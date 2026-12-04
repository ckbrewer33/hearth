package grocery

// Two-way sync with one Google Tasks list, so the grocery list can be read
// and edited in the Google Tasks app (or by asking a phone's assistant to
// "add milk to my Groceries list").
//
// The rules:
//   - Google holds the truth, except for changes made here that haven't been
//     sent yet (counted in the changes column).
//   - A task missing from Google was deleted there, so it goes here too. This
//     is only trusted after every page of the list was read successfully.
//   - Items removed here are kept, marked deleted and hidden, until Google
//     has been told.
//   - Ticked tasks Hearth never had (old ones in the list) are not brought
//     in, and items ticked here before the list was linked stay local.
//   - Every write after a call to Google allows for the item having changed
//     here in the meantime; the next sync picks that change up.
//
// API:
//
//	GET  /api/grocery/google        which list is linked, and how the sync is going
//	GET  /api/grocery/google/lists  the Google account's task lists
//	PUT  /api/grocery/google        {"listId", "listName"} link a list ("" stops syncing); syncs at once
//	POST /api/grocery/sync          sync now

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ckbrewer33/hearth/internal/google"
	"github.com/ckbrewer33/hearth/internal/httpx"
)

const (
	googleKey = "grocery.google"
	syncEvery = 30 * time.Second
)

// linkedList is the "grocery.google" setting.
type linkedList struct {
	ListID   string `json:"listId"`
	ListName string `json:"listName"`
	// The list the items' google_id values belong to. When ListID changes,
	// those links mean nothing in the new list and are dropped.
	LinkedID string `json:"linkedId,omitempty"`
}

type syncStatus struct {
	at      time.Time
	problem string
}

// changed is called after every change made here: it asks for a sync soon.
func (m *Module) changed() {
	select {
	case m.nudge <- struct{}{}:
	default: // one is already waiting
	}
}

