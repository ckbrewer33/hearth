package wall

import (
	"slices"
	"testing"

	"github.com/ckbrewer33/hearth/internal/apitest"
	"github.com/ckbrewer33/hearth/internal/settings"
)

func TestMenu(t *testing.T) {
	conn := apitest.Open(t)
	s := settings.New(conn)
	api := apitest.Serve(t, conn, s, New(s))

	hidden := func() []string {
		return apitest.Decode[Menu](t, apitest.Expect(t, api, 200, "GET", "/api/wall/menu", "")).Hidden
	}
	if got := hidden(); got == nil || len(got) != 0 {
		t.Fatalf("new wall hides %#v, want [] (an empty list, not null)", got)
	}

	apitest.Expect(t, api, 200, "PUT", "/api/wall/menu", `{"hidden":["points","photos"]}`)
	if got := hidden(); !slices.Equal(got, []string{"points", "photos"}) {
		t.Fatalf("got %v", got)
	}

	apitest.Expect(t, api, 400, "PUT", "/api/wall/menu", `{"hidden":["Points!"]}`)
	apitest.Expect(t, api, 200, "PUT", "/api/wall/menu", `{}`)
	if got := hidden(); len(got) != 0 {
		t.Fatalf("after showing everything: got %v", got)
	}
}
