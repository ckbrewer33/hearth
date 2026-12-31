// Package photos keeps family photos for the wall, uploaded from a phone or laptop.
//
// Files are stored as uploaded, never re-encoded: browsers apply each
// photo's EXIF orientation themselves, which re-encoding would lose.
// Uploads are checked by their content, not their file name, and must be
// JPEG, PNG or WebP. (iPhone HEIC photos are refused with advice; Safari
// normally converts them to JPEG when uploading.)
//
// API:
//
//	GET    /api/photos              every photo, newest first
//	POST   /api/photos              multipart form, one or more "photos" files
//	GET    /api/photos/{id}/file    the image itself
//	PATCH  /api/photos/{id}         {"caption": "Lake trip"}
//	DELETE /api/photos/{id}
package photos

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // registers JPEG for image.DecodeConfig
	_ "image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	_ "golang.org/x/image/webp"

	"github.com/ckbrewer33/hearth/internal/disk"
	"github.com/ckbrewer33/hearth/internal/httpx"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	maxPhotoBytes  = 40 << 20    // one photo
	maxUploadBytes = 400 << 20   // one upload request, however many photos
	maxPixels      = 100_000_000 // a small file can claim a size that would crash the wall
	maxCaptionLen  = 120
)

type Photo struct {
	ID        int64     `json:"id"`
	URL       string    `json:"url"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	Caption   string    `json:"caption"`
	CreatedAt time.Time `json:"createdAt"`
}

type Module struct {
	db      *sql.DB
	dir     string
	minFree uint64 // disk space uploads must leave; tests raise it
}

// New stores photos in dir, creating it if needed.
func New(db *sql.DB, dir string) *Module {
	return &Module{db: db, dir: dir, minFree: disk.MinFree}
}

func (m *Module) Name() string { return "photos" }

func (m *Module) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/photos", m.handleList)
	mux.HandleFunc("POST /api/photos", m.handleUpload)
	mux.HandleFunc("GET /api/photos/{id}/file", m.handleFile)
	mux.HandleFunc("PATCH /api/photos/{id}", m.handleCaption)
	mux.HandleFunc("DELETE /api/photos/{id}", m.handleRemove)
}

// ---- handlers ----

func (m *Module) handleList(w http.ResponseWriter, r *http.Request) {
	rows, err := m.db.Query(`SELECT id, width, height, caption, created_at FROM photos ORDER BY id DESC`)
	if err != nil {
		httpx.InternalError(w, "photos", err)
		return
	}
	defer rows.Close()

	photos := []Photo{}
	for rows.Next() {
		var p Photo
		var created string
		if err := rows.Scan(&p.ID, &p.Width, &p.Height, &p.Caption, &created); err != nil {
			httpx.InternalError(w, "photos", err)
			return
		}
		p.CreatedAt, _ = time.Parse(time.RFC3339, created)
		p.URL = fileURL(p.ID)
		photos = append(photos, p)
	}
	if err := rows.Err(); err != nil {
		httpx.InternalError(w, "photos", err)
		return
	}
	httpx.JSON(w, http.StatusOK, photos)
}

// handleUpload streams each file to disk as it arrives, so a batch of big
// photos never has to fit in memory. It answers with what was added and,
// per file, why anything was refused.
func (m *Module) handleUpload(w http.ResponseWriter, r *http.Request) {
	if !disk.Ready(w, "photos", m.dir, m.minFree) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	reader, err := r.MultipartReader()
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "expected a multipart form upload")
		return
	}

	type refusal struct {
		File   string `json:"file"`
		Reason string `json:"reason"`
	}
	result := struct {
		Added   []Photo   `json:"added"`
		Refused []refusal `json:"refused"`
		Error   string    `json:"error,omitempty"` // set when nothing could be added
	}{Added: []Photo{}, Refused: []refusal{}}

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "upload interrupted or too large (400 MB at most per upload)")
			return
		}
		if part.FormName() != "photos" || part.FileName() == "" {
			part.Close()
			continue
		}
		photo, reason, err := m.save(part)
		part.Close()
		if err != nil {
			httpx.InternalError(w, "photos", err)
			return
		}
		if reason != "" {
			result.Refused = append(result.Refused, refusal{File: part.FileName(), Reason: reason})
			continue
		}
		result.Added = append(result.Added, photo)
	}

	status := http.StatusCreated
	if len(result.Added) == 0 {
		status = http.StatusBadRequest
		var reasons []string
		for _, r := range result.Refused {
			reasons = append(reasons, r.File+": "+r.Reason)
		}
		result.Error = "no photos added"
		if len(reasons) > 0 {
			result.Error += ". " + strings.Join(reasons, "; ")
		}
	}
	httpx.JSON(w, status, result)
}

func (m *Module) handleFile(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	var file, contentType string
	err := m.db.QueryRow(`SELECT file, content_type FROM photos WHERE id = ?`, id).Scan(&file, &contentType)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "no such photo")
		return
	}
	if err != nil {
		httpx.InternalError(w, "photos", err)
		return
	}
	// A photo's file never changes (ids aren't reused), so browsers may keep it.
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, filepath.Join(m.dir, file))
}

func (m *Module) handleCaption(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Caption string `json:"caption"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	caption := strings.Join(strings.Fields(body.Caption), " ")
	if utf8.RuneCountInString(caption) > maxCaptionLen {
		httpx.Error(w, http.StatusBadRequest, "caption is too long (120 characters at most)")
		return
	}
	res, err := m.db.Exec(`UPDATE photos SET caption = ? WHERE id = ?`, caption, id)
	if err != nil {
		httpx.InternalError(w, "photos", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusNotFound, "no such photo")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *Module) handleRemove(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	var file string
	err := m.db.QueryRow(`DELETE FROM photos WHERE id = ? RETURNING file`, id).Scan(&file)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "no such photo")
		return
	}
	if err != nil {
		httpx.InternalError(w, "photos", err)
		return
	}
	if err := os.Remove(filepath.Join(m.dir, file)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		httpx.InternalError(w, "photos", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- saving an upload ----

// save writes one uploaded file and records it. A non-empty reason means the
// file was refused (and nothing was kept); err is for server-side failures.
func (m *Module) save(part io.Reader) (photo Photo, reason string, err error) {
	// Look at the first bytes to decide what the file really is.
	head := make([]byte, 512)
	n, err := io.ReadFull(part, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return Photo{}, "", err
	}
	head = head[:n]
	contentType, ext, reason := sniff(head)
	if reason != "" {
		return Photo{}, reason, nil
	}

	name := randomName() + ext
	path := filepath.Join(m.dir, name)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return Photo{}, "", err
	}
	keep := false
	defer func() {
		f.Close()
		if !keep {
			os.Remove(path)
		}
	}()

	written, err := io.Copy(f, io.LimitReader(io.MultiReader(bytes.NewReader(head), part), maxPhotoBytes+1))
	if err != nil {
		return Photo{}, "", err
	}
	if written > maxPhotoBytes {
		return Photo{}, "too large (40 MB at most)", nil
	}
	if err := f.Sync(); err != nil {
		return Photo{}, "", err
	}

	// Make sure it's a real image we can describe, not just the right first bytes.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return Photo{}, "", err
	}
	cfg, _, err := image.DecodeConfig(readerOnly{f})
	if err != nil {
		return Photo{}, "not a readable image", nil
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return Photo{}, "too many pixels (100 megapixels at most)", nil
	}

	created := time.Now().UTC()
	res, err := m.db.Exec(`INSERT INTO photos (file, content_type, width, height, created_at) VALUES (?, ?, ?, ?, ?)`,
		name, contentType, cfg.Width, cfg.Height, created.Format(time.RFC3339))
	if err != nil {
		return Photo{}, "", err
	}
	keep = true
	id, _ := res.LastInsertId()
	return Photo{ID: id, URL: fileURL(id), Width: cfg.Width, Height: cfg.Height, CreatedAt: created.Truncate(time.Second)}, "", nil
}

// sniff identifies a photo by its first bytes.
func sniff(head []byte) (contentType, ext, reason string) {
	switch {
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg", ".jpg", ""
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", ".png", ""
	case len(head) >= 12 && string(head[0:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return "image/webp", ".webp", ""
	case len(head) >= 12 && string(head[4:8]) == "ftyp" && isHEIF(string(head[8:12])):
		return "", "", "HEIC photos can't be shown. On iPhone, upload from Safari (it converts to JPEG), " +
			"or set Settings › Camera › Formats to Most Compatible"
	}
	return "", "", "not a JPEG, PNG or WebP image"
}

func isHEIF(brand string) bool {
	switch brand {
	case "heic", "heix", "hevc", "hevx", "heim", "heis", "mif1", "msf1":
		return true
	}
	return false
}

func randomName() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func fileURL(id int64) string { return fmt.Sprintf("/api/photos/%d/file", id) }

// readerOnly hides a file's other methods so image decoders just read it.
type readerOnly struct{ io.Reader }
