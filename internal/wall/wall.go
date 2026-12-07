// Package wall keeps choices about the wall's frame: for now, which pages the
// menu down the left hides. It's kept on the server, so a parent can change
// it from a phone and the wall follows.
//
// The page ids belong to the web app (wall/Wall.tsx); the server only checks
// they look like ids. Hidden pages are stored rather than shown ones, so a
// page added later shows until a parent hides it.
//
// API:
//
//	GET /api/wall/menu    {"hidden": ["points"]}
//	PUT /api/wall/menu    {"hidden": [...]}
package wall

import (
	"io/fs"
	"net/http"
	"regexp"

	"github.com/ckbrewer33/hearth/internal/httpx"
	"github.com/ckbrewer33/hearth/internal/module"
	"github.com/ckbrewer33/hearth/internal/settings"
)

const menuKey = "wall.menu"

var pageID = regexp.MustCompile(`^[a-z]{1,30}$`)

type Menu struct {
	Hidden []string `json:"hidden"`
}

type Module struct{ settings *settings.Store }

func New(s *settings.Store) *Module { return &Module{settings: s} }

func (m *Module) Name() string      { return "wall" }
func (m *Module) Migrations() fs.FS { return module.NoTables } // kept in the settings store

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/wall/menu", m.handleGet)
	mux.HandleFunc("PUT /api/wall/menu", m.handlePut)
}

func (m *Module) handleGet(w http.ResponseWriter, r *http.Request) {
	menu := Menu{Hidden: []string{}}
	if _, err := m.settings.Get(menuKey, &menu); err != nil {
		httpx.InternalError(w, "wall", err)
		return
	}
	httpx.JSON(w, http.StatusOK, menu)
}

func (m *Module) handlePut(w http.ResponseWriter, r *http.Request) {
	var menu Menu
	if !httpx.Decode(w, r, &menu) {
		return
	}
	if menu.Hidden == nil {
		menu.Hidden = []string{}
	}
	if len(menu.Hidden) > 50 {
		httpx.Error(w, http.StatusBadRequest, "too many pages")
		return
	}
	for _, id := range menu.Hidden {
		if !pageID.MatchString(id) {
			httpx.Error(w, http.StatusBadRequest, "page ids are lowercase letters, like \"points\"")
			return
		}
	}
	if err := m.settings.Set(menuKey, menu); err != nil {
		httpx.InternalError(w, "wall", err)
		return
	}
	httpx.JSON(w, http.StatusOK, menu)
}
