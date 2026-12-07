package points

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/ckbrewer33/hearth/internal/apitest"
	"github.com/ckbrewer33/hearth/internal/people"
)

// setup returns the points API with Avery (1, kid), Mum (2, parent) and Sam (3, kid).
func setup(t *testing.T) http.Handler {
	t.Helper()
	conn := apitest.Open(t)
	p := people.New(conn)
	api := apitest.Serve(t, conn, p, New(conn, p))
	for _, body := range []string{
		`{"name":"Avery","color":"#2fa36b"}`,
		`{"name":"Mum","color":"#e08a1e","role":"parent"}`,
		`{"name":"Sam","color":"#3a7bd5"}`,
	} {
		apitest.Expect(t, api, 201, "POST", "/api/people", body)
	}
	return api
}

// standings renders the list as "Avery 3, Sam 0".
func standings(t *testing.T, api http.Handler) string {
	t.Helper()
	var parts []string
	for _, s := range apitest.Decode[[]Standing](t, apitest.Expect(t, api, 200, "GET", "/api/points", "")) {
		parts = append(parts, fmt.Sprintf("%s %d", s.Person.Name, s.Points))
	}
	return strings.Join(parts, ", ")
}

func TestKidsStartAtZeroAndParentsAreLeftOut(t *testing.T) {
	api := setup(t)
	if got, want := standings(t, api), "Avery 0, Sam 0"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAddAndTakeAway(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 200, "POST", "/api/points/1", `{"change":5}`)
	apitest.Expect(t, api, 200, "POST", "/api/points/1", `{"change":-2}`)
	rec := apitest.Expect(t, api, 200, "POST", "/api/points/3", `{"change":10}`)
	if got := apitest.Decode[map[string]int64](t, rec)["points"]; got != 10 {
		t.Fatalf("response points = %d, want 10", got)
	}
	if got, want := standings(t, api), "Avery 3, Sam 10"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestNeverBelowZero(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 200, "POST", "/api/points/1", `{"change":2}`)
	apitest.Expect(t, api, 200, "POST", "/api/points/1", `{"change":-5}`)
	apitest.Expect(t, api, 200, "POST", "/api/points/3", `{"change":-1}`) // first ever change, taking away
	if got, want := standings(t, api), "Avery 0, Sam 0"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRefusesBadChanges(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 400, "POST", "/api/points/1", `{"change":0}`)
	apitest.Expect(t, api, 400, "POST", "/api/points/1", `{"change":101}`)
	apitest.Expect(t, api, 400, "POST", "/api/points/1", `{}`)
	apitest.Expect(t, api, 404, "POST", "/api/points/2", `{"change":1}`) // a parent
	apitest.Expect(t, api, 404, "POST", "/api/points/99", `{"change":1}`)
}

func TestResetAndRemovedPeople(t *testing.T) {
	api := setup(t)
	apitest.Expect(t, api, 200, "POST", "/api/points/1", `{"change":5}`)
	apitest.Expect(t, api, 200, "POST", "/api/points/3", `{"change":7}`)
	apitest.Expect(t, api, 204, "DELETE", "/api/people/1", "")
	if got, want := standings(t, api), "Sam 7"; got != want {
		t.Fatalf("after removing Avery: got %q, want %q", got, want)
	}
	apitest.Expect(t, api, 204, "DELETE", "/api/points", "")
	if got, want := standings(t, api), "Sam 0"; got != want {
		t.Fatalf("after reset: got %q, want %q", got, want)
	}
}
