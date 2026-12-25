package chores

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ckbrewer33/hearth/internal/apitest"
	"github.com/ckbrewer33/hearth/internal/db"
	"github.com/ckbrewer33/hearth/internal/people"
)

// setup returns the chores API with Avery (1), Jordan (2) and Sam (3).
// Today is Friday 2026-12-04, so chores created in a test start then.
func setup(t *testing.T) http.Handler {
	t.Helper()
	conn := apitest.Open(t)
	p := people.New(conn)
	m := New(conn, p)
	m.now = func() time.Time { return time.Date(2026, 12, 4, 9, 0, 0, 0, time.Local) }
	api := apitest.Serve(t, conn, p, m)
	for _, body := range []string{
		`{"name":"Avery","color":"#2fa36b"}`,
		`{"name":"Jordan","color":"#e08a1e"}`,
		`{"name":"Sam","color":"#3a7bd5"}`,
	} {
		apitest.Expect(t, api, 201, "POST", "/api/people", body)
	}
	return api
}

// summary renders a day as "Avery: [x] Feed cat, [ ] Homework | Jordan: - | Sam: -".
// A chore that's someone's turn is marked with *.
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
			turn := ""
			if c.Turns {
				turn = "*"
			}
			cs = append(cs, fmt.Sprintf("[%s] %s%s", mark, c.Title, turn))
		}
		if len(cs) == 0 {
			cs = []string{"-"}
		}
		parts = append(parts, pd.Person.Name+": "+strings.Join(cs, ", "))
	}
	return strings.Join(parts, " | ")
}

func expectDay(t *testing.T, api http.Handler, date, want string) {
	t.Helper()
	if got := summary(t, api, date); got != want {
		t.Fatalf("%s:\n got %s\nwant %s", date, got, want)
	}
}

func tick(t *testing.T, api http.Handler, status int, chore, person int, date string, done bool) {
	t.Helper()
	apitest.Expect(t, api, status, "PUT", fmt.Sprintf("/api/chores/%d/done", chore),
		fmt.Sprintf(`{"date":%q,"personId":%d,"done":%t}`, date, person, done))
}

func TestScheduleAndCompletion(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[1],"title":"Feed the cat","repeat":"daily"}`)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[1],"title":"Piano","repeat":"weekly","weekdays":34}`) // Mon (2) + Fri (32)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[2],"title":"Clean garage","repeat":"once","onDate":"2026-12-05"}`)

	expectDay(t, api, "2026-12-04", "Avery: [ ] Feed the cat, [ ] Piano | Jordan: - | Sam: -")
	expectDay(t, api, "2026-12-05", "Avery: [ ] Feed the cat | Jordan: [ ] Clean garage | Sam: -")

	// Tick on Friday; Saturday starts fresh.
	tick(t, api, 204, 1, 1, "2026-12-04", true)
	tick(t, api, 204, 1, 1, "2026-12-04", true) // twice is fine
	expectDay(t, api, "2026-12-04", "Avery: [x] Feed the cat, [ ] Piano | Jordan: - | Sam: -")
	expectDay(t, api, "2026-12-05", "Avery: [ ] Feed the cat | Jordan: [ ] Clean garage | Sam: -")
	tick(t, api, 204, 1, 1, "2026-12-04", false)
	expectDay(t, api, "2026-12-04", "Avery: [ ] Feed the cat, [ ] Piano | Jordan: - | Sam: -")
}

func TestEveryoneDoesIt(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[1,2,3],"title":"Brush teeth","share":"each","repeat":"daily"}`)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[1,2],"title":"Empty lunchbox","share":"each","repeat":"weekly","weekdays":62}`) // school days

	tick(t, api, 204, 1, 2, "2026-12-04", true) // Jordan's ticks are only Jordan's
	expectDay(t, api, "2026-12-04",
		"Avery: [ ] Brush teeth, [ ] Empty lunchbox | Jordan: [x] Brush teeth, [ ] Empty lunchbox | Sam: [ ] Brush teeth")
	expectDay(t, api, "2026-12-05", "Avery: [ ] Brush teeth | Jordan: [ ] Brush teeth | Sam: [ ] Brush teeth")
}

