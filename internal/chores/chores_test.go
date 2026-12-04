package chores

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ckbrewer33/hearth/internal/apitest"
	"github.com/ckbrewer33/hearth/internal/people"
)

func setup(t *testing.T) http.Handler {
	t.Helper()
	conn := apitest.Open(t)
	p := people.New(conn)
	api := apitest.Serve(t, conn, p, New(conn, p))
	apitest.Expect(t, api, 201, "POST", "/api/people", `{"name":"Avery","color":"#2fa36b"}`)
	apitest.Expect(t, api, 201, "POST", "/api/people", `{"name":"Jordan","color":"#e08a1e"}`)
	return api
}

// summary renders a day as "Avery: [x] Feed cat, [ ] Homework | Jordan: -".
func summary(t *testing.T, api http.Handler, date string) string {
	t.Helper()
	day := apitest.Decode[[]PersonDay](t, apitest.Expect(t, api, 200, "GET", "/api/chores/day?date="+date, ""))
	var parts []string
	for _, pd := range day {
		var cs []string
		for _, c := range pd.Chores {
			mark := " "
			if c.Done {
				mark = "x"
			}
			cs = append(cs, fmt.Sprintf("[%s] %s", mark, c.Title))
		}
		if len(cs) == 0 {
			cs = []string{"-"}
		}
		parts = append(parts, pd.Person.Name+": "+strings.Join(cs, ", "))
	}
	return strings.Join(parts, " | ")
}

func TestScheduleAndCompletion(t *testing.T) {
	api := setup(t)
	// 2026-12-04 is a Friday.
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"personId":1,"title":"Feed the cat","repeat":"daily"}`)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"personId":1,"title":"Piano","repeat":"weekly","weekdays":34}`) // Mon (2) + Fri (32)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"personId":2,"title":"Clean garage","repeat":"once","onDate":"2026-12-05"}`)

	if got, want := summary(t, api, "2026-12-04"), "Avery: [ ] Feed the cat, [ ] Piano | Jordan: -"; got != want {
		t.Fatalf("Friday:\n got %s\nwant %s", got, want)
	}
	if got, want := summary(t, api, "2026-12-05"), "Avery: [ ] Feed the cat | Jordan: [ ] Clean garage"; got != want {
		t.Fatalf("Saturday:\n got %s\nwant %s", got, want)
	}

	// Check off on Friday; Saturday starts fresh.
	apitest.Expect(t, api, 204, "PUT", "/api/chores/1/done", `{"date":"2026-12-04","done":true}`)
	apitest.Expect(t, api, 204, "PUT", "/api/chores/1/done", `{"date":"2026-12-04","done":true}`) // twice is fine
	if got, want := summary(t, api, "2026-12-04"), "Avery: [x] Feed the cat, [ ] Piano | Jordan: -"; got != want {
		t.Fatalf("after done:\n got %s\nwant %s", got, want)
	}
	if got := summary(t, api, "2026-12-05"); strings.Contains(got, "[x] Feed") {
		t.Fatalf("done carried into the next day: %s", got)
	}
	apitest.Expect(t, api, 204, "PUT", "/api/chores/1/done", `{"date":"2026-12-04","done":false}`)
	if got := summary(t, api, "2026-12-04"); !strings.Contains(got, "[ ] Feed the cat") {
		t.Fatalf("undo failed: %s", got)
	}
}

func TestOneOffCarriesOverUntilDone(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"personId":2,"title":"Clean garage","repeat":"once","onDate":"2026-12-05"}`)

	if got := summary(t, api, "2026-12-07"); !strings.Contains(got, "[ ] Clean garage") {
		t.Fatalf("missed one-off should carry over: %s", got)
	}
	apitest.Expect(t, api, 204, "PUT", "/api/chores/1/done", `{"date":"2026-12-07","done":true}`)
	if got := summary(t, api, "2026-12-07"); !strings.Contains(got, "[x] Clean garage") {
		t.Fatalf("should show as done on the day it was done: %s", got)
	}
	if got := summary(t, api, "2026-12-08"); strings.Contains(got, "Clean garage") {
		t.Fatalf("should be gone the day after: %s", got)
	}
}

func TestDefaultDateIsToday(t *testing.T) {
	conn := apitest.Open(t)
	p := people.New(conn)
	m := New(conn, p)
	m.now = func() time.Time { return time.Date(2026, 12, 4, 23, 30, 0, 0, time.Local) }
	api := apitest.Serve(t, conn, p, m)
	apitest.Expect(t, api, 201, "POST", "/api/people", `{"name":"Avery","color":"#2fa36b"}`)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"personId":1,"title":"Piano","repeat":"weekly","weekdays":32}`) // Fridays

	day := apitest.Decode[[]PersonDay](t, apitest.Expect(t, api, 200, "GET", "/api/chores/day", ""))
	if len(day) != 1 || len(day[0].Chores) != 1 {
		t.Fatalf("Friday's chore missing: %+v", day)
	}
}

func TestRemovingAPersonRemovesTheirChores(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"personId":1,"title":"Feed the cat","repeat":"daily"}`)
	apitest.Expect(t, api, 204, "PUT", "/api/chores/1/done", `{"date":"2026-12-04","done":true}`)
	apitest.Expect(t, api, 204, "DELETE", "/api/people/1", "")

	if list := apitest.Decode[[]Chore](t, apitest.Expect(t, api, 200, "GET", "/api/chores", "")); len(list) != 0 {
		t.Fatalf("chores left behind: %+v", list)
	}
}

func TestBadChores(t *testing.T) {
	api := setup(t)
	for _, body := range []string{
		`{"personId":1,"title":"","repeat":"daily"}`,
		`{"personId":1,"title":"x","repeat":"sometimes"}`,
		`{"personId":1,"title":"x","repeat":"weekly","weekdays":0}`,
		`{"personId":1,"title":"x","repeat":"once"}`,
		`{"personId":1,"title":"x","repeat":"once","onDate":"next tuesday"}`,
		`{"personId":99,"title":"x","repeat":"daily"}`,
	} {
		apitest.Expect(t, api, 400, "POST", "/api/chores", body)
	}
	apitest.Expect(t, api, 404, "PUT", "/api/chores/99/done", `{"date":"2026-12-04","done":true}`)
	apitest.Expect(t, api, 400, "GET", "/api/chores/day?date=tomorrow", "")
	apitest.Expect(t, api, 404, "DELETE", "/api/chores/99", "")
}
