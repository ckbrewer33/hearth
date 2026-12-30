// Package drawing keeps the pictures made on the wall's Draw page.
//
// Each drawing is one flat PNG file. Anyone at the wall may make one, carry
// on with one or delete one (kids have no PIN), so uploads are checked and
// capped here.
//
// API:
//
//	GET    /api/drawing              every drawing, most recently changed first
//	POST   /api/drawing              a PNG as the body; makes a new drawing
//	PUT    /api/drawing/{id}         a PNG as the body; replaces the picture
//	GET    /api/drawing/{id}/file    the picture itself
//	DELETE /api/drawing/{id}
package drawing

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/ckbrewer33/hearth/internal/disk"
	"github.com/ckbrewer33/hearth/internal/httpx"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	maxBytes = 10 << 20 // more than the wall's 1920×1080 canvas can ever need
	maxSide  = 4096     // pixels; a small file can claim a size that would choke the wall

	// Fixed width, so times sort as text.
	timeFormat = "2006-01-02T15:04:05.000Z"
)

type Drawing struct {
	ID        int64  `json:"id"`
	URL       string `json:"url"`
	UpdatedAt string `json:"updatedAt"`
}

type Module struct {
	db      *sql.DB
	dir     string
	minFree uint64 // disk space uploads must leave; tests raise it
}

// New stores drawings in dir, creating it if needed.
func New(db *sql.DB, dir string) *Module {
	// Half-written saves from a power cut.
	stale, _ := filepath.Glob(filepath.Join(dir, "*.tmp"))
	for _, path := range stale {
		os.Remove(path)
	}
	return &Module{db: db, dir: dir, minFree: disk.MinFree}
}

func (m *Module) Name() string { return "drawing" }

func (m *Module) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/drawing", m.handleList)
	mux.HandleFunc("POST /api/drawing", m.handleCreate)
	mux.HandleFunc("PUT /api/drawing/{id}", m.handleReplace)
	mux.HandleFunc("GET /api/drawing/{id}/file", m.handleFile)
	mux.HandleFunc("DELETE /api/drawing/{id}", m.handleRemove)
}

// ---- handlers ----

func (m *Module) handleList(w http.ResponseWriter, r *http.Request) {
	rows, err := m.db.Query(`SELECT id, version, updated_at FROM drawing_drawings ORDER BY updated_at DESC, id DESC`)
	if err != nil {
		httpx.InternalError(w, "drawing", err)
		return
	}
	defer rows.Close()

	drawings := []Drawing{}
	for rows.Next() {
		var id, version int64
		var updated string
		if err := rows.Scan(&id, &version, &updated); err != nil {
			httpx.InternalError(w, "drawing", err)
			return
		}
		drawings = append(drawings, describe(id, version, updated))
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, "drawing", err)
		return
	}
	httpx.JSON(w, http.StatusOK, drawings)
}

func (m *Module) handleCreate(w http.ResponseWriter, r *http.Request) {
	if !disk.Ready(w, "drawing", m.dir, m.minFree) {
		return
	}
	picture, ok := readPNG(w, r)
	if !ok {
		return
	}
	file := randomName() + ".png"
	if err := m.write(file, picture); err != nil {
		httpx.InternalError(w, "drawing", err)
		return
	}
	updated := time.Now().UTC().Format(timeFormat)
	res, err := m.db.Exec(`INSERT INTO drawing_drawings (file, updated_at) VALUES (?, ?)`, file, updated)
	if err != nil {
		os.Remove(filepath.Join(m.dir, file))
		httpx.InternalError(w, "drawing", err)
		return
	}
	id, _ := res.LastInsertId()
	httpx.JSON(w, http.StatusCreated, describe(id, 1, updated))
}

func (m *Module) handleReplace(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	file, _, ok := m.find(w, id)
	if !ok {
		return
	}
	if !disk.Ready(w, "drawing", m.dir, m.minFree) {
		return
	}
	picture, ok := readPNG(w, r)
	if !ok {
		return
	}
	// The file first, then the version: a version must never be served with an older picture.
	if err := m.write(file, picture); err != nil {
		httpx.InternalError(w, "drawing", err)
		return
	}
	updated := time.Now().UTC().Format(timeFormat)
	var version int64
	err := m.db.QueryRow(`UPDATE drawing_drawings SET version = version + 1, updated_at = ? WHERE id = ? RETURNING version`,
		updated, id).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		// Deleted while this was saving, so the file just written belongs to nothing.
		os.Remove(filepath.Join(m.dir, file))
		httpx.Error(w, http.StatusNotFound, "no such drawing")
		return
	}
	if err != nil {
		httpx.InternalError(w, "drawing", err)
		return
	}
	httpx.JSON(w, http.StatusOK, describe(id, version, updated))
}

func (m *Module) handleFile(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	file, version, ok := m.find(w, id)
	if !ok {
		return
	}
	// Browsers check back every time: the picture changes. The ETag matters
	// because file times only compare to the second, and saves come faster.
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", fmt.Sprintf(`"%d-%d"`, id, version))
	http.ServeFile(w, r, filepath.Join(m.dir, file))
}

func (m *Module) handleRemove(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	var file string
	err := m.db.QueryRow(`DELETE FROM drawing_drawings WHERE id = ? RETURNING file`, id).Scan(&file)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "no such drawing")
		return
	}
	if err != nil {
		httpx.InternalError(w, "drawing", err)
		return
	}
	if err := os.Remove(filepath.Join(m.dir, file)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		httpx.InternalError(w, "drawing", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- helpers ----

// find looks up a drawing's file and version. On failure it has already
// written the response; the handler should just return.
func (m *Module) find(w http.ResponseWriter, id int64) (file string, version int64, ok bool) {
	err := m.db.QueryRow(`SELECT file, version FROM drawing_drawings WHERE id = ?`, id).Scan(&file, &version)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "no such drawing")
		return "", 0, false
	}
	if err != nil {
		httpx.InternalError(w, "drawing", err)
		return "", 0, false
	}
	return file, version, true
}

// readPNG reads the request's picture, refusing anything that isn't a PNG of
// a sensible size. On failure it has already written the response.
func readPNG(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	picture, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
		httpx.Error(w, http.StatusRequestEntityTooLarge, "drawing is too large (10 MB at most)")
		return nil, false
	}
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "upload interrupted")
		return nil, false
	}
	size, err := png.DecodeConfig(bytes.NewReader(picture))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "not a PNG image")
		return nil, false
	}
	if size.Width > maxSide || size.Height > maxSide {
		httpx.Error(w, http.StatusBadRequest, "drawing has too many pixels (4096×4096 at most)")
		return nil, false
	}
	return picture, true
}

// write puts the picture in place in one step (write beside it, then rename),
// so a failed or interrupted save leaves the last good one.
func (m *Module) write(file string, picture []byte) error {
	f, err := os.CreateTemp(m.dir, "*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // does nothing once it's renamed
	_, err = f.Write(picture)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(m.dir, file))
}

func randomName() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// describe includes the version in the URL, so a changed picture is a new address.
func describe(id, version int64, updated string) Drawing {
	return Drawing{ID: id, URL: fmt.Sprintf("/api/drawing/%d/file?v=%d", id, version), UpdatedAt: updated}
}
