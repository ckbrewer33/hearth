// Package auth is the parents' lock on Settings. Kids use the wall: they can
// tick their chores and edit the grocery list. Everything else (the family,
// chores, photos, Google...) needs a parent's PIN, once a parent has set one.
//
// Unlocking starts a session, kept in memory and named by a cookie. It ends
// after 10 minutes without a change, when someone taps "Back to the wall",
// or when Hearth restarts. Which requests need it is decided in
// internal/server; this package answers "is this request unlocked?".
//
// API:
//
//	GET    /api/auth/status           {"pinSet": true, "unlocked": false, "parentsWithPin": [3]}
//	POST   /api/auth/unlock           {"pin": "1234"}  sets the session cookie
//	POST   /api/auth/lock             ends the session
//	PUT    /api/auth/pins/{personId}  {"pin": "1234"}  parents only
//	DELETE /api/auth/pins/{personId}
package auth

import (
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/base64"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/ckbrewer33/hearth/internal/httpx"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	cookieName = "hearth_session"
	// A session lasts this long after the last change made with it.
	idleTimeout = 10 * time.Minute

	// After this many wrong PINs in a row, unlocking waits a while: 30 seconds,
	// then twice as long after each further batch, up to maxWait.
	triesBeforeWait = 5
	firstWait       = 30 * time.Second
	maxWait         = 15 * time.Minute
)

type Module struct {
	db   *sql.DB
	now  func() time.Time
	cost int // bcrypt cost; tests lower it

	mu        sync.Mutex
	sessions  map[string]time.Time // token → expiry
	failures  int                  // wrong PINs since the last right one
	waitUntil time.Time
}

func New(db *sql.DB) *Module {
	return &Module{db: db, now: time.Now, cost: bcrypt.DefaultCost, sessions: map[string]time.Time{}}
}

func (m *Module) Name() string { return "auth" }

func (m *Module) Migrations() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

func (m *Module) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/status", m.handleStatus)
	mux.HandleFunc("POST /api/auth/unlock", m.handleUnlock)
	mux.HandleFunc("POST /api/auth/lock", m.handleLock)
	mux.HandleFunc("PUT /api/auth/pins/{id}", m.handleSetPIN)
	mux.HandleFunc("DELETE /api/auth/pins/{id}", m.handleRemovePIN)
}

// Unlocked reports whether r may change things a kid can't: true while no
// parent has a PIN, or if r carries a live session, which it then extends.
func (m *Module) Unlocked(r *http.Request) (bool, error) {
	pinSet, err := m.pinSet()
	if err != nil {
		return false, err
	}
	if !pinSet {
		return true, nil
	}
	return m.checkSession(r, true), nil
}

// pinSet reports whether any parent has a PIN. It's read from the database
// every time, so `hearth reset-pins`, run as a separate process, takes
// effect at once.
func (m *Module) pinSet() (bool, error) {
	var set bool
	err := m.db.QueryRow(`SELECT EXISTS (
		SELECT 1 FROM auth_pins JOIN people ON people.id = auth_pins.person_id WHERE people.role = 'parent')`).Scan(&set)
	return set, err
}

// checkSession reports whether r's cookie names a live session, and if
// extend is true, restarts its idle timer.
func (m *Module) checkSession(r *http.Request, extend bool) bool {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	expires, ok := m.sessions[c.Value]
	now := m.now()
	if !ok || !now.Before(expires) {
		delete(m.sessions, c.Value)
		return false
	}
	if extend {
		m.sessions[c.Value] = now.Add(idleTimeout)
	}
	return true
}

func (m *Module) startSession(w http.ResponseWriter) {
	b := make([]byte, 32)
	rand.Read(b) // never fails (crypto/rand panics rather than return an error)
	token := base64.RawURLEncoding.EncodeToString(b)

	m.mu.Lock()
	now := m.now()
	for t, expires := range m.sessions {
		if !now.Before(expires) {
			delete(m.sessions, t)
		}
	}
	m.sessions[token] = now.Add(idleTimeout)
	m.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true, // the page's JavaScript can't read it
		SameSite: http.SameSiteLaxMode,
		// Not Secure: Hearth is served over plain HTTP on the home network.
	})
}

func (m *Module) endSession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		m.mu.Lock()
		delete(m.sessions, c.Value)
		m.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

type status struct {
	PinSet         bool    `json:"pinSet"`
	Unlocked       bool    `json:"unlocked"`
	ParentsWithPIN []int64 `json:"parentsWithPin"`
}

func (m *Module) handleStatus(w http.ResponseWriter, r *http.Request) {
	ids, err := m.parentsWithPIN()
	if err != nil {
		httpx.InternalError(w, "auth", err)
		return
	}
	pinSet := len(ids) > 0
	w.Header().Set("Cache-Control", "no-store")
	// Asking doesn't extend the session: the settings page asks every
	// 30 seconds, and a page left open shouldn't stay unlocked for ever.
	httpx.JSON(w, http.StatusOK, status{
		PinSet:         pinSet,
		Unlocked:       !pinSet || m.checkSession(r, false),
		ParentsWithPIN: ids,
	})
}

