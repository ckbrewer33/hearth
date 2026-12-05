package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ckbrewer33/hearth/internal/apitest"
	"github.com/ckbrewer33/hearth/internal/people"
)

type fixture struct {
	t    *testing.T
	lock *Module
	api  http.Handler
	now  time.Time
}

// setup has Mom (1) and Dad (2) as parents and Avery (3) as a kid, no PINs yet.
func setup(t *testing.T) *fixture {
	conn := apitest.Open(t)
	f := &fixture{t: t, now: time.Date(2026, 12, 4, 18, 0, 0, 0, time.UTC)}
	f.lock = New(conn)
	f.lock.cost = bcrypt.MinCost
	f.lock.now = func() time.Time { return f.now }
	f.api = apitest.Serve(t, conn, people.New(conn), f.lock)
	apitest.Expect(t, f.api, 201, "POST", "/api/people", `{"name":"Mom","color":"#d9467a","role":"parent"}`)
	apitest.Expect(t, f.api, 201, "POST", "/api/people", `{"name":"Dad","color":"#3a7bd5","role":"parent"}`)
	apitest.Expect(t, f.api, 201, "POST", "/api/people", `{"name":"Avery","color":"#2fa36b"}`)
	return f
}

// call sends a request with an optional session cookie.
func (f *fixture) call(method, path, body, session string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if session != "" {
		req.AddCookie(&http.Cookie{Name: cookieName, Value: session})
	}
	rec := httptest.NewRecorder()
	f.api.ServeHTTP(rec, req)
	return rec
}

func (f *fixture) expect(want int, method, path, body, session string) *httptest.ResponseRecorder {
	f.t.Helper()
	rec := f.call(method, path, body, session)
	if rec.Code != want {
		f.t.Fatalf("%s %s %s: got %d, want %d: %s", method, path, body, rec.Code, want, rec.Body)
	}
	return rec
}

func sessionFrom(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == cookieName && c.Value != "" {
			if !c.HttpOnly {
				t.Fatal("the session cookie must be HttpOnly")
			}
			return c.Value
		}
	}
	t.Fatalf("no session cookie in %v", rec.Header())
	return ""
}

func (f *fixture) unlocked(session string) bool {
	f.t.Helper()
	req := httptest.NewRequest("POST", "/", nil)
	if session != "" {
		req.AddCookie(&http.Cookie{Name: cookieName, Value: session})
	}
	ok, err := f.lock.Unlocked(req)
	if err != nil {
		f.t.Fatal(err)
	}
	return ok
}

func (f *fixture) status(session string) status {
	f.t.Helper()
	return apitest.Decode[status](f.t, f.expect(200, "GET", "/api/auth/status", "", session))
}

func TestOpenUntilTheFirstPIN(t *testing.T) {
	f := setup(t)
	if !f.unlocked("") {
		t.Fatal("with no PINs, everything should be open")
	}
	if s := f.status(""); s.PinSet || !s.Unlocked || len(s.ParentsWithPIN) != 0 {
		t.Fatalf("status %+v", s)
	}

	// Setting the first PIN keeps whoever set it unlocked.
	session := sessionFrom(t, f.expect(204, "PUT", "/api/auth/pins/1", `{"pin":"2468"}`, ""))
	if f.unlocked("") {
		t.Fatal("locked once a parent has a PIN")
	}
	if !f.unlocked(session) {
		t.Fatal("the parent who set it should still be in")
	}
	if s := f.status(""); !s.PinSet || s.Unlocked || len(s.ParentsWithPIN) != 1 || s.ParentsWithPIN[0] != 1 {
		t.Fatalf("status %+v", s)
	}
	if s := f.status(session); !s.Unlocked {
		t.Fatalf("status with session %+v", s)
	}
}

func TestUnlockAndLock(t *testing.T) {
	f := setup(t)
	f.expect(204, "PUT", "/api/auth/pins/1", `{"pin":"2468"}`, "")
	f.expect(204, "PUT", "/api/auth/pins/2", `{"pin":"13579"}`, "")

	f.expect(401, "POST", "/api/auth/unlock", `{"pin":"1111"}`, "")
	f.expect(401, "POST", "/api/auth/unlock", `{"pin":"abc"}`, "")
	mom := sessionFrom(t, f.expect(204, "POST", "/api/auth/unlock", `{"pin":"2468"}`, ""))
	dad := sessionFrom(t, f.expect(204, "POST", "/api/auth/unlock", `{"pin":"13579"}`, ""))
	if !f.unlocked(mom) || !f.unlocked(dad) || mom == dad {
		t.Fatal("either parent's PIN unlocks, each with their own session")
	}
	if f.unlocked("made-up") {
		t.Fatal("an unknown session must not unlock")
	}

	f.expect(204, "POST", "/api/auth/lock", "", mom)
	if f.unlocked(mom) {
		t.Fatal("locking ends the session")
	}
	if !f.unlocked(dad) {
		t.Fatal("locking ends only that session")
	}
}

