package photos

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"mime/multipart"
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
	dir := filepath.Join(t.TempDir(), "photos")
	return apitest.Serve(t, conn, New(conn, dir)), dir
}

func testImage(t *testing.T, format string, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(1, 1, color.RGBA{200, 100, 50, 255})
	var buf bytes.Buffer
	var err error
	if format == "png" {
		err = png.Encode(&buf, img)
	} else {
		err = jpeg.Encode(&buf, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type upload struct {
	name string
	data []byte
}

func post(t *testing.T, api http.Handler, files ...upload) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, f := range files {
		part, err := form.CreateFormFile("photos", f.name)
		if err != nil {
			t.Fatal(err)
		}
		part.Write(f.data)
	}
	form.Close()

	req := httptest.NewRequest("POST", "/api/photos", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	return rec
}

type uploadResult struct {
	Added   []Photo `json:"added"`
	Refused []struct {
		File   string `json:"file"`
		Reason string `json:"reason"`
	} `json:"refused"`
}

func TestUploadListServeCaptionDelete(t *testing.T) {
	api, dir := setup(t)
	jpg := testImage(t, "jpeg", 40, 30)

	rec := post(t, api,
		upload{"beach.jpg", jpg},
		upload{"cat.png", testImage(t, "png", 20, 50)},
		// Lies about its type: the name says JPEG, the bytes say text.
		upload{"notes.jpg", []byte("just some text, not a photo")},
		// An iPhone HEIC photo: an ISO media file with the "heic" brand.
		upload{"IMG_0001.HEIC", append([]byte("\x00\x00\x00\x18ftypheic"), make([]byte, 64)...)},
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	res := apitest.Decode[uploadResult](t, rec)
	if len(res.Added) != 2 || len(res.Refused) != 2 {
		t.Fatalf("result %+v", res)
	}
	if res.Added[0].Width != 40 || res.Added[0].Height != 30 || res.Added[1].Height != 50 {
		t.Fatalf("sizes %+v", res.Added)
	}
	if res.Refused[1].File != "IMG_0001.HEIC" || !bytes.Contains([]byte(res.Refused[1].Reason), []byte("HEIC")) {
		t.Fatalf("HEIC refusal %+v", res.Refused[1])
	}

	// Only the two real images were kept on disk.
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Fatalf("%d files on disk, want 2", len(entries))
	}

	list := apitest.Decode[[]Photo](t, apitest.Expect(t, api, 200, "GET", "/api/photos", ""))
	if len(list) != 2 || list[0].ID != 2 { // newest first
		t.Fatalf("list %+v", list)
	}

	file := apitest.Expect(t, api, 200, "GET", res.Added[0].URL, "")
	if !bytes.Equal(file.Body.Bytes(), jpg) || file.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("served file differs or has type %q", file.Header().Get("Content-Type"))
	}

	apitest.Expect(t, api, 204, "PATCH", "/api/photos/1", `{"caption":"  Beach   day "}`)
	list = apitest.Decode[[]Photo](t, apitest.Expect(t, api, 200, "GET", "/api/photos", ""))
	if list[1].Caption != "Beach day" {
		t.Fatalf("caption %q", list[1].Caption)
	}

	apitest.Expect(t, api, 204, "DELETE", "/api/photos/1", "")
	apitest.Expect(t, api, 404, "GET", "/api/photos/1/file", "")
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("%d files on disk after delete, want 1", len(entries))
	}
}

func TestUploadWithNothingUsableIsRefused(t *testing.T) {
	api, _ := setup(t)
	rec := post(t, api, upload{"x.gif", []byte("GIF89a....")})
	if rec.Code != http.StatusBadRequest || !bytes.Contains(rec.Body.Bytes(), []byte(`"error":"no photos added. x.gif: not a JPEG`)) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	apitest.Expect(t, api, 400, "POST", "/api/photos", `{"not":"multipart"}`)
}

func TestTruncatedImageIsRefused(t *testing.T) {
	api, _ := setup(t)
	// Right first bytes, but not a decodable JPEG.
	rec := post(t, api, upload{"broken.jpg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestImageClaimingTooManyPixelsIsRefused(t *testing.T) {
	api, dir := setup(t)
	// A tiny PNG whose header is rewritten to claim another size.
	claiming := func(w, h uint32) []byte {
		data := testImage(t, "png", 2, 2)
		binary.BigEndian.PutUint32(data[16:], w)
		binary.BigEndian.PutUint32(data[20:], h)
		binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
		return data
	}

	rec := post(t, api, upload{"bomb.png", claiming(30000, 30000)})
	if rec.Code != http.StatusBadRequest || !bytes.Contains(rec.Body.Bytes(), []byte("too many pixels")) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("%d files on disk, want 0", len(entries))
	}

	// A 48-megapixel phone photo is fine.
	if rec := post(t, api, upload{"phone.png", claiming(8064, 6048)}); rec.Code != http.StatusCreated {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestUploadIsRefusedWhenTheDiskIsNearlyFull(t *testing.T) {
	conn := apitest.Open(t)
	dir := filepath.Join(t.TempDir(), "photos")
	m := New(conn, dir)
	m.minFree = math.MaxUint64
	api := apitest.Serve(t, conn, m)

	if rec := post(t, api, upload{"beach.jpg", testImage(t, "jpeg", 40, 30)}); rec.Code != http.StatusInsufficientStorage {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("%d files on disk, want 0", len(entries))
	}
	if list := apitest.Decode[[]Photo](t, apitest.Expect(t, api, 200, "GET", "/api/photos", "")); len(list) != 0 {
		t.Fatalf("list %+v", list)
	}
}
