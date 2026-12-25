// Package meals is the family's menu plan: one meal a day, dinner. Weeks run
// Monday to Sunday, and past ones are kept.
//
// API:
//
//	GET   /api/meals?date=2026-12-24   the week that day is in: seven days from Monday, text "" where nothing is planned
//	PATCH /api/meals/{date}            {"text": "Ham\nStuffing"} and/or {"crossedOff": true}; empty text removes the meal
package meals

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
	maxTextLen = 200
	maxLines   = 5 // what a day's box on the wall has room for
)

// Meal is one day of the plan.
type Meal struct {
	Date       string `json:"date"` // YYYY-MM-DD
	Text       string `json:"text"` // first line: the meal; the rest: side dishes; "" if nothing is planned
	CrossedOff bool   `json:"crossedOff"`
}

type Module struct{ db *sql.DB }

func New(db *sql.DB) *Module { return &Module{db: db} }

func (m *Module) Name() string { return "meals" }

func (m *Module) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // the folder is embedded at compile time, so this can't happen
	}
	return sub
}

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/meals", m.handleWeek)
	mux.HandleFunc("PATCH /api/meals/{date}", m.handleChange)
}

// ---- handlers ----

func (m *Module) handleWeek(w http.ResponseWriter, r *http.Request) {
	day, ok := readDate(w, r.URL.Query().Get("date"))
	if !ok {
		return
	}
	week, err := m.week(day)
	if err != nil {
		httpx.InternalError(w, "meals", err)
		return
	}
	httpx.JSON(w, http.StatusOK, week)
}

func (m *Module) handleChange(w http.ResponseWriter, r *http.Request) {
	day, ok := readDate(w, r.PathValue("date"))
	if !ok {
		return
	}
	var body struct {
		Text       *string `json:"text"` // pointers, so a field left out stays as it was
		CrossedOff *bool   `json:"crossedOff"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	date := day.Format(time.DateOnly)

	var err error
	switch {
	case body.Text != nil:
		text := cleanText(*body.Text)
		if strings.Count(text, "\n") >= maxLines {
			httpx.Error(w, http.StatusBadRequest, "too many lines (5 at most)")
			return
		}
		if utf8.RuneCountInString(text) > maxTextLen {
			httpx.Error(w, http.StatusBadRequest, "too long (200 characters at most)")
			return
		}
		if text == "" {
			_, err = m.db.Exec(`DELETE FROM meals WHERE date = ?`, date)
			break
		}
		_, err = m.db.Exec(`INSERT INTO meals (date, text, crossed_off) VALUES (?1, ?2, coalesce(?3, 0))
			ON CONFLICT (date) DO UPDATE SET text = excluded.text, crossed_off = coalesce(?3, crossed_off)`,
			date, text, body.CrossedOff)
	case body.CrossedOff != nil:
		var res sql.Result
		res, err = m.db.Exec(`UPDATE meals SET crossed_off = ? WHERE date = ?`, *body.CrossedOff, date)
		if err != nil {
			break
		}
		if n, _ := res.RowsAffected(); n == 0 {
			httpx.Error(w, http.StatusNotFound, "no meal on that day")
			return
		}
	default:
		httpx.Error(w, http.StatusBadRequest, `"text" or "crossedOff" is required`)
		return
	}
	if err != nil {
		httpx.InternalError(w, "meals", err)
		return
	}

	meal, err := m.get(date)
	if err != nil {
		httpx.InternalError(w, "meals", err)
		return
	}
	httpx.JSON(w, http.StatusOK, meal)
}

// readDate checks a YYYY-MM-DD date, writing the error if it's bad.
func readDate(w http.ResponseWriter, s string) (time.Time, bool) {
	day, err := time.Parse(time.DateOnly, s)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "date must be a real day, like 2026-12-24")
		return time.Time{}, false
	}
	return day, true
}

// cleanText tidies the spaces in each line and drops the blank ones.
func cleanText(s string) string {
	var lines []string
	for line := range strings.Lines(s) {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// ---- queries ----

// week returns the seven days, Monday first, of the week day is in.
func (m *Module) week(day time.Time) ([]Meal, error) {
	monday := day.AddDate(0, 0, -(int(day.Weekday())+6)%7) // Weekday counts from Sunday
	week := make([]Meal, 7)
	at := map[string]*Meal{}
	for i := range week {
		week[i].Date = monday.AddDate(0, 0, i).Format(time.DateOnly)
		at[week[i].Date] = &week[i]
	}

	rows, err := m.db.Query(`SELECT date, text, crossed_off FROM meals WHERE date BETWEEN ? AND ?`, week[0].Date, week[6].Date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var meal Meal
		if err := rows.Scan(&meal.Date, &meal.Text, &meal.CrossedOff); err != nil {
			return nil, err
		}
		*at[meal.Date] = meal
	}
	return week, rows.Err()
}

// get returns one day, with no text if nothing is planned.
func (m *Module) get(date string) (Meal, error) {
	meal := Meal{Date: date}
	err := m.db.QueryRow(`SELECT text, crossed_off FROM meals WHERE date = ?`, date).Scan(&meal.Text, &meal.CrossedOff)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return meal, err
}
