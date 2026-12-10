package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ckbrewer33/hearth/internal/apitest"
	"github.com/ckbrewer33/hearth/internal/module"
	"github.com/ckbrewer33/hearth/internal/server"
	"github.com/ckbrewer33/hearth/internal/settings"
)

// fakeGitHub serves a "latest release" whose binary is a tiny shell script
// that prints its version, as a real Hearth does for `hearth version`.
type fakeGitHub struct {
	tag     string // the latest release's tag
	prints  string // what the binary prints for `version`
	badSum  bool   // SHA256SUMS lists the wrong hash
	missing bool   // the release has no binary for this machine
}

func (f *fakeGitHub) serve(t *testing.T) *httptest.Server {
	t.Helper()
	binary := "#!/bin/sh\necho " + f.prints + "\n"
	sum := sha256.Sum256([]byte(binary))
	hash := hex.EncodeToString(sum[:])
	if f.badSum {
		hash = strings.Repeat("0", 64)
	}

	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/family/hearth/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			http.Error(w, "GitHub requires a User-Agent", http.StatusForbidden)
			return
		}
		assets := []map[string]string{{"name": sumsName, "browser_download_url": srv.URL + "/dl/" + sumsName}}
		if !f.missing {
			assets = append(assets, map[string]string{"name": AssetName(), "browser_download_url": srv.URL + "/dl/" + AssetName()})
		}
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name": f.tag,
			"html_url": "https://github.com/family/hearth/releases/tag/" + f.tag,
			"assets":   assets,
		})
	})
	mux.HandleFunc("GET /dl/"+sumsName, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  hearth-plan9-mips\n%s  %s\n", strings.Repeat("1", 64), hash, AssetName())
	})
	mux.HandleFunc("GET /dl/"+AssetName(), func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(binary))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

type fixture struct {
	api      http.Handler
	cfg      Config
	restarts chan struct{}
}

func setup(t *testing.T, gh *fakeGitHub, version string) *fixture {
	t.Helper()
	srv := gh.serve(t)
	data := t.TempDir()
	f := &fixture{restarts: make(chan struct{}, 1)}
	f.cfg = Config{
		Version:   version,
		Repo:      "family/hearth",
		API:       srv.URL,
		Dir:       filepath.Join(data, "update"),
		BackupDir: filepath.Join(data, "backups"),
		Enabled:   true,
		Restart:   func() { f.restarts <- struct{}{} },
	}
	conn := apitest.Open(t)
	s := settings.New(conn)
	f.api = apitest.Serve(t, conn, s, New(conn, s, f.cfg))
	return f
}

func (f *fixture) status(t *testing.T) Status {
	t.Helper()
	return apitest.Decode[Status](t, apitest.Expect(t, f.api, 200, "GET", "/api/update", ""))
}

func (f *fixture) staged(t *testing.T) string {
	t.Helper()
	v, _ := stagedVersion(f.cfg.Dir)
	return v
}

func TestCheckFindsANewerRelease(t *testing.T) {
	f := setup(t, &fakeGitHub{tag: "v0.3.0", prints: "v0.3.0"}, "v0.2.0")

	if st := f.status(t); st.Available || st.CheckedAt != nil || !st.Auto || !st.Enabled {
		t.Fatalf("before any check: %+v", st)
	}
	st := apitest.Decode[Status](t, apitest.Expect(t, f.api, 200, "POST", "/api/update/check", ""))
	if !st.Available || st.Latest != "v0.3.0" || st.CheckedAt == nil || st.Error != "" || st.NotesURL == "" {
		t.Fatalf("after checking: %+v", st)
	}
	if got := f.status(t); !got.Available {
		t.Fatalf("GET forgot the check: %+v", got)
	}
	if f.staged(t) != "" {
		t.Fatal("a check must not download anything")
	}
}

func TestInstallStagesTheReleaseAndRestarts(t *testing.T) {
	f := setup(t, &fakeGitHub{tag: "v0.3.0", prints: "v0.3.0"}, "v0.2.0")

	apitest.Expect(t, f.api, 202, "POST", "/api/update/install", "")
	select {
	case <-f.restarts:
	case <-time.After(5 * time.Second):
		t.Fatal("Hearth wasn't restarted into the update")
	}
	if got := f.staged(t); got != "v0.3.0" {
		t.Fatalf("staged %q, want v0.3.0", got)
	}
	backups, _ := filepath.Glob(filepath.Join(f.cfg.BackupDir, "before-v0.3.0-*.db"))
	if len(backups) != 1 {
		t.Fatalf("want one copy of the database from before the update, got %v", backups)
	}
	if _, err := os.Stat(filepath.Join(f.cfg.Dir, downloadName)); err == nil {
		t.Fatal("the download was left behind under its temporary name")
	}
}

