// Package apitest helps feature tests drive the HTTP API against a real,
// freshly migrated SQLite file.
package apitest

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ckbrewer33/hearth/internal/db"
	"github.com/ckbrewer33/hearth/internal/module"
)

// Open returns a new database in a temp folder, closed when the test ends.
func Open(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// Serve migrates the modules and returns a handler with all their routes.
func Serve(t *testing.T, conn *sql.DB, modules ...module.Module) http.Handler {
	t.Helper()
	if err := module.Migrate(conn, modules); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	for _, m := range modules {
		m.Routes(mux)
	}
	return mux
}

// Call sends one request and returns the recorded response.
func Call(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = "hearth.local:8080" // the server refuses httptest's example.com
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Expect is Call that also fails the test unless the status matches.
func Expect(t *testing.T, h http.Handler, status int, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := Call(t, h, method, path, body)
	if rec.Code != status {
		t.Fatalf("%s %s %s: got %d, want %d: %s", method, path, body, rec.Code, status, rec.Body)
	}
	return rec
}

// Decode parses a JSON response body.
func Decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}
