// Package server builds Hearth's HTTP handler: the health check, the version
// endpoint, every module's API routes, the parents' lock, and the React app.
package server

import (
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/ckbrewer33/hearth/internal/httpx"
	"github.com/ckbrewer33/hearth/internal/module"
)

type Config struct {
	// Version identifies this build. The wall polls /api/version and reloads
	// itself when it changes, so a deploy reaches the kiosk without a touch.
	Version string
	Modules []module.Module
	// Web is the built React app (web/dist). It may hold no index.html yet.
	Web fs.FS
	// Lock decides who may change things (see openToEveryone). Nil leaves
	// everything open, which only tests do.
	Lock Lock
}

// Lock is the parents' lock: internal/auth.
type Lock interface {
	// Unlocked reports whether r may make any change at all.
	Unlocked(r *http.Request) (bool, error)
}

// Changes anyone at the wall may make, kids included, written as the
// modules register them. Every other change (POST, PUT, PATCH, DELETE) needs
// the parents' lock to be open. A route added to a module is locked until
// it's listed here.
var openToEveryone = map[string]bool{
	"PUT /api/chores/{id}/done":      true, // tick a chore
	"POST /api/grocery/items":        true,
	"PATCH /api/grocery/items/{id}":  true, // tick an item
	"DELETE /api/grocery/items/{id}": true,
	"DELETE /api/grocery/done":       true, // clear the ticked ones
	// Parents add and take away points from the wall. Open for now, so it's one tap;
	// kids could give themselves points, so this is meant to tighten later.
	"POST /api/points/{id}":    true,
	"POST /api/photos":         true, // add photos from the wall's Photos page; removing them stays with parents
	"POST /api/drawing":        true, // draw, carry on with a drawing, delete one
	"PUT /api/drawing/{id}":    true,
	"DELETE /api/drawing/{id}": true,
	"POST /api/auth/unlock":    true,
	"POST /api/auth/lock":      true,
}

// Pages that change things even though they're GETs.
var lockedGets = map[string]bool{
	"GET /api/google/connect": true, // starts connecting a Google account
}

func New(cfg Config) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		httpx.JSON(w, http.StatusOK, map[string]string{"version": cfg.Version})
	})

	for _, m := range cfg.Modules {
		m.Routes(mux)
	}

	// Any other /api/ path is a JSON 404, never the web app's HTML.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, http.StatusNotFound, "no such API route")
	})

	mux.Handle("/", webApp(cfg.Web))

	// Refuse changes (POST, PATCH, DELETE...) sent by a browser from another
	// site, so a web page someone opens can't quietly edit the family's data.
	// Hearth's own pages, curl and scripts are unaffected.
	csrf := http.NewCrossOriginProtection()

	return logRequests(protect(csrf.Handler(guard(mux, cfg.Lock))))
}

// protect refuses requests for a host name that isn't Hearth's, and tells
// browsers not to frame Hearth or guess at file types.
//
// Without the host check, a website could point its own name at the Pi's
// address (DNS rebinding); a browser would then treat Hearth as part of that
// site and let it read the family's calendar and photos.
func protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !isLocalName(r.Host) {
			httpx.Error(w, http.StatusForbidden, "Hearth doesn't answer to this address. Open it by its IP address or at hearth.local.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isLocalName reports whether host (as in "hearth.local:8080") is an IP
// address or a name that can't exist in public DNS, so no website can own it.
func isLocalName(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if net.ParseIP(strings.Trim(host, "[]")) != nil {
		return true
	}
	// No dot covers "localhost" and "hearth".
	return host != "" && (!strings.Contains(host, ".") || strings.HasSuffix(strings.ToLower(host), ".local"))
}

// guard refuses changes the lock doesn't allow. It asks the mux which route
// a request is for, so it sees exactly what the mux will run.
func guard(mux *http.ServeMux, lock Lock) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lock == nil {
			mux.ServeHTTP(w, r)
			return
		}
		_, pattern := mux.Handler(r)
		needsLock := lockedGets[pattern]
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			needsLock = !openToEveryone[pattern]
		}
		if !needsLock {
			mux.ServeHTTP(w, r)
			return
		}

		unlocked, err := lock.Unlocked(r)
		switch {
		case err != nil:
			httpx.InternalError(w, "lock", err)
		case unlocked:
			mux.ServeHTTP(w, r)
		case r.Method == http.MethodGet:
			// A page, not an API call: send them to Settings, which asks for the PIN.
			http.Redirect(w, r, "/settings/google", http.StatusSeeOther)
		default:
			httpx.Error(w, http.StatusUnauthorized, "Settings are locked. A parent needs to enter their PIN.")
		}
	})
}

// webApp serves the built React app. Paths that aren't files get index.html,
// so the React side can own its own URLs later.
func webApp(dist fs.FS) http.Handler {
	files := http.FileServerFS(dist)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(dist, "index.html"); err != nil {
			http.Error(w, "The web app isn't built into this binary.\n"+
				"Run `make build`, or during development use `make dev` and open http://localhost:5173.",
				http.StatusServiceUnavailable)
			return
		}

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(dist, name); name == "" || err != nil || info.IsDir() {
			// index.html must never be cached, or the kiosk could hold on to an old build.
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, dist, "index.html")
			return
		}
		if strings.HasPrefix(name, "assets/") {
			// Vite puts a content hash in every asset filename, so they can be cached forever.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

// logRequests logs changes and failures. Successful GETs aren't logged:
// the wall polls every few seconds and would fill the journal.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.Method != http.MethodGet || rec.status >= 400 {
			slog.Info("http", "method", r.Method, "path", r.URL.Path, "status", rec.status, "took", time.Since(start).Round(time.Millisecond))
		}
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}
