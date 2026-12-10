// Package update keeps Hearth up to date from the GitHub repository's
// releases (made by `make release`): automatically overnight, or when a
// parent taps "Update now" in Settings. The repository must be public, so
// the Pi needs no GitHub credentials.
//
// An update is downloaded into the service's own data folder (the installed
// binary in /opt/hearth isn't writable by the service, on purpose), checked
// against the release's SHA256SUMS, test-run, and the database is copied
// before Hearth restarts into it. See Handover for how the restart picks the
// new binary, and how a broken one is given up on.
//
// The checksum guards against a broken download, not a hostile one: whoever
// can publish a release on the GitHub repository decides what the Pi runs.
//
// API:
//
//	GET  /api/update           {"version": "v0.2.0", "latest": "v0.3.0", "available": true, ...}
//	PUT  /api/update/settings  {"auto": true}
//	POST /api/update/check     ask GitHub now
//	POST /api/update/install   download and restart into the newest release
package update

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ckbrewer33/hearth/internal/httpx"
	"github.com/ckbrewer33/hearth/internal/module"
	"github.com/ckbrewer33/hearth/internal/settings"
)

const (
	settingsKey = "update.settings"
	checkEvery  = 6 * time.Hour
	tickEvery   = 30 * time.Minute
	// Automatic updates install between these hours, local time, while the family sleeps.
	nightFrom, nightTo = 3, 5
	keepBackups        = 3
)

type Config struct {
	Version string // this build's, e.g. "v0.2.0"
	Repo    string // "owner/name" on GitHub
	API     string // "https://api.github.com"; tests point it at a fake
	Client  *http.Client

	Dir       string // where an update is downloaded and kept: beside the database
	BackupDir string // where the database is copied before an update

	// Enabled is true when something will start Hearth again after it exits
	// to update (systemd on the Pi: see EnabledEnv).
	Enabled bool
	// Restart ends Hearth cleanly; systemd starts it again, into the update.
	Restart func()
	Now     func() time.Time
}

// Settings are the parents' choices, kept in the settings store.
type Settings struct {
	Auto bool `json:"auto"` // install new releases overnight without asking
}

// Status is what Settings shows. It's what Hearth last heard from GitHub:
// GETs never call GitHub themselves.
type Status struct {
	Version   string     `json:"version"`
	Enabled   bool       `json:"enabled"`
	Disabled  string     `json:"disabled,omitempty"` // why updating is off on this machine
	Auto      bool       `json:"auto"`
	Latest    string     `json:"latest,omitempty"`
	NotesURL  string     `json:"notesUrl,omitempty"`
	Available bool       `json:"available"`
	CheckedAt *time.Time `json:"checkedAt,omitempty"`
	Error     string     `json:"error,omitempty"` // the last check's or install's problem
	// Failing is a downloaded version that wouldn't start, so this one is still running.
	Failing    string `json:"failing,omitempty"`
	Installing bool   `json:"installing"`
}

type Module struct {
	cfg      Config
	db       *sql.DB
	settings *settings.Store

	busy sync.Mutex // one check or install at a time

	mu         sync.Mutex // guards the fields below
	latest     latest
	checkedAt  time.Time
	lastErr    string
	installing bool
}

func New(db *sql.DB, s *settings.Store, cfg Config) *Module {
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: 10 * time.Minute} // a slow link downloading ~15 MB
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Restart == nil {
		cfg.Restart = func() {}
	}
	return &Module{cfg: cfg, db: db, settings: s}
}

func (m *Module) Name() string      { return "update" }
func (m *Module) Migrations() fs.FS { return module.NoTables } // kept in the settings store

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/update", m.handleStatus)
	mux.HandleFunc("PUT /api/update/settings", m.handleSettings)
	mux.HandleFunc("POST /api/update/check", m.handleCheck)
	mux.HandleFunc("POST /api/update/install", m.handleInstall)
}

// ---- background ----

