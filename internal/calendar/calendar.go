// Package calendar shows the family's Google Calendars on the wall.
//
// In Settings the family picks which of the connected account's calendars to
// show, and can give each one to a person, so it wears their colour. Every
// five minutes Hearth copies those calendars' events, from six weeks back to
// seven weeks ahead, into its database, and the wall reads that copy. Dates
// further away (paging the Calendar page to another month) are asked of Google
// as they're needed, and not saved.
//
// API:
//
//	GET  /api/calendar/events?from=YYYY-MM-DD&days=5  events grouped by day (every day, even empty ones); days is 1 to 42
//	GET  /api/calendar/calendars                      the Google account's calendars, marked with which are shown
//	PUT  /api/calendar/sources                        [{"id", "name", "color", "personId"}] the calendars to show; syncs at once
//	POST /api/calendar/sync                           sync now
package calendar

import (
	"cmp"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ckbrewer33/hearth/internal/google"
	"github.com/ckbrewer33/hearth/internal/httpx"
	"github.com/ckbrewer33/hearth/internal/people"
	"github.com/ckbrewer33/hearth/internal/settings"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	sourcesKey = "calendar.sources"
	syncEvery  = 5 * time.Minute
	dateLayout = "2006-01-02"

	// The window kept in the database, in days from today: wide enough for
	// this month's grid (up to six weeks) and next week, so the usual views
	// keep working when Google can't be reached.
	keepFrom  = -42
	keepUntil = 49
	// The most days one request may ask for: a six-week month grid.
	maxDays = 42
)

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Source is a calendar chosen to be shown.
type Source struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`              // Google's colour for the calendar
	PersonID *int64 `json:"personId,omitempty"` // whose calendar it is, if anyone's
}

type Calendar struct {
	db       *sql.DB
	settings *settings.Store
	google   *google.Google
	people   *people.Module

	syncing sync.Mutex // one sync at a time

	mu       sync.Mutex
	syncedAt time.Time
	problem  string
}

func New(db *sql.DB, store *settings.Store, g *google.Google, p *people.Module) *Calendar {
	return &Calendar{db: db, settings: store, google: g, people: p}
}

func (c *Calendar) Name() string { return "calendar" }

func (c *Calendar) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

func (c *Calendar) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/calendar/events", c.handleEvents)
	mux.HandleFunc("GET /api/calendar/calendars", c.handleCalendars)
	mux.HandleFunc("PUT /api/calendar/sources", c.handleSetSources)
	mux.HandleFunc("POST /api/calendar/sync", c.handleSync)
}

// Run syncs now and then every five minutes until Hearth stops.
func (c *Calendar) Run(ctx context.Context) {
	tick := time.NewTicker(syncEvery)
	defer tick.Stop()
	for {
		if err := c.Sync(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("calendar sync", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// ---- sync ----

type storedEvent struct {
	calendarID, eventID, title, location string
	allDay                               bool
	start, end                           string
}

// Sync copies the chosen calendars' events from Google. A calendar that
// fails to fetch keeps its previous events, so a hiccup doesn't blank the wall.
func (c *Calendar) Sync(ctx context.Context) error {
	c.syncing.Lock()
	defer c.syncing.Unlock()

	sources, err := c.sources()
	if err != nil {
		return err
	}
	ids := make([]string, len(sources))
	for i, s := range sources {
		ids[i] = s.ID
	}
	idsJSON, _ := json.Marshal(ids)
	// Calendars no longer chosen go at once, connected or not.
	if _, err := c.db.Exec(`DELETE FROM calendar_events WHERE calendar_id NOT IN (SELECT value FROM json_each(?))`, string(idsJSON)); err != nil {
		return err
	}
	if len(sources) == 0 {
		c.setStatus(time.Time{}, "")
		return nil
	}
	if !c.google.Connected() {
		// Keep saying so every time, or the wall would quietly show an ageing copy.
		c.setStatus(c.lastSynced(), "Google isn't connected any more. Connect again in Settings → Google.")
		return nil
	}

	// Fetch everything first, then write in one short transaction: the
	// database has a single connection, and Google calls can be slow.
	today := midnight(time.Now())
	from, until := today.AddDate(0, 0, keepFrom), today.AddDate(0, 0, keepUntil)
	fetched := map[string][]storedEvent{}
	var failed []string
	for _, s := range sources {
		events, err := c.fetch(ctx, s.ID, from, until)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("calendar fetch", "calendar", s.Name, "err", err)
			failed = append(failed, s.Name)
			if errors.Is(err, google.ErrNotConnected) {
				break
			}
			continue
		}
		fetched[s.ID] = events
	}

	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for id, events := range fetched {
		if _, err := tx.Exec(`DELETE FROM calendar_events WHERE calendar_id = ?`, id); err != nil {
			return err
		}
		for _, e := range events {
			if _, err := tx.Exec(`INSERT OR REPLACE INTO calendar_events (calendar_id, event_id, title, location, all_day, start, end)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, e.calendarID, e.eventID, e.title, e.location, e.allDay, e.start, e.end); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	problem := ""
	if len(failed) > 0 {
		problem = "Couldn't update " + strings.Join(failed, ", ") + " from Google."
		if !c.google.Connected() {
			problem = "Google isn't connected any more. Connect again in Settings → Google."
		}
	}
	c.setStatus(time.Now(), problem)
	return nil
}