// Run syncs every 30 seconds, and a moment after each change made here.
func (m *Module) Run(ctx context.Context) {
	tick := time.NewTicker(syncEvery)
	defer tick.Stop()
	for {
		if err := m.Sync(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("grocery sync", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-m.nudge:
			// Let a burst of taps settle into one sync.
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}
}

// googleTask is the part of a Google task Hearth uses.
type googleTask struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"` // "needsAction" or "completed"
	Completed string `json:"completed"`
	Deleted   bool   `json:"deleted"`
}

func (t googleTask) done() bool { return t.Status == "completed" }

// localItem is a row as the sync sees it, deleted ones included.
type localItem struct {
	id       int64
	name     string
	done     bool
	googleID string
	changes  int64
	deleted  bool
}

// Sync brings the list and the linked Google Tasks list into step.
func (m *Module) Sync(ctx context.Context) error {
	m.syncing.Lock()
	defer m.syncing.Unlock()

	list, err := m.linkedList()
	if err != nil {
		return err
	}
	if list.ListID == "" {
		m.setStatus(time.Time{}, "")
		return nil
	}
	if list.LinkedID != list.ListID { // shouldn't happen (PUT relinks), but never apply links to the wrong list
		if err := m.relink(list); err != nil {
			return err
		}
	}

	remote, err := m.fetchTasks(ctx, list.ListID)
	switch {
	case errors.Is(err, google.ErrNotConnected):
		m.setStatus(time.Time{}, "Google isn't connected. Connect it in Settings → Google.")
		return nil
	case google.IsStatus(err, http.StatusNotFound):
		// Deleted, or this is a different Google account now. Never treat that as "everything was deleted".
		m.setStatus(time.Time{}, fmt.Sprintf("Can't find the %q list in Google Tasks any more. Choose a list again.", list.ListName))
		return nil
	case err != nil:
		if ctx.Err() == nil {
			m.setStatus(m.lastSync(), "Couldn't reach Google Tasks. Trying again shortly.")
		}
		return err
	}

	local, err := m.snapshot()
	if err != nil {
		return err
	}
	failed, err := m.reconcile(ctx, list.ListID, local, remote)
	if err != nil {
		return err
	}
	problem := ""
	if failed > 0 {
		problem = fmt.Sprintf("%d change(s) couldn't be sent to Google yet. Trying again shortly.", failed)
	}
	m.setStatus(m.now(), problem)
	return nil
}

// reconcile applies one round of the rules at the top of this file. It
// returns how many items couldn't be sent to Google (they're tried again
// next time); an error means the database failed.
func (m *Module) reconcile(ctx context.Context, listID string, local []localItem, remote []googleTask) (int, error) {
	tasksURL := m.google.TasksAPI() + "/lists/" + url.PathEscape(listID) + "/tasks"
	byID := map[string]googleTask{}
	for _, t := range remote {
		byID[t.ID] = t
	}
	linked := map[string]bool{} // Google tasks that have an item here
	for _, l := range local {
		if l.googleID != "" {
			linked[l.googleID] = true
		}
	}

	failed := 0
	tried := func(err error) bool { // reports whether a Google call worked, counting failures
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("grocery sync item", "err", err)
			}
			failed++
		}
		return err == nil
	}

	for _, l := range local {
		if ctx.Err() != nil {
			return failed, ctx.Err()
		}

		if l.googleID == "" {
			if l.deleted || l.done {
				// Never sent to Google, and ticked off: it stays here only until cleared.
				continue
			}
			if t, ok := findOpen(remote, linked, l.name); ok {
				// Already in Google (added on both sides, or a sync that stopped half way): link, don't duplicate.
				linked[t.ID] = true
				if _, err := m.db.Exec(`UPDATE grocery_items SET google_id = ?, changes = changes - ?
					WHERE id = ? AND google_id IS NULL`, t.ID, l.changes, l.id); err != nil {
					return failed, err
				}
				continue
			}
			var created googleTask
			if !tried(m.google.Send(ctx, http.MethodPost, tasksURL, map[string]string{"title": l.name}, &created)) {
				continue
			}
			linked[created.ID] = true
			res, err := m.db.Exec(`UPDATE grocery_items SET google_id = ?, changes = changes - ? WHERE id = ? AND google_id IS NULL`,
				created.ID, l.changes, l.id)
			if err != nil {
				return failed, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				// Removed here while it was being added there: take it back out.
				tried(m.deleteTask(ctx, tasksURL, created.ID))
			}
			continue
		}

		t, inGoogle := byID[l.googleID]
		switch {
		case !inGoogle:
			// Deleted in Google. Gone here too, unless it changed here meanwhile (then the next sync decides).
			if _, err := m.db.Exec(`DELETE FROM grocery_items WHERE id = ? AND changes = ?`, l.id, l.changes); err != nil {
				return failed, err
			}

		case l.deleted:
			if !tried(m.deleteTask(ctx, tasksURL, l.googleID)) {
				continue
			}
			if _, err := m.db.Exec(`DELETE FROM grocery_items WHERE id = ?`, l.id); err != nil {
				return failed, err
			}

		case l.changes > 0:
			// Ticked or unticked here: tell Google.
			change := map[string]any{"status": "needsAction", "completed": nil}
			if l.done {
				change = map[string]any{"status": "completed"}
			}
			var updated googleTask
			err := m.google.Send(ctx, http.MethodPatch, tasksURL+"/"+url.PathEscape(l.googleID), change, &updated)
			if google.IsStatus(err, http.StatusNotFound) { // deleted in Google since we listed it
				if _, err := m.db.Exec(`DELETE FROM grocery_items WHERE id = ?`, l.id); err != nil {
					return failed, err
				}
				continue
			}
			if !tried(err) {
				continue
			}
			if _, err := m.db.Exec(`UPDATE grocery_items SET changes = changes - ? WHERE id = ?`, l.changes, l.id); err != nil {
				return failed, err
			}

		default:
			// Nothing pending here: take Google's version (renamed or ticked on a phone).
			name := cleanTitle(t.Title)
			if name == "" {
				name = l.name
			}
			if name == l.name && t.done() == l.done {
				continue
			}
			var doneAt any
			if t.done() {
				doneAt = stamp(m.completedAt(t))
			}
			if _, err := m.db.Exec(`UPDATE grocery_items SET name = ?, done = ?, done_at = ? WHERE id = ? AND changes = 0`,
				name, t.done(), doneAt, l.id); err != nil {
				return failed, err
			}
		}
	}

	// Open tasks Hearth hasn't got: added in Google (on a phone, say).
	for _, t := range remote {
		name := cleanTitle(t.Title)
		if linked[t.ID] || t.done() || name == "" {
			continue
		}
		if _, err := m.db.Exec(`INSERT OR IGNORE INTO grocery_items (name, created_at, google_id) VALUES (?, ?, ?)`,
			name, stamp(m.now()), t.ID); err != nil {
			return failed, err
		}
	}
	return failed, nil
}

