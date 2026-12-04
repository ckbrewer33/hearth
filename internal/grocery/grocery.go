// Package grocery is the shared household shopping list.
//
// API:
//
//	GET    /api/grocery/items        the list: unchecked items first, oldest first
//	POST   /api/grocery/items        {"name": "milk"}; adding an unchecked duplicate returns the existing item
//	PATCH  /api/grocery/items/{id}   {"done": true} checks it off, {"done": false} puts it back
//	DELETE /api/grocery/items/{id}   removes one item
//	DELETE /api/grocery/done         removes every checked item
//
// The list can also be kept in step with a Google Tasks list, so it can be
// edited from the Google Tasks app on a phone; see sync.go for that and its routes.
package grocery

import (
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ckbrewer33/hearth/internal/google"
	"github.com/ckbrewer33/hearth/internal/httpx"
	"github.com/ckbrewer33/hearth/internal/settings"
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
	db       *sql.DB
	settings *settings.Store
	google   *google.Google
	now      func() time.Time // replaceable in tests

	syncing sync.Mutex    // one Google sync at a time
	nudge   chan struct{} // a local change: sync soon

	statusMu sync.Mutex
	status   syncStatus
}

func New(db *sql.DB, store *settings.Store, g *google.Google) *Module {
	return &Module{db: db, settings: store, google: g, now: time.Now, nudge: make(chan struct{}, 1)}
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
	m.syncRoutes(mux)
}

// ---- handlers ----

func (m *Module) handleList(w http.ResponseWriter, r *http.Request) {
	items, err := m.list()
	if err != nil {
		httpx.InternalError(w, "grocery", err)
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
		httpx.InternalError(w, "grocery", err)
		return
	}
	if existing != nil {
		httpx.JSON(w, http.StatusOK, existing)
		return
	}

	res, err := m.db.Exec(`INSERT INTO grocery_items (name, created_at, changes) VALUES (?, ?, 1)`, name, stamp(m.now()))
	if err != nil {
		httpx.InternalError(w, "grocery", err)
		return
	}
	id, _ := res.LastInsertId()
	item, err := m.get(id)
	if err != nil {
		httpx.InternalError(w, "grocery", err)
		return
	}
	m.changed()
	httpx.JSON(w, http.StatusCreated, item)
}

func (m *Module) handleUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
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
	res, err := m.db.Exec(`UPDATE grocery_items SET done = ?, done_at = ?, changes = changes + 1
		WHERE id = ? AND deleted = 0`, *body.Done, doneAt, id)
	if err != nil {
		httpx.InternalError(w, "grocery", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusNotFound, "no such item")
		return
	}
	item, err := m.get(id)
	if err != nil {
		httpx.InternalError(w, "grocery", err)
		return
	}
	m.changed()
	httpx.JSON(w, http.StatusOK, item)
}

func (m *Module) handleRemove(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	n, err := m.remove(`id = ?`, id)
	if err != nil {
		httpx.InternalError(w, "grocery", err)
		return
	}
	if n == 0 {
		httpx.Error(w, http.StatusNotFound, "no such item")
		return
	}
	m.changed()
	w.WriteHeader(http.StatusNoContent)
}

func (m *Module) handleClearDone(w http.ResponseWriter, r *http.Request) {
	n, err := m.remove(`done = 1`)
	if err != nil {
		httpx.InternalError(w, "grocery", err)
		return
	}
	m.changed()
	httpx.JSON(w, http.StatusOK, map[string]int64{"removed": n})
}

// remove takes items off the list. Items Google has never seen go at once;
// the others stay hidden, marked deleted, until the sync has told Google.
func (m *Module) remove(where string, args ...any) (int64, error) {
	tx, err := m.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	gone, err := tx.Exec(`DELETE FROM grocery_items WHERE deleted = 0 AND google_id IS NULL AND `+where, args...)
	if err != nil {
		return 0, err
	}
	hidden, err := tx.Exec(`UPDATE grocery_items SET deleted = 1, changes = changes + 1 WHERE deleted = 0 AND `+where, args...)
	if err != nil {
		return 0, err
	}
	a, _ := gone.RowsAffected()
	b, _ := hidden.RowsAffected()
	return a + b, tx.Commit()
}

// ---- queries ----

// selectItem reads the list as people see it: without items deleted but not yet synced.
const selectItem = `SELECT id, name, done, created_at, done_at FROM grocery_items WHERE deleted = 0`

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
	return scanItem(m.db.QueryRow(selectItem+` AND id = ?`, id))
}

// findUnchecked returns the unchecked item with this name (ignoring case), or nil.
func (m *Module) findUnchecked(name string) (*Item, error) {
	item, err := scanItem(m.db.QueryRow(selectItem+` AND done = 0 AND lower(name) = lower(?) LIMIT 1`, name))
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
