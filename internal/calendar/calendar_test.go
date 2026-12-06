package calendar

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ckbrewer33/hearth/internal/apitest"
	"github.com/ckbrewer33/hearth/internal/google"
	"github.com/ckbrewer33/hearth/internal/google/fakegoogle"
	"github.com/ckbrewer33/hearth/internal/people"
	"github.com/ckbrewer33/hearth/internal/settings"
)

type fixture struct {
	api   http.Handler
	cal   *Calendar
	fake  *fakegoogle.Server
	store *settings.Store
	// net is the fake's HTTP server: close it to make Google unreachable.
	net *httptest.Server
}

func setup(t *testing.T) fixture {
	t.Helper()
	fake := fakegoogle.New()
	fake.PageSize = 2 // so every list takes several pages
	fakeServer := httptest.NewServer(fake)
	t.Cleanup(fakeServer.Close)

	conn := apitest.Open(t)
	store := settings.New(conn)
	g := google.New(store, google.FakeAt(fakeServer.URL))
	p := people.New(conn)
	cal := New(conn, store, g, p)
	return fixture{apitest.Serve(t, conn, store, p, g, cal), cal, fake, store, fakeServer}
}

// day is local midnight n days from today.
func day(n int) time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day()+n, 0, 0, 0, 0, time.Local)
}

func at(n, hour int) fakegoogle.EventTime {
	return fakegoogle.EventTime{DateTime: day(n).Add(time.Duration(hour) * time.Hour).Format(time.RFC3339)}
}

func allDay(n int) fakegoogle.EventTime {
	return fakegoogle.EventTime{Date: day(n).Format(dateLayout)}
}

func events(t *testing.T, api http.Handler, days int) eventsResponse {
	t.Helper()
	path := "/api/calendar/events?days=" + strconv.Itoa(days)
	return apitest.Decode[eventsResponse](t, apitest.Expect(t, api, 200, "GET", path, ""))
}