// deleteTask deletes a Google task; one that's already gone counts as deleted.
func (m *Module) deleteTask(ctx context.Context, tasksURL, id string) error {
	err := m.google.Send(ctx, http.MethodDelete, tasksURL+"/"+url.PathEscape(id), nil, nil)
	if google.IsStatus(err, http.StatusNotFound) {
		return nil
	}
	return err
}

// findOpen finds an unticked task with this name that no item has claimed.
func findOpen(remote []googleTask, linked map[string]bool, name string) (googleTask, bool) {
	for _, t := range remote {
		if !linked[t.ID] && !t.done() && strings.EqualFold(cleanTitle(t.Title), name) {
			return t, true
		}
	}
	return googleTask{}, false
}

// fetchTasks reads the whole list. It fails rather than return part of it,
// because a task missing from the result is taken to be deleted.
func (m *Module) fetchTasks(ctx context.Context, listID string) ([]googleTask, error) {
	q := url.Values{
		"showCompleted": {"true"},
		// Tasks ticked off in Google's own apps come back "hidden", and are only listed with this.
		"showHidden": {"true"},
		"maxResults": {"100"},
	}
	var all []googleTask
	for page := 0; page < 50; page++ {
		var res struct {
			Items         []googleTask `json:"items"`
			NextPageToken string       `json:"nextPageToken"`
		}
		u := m.google.TasksAPI() + "/lists/" + url.PathEscape(listID) + "/tasks?" + q.Encode()
		if err := m.google.Get(ctx, u, &res); err != nil {
			return nil, err
		}
		for _, t := range res.Items {
			if !t.Deleted && t.ID != "" {
				all = append(all, t)
			}
		}
		if res.NextPageToken == "" {
			return all, nil
		}
		q.Set("pageToken", res.NextPageToken)
	}
	return nil, errors.New("google tasks: list too long (over 5,000 tasks)")
}

