// Package fakegoogle is an in-memory stand-in for the parts of Google that
// Hearth uses: OAuth sign-in and Calendar (calendar list and events).
//
// It exists so the Google features can be tested, in Go tests and by hand in
// a browser (cmd/fakegoogle), without a real Google account. It copies the
// real APIs' behaviour where Hearth's sync depends on it: paging with
// nextPageToken, all-day events with an exclusive end date, cancelled events,
// and 401s for bad or revoked tokens.
package fakegoogle

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ckbrewer33/hearth/internal/settings"
)

const (
	ClientID     = "fake-client-id"
	ClientSecret = "fake-client-secret"
)

type Calendar struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
	Color   string `json:"backgroundColor"`
	Primary bool   `json:"primary,omitempty"`
}

// EventTime is Google's start/end: Date for all-day events, DateTime otherwise.
type EventTime struct {
	Date     string `json:"date,omitempty"`     // YYYY-MM-DD; for an end, the day *after* the last day
	DateTime string `json:"dateTime,omitempty"` // RFC 3339
}

type Event struct {
	ID       string    `json:"id"`
	Status   string    `json:"status"` // "confirmed" or "cancelled"
	Summary  string    `json:"summary"`
	Location string    `json:"location,omitempty"`
	Start    EventTime `json:"start"`
	End      EventTime `json:"end"`
}

// Server is the fake. Seed it with the Add* methods.
type Server struct {
	// PageSize forces small pages, to exercise paging. 0 means Google's defaults.
	PageSize int

	mu        sync.Mutex
	calendars []Calendar
	events    map[string][]Event // by calendar id

	accessTokens  map[string]bool
	refreshTokens map[string]bool
	tokenCount    int
	Refreshes     int // how many times a refresh token was used
}

func New() *Server {
	return &Server{
		events:        map[string][]Event{},
		accessTokens:  map[string]bool{},
		refreshTokens: map[string]bool{},
	}
}

// ---- seeding and inspection ----

func (s *Server) AddCalendar(c Calendar) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calendars = append(s.calendars, c)
}

func (s *Server) AddEvent(calendarID string, e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.Status == "" {
		e.Status = "confirmed"
	}
	s.events[calendarID] = append(s.events[calendarID], e)
}

// EditEvent changes an event as if edited in Google Calendar. Deleting one
// there makes it "cancelled".
func (s *Server) EditEvent(calendarID, eventID string, edit func(*Event)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.events[calendarID] {
		if s.events[calendarID][i].ID == eventID {
			edit(&s.events[calendarID][i])
		}
	}
}

// Connect saves this fake's client and a valid sign-in into Hearth's
// settings, as if the family had pressed Connect. For tests of features
// that use Google; the sign-in itself is tested in package google.
func (s *Server) Connect(store *settings.Store) error {
	s.mu.Lock()
	s.tokenCount++
	refresh := fmt.Sprintf("refresh-%d", s.tokenCount)
	s.refreshTokens[refresh] = true
	s.mu.Unlock()

	if err := store.Set("google.client", map[string]string{"clientId": ClientID, "clientSecret": ClientSecret}); err != nil {
		return err
	}
	// No access token yet: Hearth gets one with the refresh token on its first call.
	return store.Set("google.token", map[string]string{"refresh_token": refresh})
}

// RevokeAccessTokens makes every issued access token invalid, as if Google
// had expired them early. Clients must refresh to carry on.
func (s *Server) RevokeAccessTokens() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accessTokens = map[string]bool{}
}

// RevokeRefreshTokens is the user removing Hearth's access in their Google account.
func (s *Server) RevokeRefreshTokens() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accessTokens = map[string]bool{}
	s.refreshTokens = map[string]bool{}
}

// ---- HTTP ----

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/o/oauth2/v2/auth":
		s.authorize(w, r)
	case r.URL.Path == "/token":
		s.token(w, r)
	case strings.HasPrefix(r.URL.Path, "/calendar/v3/"):
		if s.authorized(w, r) {
			s.calendarAPI(w, r, strings.TrimPrefix(r.URL.Path, "/calendar/v3"))
		}
	default:
		apiError(w, http.StatusNotFound, "not found")
	}
}

