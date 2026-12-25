package quote

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ckbrewer33/hearth/internal/apitest"
)

// setup returns the quote API and a function that moves its clock to a day of December 2026.
func setup(t *testing.T) (http.Handler, func(day int)) {
	t.Helper()
	conn := apitest.Open(t)
	m := New(conn)
	setDay := func(day int) {
		// Late evening, when the UTC date can already be tomorrow's.
		m.now = func() time.Time { return time.Date(2026, 12, day, 23, 30, 0, 0, time.FixedZone("MST", -7*3600)) }
	}
	setDay(1)
	return apitest.Serve(t, conn, m), setDay
}

func add(t *testing.T, api http.Handler, texts ...string) {
	t.Helper()
	for _, text := range texts {
		apitest.Expect(t, api, 201, "POST", "/api/quote", fmt.Sprintf(`{"text":%q}`, text))
	}
}

// today is the text of today's quote, or "none".
func today(t *testing.T, api http.Handler) string {
	t.Helper()
	body := apitest.Decode[struct{ Quote *Quote }](t, apitest.Expect(t, api, 200, "GET", "/api/quote/today", ""))
	if body.Quote == nil {
		return "none"
	}
	return body.Quote.Text
}

func expectToday(t *testing.T, api http.Handler, want string) {
	t.Helper()
	if got := today(t, api); got != want {
		t.Fatalf("today's quote is %q, want %q", got, want)
	}
}

func TestNoQuotes(t *testing.T) {
	api, _ := setup(t)
	if got := strings.TrimSpace(apitest.Expect(t, api, 200, "GET", "/api/quote", "").Body.String()); got != "[]" {
		t.Errorf("list = %s", got)
	}
	if got := strings.TrimSpace(apitest.Expect(t, api, 200, "GET", "/api/quote/today", "").Body.String()); got != `{"quote":null}` {
		t.Errorf("today = %s", got)
	}
}

func TestOneQuoteADayInTurn(t *testing.T) {
	api, setDay := setup(t)
	add(t, api, "A", "B", "C")
	for i, want := range []string{"A", "B", "C", "A", "B", "C", "A"} {
		setDay(i + 1)
		expectToday(t, api, want)
		expectToday(t, api, want) // the same all day
	}
}

func TestANewQuoteComesNextButNotToday(t *testing.T) {
	api, setDay := setup(t)
	add(t, api, "A", "B")
	expectToday(t, api, "A")
	setDay(2)
	expectToday(t, api, "B")

	add(t, api, "New")
	expectToday(t, api, "B")
	setDay(3)
	expectToday(t, api, "New")
	setDay(4)
	expectToday(t, api, "A") // then back to the one shown longest ago
}

func TestEditingKeepsTodaysQuote(t *testing.T) {
	api, setDay := setup(t)
	add(t, api, "A", "B")
	expectToday(t, api, "A")

	saved := apitest.Decode[Quote](t, apitest.Expect(t, api, 200, "PUT", "/api/quote/1", `{"text":" A,  corrected ","source":" Gran "}`))
	if want := (Quote{ID: 1, Text: "A, corrected", Source: "Gran"}); saved != want {
		t.Fatalf("saved %+v, want %+v", saved, want)
	}
	apitest.Expect(t, api, 200, "PUT", "/api/quote/2", `{"text":"B, corrected"}`)
	expectToday(t, api, "A, corrected")
	setDay(2)
	expectToday(t, api, "B, corrected")
}

func TestRemovingTodaysQuoteLetsTheNextTakeOver(t *testing.T) {
	api, setDay := setup(t)
	add(t, api, "A", "B", "C")
	expectToday(t, api, "A")

	apitest.Expect(t, api, 204, "DELETE", "/api/quote/3", "") // not today's: nothing changes
	expectToday(t, api, "A")
	apitest.Expect(t, api, 204, "DELETE", "/api/quote/1", "")
	expectToday(t, api, "B")
	setDay(2)
	expectToday(t, api, "B") // the only one left
	apitest.Expect(t, api, 204, "DELETE", "/api/quote/2", "")
	expectToday(t, api, "none")
}

func TestScreensAskingAtOnceAgree(t *testing.T) {
	api, _ := setup(t)
	add(t, api, "A", "B", "C")
	got := make([]string, 20)
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() { got[i] = apitest.Call(t, api, "GET", "/api/quote/today", "").Body.String() })
	}
	wg.Wait()
	for _, body := range got {
		if !strings.Contains(body, `"text":"A"`) {
			t.Fatalf("got %s, want A", body)
		}
	}
}

func TestBadQuotes(t *testing.T) {
	api, _ := setup(t)
	for _, body := range []string{
		`{"text":""}`,
		`{"text":"  \n "}`,
		`{"source":"Gran"}`,
		`{"text":"` + strings.Repeat("a", 201) + `"}`,
		`{"text":"x","source":"` + strings.Repeat("a", 81) + `"}`,
	} {
		apitest.Expect(t, api, 400, "POST", "/api/quote", body)
	}
	apitest.Expect(t, api, 404, "PUT", "/api/quote/9", `{"text":"x"}`)
	apitest.Expect(t, api, 404, "DELETE", "/api/quote/9", "")

	// At the limits is fine; multi-byte characters count as one each.
	apitest.Expect(t, api, 201, "POST", "/api/quote",
		`{"text":"`+strings.Repeat("é", 200)+`","source":"`+strings.Repeat("é", 80)+`"}`)
	apitest.Expect(t, api, 400, "PUT", "/api/quote/1", `{"text":" "}`)
}