func TestSessionsEndWhenIdle(t *testing.T) {
	f := setup(t)
	session := sessionFrom(t, f.expect(204, "PUT", "/api/auth/pins/1", `{"pin":"2468"}`, ""))

	// Changes keep it going...
	for range 3 {
		f.now = f.now.Add(9 * time.Minute)
		if !f.unlocked(session) {
			t.Fatal("a change within 10 minutes of the last should keep the session")
		}
	}
	// ...but asking for the status doesn't.
	f.now = f.now.Add(9 * time.Minute)
	if !f.status(session).Unlocked {
		t.Fatal("still unlocked after 9 minutes")
	}
	f.now = f.now.Add(2 * time.Minute)
	if f.status(session).Unlocked || f.unlocked(session) {
		t.Fatal("over 10 minutes idle should lock it")
	}
}

func TestWrongPINsMeanWaiting(t *testing.T) {
	f := setup(t)
	f.expect(204, "PUT", "/api/auth/pins/1", `{"pin":"2468"}`, "")

	for range 5 {
		f.expect(401, "POST", "/api/auth/unlock", `{"pin":"0000"}`, "")
	}
	// Now even the right PIN has to wait.
	rec := f.expect(429, "POST", "/api/auth/unlock", `{"pin":"2468"}`, "")
	if rec.Header().Get("Retry-After") != "30" {
		t.Fatalf("Retry-After %q", rec.Header().Get("Retry-After"))
	}
	f.now = f.now.Add(31 * time.Second)

	// The next batch of wrong ones waits twice as long.
	for range 5 {
		f.expect(401, "POST", "/api/auth/unlock", `{"pin":"0000"}`, "")
	}
	f.now = f.now.Add(31 * time.Second)
	f.expect(429, "POST", "/api/auth/unlock", `{"pin":"2468"}`, "")
	f.now = f.now.Add(30 * time.Second)

	// The right PIN clears the count.
	f.expect(204, "POST", "/api/auth/unlock", `{"pin":"2468"}`, "")
	for range 4 {
		f.expect(401, "POST", "/api/auth/unlock", `{"pin":"0000"}`, "")
	}
	f.expect(204, "POST", "/api/auth/unlock", `{"pin":"2468"}`, "")
}

func TestGuessesAllAtOnceAreLimitedToo(t *testing.T) {
	f := setup(t)
	f.expect(204, "PUT", "/api/auth/pins/1", `{"pin":"2468"}`, "")

	var wg sync.WaitGroup
	codes := make(chan int, 50)
	for i := range 50 {
		wg.Go(func() {
			codes <- f.call("POST", "/api/auth/unlock", `{"pin":"`+strings.Repeat(string(rune('0'+i%10)), 4)+`"}`, "").Code
		})
	}
	wg.Wait()
	close(codes)
	checked := 0
	for c := range codes {
		if c != 429 {
			checked++
		}
	}
	if checked != 5 {
		t.Fatalf("%d guesses were checked; only 5 should be before waiting", checked)
	}
}

func TestWaitsGrowButStop(t *testing.T) {
	for failures, want := range map[int]time.Duration{5: 30 * time.Second, 10: time.Minute, 15: 2 * time.Minute, 30: 15 * time.Minute, 500: 15 * time.Minute} {
		if got := waitAfter(failures); got != want {
			t.Errorf("waitAfter(%d) = %v, want %v", failures, got, want)
		}
	}
}

func TestOnlyParentsHavePINs(t *testing.T) {
	f := setup(t)
	f.expect(400, "PUT", "/api/auth/pins/3", `{"pin":"2468"}`, "")
	f.expect(404, "PUT", "/api/auth/pins/99", `{"pin":"2468"}`, "")
	for _, bad := range []string{`""`, `"123"`, `"123456789"`, `"12a4"`, `" 1234"`, `"１２３４"`} {
		f.expect(400, "PUT", "/api/auth/pins/1", `{"pin":`+bad+`}`, "")
	}

	// Making a parent a kid takes their PIN away, which can reopen Settings.
	session := sessionFrom(t, f.expect(204, "PUT", "/api/auth/pins/1", `{"pin":"2468"}`, ""))
	f.expect(204, "PUT", "/api/auth/pins/2", `{"pin":"1357"}`, session)
	f.expect(200, "PATCH", "/api/people/2", `{"role":"kid"}`, session)
	f.expect(401, "POST", "/api/auth/unlock", `{"pin":"1357"}`, "")
	if s := f.status(""); !s.PinSet || len(s.ParentsWithPIN) != 1 {
		t.Fatalf("status %+v", s)
	}
	// Removing the last parent with a PIN leaves the house open, not locked for good.
	f.expect(204, "DELETE", "/api/people/1", "", session)
	if s := f.status(""); s.PinSet || !s.Unlocked {
		t.Fatalf("status %+v", s)
	}
}

func TestRemoveAndResetPINs(t *testing.T) {
	f := setup(t)
	f.expect(204, "PUT", "/api/auth/pins/1", `{"pin":"2468"}`, "")
	f.expect(204, "PUT", "/api/auth/pins/2", `{"pin":"1357"}`, "")
	f.expect(204, "DELETE", "/api/auth/pins/2", "", "")
	f.expect(404, "DELETE", "/api/auth/pins/2", "", "")
	f.expect(401, "POST", "/api/auth/unlock", `{"pin":"1357"}`, "")

	n, err := ResetPINs(f.lock.db)
	if err != nil || n != 1 {
		t.Fatalf("reset: %d, %v", n, err)
	}
	if !f.unlocked("") {
		t.Fatal("open after a reset")
	}
}
