package meals

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/ckbrewer33/hearth/internal/apitest"
)

func setup(t *testing.T) http.Handler {
	t.Helper()
	conn := apitest.Open(t)
	return apitest.Serve(t, conn, New(conn))
}

// change sends a PATCH and returns the day it answers with.
func change(t *testing.T, api http.Handler, date string, body map[string]any) Meal {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return apitest.Decode[Meal](t, apitest.Expect(t, api, 200, "PATCH", "/api/meals/"+date, string(b)))
}

func week(t *testing.T, api http.Handler, date string) []Meal {
	t.Helper()
	days := apitest.Decode[[]Meal](t, apitest.Expect(t, api, 200, "GET", "/api/meals?date="+date, ""))
	if len(days) != 7 {
		t.Fatalf("week of %s has %d days", date, len(days))
	}
	return days
}

func TestSavingAndReadingAWeek(t *testing.T) {
	api := setup(t)
	for i, day := range week(t, api, "2026-12-23") {
		if day.Text != "" || day.CrossedOff {
			t.Errorf("day %d of an empty week: %+v", i, day)
		}
	}

	// The Sunday before, both ends of the week, and the Monday after.
	for date, text := range map[string]string{"2026-12-20": "Soup", "2026-12-21": "Tacos", "2026-12-27": "Roast", "2026-12-28": "Pizza"} {
		if got, want := change(t, api, date, map[string]any{"text": text}), (Meal{Date: date, Text: text}); got != want {
			t.Errorf("saved %+v, want %+v", got, want)
		}
	}
	for _, date := range []string{"2026-12-21", "2026-12-24", "2026-12-27"} {
		days := week(t, api, date)
		if days[0] != (Meal{Date: "2026-12-21", Text: "Tacos"}) || days[6] != (Meal{Date: "2026-12-27", Text: "Roast"}) {
			t.Errorf("week of %s: %+v", date, days)
		}
		for _, day := range days[1:6] {
			if day.Text != "" {
				t.Errorf("week of %s has an extra meal: %+v", date, day)
			}
		}
	}
	if days := week(t, api, "2026-12-20"); days[6].Text != "Soup" {
		t.Errorf("the week before: %+v", days)
	}
}

func TestAWeekAcrossNewYear(t *testing.T) {
	api := setup(t)
	change(t, api, "2026-12-31", map[string]any{"text": "Fondue"})
	change(t, api, "2027-01-01", map[string]any{"text": "Leftovers"})
	for _, date := range []string{"2026-12-28", "2027-01-03"} {
		days := week(t, api, date)
		if days[0].Date != "2026-12-28" || days[3].Text != "Fondue" || days[4].Text != "Leftovers" || days[6].Date != "2027-01-03" {
			t.Errorf("week of %s: %+v", date, days)
		}
	}
}

func TestTextIsTidied(t *testing.T) {
	api := setup(t)
	got := change(t, api, "2026-12-24", map[string]any{"text": "\n  Ham  \r\n\n sweet   potatoes\n \t \nStuffing\n\n"})
	if want := "Ham\nsweet potatoes\nStuffing"; got.Text != want {
		t.Errorf("text = %q, want %q", got.Text, want)
	}
}

func TestLimits(t *testing.T) {
	api := setup(t)
	// At the limits is fine: blank lines don't count, and multi-byte characters count as one each.
	change(t, api, "2026-12-24", map[string]any{"text": "a\n\nb\nc\n\nd\ne\n"})
	change(t, api, "2026-12-24", map[string]any{"text": strings.Repeat("é", 200)})

	for text, message := range map[string]string{"a\nb\nc\nd\ne\nf": "5 at most", strings.Repeat("é", 201): "200 characters"} {
		b, _ := json.Marshal(map[string]string{"text": text})
		if rec := apitest.Expect(t, api, 400, "PATCH", "/api/meals/2026-12-24", string(b)); !strings.Contains(rec.Body.String(), message) {
			t.Errorf("error is %s, want it to mention %q", rec.Body, message)
		}
	}
	if got := week(t, api, "2026-12-24")[3].Text; got != strings.Repeat("é", 200) {
		t.Errorf("a refused change got through: %q", got)
	}
}

func TestEmptyTextRemovesTheMeal(t *testing.T) {
	api := setup(t)
	change(t, api, "2026-12-24", map[string]any{"text": "Ham", "crossedOff": true})
	if got := change(t, api, "2026-12-24", map[string]any{"text": " \n "}); got != (Meal{Date: "2026-12-24"}) {
		t.Errorf("after emptying: %+v", got)
	}
	// Another meal on that day starts afresh, not crossed off.
	if got := change(t, api, "2026-12-24", map[string]any{"text": "Soup"}); got.CrossedOff {
		t.Errorf("new meal is crossed off: %+v", got)
	}
}

func TestCrossingOff(t *testing.T) {
	api := setup(t)
	const date = "2026-12-24"
	apitest.Expect(t, api, 404, "PATCH", "/api/meals/"+date, `{"crossedOff":true}`) // nothing to cross off

	change(t, api, date, map[string]any{"text": "Ham\nStuffing"})
	if got := change(t, api, date, map[string]any{"crossedOff": true}); got != (Meal{date, "Ham\nStuffing", true}) {
		t.Errorf("crossed off: %+v", got)
	}
	if got := change(t, api, date, map[string]any{"text": "Ribs"}); got != (Meal{date, "Ribs", true}) {
		t.Errorf("editing the text: %+v", got)
	}
	if got := change(t, api, date, map[string]any{"crossedOff": false}); got != (Meal{date, "Ribs", false}) {
		t.Errorf("un-crossed: %+v", got)
	}
}

func TestBadRequests(t *testing.T) {
	api := setup(t)
	for _, date := range []string{"2026-02-30", "2026-2-3", "26-12-24", "2026-12-24T00:00:00Z", "today", " 2026-12-24"} {
		apitest.Expect(t, api, 400, "PATCH", "/api/meals/"+url.PathEscape(date), `{"text":"x"}`)
		apitest.Expect(t, api, 400, "GET", "/api/meals?date="+url.QueryEscape(date), "")
	}
	apitest.Expect(t, api, 400, "GET", "/api/meals", "")
	apitest.Expect(t, api, 400, "PATCH", "/api/meals/2026-12-24", `{}`)
}
