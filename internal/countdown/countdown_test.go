package countdown

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ckbrewer33/hearth/internal/apitest"
)

// setup returns the countdown API with the clock at the given local date and time.
func setup(t *testing.T, now time.Time) http.Handler {
	t.Helper()
	conn := apitest.Open(t)
	m := New(conn)
	m.now = func() time.Time { return now }
	return apitest.Serve(t, conn, m)
}

// summary renders the list as "Beach 3 (2027-01-04), Sam's birthday 10 (2026-12-14)".
func summary(t *testing.T, api http.Handler) string {
	t.Helper()
	var parts []string
	for _, e := range apitest.Decode[[]Event](t, apitest.Expect(t, api, 200, "GET", "/api/countdown", "")) {
		parts = append(parts, fmt.Sprintf("%s %d (%s)", e.Name, e.DaysLeft, e.Next))
	}
	return strings.Join(parts, ", ")
}

func add(t *testing.T, api http.Handler, name, date string, yearly bool) Event {
	t.Helper()
	body := fmt.Sprintf(`{"name":%q,"date":%q,"yearly":%t}`, name, date, yearly)
	return apitest.Decode[Event](t, apitest.Expect(t, api, 201, "POST", "/api/countdown", body))
}

func TestEmptyListIsAnEmptyArray(t *testing.T) {
	api := setup(t, time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	rec := apitest.Expect(t, api, 200, "GET", "/api/countdown", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("got %q", rec.Body.String())
	}
}

func TestSoonestFirstWithBirthdaysComingRound(t *testing.T) {
	api := setup(t, time.Date(2026, 12, 9, 22, 30, 0, 0, time.UTC))
	add(t, api, "Beach trip", "2027-07-04", false)
	add(t, api, "Sam's birthday", "2018-12-14", true)   // later this month
	add(t, api, "Avery's birthday", "2016-03-02", true) // already passed this year: next March
	add(t, api, "Mum's birthday", "1985-12-09", true)   // today

	want := "Mum's birthday 0 (2026-12-09), Sam's birthday 5 (2026-12-14), " +
		"Avery's birthday 83 (2027-03-02), Beach trip 207 (2027-07-04)"
	if got := summary(t, api); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestLeapDayBirthdayFallsOnThe28thInOtherYears(t *testing.T) {
	api := setup(t, time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC))
	add(t, api, "Leap baby", "2020-02-29", true)
	if got, want := summary(t, api), "Leap baby 58 (2027-02-28)"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}

	api = setup(t, time.Date(2028, 1, 1, 9, 0, 0, 0, time.UTC))
	add(t, api, "Leap baby", "2020-02-29", true)
	if got, want := summary(t, api), "Leap baby 59 (2028-02-29)"; got != want {
		t.Fatalf("in a leap year: got %s, want %s", got, want)
	}
}

func TestDaysCountCalendarDaysAcrossDaylightSaving(t *testing.T) {
	zone, err := time.LoadLocation("America/Denver")
	if err != nil {
		t.Skip("no time zone data:", err)
	}
	// The clocks go forward on 14 March 2027; counting hours across it would come up an hour short of 7 days.
	api := setup(t, time.Date(2027, 3, 13, 23, 30, 0, 0, zone))
	add(t, api, "Spring break", "2027-03-20", false)
	if got, want := summary(t, api), "Spring break 7 (2027-03-20)"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestPassedEventsStayListedLast(t *testing.T) {
	conn := apitest.Open(t)
	m := New(conn)
	now := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	api := apitest.Serve(t, conn, m)

	add(t, api, "Trip", "2026-12-10", false)
	add(t, api, "Party", "2026-12-20", false)
	now = now.AddDate(0, 0, 2) // the trip has been and gone

	// Still listed, so Settings can show it and it can be removed.
	if got, want := summary(t, api), "Party 9 (2026-12-20), Trip -1 (2026-12-10)"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestEditAndRemove(t *testing.T) {
	api := setup(t, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	trip := add(t, api, "Trip", "2027-01-10", false)

	rec := apitest.Expect(t, api, 200, "PUT", fmt.Sprintf("/api/countdown/%d", trip.ID),
		`{"name":"  Ski   trip ","date":"2027-01-12","yearly":false}`)
	if got := apitest.Decode[Event](t, rec); got.Name != "Ski trip" || got.DaysLeft != 34 {
		t.Fatalf("edited = %+v", got)
	}

	apitest.Expect(t, api, 204, "DELETE", fmt.Sprintf("/api/countdown/%d", trip.ID), "")
	if got := summary(t, api); got != "" {
		t.Fatalf("after remove: %s", got)
	}
}

func TestBadRequestsAreRejected(t *testing.T) {
	api := setup(t, time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	cases := []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/api/countdown", `{"name":"  ","date":"2027-01-01"}`, 400},
		{"POST", "/api/countdown", `{"name":"` + strings.Repeat("a", 61) + `","date":"2027-01-01"}`, 400},
		{"POST", "/api/countdown", `{"name":"Trip","date":"2027-02-30"}`, 400}, // no such day
		{"POST", "/api/countdown", `{"name":"Trip","date":"1/2/2027"}`, 400},
		{"POST", "/api/countdown", `{"name":"Trip"}`, 400},
		{"POST", "/api/countdown", `{"name":"Trip","date":"2026-12-08"}`, 400}, // a one-off in the past
		{"POST", "/api/countdown", `{"name":"Trip","date":"2027-01-01","yaerly":true}`, 400},
		{"PUT", "/api/countdown/99", `{"name":"Trip","date":"2027-01-01"}`, 404},
		{"DELETE", "/api/countdown/99", ``, 404},
	}
	for _, c := range cases {
		apitest.Expect(t, api, c.want, c.method, c.path, c.body)
	}
	// Today itself is fine, and so is a yearly date long ago.
	add(t, api, "Today", "2026-12-09", false)
	add(t, api, "Grandad", "1950-06-01", true)
}
