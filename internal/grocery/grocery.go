// Package grocery is the shared household shopping list.
//
// API:
//
//	GET    /api/grocery/items        the list: unchecked items first, oldest first
//	POST   /api/grocery/items        {"name": "milk"}; adding an unchecked duplicate returns the existing item
//	PATCH  /api/grocery/items/{id}   {"done": true} checks it off, {"done": false} puts it back
//	DELETE /api/grocery/items/{id}   removes one item
//	DELETE /api/grocery/done         removes every checked item
package grocery

import (
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ckbrewer33/hearth/internal/httpx"
)

//go:embed migrations/*.sql
var migrations embed.FS

const maxNameLen = 100

type Item struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Done      bool       `json:"done"`
	CreatedAt time.Time  `json:"createdAt"`
	DoneAt    *time.Time `json:"doneAt"`
}

type Module struct {
	db  *sql.DB
	now func() time.Time // replaceable in tests
}

func New(db *sql.DB) *Module {
	return &Module{db: db, now: time.Now}
}

func (m *Module) Name() string { return "grocery" }

func (m *Module) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the folder is embedded at compile time, so this can't happen
	}
	return sub
}

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/grocery/items", m.handleList)
	mux.HandleFunc("POST /api/grocery/items", m.handleAdd)
	mux.HandleFunc("PATCH /api/grocery/items/{id}", m.handleUpdate)
	mux.HandleFunc("DELETE /api/grocery/items/{id}", m.handleRemove)
	mux.HandleFunc("DELETE /api/grocery/done", m.handleClearDone)
}

// ---- handlers ----

func (m *Module) handleList(w http.ResponseWriter, r *http.Request) {
	items, err := m.list()
	if err != nil {
		internalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) handleAdd(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	name := strings.Join(strings.Fields(body.Name), " ") // trim and collapse inner whitespace
	if name == "" {
		httpx.Error(w, http.StatusBadRequest, "name is required")
		return
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		httpx.Error(w, http.StatusBadRequest, "name is too long (100 characters at most)")
		return
	}

	// Two people adding "milk" should get one milk.
	existing, err := m.findUnchecked(name)
	if err != nil {
		internalError(w, err)
		return
	}
	if existing != nil {
		httpx.JSON(w, http.StatusOK, existing)
		return
	}

	res, err := m.db.Exec(`INSERT INTO grocery_items (name, created_at) VALUES (?, ?)`, name, stamp(m.now()))
	if err != nil {
		internalError(w, err)
		return
	}
	id, _ := res.LastInsertId()
	item, err := m.get(id)
	if err != nil {
		internalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (m *Module) handleUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Done *bool `json:"done"` // pointer, so a missing field is an error rather than false
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	if body.Done == nil {
		httpx.Error(w, http.StatusBadRequest, `"done" is required`)
		return
	}

	var doneAt any // NULL when unchecking
	if *body.Done {
		doneAt = stamp(m.now())
	}
	res, err := m.db.Exec(`UPDATE grocery_items SET done = ?, done_at = ? WHERE id = ?`, *body.Done, doneAt, id)
	if err != nil {
		internalError(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusNotFound, "no such item")
		return
	}
	item, err := m.get(id)
	if err != nil {
		internalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (m *Module) handleRemove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	res, err := m.db.Exec(`DELETE FROM grocery_items WHERE id = ?`, id)
	if err != nil {
		internalError(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusNotFound, "no such item")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *Module) handleClearDone(w http.ResponseWriter, r *http.Request) {
	res, err := m.db.Exec(`DELETE FROM grocery_items WHERE done = 1`)
	if err != nil {
		internalError(w, err)
		return
	}
	n, _ := res.RowsAffected()
	httpx.JSON(w, http.StatusOK, map[string]int64{"removed": n})
}

// ---- queries ----

const selectItem = `SELECT id, name, done, created_at, done_at FROM grocery_items`

func (m *Module) list() ([]Item, error) {
	rows, err := m.db.Query(selectItem + ` ORDER BY done, created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []Item{} // not nil, so an empty list is [] in JSON rather than null
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (m *Module) get(id int64) (Item, error) {
	return scanItem(m.db.QueryRow(selectItem+` WHERE id = ?`, id))
}

// findUnchecked returns the unchecked item with this name (ignoring case), or nil.
func (m *Module) findUnchecked(name string) (*Item, error) {
	item, err := scanItem(m.db.QueryRow(selectItem+` WHERE done = 0 AND lower(name) = lower(?) LIMIT 1`, name))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// scanner is satisfied by both *sql.Row and *sql.Rows.
type scanner interface{ Scan(dest ...any) error }

func scanItem(s scanner) (Item, error) {
	var (
		item      Item
		createdAt string
		doneAt    sql.NullString
	)
	if err := s.Scan(&item.ID, &item.Name, &item.Done, &createdAt, &doneAt); err != nil {
		return Item{}, err
	}
	var err error
	if item.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
		return Item{}, err
	}
	if doneAt.Valid {
		t, err := time.Parse(time.RFC3339Nano, doneAt.String)
		if err != nil {
			return Item{}, err
		}
		item.DoneAt = &t
	}
	return item, nil
}

// ---- helpers ----

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(w, http.StatusBadRequest, "invalid item id")
		return 0, false
	}
	return id, true
}

func internalError(w http.ResponseWriter, err error) {
	slog.Error("grocery", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "something went wrong")
}