func (m *Module) snapshot() ([]localItem, error) {
	rows, err := m.db.Query(`SELECT id, name, done, coalesce(google_id, ''), changes, deleted FROM grocery_items ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []localItem
	for rows.Next() {
		var l localItem
		if err := rows.Scan(&l.id, &l.name, &l.done, &l.googleID, &l.changes, &l.deleted); err != nil {
			return nil, err
		}
		items = append(items, l)
	}
	return items, rows.Err()
}

// cleanTitle makes a Google task title fit the list: one line, single
// spaces, at most 100 characters. Google allows anything.
func cleanTitle(title string) string {
	name := strings.Join(strings.Fields(title), " ")
	if utf8.RuneCountInString(name) > maxNameLen {
		name = strings.TrimSpace(string([]rune(name)[:maxNameLen]))
	}
	return name
}

func (m *Module) completedAt(t googleTask) time.Time {
	if at, err := time.Parse(time.RFC3339, t.Completed); err == nil {
		return at
	}
	return m.now()
}

func (m *Module) linkedList() (linkedList, error) {
	var list linkedList
	_, err := m.settings.Get(googleKey, &list)
	return list, err
}

// relink points the items at a new list (or none): links to the old list
// are dropped, and items waiting to be deleted from it simply go.
func (m *Module) relink(list linkedList) error {
	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM grocery_items WHERE deleted = 1`); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE grocery_items SET google_id = NULL`); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	list.LinkedID = list.ListID
	return m.settings.Set(googleKey, list)
}

func (m *Module) lastSync() time.Time {
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	return m.status.at
}

func (m *Module) setStatus(at time.Time, problem string) {
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	m.status = syncStatus{at: at, problem: problem}
}

// ---- routes ----

func (m *Module) syncRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/grocery/google", m.handleGoogleStatus)
	mux.HandleFunc("GET /api/grocery/google/lists", m.handleTaskLists)
	mux.HandleFunc("PUT /api/grocery/google", m.handleLinkList)
	mux.HandleFunc("POST /api/grocery/sync", m.handleSync)
}

type googleStatus struct {
	Connected bool      `json:"connected"`
	ListID    string    `json:"listId,omitempty"`
	ListName  string    `json:"listName,omitempty"`
	SyncedAt  time.Time `json:"syncedAt,omitzero"`
	Problem   string    `json:"problem,omitempty"`
}

func (m *Module) googleStatus() (googleStatus, error) {
	list, err := m.linkedList()
	if err != nil {
		return googleStatus{}, err
	}
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	return googleStatus{
		Connected: m.google.Connected(),
		ListID:    list.ListID,
		ListName:  list.ListName,
		SyncedAt:  m.status.at,
		Problem:   m.status.problem,
	}, nil
}

func (m *Module) handleGoogleStatus(w http.ResponseWriter, r *http.Request) {
	status, err := m.googleStatus()
	if err != nil {
		httpx.InternalError(w, "grocery google", err)
		return
	}
	httpx.JSON(w, http.StatusOK, status)
}

func (m *Module) handleTaskLists(w http.ResponseWriter, r *http.Request) {
	type taskList struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	lists := []taskList{}
	q := url.Values{"maxResults": {"100"}}
	for page := 0; page < 10; page++ {
		var res struct {
			Items         []taskList `json:"items"`
			NextPageToken string     `json:"nextPageToken"`
		}
		err := m.google.Get(r.Context(), m.google.TasksAPI()+"/users/@me/lists?"+q.Encode(), &res)
		if errors.Is(err, google.ErrNotConnected) {
			httpx.Error(w, http.StatusConflict, "Google isn't connected. Connect it in Settings → Google.")
			return
		}
		if err != nil {
			slog.Warn("google task lists", "err", err)
			httpx.Error(w, http.StatusBadGateway, "Couldn't reach Google. Try again in a minute.")
			return
		}
		lists = append(lists, res.Items...)
		if res.NextPageToken == "" {
			break
		}
		q.Set("pageToken", res.NextPageToken)
	}
	httpx.JSON(w, http.StatusOK, lists)
}

func (m *Module) handleLinkList(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ListID   string `json:"listId"`
		ListName string `json:"listName"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	list := linkedList{ListID: strings.TrimSpace(in.ListID), ListName: strings.TrimSpace(in.ListName)}
	if list.ListID != "" && list.ListName == "" {
		httpx.Error(w, http.StatusBadRequest, "listName is required")
		return
	}

	// Wait for any sync in progress, so it can't write links to the old list afterwards.
	m.syncing.Lock()
	old, err := m.linkedList()
	if err == nil && old.LinkedID != list.ListID {
		err = m.relink(list)
	} else if err == nil {
		list.LinkedID = old.LinkedID
		err = m.settings.Set(googleKey, list)
	}
	m.syncing.Unlock()
	if err != nil {
		httpx.InternalError(w, "grocery google", err)
		return
	}
	m.setStatus(time.Time{}, "")
	m.handleSync(w, r)
}

func (m *Module) handleSync(w http.ResponseWriter, r *http.Request) {
	// Problems show in the status; this request still answers with it.
	if err := m.Sync(r.Context()); err != nil {
		slog.Warn("grocery sync", "err", err)
	}
	m.handleGoogleStatus(w, r)
}