func TestTakingTurns(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[1,2],"title":"Dishes","share":"turns","repeat":"daily"}`)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[2,1,3],"title":"Trash","share":"turns","repeat":"weekly","weekdays":18}`) // Mon + Thu

	// Dishes go Avery, Jordan, Avery... from Friday. Counting back works too: Thursday
	// was Jordan's dishes and Sam's trash (the turn before Jordan's).
	expectDay(t, api, "2026-12-03", "Avery: - | Jordan: [ ] Dishes* | Sam: [ ] Trash*")
	expectDay(t, api, "2026-12-04", "Avery: [ ] Dishes* | Jordan: - | Sam: -")
	expectDay(t, api, "2026-12-05", "Avery: - | Jordan: [ ] Dishes* | Sam: -")
	// Trash moves on only on the days it's due: Mon Jordan, Thu Avery, Mon Sam, Thu Jordan.
	// (Dishes, day by day from Friday: A J A J | A J A J...; Mon the 7th is day 3.)
	expectDay(t, api, "2026-12-07", "Avery: - | Jordan: [ ] Dishes*, [ ] Trash* | Sam: -")
	expectDay(t, api, "2026-12-10", "Avery: [ ] Dishes*, [ ] Trash* | Jordan: - | Sam: -")
	expectDay(t, api, "2026-12-14", "Avery: [ ] Dishes* | Jordan: - | Sam: [ ] Trash*")
	expectDay(t, api, "2026-12-17", "Avery: - | Jordan: [ ] Dishes*, [ ] Trash* | Sam: -")

	// Only whoever's turn it is can tick it.
	tick(t, api, 404, 1, 2, "2026-12-04", true)
	tick(t, api, 204, 1, 1, "2026-12-04", true)
	expectDay(t, api, "2026-12-04", "Avery: [x] Dishes* | Jordan: - | Sam: -")

	// Settings shows whose turn it is now and next. Trash isn't due today: its next two days are Mon and Thu.
	list := apitest.Decode[[]Chore](t, apitest.Expect(t, api, 200, "GET", "/api/chores", ""))
	if *list[0].TurnNow != 1 || *list[0].TurnNext != 2 || *list[1].TurnNow != 2 || *list[1].TurnNext != 1 {
		t.Fatalf("turns now/next: dishes %d/%d, trash %d/%d", *list[0].TurnNow, *list[0].TurnNext, *list[1].TurnNow, *list[1].TurnNext)
	}

	// A new turn order applies from the same starting day: Jordan's turn today, then Avery, then Sam.
	apitest.Expect(t, api, 200, "PUT", "/api/chores/1", `{"people":[2,1,3],"title":"Dishes","share":"turns","repeat":"daily"}`)
	expectDay(t, api, "2026-12-04", "Avery: - | Jordan: [ ] Dishes* | Sam: -")
	expectDay(t, api, "2026-12-06", "Avery: - | Jordan: - | Sam: [ ] Dishes*")

	// One person "taking turns" alone isn't marked as a turn.
	apitest.Expect(t, api, 200, "PUT", "/api/chores/1", `{"people":[3],"title":"Dishes","share":"turns","repeat":"daily"}`)
	expectDay(t, api, "2026-12-04", "Avery: - | Jordan: - | Sam: [ ] Dishes")
}

