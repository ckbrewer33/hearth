// Package google connects Hearth to one Google account, for the calendar and
// the grocery list's Google Tasks sync.
//
// Google needs to know which app is asking, so the family creates their own
// "Desktop app" OAuth client in Google Cloud (deploy/GOOGLE-SETUP.md walks
// through it) and pastes its ID and secret into Settings → Google. Then
// "Connect" sends the browser to Google's consent screen and back.
//
// Google only sends a desktop client back to a loopback address
// (http://127.0.0.1:port or http://localhost:port), so Connect must be clicked
// in a browser on the Hearth machine itself (the wall), or through an SSH
// tunnel from a laptop. After that, Hearth keeps a refresh token and never
// needs the browser again.
//
// Other features use Get and Send to call Google's APIs. They must not hold a
// database transaction or open rows while they do: the database has one
// connection, and a token refresh writes the new token to it.
package google

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"github.com/ckbrewer33/hearth/internal/httpx"
	"github.com/ckbrewer33/hearth/internal/module"
	"github.com/ckbrewer33/hearth/internal/settings"
)

const (
	keyClient = "google.client"
	keyToken  = "google.token"

	settingsPage = "/settings/google"
)

// Scopes: read the calendars, and read and write Google Tasks (the grocery list).
var scopes = []string{
	"https://www.googleapis.com/auth/calendar.readonly",
	"https://www.googleapis.com/auth/tasks",
}

// ErrNotConnected means no Google account is connected (or Google withdrew access).
var ErrNotConnected = errors.New("google: not connected")

// Endpoints are where Google lives. Tests and the browser fake swap them.
type Endpoints struct {
	Auth, Token, Calendar, Tasks string
}

var RealGoogle = Endpoints{
	Auth:     "https://accounts.google.com/o/oauth2/v2/auth",
	Token:    "https://oauth2.googleapis.com/token",
	Calendar: "https://www.googleapis.com/calendar/v3",
	Tasks:    "https://tasks.googleapis.com/tasks/v1",
}

// FakeAt returns the endpoints of a fakegoogle server at base, e.g. "http://127.0.0.1:9999".
func FakeAt(base string) Endpoints {
	base = strings.TrimRight(base, "/")
	return Endpoints{
		Auth:     base + "/o/oauth2/v2/auth",
		Token:    base + "/token",
		Calendar: base + "/calendar/v3",
		Tasks:    base + "/tasks/v1",
	}
}

// EndpointsFromEnv is RealGoogle, unless HEARTH_GOOGLE_FAKE points at a
// fakegoogle server (`go run ./cmd/fakegoogle`) for testing in a browser.
func EndpointsFromEnv() Endpoints {
	if base := os.Getenv("HEARTH_GOOGLE_FAKE"); base != "" {
		slog.Warn("using a FAKE Google", "url", base)
		return FakeAt(base)
	}
	return RealGoogle
}

// ClientCredentials is the OAuth client the family created in Google Cloud.
type ClientCredentials struct {
	ID     string `json:"clientId"`
	Secret string `json:"clientSecret"`
}

type Google struct {
	settings *settings.Store
	ep       Endpoints
	http     *http.Client

	mu      sync.Mutex
	source  oauth2.TokenSource // built from the saved token on first use
	saved   string             // the access token last written to settings
	pending map[string]pending // sign-ins in progress, by state
	problem string             // why the last connection was lost, shown in Settings
}

// pending is a sign-in that went to Google and hasn't come back yet.
type pending struct {
	redirect string
	verifier string // PKCE: proves the code is redeemed by whoever asked for it
	started  time.Time
}

func New(store *settings.Store, ep Endpoints) *Google {
	return &Google{
		settings: store,
		ep:       ep,
		http:     &http.Client{Timeout: 30 * time.Second},
		pending:  map[string]pending{},
	}
}

func (g *Google) Name() string      { return "google" }
func (g *Google) Migrations() fs.FS { return module.NoTables }

// CalendarAPI and TasksAPI are the base URLs of the two APIs Hearth uses.
func (g *Google) CalendarAPI() string { return g.ep.Calendar }
func (g *Google) TasksAPI() string    { return g.ep.Tasks }

func (g *Google) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/google/status", g.handleStatus)
	mux.HandleFunc("PUT /api/google/client", g.handleSetClient)
	mux.HandleFunc("DELETE /api/google/client", g.handleDeleteClient)
	mux.HandleFunc("GET /api/google/connect", g.handleConnect)
	mux.HandleFunc("GET /api/google/callback", g.handleCallback)
	mux.HandleFunc("POST /api/google/disconnect", g.handleDisconnect)
}

