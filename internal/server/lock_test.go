package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ckbrewer33/hearth/internal/apitest"
	"github.com/ckbrewer33/hearth/internal/auth"
	"github.com/ckbrewer33/hearth/internal/calendar"
	"github.com/ckbrewer33/hearth/internal/chores"
	"github.com/ckbrewer33/hearth/internal/drawing"
	"github.com/ckbrewer33/hearth/internal/google"
	"github.com/ckbrewer33/hearth/internal/grocery"
	"github.com/ckbrewer33/hearth/internal/meals"
	"github.com/ckbrewer33/hearth/internal/module"
	"github.com/ckbrewer33/hearth/internal/people"
	"github.com/ckbrewer33/hearth/internal/photos"
	"github.com/ckbrewer33/hearth/internal/settings"
	"github.com/ckbrewer33/hearth/internal/weather"
)

// wholeHearth builds the server the way cmd/hearth does, with every feature.
func wholeHearth(t *testing.T) http.Handler {
	conn := apitest.Open(t)
	store := settings.New(conn)
	family := people.New(conn)
	lock := auth.New(conn)
	g := google.New(store, google.FakeAt("http://127.0.0.1:1")) // never reached
	modules := []module.Module{
		store, family, lock, g,
		calendar.New(conn, store, g, family),
		chores.New(conn, family),
		grocery.New(conn),
		meals.New(conn),
		weather.New(store),
		photos.New(conn, t.TempDir()),
		drawing.New(conn, t.TempDir()),
	}
	if err := module.Migrate(conn, modules); err != nil {
		t.Fatal(err)
	}
	return New(Config{Modules: modules, Web: builtApp(), Lock: lock})
}

func send(h http.Handler, method, path, body, session string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = "hearth.local:8080" // the server refuses httptest's example.com
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "hearth_session", Value: session})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestTheLock(t *testing.T) {
	h := wholeHearth(t)
	must := func(want int, method, path, body, session string) *httptest.ResponseRecorder {
		t.Helper()
		rec := send(h, method, path, body, session)
		if rec.Code != want {
			t.Fatalf("%s %s %s: got %d, want %d: %s", method, path, body, rec.Code, want, rec.Body)
		}
		return rec
	}

	// Until a parent has a PIN, anyone can set things up.
	must(201, "POST", "/api/people", `{"name":"Mom","color":"#d9467a","role":"parent"}`, "")
	must(201, "POST", "/api/people", `{"name":"Avery","color":"#2fa36b"}`, "")
	must(201, "POST", "/api/chores", `{"title":"Dishes","people":[2],"repeat":"daily"}`, "")
	must(201, "POST", "/api/grocery/items", `{"name":"Milk"}`, "")

	rec := must(204, "PUT", "/api/auth/pins/1", `{"pin":"2468"}`, "")
	var session string
	for _, c := range rec.Result().Cookies() {
		if c.Name == "hearth_session" {
			session = c.Value
		}
	}
	if session == "" {
		t.Fatal("setting the first PIN should start a session")
	}

	// Locked: every change outside the wall's needs the PIN...
	for _, r := range []struct{ method, path, body string }{
		{"POST", "/api/people", `{"name":"Sam","color":"#8a5cc7"}`},
		{"PATCH", "/api/people/2", `{"role":"parent"}`},
		{"DELETE", "/api/people/1", ``},
		{"PUT", "/api/auth/pins/1", `{"pin":"0000"}`},
		{"DELETE", "/api/auth/pins/1", ``},
		{"POST", "/api/chores", `{"title":"Trash","people":[2],"repeat":"daily"}`},
		{"PUT", "/api/chores/1", `{"title":"Nothing","people":[2],"repeat":"daily"}`},
		{"DELETE", "/api/chores/1", ``},
		{"PATCH", "/api/meals/2026-12-24", `{"text":"Cake"}`},
		{"PATCH", "/api/meals/2026-12-24", `{"crossedOff":true}`},
		{"PATCH", "/api/photos/1", `{"caption":"x"}`},
		{"DELETE", "/api/photos/1", ``},
		{"PUT", "/api/weather/location", `{}`},
		{"DELETE", "/api/weather/location", ``},
		{"PUT", "/api/google/client", `{"clientId":"a","clientSecret":"b"}`},
		{"DELETE", "/api/google/client", ``},
		{"POST", "/api/google/disconnect", ``},
		{"PUT", "/api/calendar/sources", `[]`},
		{"POST", "/api/calendar/sync", ``},
		// Routes nobody listed are locked too, whatever they turn out to be.
		{"POST", "/api/nope", ``},
		{"PUT", "/api/chores/1/done/", `{"personId":2,"done":true}`},
		{"DELETE", "/api/grocery/items/1/../../../people/1", ``},
	} {
		must(401, r.method, r.path, r.body, "")
		must(401, r.method, r.path, r.body, "not-a-session")
	}
	// ...and so does starting to connect Google, which is a page: it goes to
	// Settings to ask for the PIN.
	if rec := must(303, "GET", "/api/google/connect", "", ""); rec.Header().Get("Location") != "/settings/google" {
		t.Fatalf("connect redirects to %q", rec.Header().Get("Location"))
	}
	if people := apitest.Decode[[]people.Person](t, must(200, "GET", "/api/people", "", "")); len(people) != 2 {
		t.Fatalf("a locked change got through: %+v", people)
	}

	// Kids can still use the wall, and anyone can look.
	must(204, "PUT", "/api/chores/1/done", `{"personId":2,"done":true}`, "")
	must(201, "POST", "/api/grocery/items", `{"name":"Bread"}`, "")
	must(200, "PATCH", "/api/grocery/items/1", `{"done":true}`, "")
	must(200, "DELETE", "/api/grocery/done", "", "")
	must(204, "DELETE", "/api/grocery/items/2", "", "")
	must(400, "POST", "/api/photos", "", "") // past the lock: refused only for not being an upload
	must(400, "POST", "/api/drawing", "", "")
	must(404, "PUT", "/api/drawing/1", "", "")
	must(404, "DELETE", "/api/drawing/1", "", "")
	for _, path := range []string{"/", "/settings/people", "/api/people", "/api/chores", "/api/chores/day", "/api/grocery/items", "/api/meals?date=2026-12-24", "/api/auth/status", "/api/google/status"} {
		must(200, "GET", path, "", "")
	}

	// A parent's session can change anything.
	must(201, "POST", "/api/people", `{"name":"Sam","color":"#8a5cc7"}`, session)
	must(200, "PATCH", "/api/meals/2026-12-24", `{"text":"Ham"}`, session)
	must(204, "POST", "/api/auth/lock", "", session)
	must(401, "POST", "/api/people", `{"name":"Jo","color":"#8a5cc7"}`, session)

	must(401, "POST", "/api/auth/unlock", `{"pin":"1111"}`, "")
	rec = must(204, "POST", "/api/auth/unlock", `{"pin":"2468"}`, "")
	session = rec.Result().Cookies()[0].Value
	must(201, "POST", "/api/people", `{"name":"Jo","color":"#8a5cc7"}`, session)
}
