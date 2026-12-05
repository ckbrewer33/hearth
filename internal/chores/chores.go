// Package chores keeps the family's chores and who did them each day.
//
// A chore belongs to one or more people, who either each do it ("each":
// brush teeth) or take turns ("turns": one person per day it's due, in the
// order given, like doing the dishes). It repeats every day ("daily"), on
// chosen weekdays ("weekly"), or happens once ("once"; never "turns"). A
// one-off chore shows from its date until the day it's done, so a missed one
// carries over.
//
// Turns move on by one each day the chore is due, counted from the day the
// chore was created; changing who's in the turn order doesn't reset that count.
//
// API:
//
//	GET    /api/chores                     every chore, for Settings (with whose turn it is now and next)
//	POST   /api/chores                     {"title", "people": [ids, in turn order], "share", "repeat", "weekdays", "onDate"}
//	PUT    /api/chores/{id}                the same fields, to change a chore
//	DELETE /api/chores/{id}
//	GET    /api/chores/day?date=YYYY-MM-DD everyone's chores for that day (date defaults to today)
//	PUT    /api/chores/{id}/done           {"date", "personId", "done": true|false}
package chores

import (
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"slices"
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
	Title    string  `json:"title"`
	People   []int64 `json:"people"` // for "turns", in turn order
	Share    string  `json:"share"`  // "each" or "turns"
	Repeat   string  `json:"repeat"` // "daily", "weekly" or "once"
	Weekdays int     `json:"weekdays"`
	OnDate   *string `json:"onDate"`
	StartsOn string  `json:"startsOn"`

	// For "turns": whose turn it is today (or on the next day it's due), and the time after.
	TurnNow  *int64 `json:"turnNow,omitempty"`
	TurnNext *int64 `json:"turnNext,omitempty"`
}

// DayChore is a chore as one person sees it on a given day.
type DayChore struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
	Turns bool   `json:"turns,omitempty"` // it's this person's turn (others share the chore)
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
	mux.HandleFunc("POST /api/chores", m.handleSave)
	mux.HandleFunc("PUT /api/chores/{id}", m.handleSave)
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
	today := m.today()
	for i := range chores {
		c := &chores[i]
		if c.Share != "turns" || len(c.People) == 0 {
			continue
		}
		// Whose turn it is on the next two days it's due, from today on.
		var turns []int64
		for d := today; len(turns) < 2 && d.Before(today.AddDate(0, 0, 8)); d = d.AddDate(0, 0, 1) {
			if c.scheduledOn(d) {
				turns = append(turns, c.turnOn(d))
			}
		}
		if len(turns) == 2 {
			c.TurnNow, c.TurnNext = &turns[0], &turns[1]
		}
	}
	httpx.JSON(w, http.StatusOK, chores)
}

// handleSave adds a chore (POST) or changes one (PUT /api/chores/{id}).
func (m *Module) handleSave(w http.ResponseWriter, r *http.Request) {
	var id int64
	if r.Method == http.MethodPut {
		var ok bool
		if id, ok = httpx.PathID(w, r); !ok {
			return
		}
	}
	var c Chore
	if !httpx.Decode(w, r, &c) {
		return
	}
	c.Title = strings.Join(strings.Fields(c.Title), " ")
	if msg := validate(&c); msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}
	everyone, err := m.people.List()
	if err != nil {
		httpx.InternalError(w, "chores", err)
		return
	}
	for _, pid := range c.People {
		if !slices.ContainsFunc(everyone, func(p people.Person) bool { return p.ID == pid }) {
			httpx.Error(w, http.StatusBadRequest, "no such person")
			return
		}
	}

	id, err = m.save(id, c)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "no such chore")
		return
	}
	if err != nil {
		httpx.InternalError(w, "chores", err)
		return
	}
	saved, err := m.get(id)
	if err != nil {
		httpx.InternalError(w, "chores", err)
		return
	}
	status := http.StatusOK
	if r.Method == http.MethodPost {
		status = http.StatusCreated
	}
	httpx.JSON(w, status, saved)
}

