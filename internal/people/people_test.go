package people

import (
	"net/http"
	"testing"

	"github.com/ckbrewer33/hearth/internal/apitest"
)

func TestAddRenameRecolorRemove(t *testing.T) {
	conn := apitest.Open(t)
	api := apitest.Serve(t, conn, New(conn))

	avery := apitest.Decode[Person](t, apitest.Expect(t, api, http.StatusCreated, "POST", "/api/people", `{"name":" Avery ","color":"#2FA36B"}`))
	if avery.Name != "Avery" || avery.Color != "#2fa36b" {
		t.Fatalf("added %+v", avery)
	}
	apitest.Expect(t, api, http.StatusCreated, "POST", "/api/people", `{"name":"Jordan","color":"#e08a1e"}`)

	renamed := apitest.Decode[Person](t, apitest.Expect(t, api, 200, "PATCH", "/api/people/1", `{"name":"Ave"}`))
	if renamed.Name != "Ave" || renamed.Color != "#2fa36b" {
		t.Fatalf("renamed %+v", renamed)
	}
	apitest.Expect(t, api, 200, "PATCH", "/api/people/1", `{"color":"#3a7bd5"}`)

	list := apitest.Decode[[]Person](t, apitest.Expect(t, api, 200, "GET", "/api/people", ""))
	if len(list) != 2 || list[0].Name != "Ave" || list[0].Color != "#3a7bd5" || list[1].Name != "Jordan" {
		t.Fatalf("list %+v", list)
	}

	apitest.Expect(t, api, http.StatusNoContent, "DELETE", "/api/people/1", "")
	list = apitest.Decode[[]Person](t, apitest.Expect(t, api, 200, "GET", "/api/people", ""))
	if len(list) != 1 || list[0].Name != "Jordan" {
		t.Fatalf("after delete %+v", list)
	}
}

func TestBadPeopleRequests(t *testing.T) {
	conn := apitest.Open(t)
	api := apitest.Serve(t, conn, New(conn))
	apitest.Expect(t, api, http.StatusCreated, "POST", "/api/people", `{"name":"Avery","color":"#2fa36b"}`)

	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/api/people", `{"name":"","color":"#2fa36b"}`, 400},
		{"POST", "/api/people", `{"name":"Sam","color":"red"}`, 400},
		{"POST", "/api/people", `{"name":"Sam"}`, 400},
		{"PATCH", "/api/people/1", `{"color":"#12345"}`, 400},
		{"PATCH", "/api/people/99", `{"name":"x"}`, 404},
		{"DELETE", "/api/people/99", ``, 404},
		{"POST", "/api/people", `{"name":"Sam","color":"#2fa36b","role":"boss"}`, 400},
		{"PATCH", "/api/people/1", `{"role":""}`, 400},
	} {
		apitest.Expect(t, api, c.want, c.method, c.path, c.body)
	}
}

func TestRoles(t *testing.T) {
	conn := apitest.Open(t)
	api := apitest.Serve(t, conn, New(conn))

	kid := apitest.Decode[Person](t, apitest.Expect(t, api, http.StatusCreated, "POST", "/api/people", `{"name":"Avery","color":"#2fa36b"}`))
	mom := apitest.Decode[Person](t, apitest.Expect(t, api, http.StatusCreated, "POST", "/api/people", `{"name":"Mom","color":"#d9467a","role":"parent"}`))
	if kid.Role != "kid" || mom.Role != "parent" {
		t.Fatalf("roles %q %q", kid.Role, mom.Role)
	}
	// Changing the name leaves the role alone.
	if p := apitest.Decode[Person](t, apitest.Expect(t, api, 200, "PATCH", "/api/people/2", `{"name":"Mum"}`)); p.Role != "parent" {
		t.Fatalf("after rename %+v", p)
	}
	apitest.Expect(t, api, 200, "PATCH", "/api/people/1", `{"role":"parent"}`)
	list := apitest.Decode[[]Person](t, apitest.Expect(t, api, 200, "GET", "/api/people", ""))
	if list[0].Role != "parent" || list[1].Role != "parent" {
		t.Fatalf("list %+v", list)
	}
}
