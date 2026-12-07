// Package points keeps each kid's house points, which the wall shows as an
// hourglass per kid. Parents tap to add or take away points.
//
// API:
//
//	GET  /api/points                 every kid with their points, in family order
//	POST /api/points/{personId}      {"change": 5} or {"change": -1}; never goes below 0
//	DELETE /api/points               sets everyone back to 0 (a new term)
package points

import (
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"time"

	"github.com/ckbrewer33/hearth/internal/httpx"
	"github.com/ckbrewer33/hearth/internal/people"
)

//go:embed migrations/*.sql
var migrations embed.FS

// maxChange bounds one tap, so a typo can't empty or overflow an hourglass.
const maxChange = 100

// Standing is one kid and their points.
type Standing struct {
	Person people.Person `json:"person"`
	Points int64         `json:"points"`
}

type Module struct {
	db     *sql.DB
	people *people.Module
	now    func() time.Time
}

func New(db *sql.DB, p *people.Module) *Module {
	return &Module{db: db, people: p, now: time.Now}
}

func (m *Module) Name() string { return "points" }

func (m *Module) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/points", m.handleList)
	mux.HandleFunc("POST /api/points/{id}", m.handleChange)
	mux.HandleFunc("DELETE /api/points", m.handleReset)
}

func (m *Module) handleList(w http.ResponseWriter, r *http.Request) {
	standings, err := m.list()
	if err != nil {
		httpx.InternalError(w, "points", err)
		return
	}
	httpx.JSON(w, http.StatusOK, standings)
}

func (m *Module) handleChange(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Change int64 `json:"change"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	if body.Change == 0 || body.Change < -maxChange || body.Change > maxChange {
		httpx.Error(w, http.StatusBadRequest, `"change" must be between -100 and 100, and not 0`)
		return
	}

	stamp := m.now().UTC().Format(time.RFC3339)
	if _, err := m.db.Exec(`INSERT INTO points (person_id, updated_at)
		SELECT id, ? FROM people WHERE id = ? AND role = 'kid'
		ON CONFLICT (person_id) DO NOTHING`, stamp, id); err != nil {
		httpx.InternalError(w, "points", err)
		return
	}
	// The change is applied in SQL, so two quick taps (or two screens) can't lose a point between a read and a write.
	var total int64
	err := m.db.QueryRow(`UPDATE points SET points = max(0, points + ?), updated_at = ?
		WHERE person_id = ? AND person_id IN (SELECT id FROM people WHERE role = 'kid')
		RETURNING points`, body.Change, stamp, id).Scan(&total)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "no such kid")
		return
	}
	if err != nil {
		httpx.InternalError(w, "points", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]int64{"points": total})
}

func (m *Module) handleReset(w http.ResponseWriter, r *http.Request) {
	if _, err := m.db.Exec(`DELETE FROM points`); err != nil {
		httpx.InternalError(w, "points", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// list reads the family first and the totals after, so no query runs while another's rows are open.
func (m *Module) list() ([]Standing, error) {
	family, err := m.people.List()
	if err != nil {
		return nil, err
	}
	totals := map[int64]int64{}
	rows, err := m.db.Query(`SELECT person_id, points FROM points`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, n int64
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		totals[id] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	standings := []Standing{}
	for _, p := range family {
		if p.Role == "kid" {
			standings = append(standings, Standing{Person: p, Points: totals[p.ID]})
		}
	}
	return standings, nil
}
