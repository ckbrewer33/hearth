package drawing

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ckbrewer33/hearth/internal/apitest"
)

func setup(t *testing.T) (http.Handler, string) {
	t.Helper()
	conn := apitest.Open(t)
	dir := filepath.Join(t.TempDir(), "drawings")
	return apitest.Serve(t, conn, New(conn, dir)), dir
}

// picture is a PNG whose bytes differ by shade.
func picture(t *testing.T, w, h int, shade uint8) string {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.Gray{shade})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func list(t *testing.T, api http.Handler) []Drawing {
	t.Helper()
	return apitest.Decode[[]Drawing](t, apitest.Expect(t, api, 200, "GET", "/api/drawing", ""))
}

func files(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestCreateReplaceListDelete(t *testing.T) {
	api, dir := setup(t)
	if got := list(t, api); got == nil || len(got) != 0 {
		t.Fatalf("no drawings yet: got %#v, want []", got)
	}

	first := apitest.Decode[Drawing](t, apitest.Expect(t, api, 201, "POST", "/api/drawing", picture(t, 40, 30, 1)))
	second := apitest.Decode[Drawing](t, apitest.Expect(t, api, 201, "POST", "/api/drawing", picture(t, 40, 30, 2)))

	rec := apitest.Expect(t, api, 200, "GET", first.URL, "")
	if rec.Body.String() != picture(t, 40, 30, 1) || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("served file differs or has type %q", rec.Header().Get("Content-Type"))
	}
	oldTag := rec.Header().Get("ETag")

	// Carrying on with the first one changes its picture and address, and brings it to the front.
	changed := apitest.Decode[Drawing](t, apitest.Expect(t, api, 200, "PUT", "/api/drawing/1", picture(t, 40, 30, 3)))
	if changed.ID != first.ID || changed.URL == first.URL {
		t.Fatalf("replaced %+v, got %+v", first, changed)
	}
	if got := list(t, api); len(got) != 2 || got[0] != changed || got[1] != second {
		t.Fatalf("list %+v", got)
	}
	if n := files(t, dir); n != 2 {
		t.Fatalf("%d files on disk, want 2", n)
	}

	// A browser holding the old picture is given the new one, even at the old
	// address and within the same second; one holding the new picture isn't sent it again.
	ask := func(tag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", first.URL, nil)
		req.Header.Set("If-None-Match", tag)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		return rec
	}
	rec = ask(oldTag)
	if rec.Code != 200 || rec.Body.String() != picture(t, 40, 30, 3) {
		t.Fatalf("stale picture: %d", rec.Code)
	}
	if rec := ask(rec.Header().Get("ETag")); rec.Code != 304 {
		t.Fatalf("unchanged picture: got %d, want 304", rec.Code)
	}

	apitest.Expect(t, api, 204, "DELETE", "/api/drawing/2", "")
	if n := files(t, dir); n != 1 {
		t.Fatalf("%d files on disk after delete, want 1", n)
	}
	for _, r := range []struct{ method, path string }{
		{"GET", "/api/drawing/2/file"},
		{"PUT", "/api/drawing/2"},
		{"DELETE", "/api/drawing/2"},
	} {
		apitest.Expect(t, api, 404, r.method, r.path, picture(t, 4, 3, 1))
	}

	// A deleted drawing's id isn't given to a new one: a wall still showing it would save over that.
	if third := apitest.Decode[Drawing](t, apitest.Expect(t, api, 201, "POST", "/api/drawing", picture(t, 4, 3, 1))); third.ID != 3 {
		t.Fatalf("id %d was reused", third.ID)
	}
}

func TestBadPicturesAreRefusedAndTheLastGoodOneStays(t *testing.T) {
	api, dir := setup(t)
	good := picture(t, 40, 30, 1)
	d := apitest.Decode[Drawing](t, apitest.Expect(t, api, 201, "POST", "/api/drawing", good))

	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 4, 3)), nil); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]struct {
		body string
		want int
	}{
		"empty":     {"", 400},
		"text":      {"just some text", 400},
		"JPEG":      {jpg.String(), 400},
		"cut short": {good[:12], 400},
		"too wide":  {picture(t, maxSide+1, 1, 1), 400},
		"too tall":  {picture(t, 1, maxSide+1, 1), 400},
		"too large": {good + string(make([]byte, maxBytes)), 413},
	} {
		for method, path := range map[string]string{"POST": "/api/drawing", "PUT": "/api/drawing/1"} {
			if rec := apitest.Call(t, api, method, path, bad.body); rec.Code != bad.want {
				t.Errorf("%s %s: got %d, want %d: %s", method, name, rec.Code, bad.want, rec.Body)
			}
		}
	}

	if got := list(t, api); len(got) != 1 || got[0] != d {
		t.Fatalf("list %+v, want just %+v", got, d)
	}
	if rec := apitest.Expect(t, api, 200, "GET", d.URL, ""); rec.Body.String() != good {
		t.Fatal("a refused save changed the picture")
	}
	if n := files(t, dir); n != 1 {
		t.Fatalf("%d files on disk, want 1", n)
	}
}

func TestSavesAreRefusedWhenTheDiskIsNearlyFull(t *testing.T) {
	conn := apitest.Open(t)
	dir := filepath.Join(t.TempDir(), "drawings")
	m := New(conn, dir)
	api := apitest.Serve(t, conn, m)
	good := picture(t, 40, 30, 1)
	d := apitest.Decode[Drawing](t, apitest.Expect(t, api, 201, "POST", "/api/drawing", good))

	m.minFree = math.MaxUint64
	apitest.Expect(t, api, 507, "POST", "/api/drawing", picture(t, 40, 30, 2))
	apitest.Expect(t, api, 507, "PUT", "/api/drawing/1", picture(t, 40, 30, 2))

	if got := list(t, api); len(got) != 1 || got[0] != d {
		t.Fatalf("list %+v, want just %+v", got, d)
	}
	if rec := apitest.Expect(t, api, 200, "GET", d.URL, ""); rec.Body.String() != good {
		t.Fatal("a refused save changed the picture")
	}
	if n := files(t, dir); n != 1 {
		t.Fatalf("%d files on disk, want 1", n)
	}
}