func TestEditingAChore(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[1],"title":"Tidy room","repeat":"daily"}`)
	tick(t, api, 204, 1, 1, "2026-12-04", true)

	saved := apitest.Decode[Chore](t, apitest.Expect(t, api, 200, "PUT", "/api/chores/1",
		`{"people":[1,2],"title":"Pick up bedroom","share":"each","repeat":"daily"}`))
	if saved.Title != "Pick up bedroom" || len(saved.People) != 2 || saved.StartsOn != "2026-12-04" {
		t.Fatalf("saved %+v", saved)
	}
	// Avery's tick is kept; Jordan now has it too.
	expectDay(t, api, "2026-12-04", "Avery: [x] Pick up bedroom | Jordan: [ ] Pick up bedroom | Sam: -")

	apitest.Expect(t, api, 404, "PUT", "/api/chores/99", `{"people":[1],"title":"x","repeat":"daily"}`)
}

func TestOneOffCarriesOverUntilEachPersonDoesIt(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[1,2],"title":"Clean garage","repeat":"once","onDate":"2026-12-05"}`)

	expectDay(t, api, "2026-12-07", "Avery: [ ] Clean garage | Jordan: [ ] Clean garage | Sam: -")
	tick(t, api, 204, 1, 1, "2026-12-07", true)
	expectDay(t, api, "2026-12-07", "Avery: [x] Clean garage | Jordan: [ ] Clean garage | Sam: -")
	expectDay(t, api, "2026-12-08", "Avery: - | Jordan: [ ] Clean garage | Sam: -")
}

func TestDefaultDateIsToday(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[1],"title":"Piano","repeat":"weekly","weekdays":32}`) // Fridays

	day := apitest.Decode[[]PersonDay](t, apitest.Expect(t, api, 200, "GET", "/api/chores/day", ""))
	if len(day[0].Chores) != 1 {
		t.Fatalf("Friday's chore missing: %+v", day)
	}
}

func TestTicksStartFreshAtMidnight(t *testing.T) {
	conn := apitest.Open(t)
	p := people.New(conn)
	m := New(conn, p)
	m.now = func() time.Time { return time.Date(2026, 12, 4, 23, 59, 0, 0, time.Local) }
	api := apitest.Serve(t, conn, p, m)
	apitest.Expect(t, api, 201, "POST", "/api/people", `{"name":"Avery","color":"#2fa36b"}`)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[1],"title":"Feed the cat","repeat":"daily"}`)

	tick(t, api, 204, 1, 1, "", true) // no date: today
	expectDay(t, api, "", "Avery: [x] Feed the cat")

	m.now = func() time.Time { return time.Date(2026, 12, 5, 0, 0, 0, 0, time.Local) }
	expectDay(t, api, "", "Avery: [ ] Feed the cat")
	expectDay(t, api, "2026-12-04", "Avery: [x] Feed the cat")
}