// save inserts (id 0) or updates a chore and its people, in one transaction.
func (m *Module) save(id int64, c Chore) (int64, error) {
	tx, err := m.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if id == 0 {
		res, err := tx.Exec(`INSERT INTO chores (title, repeat, weekdays, on_date, share, starts_on, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			c.Title, c.Repeat, c.Weekdays, c.OnDate, c.Share, m.today().Format(dateLayout), time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			return 0, err
		}
		id, _ = res.LastInsertId()
	} else {
		res, err := tx.Exec(`UPDATE chores SET title = ?, repeat = ?, weekdays = ?, on_date = ?, share = ? WHERE id = ?`,
			c.Title, c.Repeat, c.Weekdays, c.OnDate, c.Share, id)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return 0, sql.ErrNoRows
		}
	}

	// Add and reorder people first, then take off the ones removed, so the
	// chore never has nobody (a trigger deletes chores left with nobody).
	for pos, pid := range c.People {
		if _, err := tx.Exec(`INSERT INTO chore_people (chore_id, person_id, position) VALUES (?, ?, ?)
			ON CONFLICT DO UPDATE SET position = excluded.position`, id, pid, pos); err != nil {
			return 0, err
		}
	}
	keep, _ := json.Marshal(c.People)
	if _, err := tx.Exec(`DELETE FROM chore_people WHERE chore_id = ? AND person_id NOT IN (SELECT value FROM json_each(?))`,
		id, string(keep)); err != nil {
		return 0, err
	}
	return id, tx.Commit()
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
		Date     string `json:"date"`
		PersonID int64  `json:"personId"`
		Done     *bool  `json:"done"`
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

	// Only a chore that person has that day can be ticked.
	day, err := m.day(date)
	if err != nil {
		httpx.InternalError(w, "chores", err)
		return
	}
	has := slices.ContainsFunc(day, func(pd PersonDay) bool {
		return pd.Person.ID == body.PersonID && slices.ContainsFunc(pd.Chores, func(c DayChore) bool { return c.ID == id })
	})
	if !has {
		httpx.Error(w, http.StatusNotFound, "that person doesn't have that chore that day")
		return
	}

	d := date.Format(dateLayout)
	if *body.Done {
		_, err = m.db.Exec(`INSERT INTO chore_ticks (chore_id, person_id, date, done_at) VALUES (?, ?, ?, ?)
			ON CONFLICT DO NOTHING`, id, body.PersonID, d, time.Now().UTC().Format(time.RFC3339))
	} else {
		_, err = m.db.Exec(`DELETE FROM chore_ticks WHERE chore_id = ? AND person_id = ? AND date = ?`, id, body.PersonID, d)
	}
	if err != nil {
		httpx.InternalError(w, "chores", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- queries ----

func (m *Module) all() ([]Chore, error) {
	rows, err := m.db.Query(`SELECT id, title, repeat, weekdays, on_date, share, starts_on FROM chores ORDER BY id`)
	if err != nil {
		return nil, err
	}
	chores := []Chore{}
	for rows.Next() {
		c := Chore{People: []int64{}}
		if err := rows.Scan(&c.ID, &c.Title, &c.Repeat, &c.Weekdays, &c.OnDate, &c.Share, &c.StartsOn); err != nil {
			rows.Close()
			return nil, err
		}
		chores = append(chores, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Read the people only after closing that query: one connection, one query at a time.
	rows, err = m.db.Query(`SELECT chore_id, person_id FROM chore_people ORDER BY chore_id, position, person_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byChore := map[int64][]int64{}
	for rows.Next() {
		var cid, pid int64
		if err := rows.Scan(&cid, &pid); err != nil {
			return nil, err
		}
		byChore[cid] = append(byChore[cid], pid)
	}
	for i := range chores {
		if p := byChore[chores[i].ID]; p != nil {
			chores[i].People = p
		}
	}
	return chores, rows.Err()
}

func (m *Module) get(id int64) (Chore, error) {
	chores, err := m.all()
	if err != nil {
		return Chore{}, err
	}
	for _, c := range chores {
		if c.ID == id {
			return c, nil
		}
	}
	return Chore{}, sql.ErrNoRows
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
	ticks, err := m.ticks(d)
	if err != nil {
		return nil, err
	}

	byPerson := map[int64][]DayChore{}
	for _, c := range chores {
		if len(c.People) == 0 || !c.scheduledOn(date) {
			continue
		}
		doers := c.People
		if c.Share == "turns" {
			doers = []int64{c.turnOn(date)}
		}
		for _, pid := range doers {
			done := ticks[tickKey{c.ID, pid}]
			if c.Repeat == "once" && doneBefore(done, d) {
				continue // done on an earlier day: it stops carrying over
			}
			byPerson[pid] = append(byPerson[pid], DayChore{
				ID: c.ID, Title: c.Title, Done: done[d], Turns: c.Share == "turns" && len(c.People) > 1,
			})
		}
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

type tickKey struct{ chore, person int64 }

// ticks maps (chore, person) to the dates they ticked it, up to and including date.
func (m *Module) ticks(date string) (map[tickKey]map[string]bool, error) {
	rows, err := m.db.Query(`SELECT chore_id, person_id, date FROM chore_ticks WHERE date <= ?`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[tickKey]map[string]bool{}
	for rows.Next() {
		var k tickKey
		var d string
		if err := rows.Scan(&k.chore, &k.person, &d); err != nil {
			return nil, err
		}
		if out[k] == nil {
			out[k] = map[string]bool{}
		}
		out[k][d] = true
	}
	return out, rows.Err()
}

func doneBefore(done map[string]bool, date string) bool {
	for d := range done {
		if d < date {
			return true
		}
	}
	return false
}

// scheduledOn reports whether the chore falls on date by its schedule. (A
// one-off chore also carries over until done; day() handles that per person.)
func (c Chore) scheduledOn(date time.Time) bool {
	switch c.Repeat {
	case "daily":
		return true
	case "weekly":
		return c.Weekdays&(1<<int(date.Weekday())) != 0
	case "once":
		return c.OnDate != nil && *c.OnDate <= date.Format(dateLayout)
	}
	return false
}

// turnOn is whose turn a "turns" chore is on date: the turn moves on by one
// for each day the chore was due since it started.
func (c Chore) turnOn(date time.Time) int64 {
	start, err := time.Parse(dateLayout, c.StartsOn)
	if err != nil {
		start = date
	}
	due := 0 // due days in [start, date); counted down if date is before start
	for d := start; d.Before(date); d = d.AddDate(0, 0, 1) {
		if c.scheduledOn(d) {
			due++
		}
	}
	for d := date; d.Before(start); d = d.AddDate(0, 0, 1) {
		if c.scheduledOn(d) {
			due--
		}
	}
	n := len(c.People)
	return c.People[((due%n)+n)%n]
}

// ---- helpers ----

func validate(c *Chore) string {
	switch {
	case c.Title == "":
		return "title is required"
	case utf8.RuneCountInString(c.Title) > 60:
		return "title is too long (60 characters at most)"
	case len(c.People) == 0:
		return "pick at least one person"
	}
	seen := map[int64]bool{}
	for _, pid := range c.People {
		if seen[pid] {
			return "each person can only be listed once"
		}
		seen[pid] = true
	}
	switch c.Share {
	case "each", "turns":
	case "":
		c.Share = "each"
	default:
		return `share must be "each" or "turns"`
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
		if c.Share == "turns" {
			return "a one-off chore can't take turns"
		}
		c.Weekdays = 0
	default:
		return `repeat must be "daily", "weekly" or "once"`
	}
	return ""
}

// today is the household's current date (the Pi's time zone), at midnight UTC
// like every other date here.
func (m *Module) today() time.Time {
	now := m.now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// dateParam parses a YYYY-MM-DD date, defaulting to today.
func (m *Module) dateParam(w http.ResponseWriter, s string) (time.Time, bool) {
	if s == "" {
		return m.today(), true
	}
	d, err := time.Parse(dateLayout, s)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return time.Time{}, false
	}
	return d, true
}