// Run checks GitHub soon after Hearth starts and then every few hours, and
// installs a new release overnight if the parents allow it.
func (m *Module) Run(ctx context.Context) {
	if !m.cfg.Enabled {
		return
	}
	if os.Getenv(handedOverEnv) != "" {
		// Started by Handover: once it has run a while, it's good, so stop counting its starts.
		go func() {
			select {
			case <-ctx.Done():
			case <-time.After(goodAfterSecs * time.Second):
				os.Remove(filepath.Join(m.cfg.Dir, attemptsName))
			}
		}()
	}

	first := time.NewTimer(time.Minute) // not during boot, while the Pi is busy
	defer first.Stop()
	tick := time.NewTicker(tickEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-first.C:
		case <-tick.C:
		}
		m.tick(ctx)
	}
}

func (m *Module) tick(ctx context.Context) {
	m.mu.Lock()
	due := m.cfg.Now().Sub(m.checkedAt) >= checkEvery
	m.mu.Unlock()
	if due {
		m.check(ctx)
	}

	hour := m.cfg.Now().Hour()
	if hour < nightFrom || hour >= nightTo {
		return
	}
	s, err := m.loadSettings()
	if err != nil || !s.Auto {
		return
	}
	// A release that already failed to start isn't retried every night; "Update now" still can.
	if st := m.status(s); !st.Available || st.Failing == st.Latest {
		return
	}
	if err := m.install(ctx); err != nil {
		slog.Warn("update: overnight install", "err", err)
		return
	}
	m.cfg.Restart()
}

// ---- checking and installing ----

func (m *Module) check(ctx context.Context) {
	m.busy.Lock()
	defer m.busy.Unlock()
	m.fetch(ctx)
}

// fetch asks GitHub for the latest release and records the answer. Call with busy held.
func (m *Module) fetch(ctx context.Context) (latest, error) {
	l, err := m.fetchLatest(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.checkedAt = m.cfg.Now()
	if err != nil {
		m.lastErr = err.Error()
		return latest{}, err
	}
	m.latest, m.lastErr = l, ""
	return l, nil
}

var errUpToDate = errors.New("Hearth is already up to date")

// install downloads the newest release, makes sure it runs, copies the
// database, and leaves the release where Handover will find it. The caller
// then restarts Hearth.
func (m *Module) install(ctx context.Context) (err error) {
	m.busy.Lock()
	defer m.busy.Unlock()
	m.setInstalling(true)
	defer func() {
		m.setInstalling(false)
		if err != nil && !errors.Is(err, errUpToDate) {
			m.mu.Lock()
			m.lastErr = err.Error()
			m.mu.Unlock()
		}
	}()

	// Ask again rather than trust the last check: a newer release may be out.
	l, err := m.fetch(ctx)
	if err != nil {
		return err
	}
	if !newer(l.Version, m.cfg.Version) {
		return errUpToDate
	}

	// All the network work first; the database is touched only once it's done.
	if err := os.MkdirAll(m.cfg.Dir, 0o755); err != nil {
		return err
	}
	download := filepath.Join(m.cfg.Dir, downloadName)
	if err := m.download(ctx, l, download); err != nil {
		return err
	}
	if err := tryRun(ctx, download, l.Version); err != nil {
		os.Remove(download)
		return err
	}
	if err := m.backup(l.Version); err != nil {
		os.Remove(download)
		return fmt.Errorf("copy the database before updating: %w", err)
	}

	// Swap it in: version last, so Handover never pairs a version with the wrong binary.
	removeStaged(m.cfg.Dir)
	if err := os.Rename(download, filepath.Join(m.cfg.Dir, stagedName)); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(m.cfg.Dir, versionName), []byte(l.Version+"\n"), 0o644); err != nil {
		return err
	}
	slog.Info("update: downloaded; restarting into it", "from", m.cfg.Version, "to", l.Version)
	return nil
}

// tryRun runs `<binary> version`: it proves the download runs on this
// machine and is the version the release says it is.
func tryRun(ctx context.Context, binary, want string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, binary, "version").Output()
	if err != nil {
		return fmt.Errorf("the downloaded Hearth won't run here: %w", err)
	}
	if got := strings.TrimSpace(string(out)); got != want {
		return fmt.Errorf("the downloaded Hearth says it's %q, but the release is %s", got, want)
	}
	return nil
}

