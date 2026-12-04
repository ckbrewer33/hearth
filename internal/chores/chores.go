// Package chores keeps each person's chores and which ones are done each day.
//
// A chore repeats every day ("daily"), on chosen weekdays ("weekly"), or
// happens once ("once"). A one-off chore shows from its date until the day
// it's done, so a missed one carries over.
//
// API:
//
//	GET    /api/chores                    every chore (for Settings)
//	POST   /api/chores                    {"personId", "title", "repeat", "weekdays", "onDate"}
//	DELETE /api/chores/{id}
//	GET    /api/chores/day?date=YYYY-MM-DD    that day's chores, grouped by person (date defaults to today)
//	PUT    /api/chores/{id}/done          {"date": "YYYY-MM-DD", "done": true|false}
package chores

import (
	"database/sql"
	"embed"
	"io/fs"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ckbrewer33/hearth/internal/httpx"
	"github.com/ckbrewer33/hearth/internal/people"
)

//go:embed migrations/*.sql
var migrations embed.FS

const dateLayout = "2006-01-02"

type Chore struct {
	ID       int64   `json:"id"`
	PersonID int64   `json:"personId"`
	Title    string  `json:"title"`
	Repeat   string  `json:"repeat"`   // "daily", "weekly" or "once"
	Weekdays int     `json:"weekdays"` // "weekly": bit 0 = Sunday ... bit 6 = Saturday
	OnDate   *string `json:"onDate"`   // "once": YYYY-MM-DD
}

// DayChore is a chore as shown on a given day.
type DayChore struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

type PersonDay struct {
	Person people.Person `json:"person"`
	Chores []DayChore    `json:"chores"`
}

type Module struct {
	db     *sql.DB
	people *people.Module
	now    func() time.Time
}

func New(db *sql.DB, p *people.Module) *Module {
	return &Module{db: db, people: p, now: time.Now}
}

func (m *Module) Name() string { return "chores" }

func (m *Module) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/chores", m.handleList)
	mux.HandleFunc("POST /api/chores", m.handleAdd)
	mux.HandleFunc("DELETE /api/chores/{id}", m.handleRemove)
	mux.HandleFunc("GET /api/chores/day", m.handleDay)
	mux.HandleFunc("PUT /api/chores/{id}/done", m.handleDone)
}

// ---- handlers ----

func (m *Module) handleList(w http.ResponseWriter, r *http.Request) {
	chores, err := m.all()
	if err != nil {
		httpx.InternalError(w, "chores", err)
		return
	}
	httpx.JSON(w, http.StatusOK, chores)
}

func (m *Module) handleAdd(w http.ResponseWriter, r *http.Request) {
	var c Chore
	if !httpx.Decode(w, r, &c) {
		return
	}
	c.Title = strings.Join(strings.Fields(c.Title), " ")
	if msg := validate(&c); msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}

	res, err := m.db.Exec(`INSERT INTO chores (person_id, title, repeat, weekdays, on_date, created_at)
		SELECT ?, ?, ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM people WHERE id = ?)`,
		c.PersonID, c.Title, c.Repeat, c.Weekdays, c.OnDate, time.Now().UTC().Format(time.RFC3339), c.PersonID)
	if err != nil {
		httpx.InternalError(w, "chores", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusBadRequest, "no such person")
		return
	}
	c.ID, _ = res.LastInsertId()
	httpx.JSON(w, http.StatusCreated, c)
}

