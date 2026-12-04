package grocery

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ckbrewer33/hearth/internal/apitest"
	"github.com/ckbrewer33/hearth/internal/google"
	"github.com/ckbrewer33/hearth/internal/google/fakegoogle"
	"github.com/ckbrewer33/hearth/internal/settings"
)

// newTestAPI returns the grocery API backed by a fresh database file.
func newTestAPI(t *testing.T) http.Handler {
	return newFixture(t).api
}

type fixture struct {
	api   http.Handler
	m     *Module
	fake  *fakegoogle.Server
	store *settings.Store
}

// newFixture is the grocery API with a fake Google, not yet connected.
// The clock advances one second per read, so items get distinct, ordered timestamps.
func newFixture(t *testing.T) fixture {
	t.Helper()
	fake := fakegoogle.New()
	fakeServer := httptest.NewServer(fake)
	t.Cleanup(fakeServer.Close)

	conn := apitest.Open(t)
	store := settings.New(conn)
	g := google.New(store, google.FakeAt(fakeServer.URL))
	m := New(conn, store, g)
	clock := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	m.now = func() time.Time { clock = clock.Add(time.Second); return clock }
	return fixture{apitest.Serve(t, conn, store, g, m), m, fake, store}
}

func call(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func names(items []Item) string {
	var out []string
	for _, it := range items {
		mark := " "
		if it.Done {
			mark = "x"
		}
		out = append(out, "["+mark+"] "+it.Name)
	}
	return strings.Join(out, ", ")
}

func TestEmptyListIsAnEmptyArray(t *testing.T) {
	api := newTestAPI(t)
	rec := call(t, api, "GET", "/api/grocery/items", "")
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestAddCheckOffAndList(t *testing.T) {
	api := newTestAPI(t)

	for _, name := range []string{"milk", "  eggs  ", "bread"} {
		if rec := call(t, api, "POST", "/api/grocery/items", `{"name":"`+name+`"}`); rec.Code != http.StatusCreated {
			t.Fatalf("add %q: %d %s", name, rec.Code, rec.Body)
		}
	}

	list := decode[[]Item](t, call(t, api, "GET", "/api/grocery/items", ""))
	if got := names(list); got != "[ ] milk, [ ] eggs, [ ] bread" {
		t.Fatalf("list = %s", got)
	}

	milk := list[0]
	rec := call(t, api, "PATCH", "/api/grocery/items/"+itoa(milk.ID), `{"done":true}`)
	if rec.Code != 200 {
		t.Fatalf("check off: %d %s", rec.Code, rec.Body)
	}
	if checked := decode[Item](t, rec); !checked.Done || checked.DoneAt == nil {
		t.Fatalf("checked item = %+v", checked)
	}

	// Checked items move to the end of the list.
	list = decode[[]Item](t, call(t, api, "GET", "/api/grocery/items", ""))
	if got := names(list); got != "[ ] eggs, [ ] bread, [x] milk" {
		t.Fatalf("list = %s", got)
	}

	// And can be put back.
	rec = call(t, api, "PATCH", "/api/grocery/items/"+itoa(milk.ID), `{"done":false}`)
	if unchecked := decode[Item](t, rec); unchecked.Done || unchecked.DoneAt != nil {
		t.Fatalf("unchecked item = %+v", unchecked)
	}
}

func TestAddingAnUncheckedDuplicateReturnsTheExistingItem(t *testing.T) {
	api := newTestAPI(t)

	first := decode[Item](t, call(t, api, "POST", "/api/grocery/items", `{"name":"Milk"}`))
	rec := call(t, api, "POST", "/api/grocery/items", `{"name":"  milk "}`)
	if rec.Code != 200 {
		t.Fatalf("duplicate add: %d", rec.Code)
	}
	if again := decode[Item](t, rec); again.ID != first.ID {
		t.Fatalf("duplicate created a new item: %+v vs %+v", again, first)
	}

	// Once checked off, the same name is a new item (you need milk again).
	call(t, api, "PATCH", "/api/grocery/items/"+itoa(first.ID), `{"done":true}`)
	if rec := call(t, api, "POST", "/api/grocery/items", `{"name":"milk"}`); rec.Code != http.StatusCreated {
		t.Fatalf("re-add after checking off: %d", rec.Code)
	}
}

func TestBadRequestsAreRejected(t *testing.T) {
	api := newTestAPI(t)
	cases := []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/api/grocery/items", `{"name":"   "}`, 400},
		{"POST", "/api/grocery/items", `{"name":"` + strings.Repeat("a", 101) + `"}`, 400},
		{"POST", "/api/grocery/items", `{"nmae":"milk"}`, 400}, // typo'd field
		{"POST", "/api/grocery/items", `not json`, 400},
		{"PATCH", "/api/grocery/items/1", `{}`, 400}, // "done" missing
		{"PATCH", "/api/grocery/items/abc", `{"done":true}`, 400},
		{"PATCH", "/api/grocery/items/999", `{"done":true}`, 404},
		{"DELETE", "/api/grocery/items/999", ``, 404},
	}
	for _, c := range cases {
		if rec := call(t, api, c.method, c.path, c.body); rec.Code != c.want {
			t.Errorf("%s %s %s: got %d, want %d (%s)", c.method, c.path, c.body, rec.Code, c.want, rec.Body)
		}
	}

	// A 100-character name is fine; multi-byte characters count as one each.
	if rec := call(t, api, "POST", "/api/grocery/items", `{"name":"`+strings.Repeat("é", 100)+`"}`); rec.Code != 201 {
		t.Errorf("100-char name: %d %s", rec.Code, rec.Body)
	}
}

func TestRemoveAndClearDone(t *testing.T) {
	api := newTestAPI(t)
	var ids []int64
	for _, name := range []string{"milk", "eggs", "bread", "jam"} {
		ids = append(ids, decode[Item](t, call(t, api, "POST", "/api/grocery/items", `{"name":"`+name+`"}`)).ID)
	}

	if rec := call(t, api, "DELETE", "/api/grocery/items/"+itoa(ids[0]), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("remove: %d", rec.Code)
	}
	call(t, api, "PATCH", "/api/grocery/items/"+itoa(ids[1]), `{"done":true}`)
	call(t, api, "PATCH", "/api/grocery/items/"+itoa(ids[2]), `{"done":true}`)

	rec := call(t, api, "DELETE", "/api/grocery/done", "")
	if got := decode[map[string]int64](t, rec); got["removed"] != 2 {
		t.Fatalf("clear done = %v", got)
	}
	list := decode[[]Item](t, call(t, api, "GET", "/api/grocery/items", ""))
	if got := names(list); got != "[ ] jam" {
		t.Fatalf("list = %s", got)
	}
}

func itoa(id int64) string { return strconv.FormatInt(id, 10) }
