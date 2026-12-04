package google

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/ckbrewer33/hearth/internal/apitest"
	"github.com/ckbrewer33/hearth/internal/google/fakegoogle"
	"github.com/ckbrewer33/hearth/internal/settings"
)

// setup returns Hearth's API with the Google module, pointed at a fresh fake Google.
func setup(t *testing.T) (http.Handler, *Google, *fakegoogle.Server) {
	t.Helper()
	fake := fakegoogle.New()
	fakeServer := httptest.NewServer(fake)
	t.Cleanup(fakeServer.Close)

	conn := apitest.Open(t)
	store := settings.New(conn)
	g := New(store, FakeAt(fakeServer.URL))
	return apitest.Serve(t, conn, store, g), g, fake
}

// browse sends a GET as a browser would, with the given Host, and returns the redirect target.
func browse(t *testing.T, h http.Handler, host, target string) *url.URL {
	t.Helper()
	req := httptest.NewRequest("GET", target, nil)
	req.Host = host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("GET %s: %d %s", target, rec.Code, rec.Body)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// connect runs the whole sign-in: Hearth → Google's consent screen → back to Hearth.
func connect(t *testing.T, api http.Handler) *url.URL {
	t.Helper()
	apitest.Expect(t, api, 204, "PUT", "/api/google/client",
		`{"clientId":" `+fakegoogle.ClientID+` ","clientSecret":"`+fakegoogle.ClientSecret+`"}`)

	toGoogle := browse(t, api, "127.0.0.1:8080", "/api/google/connect")
	q := toGoogle.Query()
	if q.Get("access_type") != "offline" || q.Get("prompt") != "consent" || q.Get("code_challenge") == "" ||
		q.Get("redirect_uri") != "http://127.0.0.1:8080/api/google/callback" {
		t.Fatalf("consent URL %s", toGoogle)
	}

	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := noFollow.Get(toGoogle.String())
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	back, _ := url.Parse(res.Header.Get("Location"))
	return browse(t, api, "127.0.0.1:8080", back.RequestURI())
}

func getStatus(t *testing.T, api http.Handler) map[string]any {
	return apitest.Decode[map[string]any](t, apitest.Expect(t, api, 200, "GET", "/api/google/status", ""))
}

func TestConnectAndCallGoogle(t *testing.T) {
	api, g, fake := setup(t)
	fake.AddTaskList(fakegoogle.TaskList{ID: "groceries", Title: "Groceries"})

	if s := getStatus(t, api); s["connected"] != false || s["hasClient"] != false {
		t.Fatalf("status before %+v", s)
	}
	if err := g.Get(context.Background(), g.TasksAPI()+"/users/@me/lists", nil); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("call before connecting: %v", err)
	}

	if done := connect(t, api); done.String() != "/settings/google?connected=1" {
		t.Fatalf("after sign-in went to %s", done)
	}
	s := getStatus(t, api)
	if s["connected"] != true || s["clientId"] != fakegoogle.ClientID {
		t.Fatalf("status after %+v", s)
	}

	var lists struct{ Items []fakegoogle.TaskList }
	if err := g.Get(context.Background(), g.TasksAPI()+"/users/@me/lists", &lists); err != nil {
		t.Fatal(err)
	}
	if len(lists.Items) != 1 || lists.Items[0].Title != "Groceries" {
		t.Fatalf("lists %+v", lists)
	}

	// Google drops the access token early: Hearth refreshes once and carries on.
	fake.RevokeAccessTokens()
	if err := g.Send(context.Background(), "POST", g.TasksAPI()+"/lists/groceries/tasks", map[string]string{"title": "Milk"}, nil); err != nil {
		t.Fatal(err)
	}
	if fake.Refreshes != 1 || strings.Join(fake.Tasks("groceries"), ",") != "Milk" {
		t.Fatalf("refreshes %d, tasks %v", fake.Refreshes, fake.Tasks("groceries"))
	}

	// The refreshed token was saved: a restarted Hearth (a new Google value) uses it without refreshing.
	restarted := New(g.settings, g.ep)
	if err := restarted.Get(context.Background(), g.TasksAPI()+"/users/@me/lists", nil); err != nil || fake.Refreshes != 1 {
		t.Fatalf("after restart: %v, refreshes %d", err, fake.Refreshes)
	}

	// Access removed in the Google account: Hearth says so and shows as not connected.
	fake.RevokeRefreshTokens()
	if err := g.Get(context.Background(), g.TasksAPI()+"/users/@me/lists", nil); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("after revoke: %v", err)
	}
	if s := getStatus(t, api); s["connected"] != false || !strings.Contains(s["problem"].(string), "withdrew") {
		t.Fatalf("status after revoke %+v", s)
	}

	// Connecting again clears the problem.
	connect(t, api)
	if s := getStatus(t, api); s["connected"] != true || s["problem"] != nil {
		t.Fatalf("status after reconnect %+v", s)
	}

	apitest.Expect(t, api, 204, "POST", "/api/google/disconnect", "")
	if s := getStatus(t, api); s["connected"] != false || s["hasClient"] != true {
		t.Fatalf("status after disconnect %+v", s)
	}
	apitest.Expect(t, api, 204, "DELETE", "/api/google/client", "")
	if s := getStatus(t, api); s["hasClient"] != false {
		t.Fatalf("status after deleting client %+v", s)
	}
}

func TestConnectProblemsGoBackToSettings(t *testing.T) {
	api, _, _ := setup(t)

	// No client saved yet.
	if loc := browse(t, api, "localhost:8080", "/api/google/connect"); !strings.Contains(loc.Query().Get("error"), "client ID") {
		t.Fatalf("no client: %s", loc)
	}

	apitest.Expect(t, api, 204, "PUT", "/api/google/client", `{"clientId":"x","clientSecret":"y"}`)
	// Opened from another computer on the network: Google wouldn't send the browser back here.
	if loc := browse(t, api, "hearth.local:8080", "/api/google/connect"); !strings.Contains(loc.Query().Get("error"), "SSH tunnel") {
		t.Fatalf("not loopback: %s", loc)
	}
	// A callback nobody started.
	if loc := browse(t, api, "127.0.0.1:8080", "/api/google/callback?state=made-up&code=x"); !strings.Contains(loc.Query().Get("error"), "expired") {
		t.Fatalf("bad state: %s", loc)
	}
	apitest.Expect(t, api, 400, "PUT", "/api/google/client", `{"clientId":"x","clientSecret":"  "}`)
}

func TestCancelledSignIn(t *testing.T) {
	api, _, _ := setup(t)
	apitest.Expect(t, api, 204, "PUT", "/api/google/client", `{"clientId":"x","clientSecret":"y"}`)
	toGoogle := browse(t, api, "[::1]:8080", "/api/google/connect")
	state := toGoogle.Query().Get("state")
	loc := browse(t, api, "[::1]:8080", "/api/google/callback?error=access_denied&state="+state)
	if loc.Query().Get("error") != "Google sign-in was cancelled." {
		t.Fatalf("cancel: %s", loc)
	}
}

func TestIsLoopback(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost:8080": true, "127.0.0.1:5173": true, "[::1]:8080": true, "127.0.0.1": true,
		"hearth.local:8080": false, "192.168.1.20:8080": false, "localhost.evil.com": false,
	} {
		if isLoopback(host) != want {
			t.Errorf("isLoopback(%q) = %v", host, !want)
		}
	}
}