func TestRemovingAPerson(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[1],"title":"Feed the cat","repeat":"daily"}`)
	apitest.Expect(t, api, 201, "POST", "/api/chores", `{"people":[1,2],"title":"Dishes","share":"turns","repeat":"daily"}`)
	tick(t, api, 204, 1, 1, "2026-12-04", true)
	apitest.Expect(t, api, 204, "DELETE", "/api/people/1", "")

	// Avery's own chore goes; the shared one stays, now all Jordan's.
	list := apitest.Decode[[]Chore](t, apitest.Expect(t, api, 200, "GET", "/api/chores", ""))
	if len(list) != 1 || list[0].Title != "Dishes" || len(list[0].People) != 1 {
		t.Fatalf("chores after removing Avery: %+v", list)
	}
	expectDay(t, api, "2026-12-04", "Jordan: [ ] Dishes | Sam: -")
}

func TestBadChores(t *testing.T) {
	api := setup(t)
	for _, body := range []string{
		`{"people":[1],"title":"","repeat":"daily"}`,
		`{"people":[1],"title":"x","repeat":"sometimes"}`,
		`{"people":[1],"title":"x","repeat":"weekly","weekdays":0}`,
		`{"people":[1],"title":"x","repeat":"once"}`,
		`{"people":[1],"title":"x","repeat":"once","onDate":"next tuesday"}`,
		`{"people":[1],"title":"x","repeat":"once","onDate":"2026-12-05","share":"turns"}`,
		`{"people":[1],"title":"x","repeat":"daily","share":"sometimes"}`,
		`{"people":[],"title":"x","repeat":"daily"}`,
		`{"people":[1,1],"title":"x","repeat":"daily"}`,
		`{"people":[99],"title":"x","repeat":"daily"}`,
	} {
		apitest.Expect(t, api, 400, "POST", "/api/chores", body)
	}
	tick(t, api, 404, 99, 1, "2026-12-04", true)
	apitest.Expect(t, api, 400, "GET", "/api/chores/day?date=tomorrow", "")
	apitest.Expect(t, api, 404, "DELETE", "/api/chores/99", "")
}

// The upgrade from one-person chores keeps every chore and tick.
func TestUpgradeFromOnePersonChores(t *testing.T) {
	conn := apitest.Open(t)
	p := people.New(conn)
	m := New(conn, p)
	all := func() []db.Migration {
		pm, _ := db.FromFS("people", p.Migrations())
		cm, _ := db.FromFS("chores", m.Migrations())
		return append(pm, cm...)
	}
	// The database as it was: everything but the shared-chores migration.
	var before []db.Migration
	for _, mig := range all() {
		if mig.Name != "chores/002_shared_chores.sql" {
			before = append(before, mig)
		}
	}
	if len(before) != len(all())-1 {
		t.Fatal("002 not found")
	}
	if err := db.Migrate(conn, before); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO people (id, name, color, created_at) VALUES (1, 'Avery', '#2fa36b', '2026-11-01T10:00:00Z'), (2, 'Jordan', '#e08a1e', '2026-11-01T10:00:00Z')`,
		`INSERT INTO chores (id, person_id, title, repeat, weekdays, on_date, created_at) VALUES
			(1, 1, 'Feed the cat', 'daily', 0, NULL, '2026-11-02T18:00:00Z'),
			(2, 2, 'Piano', 'weekly', 34, NULL, '2026-11-03T18:00:00Z'),
			(3, 2, 'Clean garage', 'once', 0, '2026-12-01', '2026-11-04T18:00:00Z')`,
		`INSERT INTO chore_completions (chore_id, date, done_at) VALUES (1, '2026-12-04', '2026-12-04T15:00:00Z'), (3, '2026-12-02', '2026-12-02T15:00:00Z')`,
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	if err := db.Migrate(conn, all()); err != nil {
		t.Fatal(err)
	}
	var problems int
	if err := conn.QueryRow(`SELECT count(*) FROM pragma_foreign_key_check`).Scan(&problems); err != nil || problems != 0 {
		t.Fatalf("foreign key problems: %d %v", problems, err)
	}

	m.now = func() time.Time { return time.Date(2026, 12, 4, 9, 0, 0, 0, time.Local) }
	api := apitest.Serve(t, conn, p, m)
	expectDay(t, api, "2026-12-04", "Avery: [x] Feed the cat | Jordan: [ ] Piano") // the garage was done on the 2nd
	list := apitest.Decode[[]Chore](t, apitest.Expect(t, api, 200, "GET", "/api/chores", ""))
	if len(list) != 3 || list[0].StartsOn != "2026-11-02" || list[2].People[0] != 2 || list[0].Share != "each" {
		t.Fatalf("chores after upgrade %+v", list)
	}

	// The renamed tables' links work: deleting a chore deletes its ticks.
	apitest.Expect(t, api, 204, "DELETE", "/api/chores/1", "")
	var ticks int
	conn.QueryRow(`SELECT count(*) FROM chore_ticks WHERE chore_id = 1`).Scan(&ticks)
	if ticks != 0 {
		t.Fatalf("%d ticks left for a deleted chore", ticks)
	}
}
