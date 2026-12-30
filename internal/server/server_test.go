package server

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ckbrewer33/hearth/internal/module"
)

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	req.Host = "hearth.local:8080" // the server refuses httptest's example.com
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealthAndVersion(t *testing.T) {
	h := New(Config{Version: "abc123", Web: fstest.MapFS{}})

	if rec := get(t, h, "/healthz"); rec.Code != 200 {
		t.Fatalf("healthz: %d", rec.Code)
	}
	rec := get(t, h, "/api/version")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"version":"abc123"`) {
		t.Fatalf("version: %d %s", rec.Code, rec.Body)
	}
}

func TestUnknownAPIRouteIsJSON404(t *testing.T) {
	h := New(Config{Web: builtApp()})
	rec := get(t, h, "/api/nope")
	if rec.Code != 404 || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("got %d %q %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
}

func TestWebAppNotBuilt(t *testing.T) {
	h := New(Config{Web: fstest.MapFS{".gitkeep": {}}})
	if rec := get(t, h, "/"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestWebAppServesIndexAndAssets(t *testing.T) {
	h := New(Config{Web: builtApp()})

	for _, p := range []string{"/", "/some/react/route"} {
		rec := get(t, h, p)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<div id=\"root\">") {
			t.Fatalf("%s: %d %s", p, rec.Code, rec.Body)
		}
		if rec.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: index.html must not be cached", p)
		}
	}

	rec := get(t, h, "/assets/app-1a2b3c.js")
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}

func TestCrossSiteChangesAreRefused(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/thing", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
	h := New(Config{Modules: []module.Module{fakeModule{mux}}, Web: builtApp()})

	post := func(headers map[string]string) int {
		req := httptest.NewRequest("POST", "http://hearth.local:8080/api/thing", strings.NewReader(`{}`))
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := post(map[string]string{"Sec-Fetch-Site": "cross-site"}); code != http.StatusForbidden {
		t.Errorf("cross-site browser request: got %d, want 403", code)
	}
	if code := post(map[string]string{"Origin": "https://evil.example"}); code != http.StatusForbidden {
		t.Errorf("foreign Origin: got %d, want 403", code)
	}
	if code := post(map[string]string{"Sec-Fetch-Site": "same-origin"}); code != http.StatusCreated {
		t.Errorf("same-origin browser request: got %d, want 201", code)
	}
	if code := post(nil); code != http.StatusCreated {
		t.Errorf("non-browser request (curl): got %d, want 201", code)
	}
}

func TestOnlyLocalHostNamesAreAnswered(t *testing.T) {
	h := New(Config{Version: "abc123", Web: builtApp()})
	for host, want := range map[string]int{
		"192.168.1.20":           200,
		"192.168.1.20:8080":      200,
		"[fd00::1]":              200,
		"[fd00::1]:8080":         200,
		"localhost:8080":         200,
		"hearth":                 200,
		"hearth.local":           200,
		"Hearth.LOCAL:8080":      200,
		"":                       403,
		"evil.example.com":       403,
		"evil.example.com:8080":  403,
		"hearth.local.evil.com":  403,
		"192.168.1.20.evil.com":  403,
		"evillocal.example:8080": 403,
	} {
		req := httptest.NewRequest("GET", "/api/version", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("Host %q: got %d, want %d: %s", host, rec.Code, want, rec.Body)
		}
		if rec.Header().Get("X-Frame-Options") != "DENY" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("Host %q: security headers missing: %v", host, rec.Header())
		}
	}
}

// fakeModule lets a test register arbitrary routes as if they were a feature's.
type fakeModule struct{ mux *http.ServeMux }

func (f fakeModule) Name() string              { return "fake" }
func (f fakeModule) Migrations() fs.FS         { return fstest.MapFS{} }
func (f fakeModule) Routes(mux *http.ServeMux) { mux.Handle("/api/thing", f.mux) }

func builtApp() fstest.MapFS {
	return fstest.MapFS{
		"index.html":           {Data: []byte(`<!doctype html><div id="root"></div>`)},
		"assets/app-1a2b3c.js": {Data: []byte(`console.log("hi")`)},
	}
}