// Connected reports whether a Google account is connected.
func (g *Google) Connected() bool {
	var tok oauth2.Token
	ok, err := g.settings.Get(keyToken, &tok)
	return ok && err == nil
}

// ---- calling Google ----

// APIError is an error response from a Google API.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("google: %d %s", e.Status, e.Message) }

// IsStatus reports whether err is a Google API error with the given HTTP status.
func IsStatus(err error, status int) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == status
}

// Get fetches url and decodes the JSON response into out.
func (g *Google) Get(ctx context.Context, url string, out any) error {
	return g.Send(ctx, http.MethodGet, url, nil, out)
}

// Send calls a Google API with an optional JSON body, decoding the response
// into out (which may be nil). If Google says the access token is no good,
// it refreshes the token once and tries again.
func (g *Google) Send(ctx context.Context, method, url string, in, out any) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
	}
	err := g.send(ctx, method, url, body, out, false)
	if IsStatus(err, http.StatusUnauthorized) {
		err = g.send(ctx, method, url, body, out, true)
	}
	return err
}

func (g *Google) send(ctx context.Context, method, url string, body []byte, out any, refresh bool) error {
	tok, err := g.token(refresh)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	tok.SetAuthHeader(req)

	res, err := g.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var e struct {
			Error struct{ Message string } `json:"error"`
		}
		json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&e)
		return &APIError{Status: res.StatusCode, Message: e.Error.Message}
	}
	if out == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// token returns a valid access token, refreshing it when it has expired (or
// when forced to), and saves any new token so a restart doesn't lose it.
func (g *Google) token(force bool) (*oauth2.Token, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.source == nil || force {
		var client ClientCredentials
		var saved oauth2.Token
		hasClient, err := g.settings.Get(keyClient, &client)
		if err != nil {
			return nil, err
		}
		hasToken, err := g.settings.Get(keyToken, &saved)
		if err != nil {
			return nil, err
		}
		if !hasClient || !hasToken {
			return nil, ErrNotConnected
		}
		if force {
			saved.AccessToken = "" // makes the source fetch a new one
		}
		g.source = g.config(client, "").TokenSource(g.oauthContext(), &saved)
		g.saved = saved.AccessToken
	}

	tok, err := g.source.Token()
	if err != nil {
		g.source = nil
		var re *oauth2.RetrieveError
		if errors.As(err, &re) && re.ErrorCode == "invalid_grant" {
			// The refresh token is dead: access was removed in the Google
			// account, the password changed, or (for an app still in
			// "Testing") seven days passed. Only a new Connect fixes that.
			slog.Warn("google withdrew access; connect again in Settings")
			g.problem = "Google withdrew Hearth's access. Connect again to carry on."
			if err := g.settings.Delete(keyToken); err != nil {
				return nil, err
			}
			return nil, ErrNotConnected
		}
		return nil, fmt.Errorf("google: refresh token: %w", err)
	}
	if tok.AccessToken != g.saved {
		// The oauth2 package keeps the refresh token when Google doesn't send a new one.
		if err := g.settings.Set(keyToken, tok); err != nil {
			return nil, err
		}
		g.saved = tok.AccessToken
	}
	return tok, nil
}

func (g *Google) config(client ClientCredentials, redirect string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     client.ID,
		ClientSecret: client.Secret,
		Endpoint: oauth2.Endpoint{
			AuthURL:   g.ep.Auth,
			TokenURL:  g.ep.Token,
			AuthStyle: oauth2.AuthStyleInParams,
		},
		RedirectURL: redirect,
		Scopes:      scopes,
	}
}

// oauthContext makes the oauth2 package use our HTTP client, with its timeout.
func (g *Google) oauthContext() context.Context {
	return context.WithValue(context.Background(), oauth2.HTTPClient, g.http)
}

// ---- routes ----

type status struct {
	HasClient bool   `json:"hasClient"`
	ClientID  string `json:"clientId,omitempty"`
	Connected bool   `json:"connected"`
	Problem   string `json:"problem,omitempty"`
	Fake      bool   `json:"fake,omitempty"`
}

func (g *Google) handleStatus(w http.ResponseWriter, r *http.Request) {
	var client ClientCredentials
	hasClient, err := g.settings.Get(keyClient, &client)
	if err != nil {
		httpx.InternalError(w, "google status", err)
		return
	}
	g.mu.Lock()
	problem := g.problem
	g.mu.Unlock()
	httpx.JSON(w, http.StatusOK, status{
		HasClient: hasClient,
		ClientID:  client.ID,
		Connected: g.Connected(),
		Problem:   problem,
		Fake:      g.ep != RealGoogle,
	})
}