func TestInstallRefusesABadDownload(t *testing.T) {
	for name, gh := range map[string]*fakeGitHub{
		"wrong checksum":       {tag: "v0.3.0", prints: "v0.3.0", badSum: true},
		"no binary":            {tag: "v0.3.0", prints: "v0.3.0", missing: true},
		"not the version said": {tag: "v0.3.0", prints: "v0.2.9"},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t, gh, "v0.2.0")
			apitest.Expect(t, f.api, 502, "POST", "/api/update/install", "")
			if f.staged(t) != "" {
				t.Fatal("a bad download was staged")
			}
			if files, _ := os.ReadDir(f.cfg.Dir); len(files) != 0 {
				t.Fatalf("left files behind: %v", files)
			}
			if backups, _ := filepath.Glob(filepath.Join(f.cfg.BackupDir, "*")); len(backups) != 0 {
				t.Fatalf("copied the database for an update that didn't happen: %v", backups)
			}
			if st := f.status(t); st.Error == "" {
				t.Fatal("the problem isn't shown in Settings")
			}
			select {
			case <-f.restarts:
				t.Fatal("restarted after a failed update")
			case <-time.After(1200 * time.Millisecond):
			}
		})
	}
}

func TestNothingToInstallWhenUpToDate(t *testing.T) {
	// A build a few commits past the latest release is not older than it.
	f := setup(t, &fakeGitHub{tag: "v0.3.0", prints: "v0.3.0"}, "v0.3.0-2-gabc1234")
	apitest.Expect(t, f.api, 409, "POST", "/api/update/install", "")
	if st := f.status(t); st.Available || st.Error != "" {
		t.Fatalf("%+v", st)
	}
}

func TestOffWhereNothingWouldRestartHearth(t *testing.T) {
	gh := &fakeGitHub{tag: "v0.3.0", prints: "v0.3.0"}
	srv := gh.serve(t)
	conn := apitest.Open(t)
	s := settings.New(conn)
	api := apitest.Serve(t, conn, s, New(conn, s, Config{Version: "dev", Repo: "family/hearth", API: srv.URL, Dir: t.TempDir()}))

	st := apitest.Decode[Status](t, apitest.Expect(t, api, 200, "GET", "/api/update", ""))
	if st.Enabled || st.Disabled == "" {
		t.Fatalf("%+v", st)
	}
	apitest.Expect(t, api, 409, "POST", "/api/update/check", "")
	apitest.Expect(t, api, 409, "POST", "/api/update/install", "")
}

func TestAutoUpdatesCanBeTurnedOff(t *testing.T) {
	f := setup(t, &fakeGitHub{tag: "v0.3.0", prints: "v0.3.0"}, "v0.2.0")
	apitest.Expect(t, f.api, 200, "PUT", "/api/update/settings", `{"auto":false}`)
	if f.status(t).Auto {
		t.Fatal("still automatic")
	}
}

// lockedTight is the parents' lock with no one unlocked.
type lockedTight struct{}

func (lockedTight) Unlocked(*http.Request) (bool, error) { return false, nil }

func TestOnlyParentsCanUpdate(t *testing.T) {
	gh := &fakeGitHub{tag: "v0.3.0", prints: "v0.3.0"}
	srv := gh.serve(t)
	conn := apitest.Open(t)
	s := settings.New(conn)
	m := New(conn, s, Config{Version: "v0.2.0", Repo: "family/hearth", API: srv.URL, Dir: t.TempDir(), BackupDir: t.TempDir(), Enabled: true})
	apitest.Serve(t, conn, s, m) // migrate
	h := server.New(server.Config{Modules: []module.Module{s, m}, Web: fstest.MapFS{}, Lock: lockedTight{}})

	apitest.Expect(t, h, 200, "GET", "/api/update", "")
	for _, route := range [][2]string{{"POST", "/api/update/check"}, {"POST", "/api/update/install"}, {"PUT", "/api/update/settings"}} {
		apitest.Expect(t, h, 401, route[0], route[1], `{"auto":false}`)
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v0.3.0", "v0.2.0", true},
		{"v0.10.0", "v0.9.9", true},
		{"v1.0.0", "v0.99.99", true},
		{"v0.2.0", "v0.2.0", false},
		{"v0.2.0", "v0.3.0", false},
		{"v0.2.0", "v0.2.0-3-gabc1234", false}, // a build past the release
		{"v0.2.0-3-gabc1234", "v0.2.0", true},
		{"v0.2.0", "v0.2.0-dirty", false},
		{"v0.1.0", "abc1234", true}, // anything beats a build from before the first release
		{"v0.1.0", "dev", true},
		{"dev", "v0.1.0", false},
		{"v1.2", "v0.1.0", false},
	} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
