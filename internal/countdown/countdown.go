// Package countdown keeps the days the family is counting down to (a
// vacation, the next birthday), which the wall shows as "12 days".
//
// API:
//
//	GET    /api/countdown        every event with its next date and days left: soonest first, passed ones last
//	POST   /api/countdown        {"name": "Beach trip", "date": "2027-07-04", "yearly": false}
//	PUT    /api/countdown/{id}   the same body, replacing the event
//	DELETE /api/countdown/{id}   removes one event
package countdown

import (
	"database/sql"
	"embed"
	"io/fs"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ckbrewer33/hearth/internal/httpx"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	maxNameLen = 60
	dateLayout = "2006-01-02"
)

// Event is one countdown, with where it stands today.
type Event struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Date   string `json:"date"`   // as entered; for a yearly event, any year (a birth date works)
	Yearly bool   `json:"yearly"` // comes round every year, like a birthday
	// Next is the day being counted down to: Date itself, or for a yearly
	// event its next anniversary (today counts, so a birthday shows "today").
	Next     string `json:"next"`
	DaysLeft int    `json:"daysLeft"` // 0 is today; below 0 means a one-off event has passed
}

type Module struct {
	db  *sql.DB
	now func() time.Time // replaceable in tests
}

func New(db *sql.DB) *Module {
	return &Module{db: db, now: time.Now}
}

func (m *Module) Name() string { return "countdown" }

func (m *Module) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the folder is embedded at compile time, so this can't happen
	}
	return sub
}

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/countdown", m.handleList)
	mux.HandleFunc("POST /api/countdown", m.handleAdd)
	mux.HandleFunc("PUT /api/countdown/{id}", m.handleReplace)
	mux.HandleFunc("DELETE /api/countdown/{id}", m.handleRemove)
}

// ---- handlers ----

func (m *Module) handleList(w http.ResponseWriter, r *http.Request) {
	events, err := m.list()
	if err != nil {
		httpx.InternalError(w, "countdown", err)
		return
	}
	httpx.JSON(w, http.StatusOK, events)
}

func (m *Module) handleAdd(w http.ResponseWriter, r *http.Request) {
	in, ok := m.readEvent(w, r)
	if !ok {
		return
	}
	res, err := m.db.Exec(`INSERT INTO countdown_events (name, date, yearly, created_at) VALUES (?, ?, ?, ?)`,
		in.Name, in.Date, in.Yearly, m.now().UTC().Format(time.RFC3339))
	if err != nil {
		httpx.InternalError(w, "countdown", err)
		return
	}
	id, _ := res.LastInsertId()
	m.respondWith(w, http.StatusCreated, id)
}

func (m *Module) handleReplace(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	in, ok := m.readEvent(w, r)
	if !ok {
		return
	}
	res, err := m.db.Exec(`UPDATE countdown_events SET name = ?, date = ?, yearly = ? WHERE id = ?`,
		in.Name, in.Date, in.Yearly, id)
	if err != nil {
		httpx.InternalError(w, "countdown", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusNotFound, "no such countdown")
		return
	}
	m.respondWith(w, http.StatusOK, id)
}

func (m *Module) handleRemove(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	res, err := m.db.Exec(`DELETE FROM countdown_events WHERE id = ?`, id)
	if err != nil {
		httpx.InternalError(w, "countdown", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusNotFound, "no such countdown")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readEvent decodes and checks a POST or PUT body, writing the error if it's bad.
func (m *Module) readEvent(w http.ResponseWriter, r *http.Request) (Event, bool) {
	var body struct {
		Name   string `json:"name"`
		Date   string `json:"date"`
		Yearly bool   `json:"yearly"`
	}
	if !httpx.Decode(w, r, &body) {
		return Event{}, false
	}
	name := strings.Join(strings.Fields(body.Name), " ")
	if name == "" {
		httpx.Error(w, http.StatusBadRequest, "name is required")
		return Event{}, false
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		httpx.Error(w, http.StatusBadRequest, "name is too long (60 characters at most)")
		return Event{}, false
	}
	date, err := time.Parse(dateLayout, body.Date) // also refuses days that don't exist, like 2027-02-30
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, `"date" must be a real date, written YYYY-MM-DD`)
		return Event{}, false
	}
	// A yearly date can be long ago (a birth date); a one-off one in the past would count nothing.
	if !body.Yearly && date.Before(today(m.now())) {
		httpx.Error(w, http.StatusBadRequest, "that date has already passed")
		return Event{}, false
	}
	return Event{Name: name, Date: date.Format(dateLayout), Yearly: body.Yearly}, true
}

func (m *Module) respondWith(w http.ResponseWriter, status int, id int64) {
	events, err := m.list()
	if err != nil {
		httpx.InternalError(w, "countdown", err)
		return
	}
	for _, e := range events {
		if e.ID == id {
			httpx.JSON(w, status, e)
			return
		}
	}
	httpx.Error(w, http.StatusNotFound, "no such countdown")
}

// ---- queries ----

// list returns every event, the soonest first and passed one-offs last (most recent first).
func (m *Module) list() ([]Event, error) {
	rows, err := m.db.Query(`SELECT id, name, date, yearly FROM countdown_events`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	t := today(m.now())
	events := []Event{} // not nil, so an empty list is [] in JSON rather than null
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Name, &e.Date, &e.Yearly); err != nil {
			return nil, err
		}
		date, err := time.Parse(dateLayout, e.Date)
		if err != nil {
			return nil, err
		}
		next := date
		if e.Yearly {
			next = nextAnniversary(date, t)
		}
		e.Next = next.Format(dateLayout)
		e.DaysLeft = daysBetween(t, next)
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sort.SliceStable(events, func(i, j int) bool {
		a, b := events[i].DaysLeft, events[j].DaysLeft
		if (a < 0) != (b < 0) {
			return a >= 0 // upcoming before passed
		}
		if a < 0 {
			return a > b // passed: the most recent first
		}
		if a != b {
			return a < b
		}
		return events[i].Name < events[j].Name
	})
	return events, nil
}

// ---- dates ----
//
// Every date here is midnight UTC standing for a calendar day, so counting
// days is plain division with no daylight-saving hour to trip over.

// today is the calendar day of now, in now's own time zone (the Pi's, which is the family's).
func today(now time.Time) time.Time {
	y, mo, d := now.Date()
	return time.Date(y, mo, d, 0, 0, 0, 0, time.UTC)
}

// nextAnniversary is the first anniversary of date on or after today.
func nextAnniversary(date, today time.Time) time.Time {
	for year := today.Year(); ; year++ {
		if day := onYear(date, year); !day.Before(today) {
			return day
		}
	}
}

// onYear moves date to another year. A 29 February birthday falls on the
// 28th in other years (time.Date alone would push it to 1 March).
func onYear(date time.Time, year int) time.Time {
	_, mo, d := date.Date()
	if mo == time.February && d == 29 && !isLeap(year) {
		d = 28
	}
	return time.Date(year, mo, d, 0, 0, 0, 0, time.UTC)
}

func isLeap(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

func daysBetween(from, to time.Time) int {
	return int(to.Sub(from).Hours() / 24)
}
