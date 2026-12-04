// Package people is the family: names and colours that other features
// (chores, calendar) use to show who something belongs to.
//
// API:
//
//	GET    /api/people         everyone, in the order they were added
//	POST   /api/people         {"name": "Avery", "color": "#2fa36b"}
//	PATCH  /api/people/{id}    {"name": ...} and/or {"color": ...}
//	DELETE /api/people/{id}    also removes that person's chores
package people

import (
	"database/sql"
	"embed"
	"io/fs"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ckbrewer33/hearth/internal/httpx"
)

//go:embed migrations/*.sql
var migrations embed.FS

const maxNameLen = 40

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

type Person struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type Module struct{ db *sql.DB }

func New(db *sql.DB) *Module { return &Module{db: db} }

func (m *Module) Name() string { return "people" }

func (m *Module) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/people", m.handleList)
	mux.HandleFunc("POST /api/people", m.handleAdd)
	mux.HandleFunc("PATCH /api/people/{id}", m.handleUpdate)
	mux.HandleFunc("DELETE /api/people/{id}", m.handleRemove)
}

// List returns everyone. Other features use it to attach names and colours.
func (m *Module) List() ([]Person, error) {
	rows, err := m.db.Query(`SELECT id, name, color FROM people ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	people := []Person{}
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.Name, &p.Color); err != nil {
			return nil, err
		}
		people = append(people, p)
	}
	return people, rows.Err()
}

func (m *Module) handleList(w http.ResponseWriter, r *http.Request) {
	people, err := m.List()
	if err != nil {
		httpx.InternalError(w, "people", err)
		return
	}
	httpx.JSON(w, http.StatusOK, people)
}

func (m *Module) handleAdd(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	name, color, msg := clean(body.Name, body.Color)
	if msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}

	res, err := m.db.Exec(`INSERT INTO people (name, color, created_at) VALUES (?, ?, ?)`,
		name, color, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		httpx.InternalError(w, "people", err)
		return
	}
	id, _ := res.LastInsertId()
	httpx.JSON(w, http.StatusCreated, Person{ID: id, Name: name, Color: color})
}

func (m *Module) handleUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Name  *string `json:"name"`
		Color *string `json:"color"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}

	var p Person
	err := m.db.QueryRow(`SELECT id, name, color FROM people WHERE id = ?`, id).Scan(&p.ID, &p.Name, &p.Color)
	if err == sql.ErrNoRows {
		httpx.Error(w, http.StatusNotFound, "no such person")
		return
	}
	if err != nil {
		httpx.InternalError(w, "people", err)
		return
	}
	if body.Name != nil {
		p.Name = *body.Name
	}
	if body.Color != nil {
		p.Color = *body.Color
	}
	name, color, msg := clean(p.Name, p.Color)
	if msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}
	if _, err := m.db.Exec(`UPDATE people SET name = ?, color = ? WHERE id = ?`, name, color, id); err != nil {
		httpx.InternalError(w, "people", err)
		return
	}
	httpx.JSON(w, http.StatusOK, Person{ID: id, Name: name, Color: color})
}

func (m *Module) handleRemove(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	res, err := m.db.Exec(`DELETE FROM people WHERE id = ?`, id)
	if err != nil {
		httpx.InternalError(w, "people", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusNotFound, "no such person")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// clean normalises and checks a name and colour, returning a message if either is invalid.
func clean(name, color string) (string, string, string) {
	name = strings.Join(strings.Fields(name), " ")
	color = strings.ToLower(strings.TrimSpace(color))
	switch {
	case name == "":
		return "", "", "name is required"
	case utf8.RuneCountInString(name) > maxNameLen:
		return "", "", "name is too long (40 characters at most)"
	case !hexColor.MatchString(color):
		return "", "", `color must look like "#2fa36b"`
	}
	return name, color, ""
}