// googleEvent is the part of a Google Calendar event Hearth uses.
type googleEvent struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Summary  string `json:"summary"`
	Location string `json:"location"`
	Start    struct {
		Date     string `json:"date"`
		DateTime string `json:"dateTime"`
	} `json:"start"`
	End struct {
		Date     string `json:"date"`
		DateTime string `json:"dateTime"`
	} `json:"end"`
}

func (c *Calendar) fetch(ctx context.Context, calendarID string, from, until time.Time) ([]storedEvent, error) {
	q := url.Values{
		"singleEvents": {"true"}, // repeating events come as one event per occurrence
		"orderBy":      {"startTime"},
		"timeMin":      {from.Format(time.RFC3339)},
		"timeMax":      {until.Format(time.RFC3339)},
		"maxResults":   {"250"},
	}
	var out []storedEvent
	for page := 0; page < 20; page++ { // 5,000 events is plenty for a few months
		var res struct {
			Items         []googleEvent `json:"items"`
			NextPageToken string        `json:"nextPageToken"`
		}
		u := c.google.CalendarAPI() + "/calendars/" + url.PathEscape(calendarID) + "/events?" + q.Encode()
		if err := c.google.Get(ctx, u, &res); err != nil {
			return nil, err
		}
		for _, e := range res.Items {
			if s, ok := toStored(calendarID, e); ok {
				out = append(out, s)
			}
		}
		if res.NextPageToken == "" {
			return out, nil
		}
		q.Set("pageToken", res.NextPageToken)
	}
	return out, nil
}

func toStored(calendarID string, e googleEvent) (storedEvent, bool) {
	if e.Status == "cancelled" || e.ID == "" {
		return storedEvent{}, false
	}
	s := storedEvent{
		calendarID: calendarID,
		eventID:    e.ID,
		title:      strings.TrimSpace(e.Summary),
		location:   strings.TrimSpace(e.Location),
	}
	if s.title == "" {
		s.title = "(No title)"
	}
	if e.Start.Date != "" {
		s.allDay, s.start, s.end = true, e.Start.Date, e.End.Date
		if s.end <= s.start { // shouldn't happen; treat it as one day
			s.end = s.start
		}
		return s, true
	}
	start, err1 := time.Parse(time.RFC3339, e.Start.DateTime)
	end, err2 := time.Parse(time.RFC3339, e.End.DateTime)
	if err1 != nil || err2 != nil {
		return storedEvent{}, false
	}
	s.start, s.end = start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339)
	return s, true
}

func (c *Calendar) lastSynced() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.syncedAt
}

func (c *Calendar) setStatus(at time.Time, problem string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.syncedAt, c.problem = at, problem
}

func (c *Calendar) sources() ([]Source, error) {
	sources := []Source{}
	_, err := c.settings.Get(sourcesKey, &sources)
	return sources, err
}

// ---- the wall's view ----

type DayEvent struct {
	Title    string `json:"title"`
	Location string `json:"location,omitempty"`
	AllDay   bool   `json:"allDay"`
	// All-day events: YYYY-MM-DD (end is the day after the last). Others: local RFC 3339.
	Start    string `json:"start"`
	End      string `json:"end"`
	Calendar string `json:"calendar"`
	Color    string `json:"color"` // the person's colour, or else the calendar's
	PersonID *int64 `json:"personId,omitempty"`
	// Began on an earlier day / goes on past this one.
	FromEarlier bool `json:"fromEarlier,omitempty"`
	Continues   bool `json:"continues,omitempty"`

	sortKey string
}

type Day struct {
	Date   string     `json:"date"`
	Events []DayEvent `json:"events"`
}

type Status struct {
	Connected    bool      `json:"connected"`
	HasCalendars bool      `json:"hasCalendars"`
	SyncedAt     time.Time `json:"syncedAt,omitzero"`
	Problem      string    `json:"problem,omitempty"`
}

type eventsResponse struct {
	Status
	Days []Day `json:"days"`
}

func (c *Calendar) status(sources []Source) Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Status{
		Connected:    c.google.Connected(),
		HasCalendars: len(sources) > 0,
		SyncedAt:     c.syncedAt,
		Problem:      c.problem,
	}
}