func (g *Google) handleSetClient(w http.ResponseWriter, r *http.Request) {
	var in ClientCredentials
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.ID, in.Secret = strings.TrimSpace(in.ID), strings.TrimSpace(in.Secret)
	if in.ID == "" || in.Secret == "" {
		httpx.Error(w, http.StatusBadRequest, "both the client ID and the client secret are needed")
		return
	}
	// A token belongs to the client that got it, so a new client means connecting again.
	if err := g.forget(keyToken); err != nil {
		httpx.InternalError(w, "google client", err)
		return
	}
	if err := g.settings.Set(keyClient, in); err != nil {
		httpx.InternalError(w, "google client", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (g *Google) handleDeleteClient(w http.ResponseWriter, r *http.Request) {
	if err := g.forget(keyToken, keyClient); err != nil {
		httpx.InternalError(w, "google client", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (g *Google) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	if err := g.forget(keyToken); err != nil {
		httpx.InternalError(w, "google disconnect", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// forget drops the in-memory token, so the next call reads settings again,
// and deletes the given settings. Both happen under the lock, so a call to
// Google running meanwhile can't save the old token back.
func (g *Google) forget(deleteKeys ...string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.source = nil
	g.saved = ""
	g.problem = ""
	for _, key := range deleteKeys {
		if err := g.settings.Delete(key); err != nil {
			return err
		}
	}
	return nil
}

// handleConnect starts the sign-in: the browser is sent to Google's consent
// screen, which sends it back to handleCallback. It is a page navigation, not
// a fetch, so problems are reported by going back to the settings page.
func (g *Google) handleConnect(w http.ResponseWriter, r *http.Request) {
	if !isLoopback(r.Host) {
		backWithError(w, r, "Google only finishes signing in on the Hearth machine itself. "+
			"Open Hearth at http://localhost:8080 on it, or use an SSH tunnel (see the steps below).")
		return
	}
	var client ClientCredentials
	if ok, err := g.settings.Get(keyClient, &client); err != nil || !ok {
		backWithError(w, r, "Save the client ID and secret first.")
		return
	}

	state := oauth2.GenerateVerifier() // any long random string will do
	p := pending{
		redirect: "http://" + r.Host + "/api/google/callback",
		verifier: oauth2.GenerateVerifier(),
		started:  time.Now(),
	}
	g.mu.Lock()
	for s, old := range g.pending { // drop sign-ins that were abandoned
		if time.Since(old.started) > 15*time.Minute {
			delete(g.pending, s)
		}
	}
	g.pending[state] = p
	g.mu.Unlock()

	url := g.config(client, p.redirect).AuthCodeURL(state,
		oauth2.AccessTypeOffline,                    // we want a refresh token...
		oauth2.SetAuthURLParam("prompt", "consent"), // ...every time, even on a second Connect
		oauth2.S256ChallengeOption(p.verifier))
	http.Redirect(w, r, url, http.StatusFound)
}

func (g *Google) handleCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	g.mu.Lock()
	p, ok := g.pending[q.Get("state")]
	delete(g.pending, q.Get("state"))
	g.mu.Unlock()

	switch {
	case !ok:
		backWithError(w, r, "That sign-in had expired or didn't start here. Press Connect again.")
		return
	case q.Get("error") == "access_denied":
		backWithError(w, r, "Google sign-in was cancelled.")
		return
	case q.Get("error") != "":
		backWithError(w, r, "Google said: "+q.Get("error"))
		return
	}

	var client ClientCredentials
	if ok, err := g.settings.Get(keyClient, &client); err != nil || !ok {
		backWithError(w, r, "Save the client ID and secret first.")
		return
	}
	ctx, cancel := context.WithTimeout(g.oauthContext(), 30*time.Second)
	defer cancel()
	tok, err := g.config(client, p.redirect).Exchange(ctx, q.Get("code"), oauth2.VerifierOption(p.verifier))
	if err != nil {
		slog.Warn("google sign-in failed", "err", err)
		backWithError(w, r, "Google refused the sign-in. Check the client ID and secret, then try again.")
		return
	}
	if tok.RefreshToken == "" {
		backWithError(w, r, "Google didn't give Hearth lasting access. Press Connect again.")
		return
	}

	if err := g.forget(); err != nil {
		httpx.InternalError(w, "google callback", err)
		return
	}
	if err := g.settings.Set(keyToken, tok); err != nil {
		httpx.InternalError(w, "google callback", err)
		return
	}
	slog.Info("google connected")
	http.Redirect(w, r, settingsPage+"?connected=1", http.StatusFound)
}

func backWithError(w http.ResponseWriter, r *http.Request, msg string) {
	http.Redirect(w, r, settingsPage+"?error="+url.QueryEscape(msg), http.StatusFound)
}

// isLoopback reports whether host (as in "localhost:8080") is this machine.
func isLoopback(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}