// backup copies the database (consistently, even mid-write) before an
// update's migrations run, keeping the newest few copies.
func (m *Module) backup(to string) error {
	if err := os.MkdirAll(m.cfg.BackupDir, 0o755); err != nil {
		return err
	}
	name := fmt.Sprintf("before-%s-%s.db", to, m.cfg.Now().Format("20060102-150405"))
	if _, err := m.db.Exec(`VACUUM INTO ?`, filepath.Join(m.cfg.BackupDir, name)); err != nil {
		return err
	}

	old, err := filepath.Glob(filepath.Join(m.cfg.BackupDir, "before-*.db"))
	if err != nil {
		return err
	}
	modified := func(p string) time.Time {
		info, err := os.Stat(p)
		if err != nil {
			return time.Time{}
		}
		return info.ModTime()
	}
	sort.Slice(old, func(i, j int) bool { return modified(old[i]).After(modified(old[j])) })
	for _, p := range old[min(len(old), keepBackups):] {
		os.Remove(p)
	}
	return nil
}

func (m *Module) setInstalling(on bool) {
	m.mu.Lock()
	m.installing = on
	m.mu.Unlock()
}

// ---- status and settings ----

func (m *Module) loadSettings() (Settings, error) {
	s := Settings{Auto: true} // until a parent says otherwise
	_, err := m.settings.Get(settingsKey, &s)
	return s, err
}

func (m *Module) status(s Settings) Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := Status{
		Version:    m.cfg.Version,
		Enabled:    m.cfg.Enabled,
		Auto:       s.Auto,
		Latest:     m.latest.Version,
		NotesURL:   m.latest.NotesURL,
		Available:  m.latest.Version != "" && newer(m.latest.Version, m.cfg.Version),
		Error:      m.lastErr,
		Installing: m.installing,
	}
	if !m.checkedAt.IsZero() {
		t := m.checkedAt
		st.CheckedAt = &t
	}
	if !m.cfg.Enabled {
		st.Disabled = "Updates are installed only on the Pi, where the service can restart Hearth."
	}
	if v, ok := stagedVersion(m.cfg.Dir); ok && newer(v, m.cfg.Version) && attempts(m.cfg.Dir) >= maxAttempts {
		st.Failing = v
	}
	return st
}

func (m *Module) handleStatus(w http.ResponseWriter, r *http.Request) {
	s, err := m.loadSettings()
	if err != nil {
		httpx.InternalError(w, "update", err)
		return
	}
	httpx.JSON(w, http.StatusOK, m.status(s))
}

func (m *Module) handleSettings(w http.ResponseWriter, r *http.Request) {
	var s Settings
	if !httpx.Decode(w, r, &s) {
		return
	}
	if err := m.settings.Set(settingsKey, s); err != nil {
		httpx.InternalError(w, "update", err)
		return
	}
	httpx.JSON(w, http.StatusOK, m.status(s))
}

func (m *Module) handleCheck(w http.ResponseWriter, r *http.Request) {
	if !m.cfg.Enabled {
		httpx.Error(w, http.StatusConflict, "Updates are installed only on the Pi.")
		return
	}
	m.check(r.Context())
	m.handleStatus(w, r) // a failed check shows in the status's error
}

func (m *Module) handleInstall(w http.ResponseWriter, r *http.Request) {
	if !m.cfg.Enabled {
		httpx.Error(w, http.StatusConflict, "Updates are installed only on the Pi.")
		return
	}
	err := m.install(r.Context())
	switch {
	case errors.Is(err, errUpToDate):
		httpx.Error(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		httpx.Error(w, http.StatusBadGateway, err.Error())
		return
	}
	s, _ := m.loadSettings()
	httpx.JSON(w, http.StatusAccepted, m.status(s))
	// Answer first, then go: the page sees "restarting", then reloads into the new version.
	go func() {
		time.Sleep(time.Second)
		m.cfg.Restart()
	}()
}