func (m *Module) parentsWithPIN() ([]int64, error) {
	rows, err := m.db.Query(`SELECT person_id FROM auth_pins
		JOIN people ON people.id = auth_pins.person_id WHERE people.role = 'parent' ORDER BY person_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (m *Module) handleUnlock(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PIN string `json:"pin"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}

	// Count the guess before checking it, so guesses sent all at once can't
	// slip past the limit while bcrypt runs.
	m.mu.Lock()
	now := m.now()
	if now.Before(m.waitUntil) {
		wait := m.waitUntil.Sub(now)
		m.mu.Unlock()
		w.Header().Set("Retry-After", fmt.Sprint(int(wait.Seconds()+0.999)))
		httpx.Error(w, http.StatusTooManyRequests, "Too many wrong PINs. Try again in "+wait.Round(time.Second).String()+".")
		return
	}
	m.failures++
	if m.failures%triesBeforeWait == 0 {
		m.waitUntil = now.Add(waitAfter(m.failures))
	}
	m.mu.Unlock()

	ok, err := m.matches(body.PIN)
	if err != nil {
		httpx.InternalError(w, "auth", err)
		return
	}
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "That PIN isn't right.")
		return
	}

	m.mu.Lock()
	m.failures, m.waitUntil = 0, time.Time{}
	m.mu.Unlock()
	m.startSession(w)
	w.WriteHeader(http.StatusNoContent)
}

// waitAfter is how long to wait after the given number of wrong PINs.
func waitAfter(failures int) time.Duration {
	wait := firstWait
	for range failures/triesBeforeWait - 1 {
		wait *= 2
		if wait >= maxWait {
			return maxWait
		}
	}
	return wait
}

// matches reports whether pin is any parent's PIN.
func (m *Module) matches(pin string) (bool, error) {
	if !validPIN(pin) {
		return false, nil
	}
	// Read every hash first: bcrypt is slow on purpose, and the database's
	// one connection mustn't be held while it runs.
	rows, err := m.db.Query(`SELECT hash FROM auth_pins
		JOIN people ON people.id = auth_pins.person_id WHERE people.role = 'parent'`)
	if err != nil {
		return false, err
	}
	var hashes []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			rows.Close()
			return false, err
		}
		hashes = append(hashes, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}

	for _, h := range hashes {
		if bcrypt.CompareHashAndPassword([]byte(h), []byte(pin)) == nil {
			return true, nil
		}
	}
	return false, nil
}

func (m *Module) handleLock(w http.ResponseWriter, r *http.Request) {
	m.endSession(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (m *Module) handleSetPIN(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	var body struct {
		PIN string `json:"pin"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	if !validPIN(body.PIN) {
		httpx.Error(w, http.StatusBadRequest, "A PIN is 4 to 8 digits.")
		return
	}

	var role string
	err := m.db.QueryRow(`SELECT role FROM people WHERE id = ?`, id).Scan(&role)
	if err == sql.ErrNoRows {
		httpx.Error(w, http.StatusNotFound, "no such person")
		return
	}
	if err != nil {
		httpx.InternalError(w, "auth", err)
		return
	}
	if role != "parent" {
		httpx.Error(w, http.StatusBadRequest, "Only parents have PINs.")
		return
	}

	// Whoever sets the first PIN stays unlocked, rather than being asked
	// for it straight away. (Later, only an unlocked parent gets this far.)
	wasOpen, err := m.pinSet()
	if err != nil {
		httpx.InternalError(w, "auth", err)
		return
	}
	wasOpen = !wasOpen

	hash, err := bcrypt.GenerateFromPassword([]byte(body.PIN), m.cost)
	if err != nil {
		httpx.InternalError(w, "auth", err)
		return
	}
	_, err = m.db.Exec(`INSERT INTO auth_pins (person_id, hash, set_at) VALUES (?, ?, ?)
		ON CONFLICT (person_id) DO UPDATE SET hash = excluded.hash, set_at = excluded.set_at`,
		id, string(hash), m.now().UTC().Format(time.RFC3339))
	if err != nil {
		httpx.InternalError(w, "auth", err)
		return
	}
	if wasOpen {
		m.startSession(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *Module) handleRemovePIN(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	res, err := m.db.Exec(`DELETE FROM auth_pins WHERE person_id = ?`, id)
	if err != nil {
		httpx.InternalError(w, "auth", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusNotFound, "that person has no PIN")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ResetPINs removes every PIN, opening Settings to anyone until a parent
// sets a new one. It's `hearth reset-pins`, for a family that forgot theirs.
func ResetPINs(db *sql.DB) (int64, error) {
	res, err := db.Exec(`DELETE FROM auth_pins`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func validPIN(pin string) bool {
	return len(pin) >= 4 && len(pin) <= 8 && strings.Trim(pin, "0123456789") == ""
}