// titles lists a day's events as "title" plus "<" if it began earlier and ">" if it continues.
func titles(d Day) string {
	var out []string
	for _, e := range d.Events {
		s := e.Title
		if e.FromEarlier {
			s = "<" + s
		}
		if e.Continues {
			s += ">"
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

func TestCalendarSync(t *testing.T) {
	f := setup(t)
	f.fake.AddCalendar(fakegoogle.Calendar{ID: "work@example.com", Summary: "Work", Color: "#7BD148"})
	f.fake.AddCalendar(fakegoogle.Calendar{ID: "family@example.com", Summary: "Family", Color: "#9fe1e7", Primary: true})
	f.fake.AddCalendar(fakegoogle.Calendar{ID: "en.usa#holiday@group.v.calendar.google.com", Summary: "Holidays", Color: "#16a765"})

	f.fake.AddEvent("family@example.com", fakegoogle.Event{ID: "lunch", Summary: "Lunch", Start: at(0, 12), End: at(0, 13)})
	f.fake.AddEvent("family@example.com", fakegoogle.Event{ID: "breakfast", Summary: "Breakfast", Start: at(0, 8), End: at(0, 9)})
	f.fake.AddEvent("family@example.com", fakegoogle.Event{ID: "late", Summary: "Late show", Start: at(0, 23), End: at(1, 1)})
	f.fake.AddEvent("family@example.com", fakegoogle.Event{ID: "visit", Summary: "Grandma", Start: allDay(1), End: allDay(4)}) // days 1, 2 and 3
	f.fake.AddEvent("family@example.com", fakegoogle.Event{ID: "off", Summary: "Cancelled", Status: "cancelled", Start: at(1, 10), End: at(1, 11)})
	f.fake.AddEvent("family@example.com", fakegoogle.Event{ID: "far", Summary: "Next month", Start: at(40, 10), End: at(40, 11)})
	f.fake.AddEvent("en.usa#holiday@group.v.calendar.google.com", fakegoogle.Event{ID: "h", Summary: "Holiday", Start: allDay(2), End: allDay(3)})
	f.fake.AddEvent("work@example.com", fakegoogle.Event{ID: "standup", Summary: "Standup", Start: at(0, 9), End: at(0, 10)})

	// Not connected yet: every day is there, empty, and the wall knows why.
	res := events(t, f.api, 5)
	if len(res.Days) != 5 || res.Connected || res.HasCalendars || len(res.Days[0].Events) != 0 {
		t.Fatalf("before connecting %+v", res)
	}
	if res.Days[0].Date != day(0).Format(dateLayout) || res.Days[4].Date != day(4).Format(dateLayout) {
		t.Fatalf("dates %s..%s", res.Days[0].Date, res.Days[4].Date)
	}
	apitest.Expect(t, f.api, 409, "GET", "/api/calendar/calendars", "")

	if err := f.fake.Connect(f.store); err != nil {
		t.Fatal(err)
	}
	choices := apitest.Decode[[]calendarChoice](t, apitest.Expect(t, f.api, 200, "GET", "/api/calendar/calendars", ""))
	if len(choices) != 3 || choices[0].Name != "Family" || choices[1].Name != "Holidays" || choices[2].Color != "#7bd148" || choices[0].Shown {
		t.Fatalf("choices %+v", choices)
	}

	avery := apitest.Decode[people.Person](t, apitest.Expect(t, f.api, 201, "POST", "/api/people", `{"name":"Avery","color":"#2fa36b"}`))
	apitest.Expect(t, f.api, 200, "PUT", "/api/calendar/sources", `[
		{"id":"family@example.com","name":"Family","color":"#9fe1e7","personId":`+itoa(avery.ID)+`},
		{"id":"en.usa#holiday@group.v.calendar.google.com","name":"Holidays","color":"#16a765"}]`)

	res = events(t, f.api, 5)
	if !res.Connected || !res.HasCalendars || res.SyncedAt.IsZero() || res.Problem != "" {
		t.Fatalf("status %+v", res.Status)
	}
	want := []string{
		"Breakfast, Lunch, Late show>", // in time order; work isn't shown
		"Grandma>, <Late show",
		"<Grandma>, Holiday",
		"<Grandma",
		"",
	}
	for i, w := range want {
		if got := titles(res.Days[i]); got != w {
			t.Errorf("day %d: %q, want %q", i, got, w)
		}
	}
	if e := res.Days[0].Events[0]; e.Color != "#2fa36b" || e.PersonID == nil || e.Calendar != "Family" || e.AllDay {
		t.Errorf("a family event wears Avery's colour: %+v", e)
	}
	if e := res.Days[2].Events[1]; e.Color != "#16a765" || e.PersonID != nil || !e.AllDay || e.Start != day(2).Format(dateLayout) {
		t.Errorf("holiday %+v", e)
	}
	if start, _ := time.Parse(time.RFC3339, res.Days[0].Events[0].Start); !start.Equal(day(0).Add(8 * time.Hour)) {
		t.Errorf("breakfast starts %s", res.Days[0].Events[0].Start)
	}

	// The choice shows in the picker.
	choices = apitest.Decode[[]calendarChoice](t, apitest.Expect(t, f.api, 200, "GET", "/api/calendar/calendars", ""))
	if !choices[0].Shown || choices[0].PersonID == nil || !choices[1].Shown || choices[2].Shown {
		t.Fatalf("choices after %+v", choices)
	}

	// Removing Avery leaves the calendar, in its own colour.
	apitest.Expect(t, f.api, 204, "DELETE", "/api/people/"+itoa(avery.ID), "")
	if e := events(t, f.api, 1).Days[0].Events[0]; e.Color != "#9fe1e7" || e.PersonID != nil {
		t.Errorf("after removing Avery %+v", e)
	}

	// Google loses access: the wall keeps the last copy and says why.
	f.fake.RevokeRefreshTokens()
	apitest.Expect(t, f.api, 200, "POST", "/api/calendar/sync", "")
	res = events(t, f.api, 1)
	if titles(res.Days[0]) != "Breakfast, Lunch, Late show>" || !strings.Contains(res.Problem, "Connect again") || res.Connected {
		t.Fatalf("after revoke: %q %+v", titles(res.Days[0]), res.Status)
	}
	// ...and keeps saying so on later syncs.
	apitest.Expect(t, f.api, 200, "POST", "/api/calendar/sync", "")
	if res = events(t, f.api, 1); !strings.Contains(res.Problem, "Connect again") {
		t.Fatalf("second sync after revoke: %+v", res.Status)
	}

	// Unchoosing a calendar takes its events away at once.
	apitest.Expect(t, f.api, 200, "PUT", "/api/calendar/sources", `[{"id":"en.usa#holiday@group.v.calendar.google.com","name":"Holidays","color":"#16a765"}]`)
	res = events(t, f.api, 3)
	if titles(res.Days[0]) != "" || titles(res.Days[2]) != "Holiday" {
		t.Fatalf("after unchoosing: %q / %q", titles(res.Days[0]), titles(res.Days[2]))
	}
}

func TestEventsDeletedInGoogleDisappear(t *testing.T) {
	f := setup(t)
	f.fake.AddCalendar(fakegoogle.Calendar{ID: "c", Summary: "C", Color: "#aabbcc"})
	f.fake.AddEvent("c", fakegoogle.Event{ID: "a", Summary: "A", Start: at(0, 10), End: at(0, 11)})
	f.fake.AddEvent("c", fakegoogle.Event{ID: "b", Summary: "B", Start: at(0, 12), End: at(0, 13)})
	f.fake.Connect(f.store)
	apitest.Expect(t, f.api, 200, "PUT", "/api/calendar/sources", `[{"id":"c","name":"C","color":"#aabbcc"}]`)
	if got := titles(events(t, f.api, 1).Days[0]); got != "A, B" {
		t.Fatalf("got %q", got)
	}

	f.fake.EditEvent("c", "a", func(e *fakegoogle.Event) { e.Status = "cancelled" })
	apitest.Expect(t, f.api, 200, "POST", "/api/calendar/sync", "")
	if got := titles(events(t, f.api, 1).Days[0]); got != "B" {
		t.Fatalf("after deleting A in Google: %q", got)
	}
}

func TestBadRequests(t *testing.T) {
	f := setup(t)
	apitest.Expect(t, f.api, 400, "GET", "/api/calendar/events?from=tomorrow", "")
	apitest.Expect(t, f.api, 400, "GET", "/api/calendar/events?days=43", "")
	apitest.Expect(t, f.api, 200, "GET", "/api/calendar/events?days=42", "") // a six-week month grid
	apitest.Expect(t, f.api, 400, "PUT", "/api/calendar/sources", `[{"id":"c","name":"C","color":"red"}]`)
	apitest.Expect(t, f.api, 400, "PUT", "/api/calendar/sources", `[{"id":"c","name":"C","color":"#aabbcc","personId":99}]`)
	apitest.Expect(t, f.api, 400, "PUT", "/api/calendar/sources", `[{"id":"c","name":"C","color":"#aabbcc"},{"id":"c","name":"D","color":"#aabbcc"}]`)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Dates outside the saved window (another month on the Calendar page) come
// straight from Google. If Google can't be reached, the saved copy shows and
// the page says why.
func TestFarDatesComeFromGoogle(t *testing.T) {
	f := setup(t)
	f.fake.AddCalendar(fakegoogle.Calendar{ID: "c", Summary: "C", Color: "#16a765"})
	f.fake.AddEvent("c", fakegoogle.Event{ID: "past", Summary: "Past", Start: at(-3, 10), End: at(-3, 11)}) // earlier this week
	f.fake.AddEvent("c", fakegoogle.Event{ID: "near", Summary: "Near", Start: at(45, 10), End: at(45, 11)})
	f.fake.AddEvent("c", fakegoogle.Event{ID: "far", Summary: "Far", Start: at(100, 10), End: at(100, 11)})
	if err := f.fake.Connect(f.store); err != nil {
		t.Fatal(err)
	}
	apitest.Expect(t, f.api, 200, "PUT", "/api/calendar/sources", `[{"id":"c","name":"C","color":"#16a765"}]`) // syncs
	// Added after the sync, so only asking Google again would find it.
	f.fake.AddEvent("c", fakegoogle.Event{ID: "new", Summary: "New", Start: at(46, 10), End: at(46, 11)})

	res := eventsFrom(t, f.api, 98, 7)
	if titles(res.Days[2]) != "Far" || res.Problem != "" {
		t.Fatalf("far month: %q %+v", titles(res.Days[2]), res.Status)
	}
	if res = eventsFrom(t, f.api, 45, 2); titles(res.Days[0]) != "Near" || titles(res.Days[1]) != "" {
		t.Fatalf("inside the window comes from the saved copy: %q / %q", titles(res.Days[0]), titles(res.Days[1]))
	}

	f.net.Close()
	res = eventsFrom(t, f.api, 98, 7)
	if len(res.Days) != 7 || titles(res.Days[2]) != "" || !strings.Contains(res.Problem, "Couldn't load") {
		t.Fatalf("Google unreachable: %q %+v", titles(res.Days[2]), res.Status)
	}
	if res = eventsFrom(t, f.api, -3, 1); titles(res.Days[0]) != "Past" || res.Problem != "" {
		t.Fatalf("a few days ago, from the saved copy: %q %+v", titles(res.Days[0]), res.Status)
	}
	if res = eventsFrom(t, f.api, 45, 1); titles(res.Days[0]) != "Near" || res.Problem != "" {
		t.Fatalf("saved copy while Google is unreachable: %q %+v", titles(res.Days[0]), res.Status)
	}
}

// eventsFrom asks for days days starting n days from today.
func eventsFrom(t *testing.T, api http.Handler, n, days int) eventsResponse {
	t.Helper()
	path := "/api/calendar/events?from=" + day(n).Format(dateLayout) + "&days=" + strconv.Itoa(days)
	return apitest.Decode[eventsResponse](t, apitest.Expect(t, api, 200, "GET", path, ""))
}