func (c *Calendar) handleEvents(w http.ResponseWriter, r *http.Request) {
	from := midnight(time.Now())
	if s := r.URL.Query().Get("from"); s != "" {
		d, err := time.ParseInLocation(dateLayout, s, time.Local)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "from must be a date like 2026-03-14")
			return
		}
		from = d
	}
	days := 5
	if s := r.URL.Query().Get("days"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxDays {
			httpx.Error(w, http.StatusBadRequest, "days must be 1 to "+strconv.Itoa(maxDays))
			return
		}
		days = n
	}

	res, err := c.events(r.Context(), from, days)
	if err != nil {
		httpx.InternalError(w, "calendar events", err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (c *Calendar) events(ctx context.Context, from time.Time, days int) (eventsResponse, error) {
	sources, err := c.sources()
	if err != nil {
		return eventsResponse{}, err
	}
	everyone, err := c.people.List()
	if err != nil {
		return eventsResponse{}, err
	}
	colors := map[int64]string{}
	for _, p := range everyone {
		colors[p.ID] = p.Color
	}
	bySource := map[string]Source{}
	for _, s := range sources {
		if s.PersonID != nil && colors[*s.PersonID] == "" {
			s.PersonID = nil // that person was removed
		}
		bySource[s.ID] = s
	}

	stored, problem, err := c.eventsBetween(ctx, sources, from, from.AddDate(0, 0, days))
	if err != nil {
		return eventsResponse{}, err
	}

	res := eventsResponse{Status: c.status(sources), Days: make([]Day, days)}
	res.Problem = cmp.Or(problem, res.Problem)
	for i := range days {
		dayStart := from.AddDate(0, 0, i)
		dayEnd := dayStart.AddDate(0, 0, 1)
		date := dayStart.Format(dateLayout)
		day := Day{Date: date, Events: []DayEvent{}}

		for _, e := range stored {
			src, ok := bySource[e.calendarID]
			if !ok {
				continue
			}
			ev := DayEvent{Title: e.title, Location: e.location, AllDay: e.allDay, Calendar: src.Name, Color: src.Color, PersonID: src.PersonID}
			if src.PersonID != nil {
				ev.Color = colors[*src.PersonID]
			}
			if e.allDay {
				if !(e.start <= date && (date < e.end || e.start == e.end && date == e.start)) {
					continue
				}
				ev.Start, ev.End = e.start, e.end
				ev.FromEarlier = e.start < date
				ev.Continues = dayEnd.Format(dateLayout) < e.end
				ev.sortKey = "0" + e.title // all-day events first
			} else {
				start, _ := time.Parse(time.RFC3339, e.start)
				end, _ := time.Parse(time.RFC3339, e.end)
				starts := start.Before(dayEnd) && !start.Before(dayStart)
				if !(start.Before(dayEnd) && (end.After(dayStart) || starts)) {
					continue
				}
				ev.Start, ev.End = start.Local().Format(time.RFC3339), end.Local().Format(time.RFC3339)
				ev.FromEarlier = start.Before(dayStart)
				ev.Continues = end.After(dayEnd)
				if ev.FromEarlier && ev.Continues {
					ev.sortKey = "0" + e.title // runs through the whole day: list it with the all-day events
				} else {
					ev.sortKey = "1" + later(start, dayStart).Format(time.RFC3339) + e.title
				}
			}
			day.Events = append(day.Events, ev)
		}
		slices.SortStableFunc(day.Events, func(a, b DayEvent) int { return cmp.Compare(a.sortKey, b.sortKey) })
		res.Days[i] = day
	}
	return res, nil
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// eventsBetween returns the events for [from, until): the saved copy when the
// dates are inside the window it keeps, and otherwise straight from Google.
// If Google can't be reached, it falls back to the saved copy (which may have
// some of those days) and says so in problem.
func (c *Calendar) eventsBetween(ctx context.Context, sources []Source, from, until time.Time) (_ []storedEvent, problem string, _ error) {
	today := midnight(time.Now())
	inWindow := !from.Before(today.AddDate(0, 0, keepFrom)) && !until.After(today.AddDate(0, 0, keepUntil))
	if inWindow || !c.google.Connected() {
		stored, err := c.storedEvents()
		return stored, "", err
	}

	// No rows or transaction are open here: the database has a single connection.
	var live []storedEvent
	for _, s := range sources {
		events, err := c.fetch(ctx, s.ID, from, until)
		if err != nil {
			if ctx.Err() != nil {
				return nil, "", ctx.Err()
			}
			slog.Warn("calendar fetch for other dates", "calendar", s.Name, "err", err)
			stored, err := c.storedEvents()
			return stored, "Couldn't load these dates from Google.", err
		}
		live = append(live, events...)
	}
	return live, "", nil
}

func (c *Calendar) storedEvents() ([]storedEvent, error) {
	rows, err := c.db.Query(`SELECT calendar_id, event_id, title, location, all_day, start, end FROM calendar_events`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storedEvent
	for rows.Next() {
		var e storedEvent
		if err := rows.Scan(&e.calendarID, &e.eventID, &e.title, &e.location, &e.allDay, &e.start, &e.end); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---- settings ----

type calendarChoice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Primary  bool   `json:"primary"`
	Shown    bool   `json:"shown"`
	PersonID *int64 `json:"personId,omitempty"`
}

// handleCalendars lists the account's calendars, for the picker in Settings.
func (c *Calendar) handleCalendars(w http.ResponseWriter, r *http.Request) {
	sources, err := c.sources()
	if err != nil {
		httpx.InternalError(w, "calendar list", err)
		return
	}
	chosen := map[string]Source{}
	for _, s := range sources {
		chosen[s.ID] = s
	}

	list := []calendarChoice{}
	q := url.Values{"maxResults": {"250"}}
	for page := 0; page < 10; page++ {
		var res struct {
			Items []struct {
				ID              string `json:"id"`
				Summary         string `json:"summary"`
				SummaryOverride string `json:"summaryOverride"` // the name the user gave it, if they renamed it
				BackgroundColor string `json:"backgroundColor"`
				Primary         bool   `json:"primary"`
			} `json:"items"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := c.google.Get(r.Context(), c.google.CalendarAPI()+"/users/me/calendarList?"+q.Encode(), &res); err != nil {
			googleError(w, err)
			return
		}
		for _, cal := range res.Items {
			choice := calendarChoice{
				ID:      cal.ID,
				Name:    cmp.Or(cal.SummaryOverride, cal.Summary, cal.ID),
				Color:   strings.ToLower(cal.BackgroundColor),
				Primary: cal.Primary,
			}
			if !hexColor.MatchString(choice.Color) {
				choice.Color = "#8a8f98"
			}
			if s, ok := chosen[cal.ID]; ok {
				choice.Shown, choice.PersonID = true, s.PersonID
			}
			list = append(list, choice)
		}
		if res.NextPageToken == "" {
			break
		}
		q.Set("pageToken", res.NextPageToken)
	}
	// The account's own calendar first, then by name.
	slices.SortStableFunc(list, func(a, b calendarChoice) int {
		if a.Primary != b.Primary {
			if a.Primary {
				return -1
			}
			return 1
		}
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	httpx.JSON(w, http.StatusOK, list)
}

func (c *Calendar) handleSetSources(w http.ResponseWriter, r *http.Request) {
	var in []Source
	if !httpx.Decode(w, r, &in) {
		return
	}
	everyone, err := c.people.List()
	if err != nil {
		httpx.InternalError(w, "calendar sources", err)
		return
	}
	seen := map[string]bool{}
	for i := range in {
		s := &in[i]
		s.Name, s.Color = strings.TrimSpace(s.Name), strings.ToLower(s.Color)
		switch {
		case s.ID == "" || seen[s.ID]:
			httpx.Error(w, http.StatusBadRequest, "each calendar needs its own id")
			return
		case s.Name == "":
			httpx.Error(w, http.StatusBadRequest, "each calendar needs a name")
			return
		case !hexColor.MatchString(s.Color):
			httpx.Error(w, http.StatusBadRequest, fmt.Sprintf("%q is not a colour like #1a2b3c", s.Color))
			return
		case s.PersonID != nil && !slices.ContainsFunc(everyone, func(p people.Person) bool { return p.ID == *s.PersonID }):
			httpx.Error(w, http.StatusBadRequest, "no such person")
			return
		}
		seen[s.ID] = true
	}
	if in == nil {
		in = []Source{}
	}
	if err := c.settings.Set(sourcesKey, in); err != nil {
		httpx.InternalError(w, "calendar sources", err)
		return
	}
	c.handleSync(w, r)
}

func (c *Calendar) handleSync(w http.ResponseWriter, r *http.Request) {
	if err := c.Sync(r.Context()); err != nil {
		httpx.InternalError(w, "calendar sync", err)
		return
	}
	sources, err := c.sources()
	if err != nil {
		httpx.InternalError(w, "calendar sync", err)
		return
	}
	httpx.JSON(w, http.StatusOK, c.status(sources))
}

// googleError answers a request that needed Google and couldn't get it.
func googleError(w http.ResponseWriter, err error) {
	if errors.Is(err, google.ErrNotConnected) {
		httpx.Error(w, http.StatusConflict, "Google isn't connected. Connect it in Settings → Google.")
		return
	}
	slog.Warn("google", "err", err)
	httpx.Error(w, http.StatusBadGateway, "Couldn't reach Google. Try again in a minute.")
}

// midnight is the start of t's day, in local time.
func midnight(t time.Time) time.Time {
	t = t.Local()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}