func (m *Module) handleRemove(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	res, err := m.db.Exec(`DELETE FROM chores WHERE id = ?`, id)
	if err != nil {
		httpx.InternalError(w, "chores", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusNotFound, "no such chore")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *Module) handleDay(w http.ResponseWriter, r *http.Request) {
	date, ok := m.dateParam(w, r.URL.Query().Get("date"))
	if !ok {
		return
	}
	day, err := m.day(date)
	if err != nil {
		httpx.InternalError(w, "chores", err)
		return
	}
	httpx.JSON(w, http.StatusOK, day)
}

func (m *Module) handleDone(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Date string `json:"date"`
		Done *bool  `json:"done"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	date, ok := m.dateParam(w, body.Date)
	if !ok {
		return
	}
	if body.Done == nil {
		httpx.Error(w, http.StatusBadRequest, `"done" is required`)
		return
	}

	var exists int
	if err := m.db.QueryRow(`SELECT COUNT(*) FROM chores WHERE id = ?`, id).Scan(&exists); err != nil {
		httpx.InternalError(w, "chores", err)
		return
	}
	if exists == 0 {
		httpx.Error(w, http.StatusNotFound, "no such chore")
		return
	}

	var err error
	if *body.Done {
		_, err = m.db.Exec(`INSERT INTO chore_completions (chore_id, date, done_at) VALUES (?, ?, ?)
			ON CONFLICT DO NOTHING`, id, date.Format(dateLayout), time.Now().UTC().Format(time.RFC3339))
	} else {
		_, err = m.db.Exec(`DELETE FROM chore_completions WHERE chore_id = ? AND date = ?`, id, date.Format(dateLayout))
	}
	if err != nil {
		httpx.InternalError(w, "chores", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- queries ----

func (m *Module) all() ([]Chore, error) {
	rows, err := m.db.Query(`SELECT id, person_id, title, repeat, weekdays, on_date FROM chores ORDER BY person_id, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	chores := []Chore{}
	for rows.Next() {
		var c Chore
		if err := rows.Scan(&c.ID, &c.PersonID, &c.Title, &c.Repeat, &c.Weekdays, &c.OnDate); err != nil {
			return nil, err
		}
		chores = append(chores, c)
	}
	return chores, rows.Err()
}

// day lists everyone's chores for a date. People with nothing to do that day
// are included with an empty list, so the wall can say so.
func (m *Module) day(date time.Time) ([]PersonDay, error) {
	everyone, err := m.people.List()
	if err != nil {
		return nil, err
	}
	chores, err := m.all()
	if err != nil {
		return nil, err
	}

	d := date.Format(dateLayout)
	doneOn, err := m.completions(`SELECT chore_id, date FROM chore_completions WHERE date <= ?`, d)
	if err != nil {
		return nil, err
	}

	byPerson := map[int64][]DayChore{}
	for _, c := range chores {
		if !c.dueOn(date, doneOn[c.ID]) {
			continue
		}
		byPerson[c.PersonID] = append(byPerson[c.PersonID], DayChore{ID: c.ID, Title: c.Title, Done: doneOn[c.ID][d]})
	}

	result := []PersonDay{}
	for _, p := range everyone {
		list := byPerson[p.ID]
		if list == nil {
			list = []DayChore{}
		}
		result = append(result, PersonDay{Person: p, Chores: list})
	}
	return result, nil
}

// completions maps chore id → the dates it was done.
func (m *Module) completions(query string, args ...any) (map[int64]map[string]bool, error) {
	rows, err := m.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[int64]map[string]bool{}
	for rows.Next() {
		var id int64
		var date string
		if err := rows.Scan(&id, &date); err != nil {
			return nil, err
		}
		if out[id] == nil {
			out[id] = map[string]bool{}
		}
		out[id][date] = true
	}
	return out, rows.Err()
}

// dueOn reports whether the chore shows on date. doneOn holds the dates it
// was done (up to and including date).
func (c Chore) dueOn(date time.Time, doneOn map[string]bool) bool {
	switch c.Repeat {
	case "daily":
		return true
	case "weekly":
		return c.Weekdays&(1<<int(date.Weekday())) != 0
	case "once":
		d := date.Format(dateLayout)
		if c.OnDate == nil || *c.OnDate > d {
			return false
		}
		// Shows until it's done, and on the day it was done.
		for doneDate := range doneOn {
			if doneDate < d {
				return false
			}
		}
		return true
	}
	return false
}

// ---- helpers ----

func validate(c *Chore) string {
	switch {
	case c.Title == "":
		return "title is required"
	case utf8.RuneCountInString(c.Title) > 60:
		return "title is too long (60 characters at most)"
	case c.PersonID <= 0:
		return "personId is required"
	}
	switch c.Repeat {
	case "daily":
		c.Weekdays, c.OnDate = 0, nil
	case "weekly":
		if c.Weekdays < 1 || c.Weekdays > 127 {
			return "pick at least one weekday"
		}
		c.OnDate = nil
	case "once":
		if c.OnDate == nil {
			return "onDate is required for a one-off chore"
		}
		if _, err := time.Parse(dateLayout, *c.OnDate); err != nil {
			return "onDate must be YYYY-MM-DD"
		}
		c.Weekdays = 0
	default:
		return `repeat must be "daily", "weekly" or "once"`
	}
	return ""
}

// dateParam parses a YYYY-MM-DD date, defaulting to today in the server's
// time zone (the Pi's, which is the household's).
func (m *Module) dateParam(w http.ResponseWriter, s string) (time.Time, bool) {
	if s == "" {
		now := m.now()
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), true
	}
	d, err := time.Parse(dateLayout, s)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return time.Time{}, false
	}
	return d, true
}
