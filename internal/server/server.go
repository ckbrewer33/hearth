// Package server builds Hearth's HTTP handler: the health check, the version
// endpoint, every module's API routes, and the React app.
package server

import (
	"io/fs"
	"log/slog"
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

	return logRequests(csrf.Handler(mux))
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
