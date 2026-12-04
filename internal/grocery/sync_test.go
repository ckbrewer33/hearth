package grocery

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ckbrewer33/hearth/internal/apitest"
	"github.com/ckbrewer33/hearth/internal/google/fakegoogle"
)

// linked is a fixture connected to the fake Google with a "Groceries" list linked.
func linked(t *testing.T) fixture {
	t.Helper()
	f := newFixture(t)
	f.fake.AddTaskList(fakegoogle.TaskList{ID: "groceries", Title: "Groceries"})
	if err := f.fake.Connect(f.store); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) link(t *testing.T, listID, name string) googleStatus {
	t.Helper()
	return apitest.Decode[googleStatus](t, apitest.Expect(t, f.api, 200, "PUT", "/api/grocery/google",
		`{"listId":"`+listID+`","listName":"`+name+`"}`))
}

func (f fixture) sync(t *testing.T) {
	t.Helper()
	if err := f.m.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// here lists the wall's items, sorted, as "name" or "name ✓".
func (f fixture) here(t *testing.T) string {
	t.Helper()
	var out []string
	for _, it := range apitest.Decode[[]Item](t, apitest.Expect(t, f.api, 200, "GET", "/api/grocery/items", "")) {
		if it.Done {
			out = append(out, it.Name+" ✓")
		} else {
			out = append(out, it.Name)
		}
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

// there lists the Google list's tasks, sorted, the same way.
func (f fixture) there(listID string) string {
	tasks := f.fake.Tasks(listID)
	slices.Sort(tasks)
	return strings.Join(tasks, ", ")
}

func (f fixture) add(t *testing.T, name string) Item {
	t.Helper()
	return apitest.Decode[Item](t, apitest.Expect(t, f.api, 201, "POST", "/api/grocery/items", `{"name":"`+name+`"}`))
}

func (f fixture) tick(t *testing.T, id int64, done bool) {
	t.Helper()
	apitest.Expect(t, f.api, 200, "PATCH", "/api/grocery/items/"+strconv.FormatInt(id, 10), `{"done":`+strconv.FormatBool(done)+`}`)
}

func (f fixture) itemID(t *testing.T, name string) int64 {
	t.Helper()
	for _, it := range apitest.Decode[[]Item](t, apitest.Expect(t, f.api, 200, "GET", "/api/grocery/items", "")) {
		if it.Name == name {
			return it.ID
		}
	}
	t.Fatalf("no item %q here: %s", name, f.here(t))
	return 0
}

func expect(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s:\n got %q\nwant %q", what, got, want)
	}
}

func TestSyncBothWays(t *testing.T) {
	f := linked(t)
	// Before linking: the wall already has a list...
	f.add(t, "Milk")
	f.add(t, "Eggs")
	f.tick(t, f.add(t, "Bread").ID, true)
	// ...and so does Google, with some overlap and an old ticked-off task.
	f.fake.AddTask("groceries", "Bananas", false)
	f.fake.AddTask("groceries", "milk", false)
	f.fake.AddTask("groceries", "Coffee", true)

	status := f.link(t, "groceries", "Groceries")
	if !status.Connected || status.ListName != "Groceries" || status.SyncedAt.IsZero() || status.Problem != "" {
		t.Fatalf("status %+v", status)
	}
	// Milk matched milk; Eggs went to Google; Bananas came here; old Coffee and local-only ticked Bread stay put.
	expect(t, "here", f.here(t), "Bananas, Bread ✓, Eggs, Milk")
	expect(t, "there", f.there("groceries"), "Bananas, Coffee ✓, Eggs, milk")

	// Changes on a phone.
	f.fake.CompleteTask("groceries", f.fake.TaskID("groceries", "Bananas"))
	f.fake.EditTask("groceries", f.fake.TaskID("groceries", "Eggs"), func(t *fakegoogle.Task) { t.Title = "Free-range  eggs" })
	f.fake.DeleteTask("groceries", f.fake.TaskID("groceries", "milk"))
	f.fake.AddTask("groceries", "Butter", false)
	f.sync(t)
	expect(t, "here after phone", f.here(t), "Bananas ✓, Bread ✓, Butter, Free-range eggs")

	// Changes on the wall.
	eggs := f.itemID(t, "Free-range eggs")
	f.tick(t, eggs, true)
	apitest.Expect(t, f.api, 204, "DELETE", "/api/grocery/items/"+strconv.FormatInt(f.itemID(t, "Butter"), 10), "")
	f.sync(t)
	expect(t, "there after wall", f.there("groceries"), "Bananas ✓, Coffee ✓, Free-range  eggs ✓") // Google keeps its own spacing

	f.tick(t, eggs, false)
	f.sync(t)
	expect(t, "there after unticking", f.there("groceries"), "Bananas ✓, Coffee ✓, Free-range  eggs")

	// "Clear checked" removes them from Google too (Bread was never there).
	apitest.Expect(t, f.api, 200, "DELETE", "/api/grocery/done", "")
	f.sync(t)
	expect(t, "here after clearing", f.here(t), "Free-range eggs")
	expect(t, "there after clearing", f.there("groceries"), "Coffee ✓, Free-range  eggs")

	// Nothing changed anywhere: a sync changes nothing.
	f.sync(t)
	expect(t, "here at rest", f.here(t), "Free-range eggs")
	expect(t, "there at rest", f.there("groceries"), "Coffee ✓, Free-range  eggs")
}

func TestDeletedItemsNeverShowOrSwallowANewAdd(t *testing.T) {
	f := linked(t)
	f.link(t, "groceries", "Groceries")
	milk := f.add(t, "Milk")
	f.sync(t)

	apitest.Expect(t, f.api, 204, "DELETE", "/api/grocery/items/"+strconv.FormatInt(milk.ID, 10), "")
	expect(t, "here", f.here(t), "")
	apitest.Expect(t, f.api, 404, "PATCH", "/api/grocery/items/"+strconv.FormatInt(milk.ID, 10), `{"done":true}`)
	apitest.Expect(t, f.api, 404, "DELETE", "/api/grocery/items/"+strconv.FormatInt(milk.ID, 10), "")

	// Adding Milk again makes a new item, not the deleted one.
	again := f.add(t, "milk")
	if again.ID == milk.ID {
		t.Fatal("the new milk is the deleted one")
	}
	f.sync(t)
	expect(t, "here", f.here(t), "milk")
	expect(t, "there", f.there("groceries"), "milk")
}

func TestPartReadListDeletesNothing(t *testing.T) {
	f := linked(t)
	f.fake.PageSize = 2
	for _, name := range []string{"A", "B", "C", "D", "E"} {
		f.fake.AddTask("groceries", name, false)
	}
	f.link(t, "groceries", "Groceries")
	expect(t, "here", f.here(t), "A, B, C, D, E")

	// The second page fails: C and D look missing, but nothing may be deleted.
	f.fake.Fail = func(r *http.Request) bool { return r.URL.Query().Get("pageToken") == "2" }
	if err := f.m.Sync(context.Background()); err == nil {
		t.Fatal("sync with a failed page: no error")
	}
	expect(t, "here", f.here(t), "A, B, C, D, E")
	status := apitest.Decode[googleStatus](t, apitest.Expect(t, f.api, 200, "GET", "/api/grocery/google", ""))
	if !strings.Contains(status.Problem, "Couldn't reach") {
		t.Fatalf("status %+v", status)
	}

	f.fake.Fail = nil
	f.sync(t)
	expect(t, "there", f.there("groceries"), "A, B, C, D, E")
}

func TestListDeletedInGoogle(t *testing.T) {
	f := linked(t)
	f.add(t, "Milk")
	f.link(t, "groceries", "Groceries")
	f.fake.DeleteTaskList("groceries")
	f.sync(t)
	expect(t, "here", f.here(t), "Milk")
	status := apitest.Decode[googleStatus](t, apitest.Expect(t, f.api, 200, "GET", "/api/grocery/google", ""))
	if !strings.Contains(status.Problem, `Can't find the "Groceries" list`) {
		t.Fatalf("status %+v", status)
	}
}

func TestSwitchingLists(t *testing.T) {
	f := linked(t)
	f.fake.AddTaskList(fakegoogle.TaskList{ID: "shop", Title: "Shopping"})
	f.add(t, "Milk")
	f.link(t, "groceries", "Groceries")
	f.fake.AddTask("shop", "Soap", false)

	// Switch: the items go into the new list as well; the old list is left alone.
	f.link(t, "shop", "Shopping")
	expect(t, "here", f.here(t), "Milk, Soap")
	expect(t, "new list", f.there("shop"), "Milk, Soap")
	expect(t, "old list", f.there("groceries"), "Milk")

	// Stop syncing: nothing is deleted anywhere, and changes stay here.
	f.link(t, "", "")
	apitest.Expect(t, f.api, 200, "DELETE", "/api/grocery/done", "")
	f.tick(t, f.itemID(t, "Soap"), true)
	f.sync(t)
	expect(t, "here", f.here(t), "Milk, Soap ✓")
	expect(t, "new list", f.there("shop"), "Milk, Soap")
}

func TestChangesWhileSyncing(t *testing.T) {
	f := linked(t)
	f.link(t, "groceries", "Groceries")
	eggs := f.add(t, "Eggs")
	f.sync(t)

	// Eggs is ticked on the wall; while that's being sent, someone unticks it again.
	f.tick(t, eggs.ID, true)
	once := true
	f.fake.Fail = func(r *http.Request) bool {
		if r.Method == http.MethodPatch && once {
			once = false
			f.tick(t, eggs.ID, false)
		}
		return false
	}
	f.sync(t)
	expect(t, "here", f.here(t), "Eggs")
	f.sync(t) // the untick is still waiting, and goes now
	expect(t, "there", f.there("groceries"), "Eggs")

	// Jam is removed on the wall while Google is creating it: it doesn't stay in Google.
	jam := f.add(t, "Jam")
	f.fake.Fail = func(r *http.Request) bool {
		if r.Method == http.MethodPost {
			apitest.Expect(t, f.api, 204, "DELETE", "/api/grocery/items/"+strconv.FormatInt(jam.ID, 10), "")
		}
		return false
	}
	f.sync(t)
	expect(t, "here", f.here(t), "Eggs")
	expect(t, "there", f.there("groceries"), "Eggs")
}

func TestOddGoogleTitles(t *testing.T) {
	f := linked(t)
	f.fake.AddTask("groceries", "   ", false)
	f.fake.AddTask("groceries", "Flour\nand sugar", false)
	f.fake.AddTask("groceries", strings.Repeat("x", 300), false)
	f.link(t, "groceries", "Groceries")
	expect(t, "here", f.here(t), "Flour and sugar, "+strings.Repeat("x", 100))
}

func TestSyncWithoutGoogle(t *testing.T) {
	f := newFixture(t) // never connected
	f.add(t, "Milk")
	status := f.link(t, "groceries", "Groceries")
	if status.Connected || !strings.Contains(status.Problem, "isn't connected") {
		t.Fatalf("status %+v", status)
	}
	expect(t, "here", f.here(t), "Milk")
	apitest.Expect(t, f.api, 409, "GET", "/api/grocery/google/lists", "")
}