// authorize stands in for Google's consent screen: it approves at once and
// sends the browser back with a code, as Google does after "Allow".
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("client_id") != ClientID {
		http.Error(w, "Error 401: invalid_client", http.StatusUnauthorized)
		return
	}
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || back.Scheme != "http" || (back.Hostname() != "127.0.0.1" && back.Hostname() != "localhost") {
		// Google refuses plain-http redirects to anything but loopback for desktop clients.
		http.Error(w, "Error 400: redirect_uri_mismatch", http.StatusBadRequest)
		return
	}
	v := back.Query()
	v.Set("code", "fake-code")
	v.Set("state", q.Get("state"))
	back.RawQuery = v.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	id, secret, ok := r.BasicAuth()
	if !ok {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != ClientID || secret != ClientSecret {
		tokenError(w, "invalid_client")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	refresh := ""
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		if r.PostForm.Get("code") != "fake-code" {
			tokenError(w, "invalid_grant")
			return
		}
		s.tokenCount++
		refresh = fmt.Sprintf("refresh-%d", s.tokenCount)
		s.refreshTokens[refresh] = true
	case "refresh_token":
		if !s.refreshTokens[r.PostForm.Get("refresh_token")] {
			tokenError(w, "invalid_grant")
			return
		}
		s.Refreshes++
	default:
		tokenError(w, "unsupported_grant_type")
		return
	}

	s.tokenCount++
	access := fmt.Sprintf("access-%d", s.tokenCount)
	s.accessTokens[access] = true
	body := map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": 3599}
	if refresh != "" {
		body["refresh_token"] = refresh
	}
	writeJSON(w, body)
}

func (s *Server) authorized(w http.ResponseWriter, r *http.Request) bool {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.mu.Lock()
	ok := s.accessTokens[token]
	s.mu.Unlock()
	if !ok {
		apiError(w, http.StatusUnauthorized, "Request had invalid authentication credentials.")
	}
	return ok
}

// ---- Calendar ----

func (s *Server) calendarAPI(w http.ResponseWriter, r *http.Request, path string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if path == "/users/me/calendarList" && r.Method == http.MethodGet {
		page, next := paginate(s.calendars, r, s.PageSize, 100)
		writeJSON(w, map[string]any{"items": page, "nextPageToken": next})
		return
	}

	// /calendars/{id}/events
	rest, ok := strings.CutPrefix(path, "/calendars/")
	calID, suffix, _ := strings.Cut(rest, "/")
	calID, _ = url.PathUnescape(calID)
	if !ok || suffix != "events" || r.Method != http.MethodGet {
		apiError(w, http.StatusNotFound, "not found")
		return
	}
	q := r.URL.Query()
	if q.Get("singleEvents") != "true" {
		apiError(w, http.StatusBadRequest, "this fake only supports singleEvents=true")
		return
	}
	timeMin, err1 := time.Parse(time.RFC3339, q.Get("timeMin"))
	timeMax, err2 := time.Parse(time.RFC3339, q.Get("timeMax"))
	if err1 != nil || err2 != nil {
		apiError(w, http.StatusBadRequest, "timeMin and timeMax are required RFC 3339 times")
		return
	}

	var matching []Event
	for _, e := range s.events[calID] {
		start, end := eventBounds(e)
		if end.After(timeMin) && start.Before(timeMax) { // overlaps the window
			matching = append(matching, e)
		}
	}
	sort.SliceStable(matching, func(i, j int) bool {
		a, _ := eventBounds(matching[i])
		b, _ := eventBounds(matching[j])
		return a.Before(b)
	})
	page, next := paginate(matching, r, s.PageSize, 250)
	writeJSON(w, map[string]any{"items": page, "nextPageToken": next})
}

func eventBounds(e Event) (time.Time, time.Time) {
	parse := func(t EventTime) time.Time {
		if t.Date != "" {
			d, _ := time.ParseInLocation("2006-01-02", t.Date, time.Local)
			return d
		}
		d, _ := time.Parse(time.RFC3339, t.DateTime)
		return d
	}
	return parse(e.Start), parse(e.End)
}

// ---- helpers ----

// paginate returns one page of items and the token for the next, honouring
// maxResults (capped by the server's PageSize when set).
func paginate[T any](items []T, r *http.Request, forced, fallback int) ([]T, string) {
	size := fallback
	if n, err := strconv.Atoi(r.URL.Query().Get("maxResults")); err == nil && n > 0 {
		size = n
	}
	if forced > 0 && forced < size {
		size = forced
	}
	start, _ := strconv.Atoi(r.URL.Query().Get("pageToken"))
	if start > len(items) {
		start = len(items)
	}
	end := min(start+size, len(items))
	next := ""
	if end < len(items) {
		next = strconv.Itoa(end)
	}
	page := items[start:end]
	if page == nil {
		page = []T{}
	}
	return page, next
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func apiError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": status, "message": msg}})
}

func tokenError(w http.ResponseWriter, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]string{"error": code})
}
