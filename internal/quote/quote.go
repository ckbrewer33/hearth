// Package quote keeps the family's quotes (a scripture, a saying) and picks
// the one the wall shows all day.
//
// Today's quote is picked the first time it's asked for each day and saved,
// so every screen shows the same one, also after a restart. Quotes that were
// never shown go first, oldest first; then the one shown longest ago.
//
// API:
//
//	GET    /api/quote         every quote, oldest first
//	POST   /api/quote         {"text": "...", "source": "Psalm 118:24"}; source is optional
//	PUT    /api/quote/{id}    the same body, replacing the quote
//	DELETE /api/quote/{id}    removes one; if it was today's, the next one takes over
//	GET    /api/quote/today   {"quote": {...}}, or {"quote": null} when there are none
package quote

import (
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ckbrewer33/hearth/internal/httpx"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	maxTextLen   = 200
	maxSourceLen = 80
)

type Quote struct {
	ID     int64  `json:"id"`
	Text   string `json:"text"`
	Source string `json:"source"` // "" if not given
}

type Module struct {
	db  *sql.DB
	now func() time.Time // replaceable in tests
}

func New(db *sql.DB) *Module {
	return &Module{db: db, now: time.Now}
}

func (m *Module) Name() string { return "quote" }

func (m *Module) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the folder is embedded at compile time, so this can't happen
	}
	return sub
}

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/quote", m.handleList)
	mux.HandleFunc("POST /api/quote", m.handleAdd)
	mux.HandleFunc("PUT /api/quote/{id}", m.handleReplace)
	mux.HandleFunc("DELETE /api/quote/{id}", m.handleRemove)
	mux.HandleFunc("GET /api/quote/today", m.handleToday)
}

// ---- handlers ----

func (m *Module) handleList(w http.ResponseWriter, r *http.Request) {
	quotes, err := m.list()
	if err != nil {
		httpx.InternalError(w, "quote", err)
		return
	}
	httpx.JSON(w, http.StatusOK, quotes)
}

func (m *Module) handleAdd(w http.ResponseWriter, r *http.Request) {
	q, ok := readQuote(w, r)
	if !ok {
		return
	}
	res, err := m.db.Exec(`INSERT INTO quote_items (text, source, created_at) VALUES (?, ?, ?)`,
		q.Text, q.Source, m.now().UTC().Format(time.RFC3339))
	if err != nil {
		httpx.InternalError(w, "quote", err)
		return
	}
	q.ID, _ = res.LastInsertId()
	httpx.JSON(w, http.StatusCreated, q)
}

func (m *Module) handleReplace(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	q, ok := readQuote(w, r)
	if !ok {
		return
	}
	res, err := m.db.Exec(`UPDATE quote_items SET text = ?, source = ? WHERE id = ?`, q.Text, q.Source, id)
	if err != nil {
		httpx.InternalError(w, "quote", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusNotFound, "no such quote")
		return
	}
	q.ID = id
	httpx.JSON(w, http.StatusOK, q)
}

func (m *Module) handleRemove(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	res, err := m.db.Exec(`DELETE FROM quote_items WHERE id = ?`, id)
	if err != nil {
		httpx.InternalError(w, "quote", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusNotFound, "no such quote")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *Module) handleToday(w http.ResponseWriter, r *http.Request) {
	q, err := m.today()
	if err != nil {
		httpx.InternalError(w, "quote", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]*Quote{"quote": q})
}

// readQuote decodes and checks a POST or PUT body, writing the error if it's bad.
func readQuote(w http.ResponseWriter, r *http.Request) (Quote, bool) {
	var body struct {
		Text   string `json:"text"`
		Source string `json:"source"`
	}
	if !httpx.Decode(w, r, &body) {
		return Quote{}, false
	}
	// Trim and collapse inner whitespace, line breaks included: the wall has room for a few lines, not a poem.
	q := Quote{
		Text:   strings.Join(strings.Fields(body.Text), " "),
		Source: strings.Join(strings.Fields(body.Source), " "),
	}
	switch {
	case q.Text == "":
		httpx.Error(w, http.StatusBadRequest, "text is required")
	case utf8.RuneCountInString(q.Text) > maxTextLen:
		httpx.Error(w, http.StatusBadRequest, "text is too long (200 characters at most)")
	case utf8.RuneCountInString(q.Source) > maxSourceLen:
		httpx.Error(w, http.StatusBadRequest, "source is too long (80 characters at most)")
	default:
		return q, true
	}
	return Quote{}, false
}

// ---- queries ----

func (m *Module) list() ([]Quote, error) {
	rows, err := m.db.Query(`SELECT id, text, source FROM quote_items ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	quotes := []Quote{} // not nil, so an empty list is [] in JSON rather than null
	for rows.Next() {
		var q Quote
		if err := rows.Scan(&q.ID, &q.Text, &q.Source); err != nil {
			return nil, err
		}
		quotes = append(quotes, q)
	}
	return quotes, rows.Err()
}

// today returns the quote for the household's current date, picking and saving
// it if today has none yet; nil when there are no quotes.
func (m *Module) today() (*Quote, error) {
	date := m.now().Format("2006-01-02")
	var q Quote
	err := m.db.QueryRow(`SELECT id, text, source FROM quote_items WHERE shown_on = ?`, date).Scan(&q.ID, &q.Text, &q.Source)
	if errors.Is(err, sql.ErrNoRows) {
		// Two screens can get here at once just after midnight, so a quote
		// already picked for today still comes first. Never shown (NULL) sorts before any date.
		err = m.db.QueryRow(`UPDATE quote_items SET shown_on = ?1
			WHERE id = (SELECT id FROM quote_items ORDER BY shown_on IS ?1 DESC, shown_on, id LIMIT 1)
			RETURNING id, text, source`, date).Scan(&q.ID, &q.Text, &q.Source)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &q, nil
}
