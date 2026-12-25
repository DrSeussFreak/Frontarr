package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Changes a device made while no server answered.
//
// A device keeps each change with an id of its own and the time it was made,
// and sends them all once the server answers: POST /api/later. Each one is a
// request the device would have made at the time (progress, watched, a
// rating, a list edit, one setting), so it runs through the same code and the
// same checks as if it had come then.
//
//   - Each id is taken once. A device that never heard the answer sends the
//     same ids again and nothing happens twice.
//   - They run in the order they were made, whatever order they arrive in.
//   - The newest wins. Every change, made here or sent later, leaves the time
//     it was made on the thing it changed (a title's place, its rating, one
//     setting, one title in one list). A change older than that is a clash:
//     it is left out, counted as taken, and written in the Activity history.
//
// When Plex is down as a change arrives, this server keeps the change and makes
// it once Plex answers. The device is told "kept" and forgets it: the apps give
// up on a change after eight tries, and Plex may be away for longer than that.
// A real no from Plex still ends it, and Activity says so.
//
// The device's clock may be wrong, so it says what time it thinks it is and
// its times are moved by the difference.

const laterTable = `
CREATE TABLE IF NOT EXISTS later_taken(user_id INT, id TEXT, at INT, outcome TEXT, taken_at INT, PRIMARY KEY(user_id,id)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS later_stamp(user_id INT, target TEXT, at INT, PRIMARY KEY(user_id,target)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS later_wait(user_id INT, id TEXT, at INT, path TEXT, body TEXT, device TEXT, agent TEXT, PRIMARY KEY(user_id,id)) WITHOUT ROWID; -- until Plex is back`

const (
	laterMost = 500                 // changes in one request
	laterKeep = 90 * 24 * time.Hour // how long an id is remembered, and how old a change may be
)

var (
	laterID     = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)
	laterListRE = regexp.MustCompile(`^list/(\d+)/edit$`)
	laterPrefRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
)

type laterChange struct {
	ID     string          `json:"id"`
	At     int64           `json:"at"` // milliseconds, by the device's clock
	Method string          `json:"method"`
	Path   string          `json:"path"` // as after /api/: "watched/12"
	Body   json.RawMessage `json:"body"`
}

type laterResult struct {
	ID string `json:"id"`
	// done: it was made here now. had: it was taken before. older: something
	// newer was there already, so it was left out. refused: it can't be made
	// (the title or list is gone, or it isn't a change that may wait). kept:
	// Plex is down, and this server makes the change once Plex is back. Only
	// "again" is to be sent again: the server couldn't do it just now.
	Outcome string `json:"outcome"`
}

type (
	laterAtKey   struct{} // when the change was made
	laterUserKey struct{} // whose it is, for one that waited here
)

// tookIt: Plex made the change, and only reading the list back failed. For a
// change sent later that counts as made, or it would be made twice.
func tookIt(ctx context.Context, err error) error {
	if ctx.Value(laterAtKey{}) != nil {
		return nil
	}
	return err
}

// laterTarget is what a change changes, for "the newest wins", and whether it
// is a change that may be sent later at all.
func laterTarget(method, path string, body []byte) (string, bool) {
	if method != "POST" {
		return "", false
	}
	switch {
	case path == "progress":
		var in struct{ Key, State, Live string }
		if json.Unmarshal(body, &in) != nil || !keyRE.MatchString(in.Key) || in.Live != "" {
			return "", false
		}
		return "seen:" + in.Key, true
	case strings.HasPrefix(path, "watched/") && keyRE.MatchString(path[len("watched/"):]):
		return "seen:" + path[len("watched/"):], true
	case strings.HasPrefix(path, "rate/") && keyRE.MatchString(path[len("rate/"):]):
		return "rate:" + path[len("rate/"):], true
	case path == "pref":
		var in struct{ Key string }
		if json.Unmarshal(body, &in) != nil || !laterPrefRE.MatchString(in.Key) {
			return "", false
		}
		return "pref:" + in.Key, true
	}
	if m := laterListRE.FindStringSubmatch(path); m != nil {
		var in struct {
			Op   string
			Keys []string
			Item spot
		}
		if json.Unmarshal(body, &in) != nil {
			return "", false
		}
		switch in.Op {
		case "add":
			if len(in.Keys) == 1 {
				return "list:" + m[1] + ":item:" + in.Keys[0], true
			}
			return "list:" + m[1] + ":add:" + strings.Join(in.Keys, ","), len(in.Keys) > 0
		case "remove":
			return "list:" + m[1] + ":item:" + in.Item.Key, in.Item.Key != ""
		case "rename", "move":
			return "list:" + m[1] + ":" + in.Op, true
		}
	}
	return "", false
}

// laterWaits says whether a change may be sent later: the same as above, and
// progress only as where someone stopped (nothing is playing any more).
func laterWaits(c laterChange) (string, bool) {
	t, ok := laterTarget(c.Method, c.Path, c.Body)
	if ok && c.Path == "progress" {
		var in struct{ State string }
		json.Unmarshal(c.Body, &in)
		ok = in.State == "stopped" || in.State == "paused"
	}
	return t, ok
}

// stampFor reads what a request is about to change, before it runs. Only for
// the few kinds of change that devices may also send later.
func (a *app) stampFor(r *http.Request) string {
	path, ok := strings.CutPrefix(r.URL.Path, "/api/")
	if !ok || r.Method != "POST" || path == "pref" || // one setting leaves its own time (savePref)
		!(path == "progress" || strings.HasPrefix(path, "watched/") || strings.HasPrefix(path, "rate/") || laterListRE.MatchString(path)) {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	r.Body = io.NopCloser(bytes.NewReader(b))
	if err != nil {
		return ""
	}
	t, _ := laterTarget(r.Method, path, b)
	return t
}

// stamp leaves the time of a change on what it changed: now, or when a device
// made it if it is one sent later. An older time never replaces a newer one.
func (a *app) stamp(r *http.Request, uid int64, target string) {
	at, ok := r.Context().Value(laterAtKey{}).(int64)
	if !ok {
		at = time.Now().UnixMilli()
	}
	a.st.db.Exec(`INSERT INTO later_stamp(user_id,target,at) VALUES(?,?,?) ON CONFLICT(user_id,target) DO UPDATE SET at=excluded.at WHERE excluded.at>later_stamp.at`, uid, target, at)
}

func (a *app) stampOf(uid int64, target string) (at int64) {
	a.st.db.QueryRow(`SELECT at FROM later_stamp WHERE user_id=? AND target=?`, uid, target).Scan(&at)
	return at
}

// savePref changes one setting and leaves the others alone, so two devices
// that each changed a different one both keep theirs.
func (a *app) savePref(c *call) (any, error) {
	var in struct {
		Key   string
		Value any
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !laterPrefRE.MatchString(in.Key) {
		return nil, bad("Which setting?")
	}
	var p map[string]any
	if json.Unmarshal(a.prefs(c.u), &p) != nil || p == nil {
		p = map[string]any{}
	}
	if in.Key == prefShut && shutAt(in.Value) <= shutAt(p[prefShut]) {
		return map[string]any{"ok": true, "prefs": a.prefs(c.u)}, nil // older folds: the ones kept stay
	}
	if in.Value == nil {
		delete(p, in.Key)
	} else {
		p[in.Key] = in.Value
	}
	b, err := json.Marshal(p)
	if err != nil || len(b) > 256<<10 {
		return nil, bad("Those settings are too large to save.")
	}
	if err := a.st.setKV(fmt.Sprintf("prefs:%d", c.u.ID), string(b)); err != nil {
		return nil, err
	}
	a.stamp(c.r, c.u.ID, "pref:"+in.Key)
	if in.Key == prefShut || in.Key == "side" {
		a.sayPrefs(c.u.ID)
	}
	return map[string]any{"ok": true, "prefs": json.RawMessage(b)}, nil
}

// stampPrefs: all settings were saved at once; only those that differ from
// what was there are changes.
func (a *app) stampPrefs(c *call, was json.RawMessage, now map[string]any) {
	var old map[string]any
	json.Unmarshal(was, &old)
	for k, v := range now {
		if o, ok := old[k]; !ok || !laterSame(o, v) {
			a.stamp(c.r, c.u.ID, "pref:"+k)
		}
	}
	for k := range old {
		if _, ok := now[k]; !ok {
			a.stamp(c.r, c.u.ID, "pref:"+k)
		}
	}
}

func laterSame(x, y any) bool {
	a, _ := json.Marshal(x)
	b, _ := json.Marshal(y)
	return bytes.Equal(a, b)
}

// A reply that is only kept, for a change that runs inside the server.
type laterReply struct {
	code int
	h    http.Header
	b    bytes.Buffer
	err  error // what went wrong, before it became an answer
}

func (w *laterReply) Header() http.Header         { return w.h }
func (w *laterReply) WriteHeader(code int)        { w.code = code }
func (w *laterReply) Write(b []byte) (int, error) { return w.b.Write(b) }

func (a *app) later(c *call) (any, error) {
	var in struct {
		Now     int64  `json:"now"` // the device's clock as it sends, milliseconds
		Device  string `json:"device"`
		Changes []laterChange
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if len(in.Changes) > laterMost {
		return nil, bad(fmt.Sprintf("At most %d changes at a time.", laterMost))
	}
	now := time.Now()
	var skew int64
	if in.Now > 0 {
		// Under a few seconds it is only the time the request took.
		if d := now.UnixMilli() - in.Now; d > 5000 || d < -5000 {
			skew = d
		}
	}
	device := strings.TrimSpace(in.Device)
	if len(device) > 60 {
		device = device[:60]
	}
	if device == "" {
		device = deviceName(c.r.UserAgent())
	}
	from := laterFrom{device: device, agent: c.r.UserAgent(), addr: c.r.RemoteAddr}
	from.cookie, _ = c.r.Cookie("frontarr")
	all := make([]laterItem, 0, len(in.Changes))
	for _, ch := range in.Changes {
		ch.At = min(ch.At+skew, now.UnixMilli())
		all = append(all, laterItem{ch, from})
	}
	return map[string]any{"results": a.laterRun(c.r.Context(), c.u, all)}, nil
}

// laterFrom is where a change came from.
type laterFrom struct {
	device, agent, addr string
	cookie              *http.Cookie // nil for one that waited in this server
	waited              bool
}

type laterItem struct {
	laterChange
	laterFrom
}

// laterWaiting are this person's changes that wait here for Plex.
func (a *app) laterWaiting(uid int64) (out []laterItem) {
	rows, err := a.st.db.Query(`SELECT id,at,path,body,device,agent FROM later_wait WHERE user_id=?`, uid)
	if err != nil {
		log.Printf("later: %v", err)
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		it := laterItem{laterChange{Method: "POST"}, laterFrom{waited: true}}
		var body string
		if rows.Scan(&it.ID, &it.At, &it.Path, &body, &it.device, &it.agent) == nil {
			it.Body = json.RawMessage(body)
			out = append(out, it)
		}
	}
	return out
}

// laterAgain makes the changes that wait for Plex, if it is back.
func (a *app) laterAgain(u *user) {
	if len(a.laterWaiting(u.ID)) > 0 {
		a.laterRun(context.Background(), u, nil)
	}
}

// laterRun makes the changes, with those that waited here in their places
// among them, and says what became of the new ones.
func (a *app) laterRun(ctx context.Context, u *user, all []laterItem) []laterResult {
	mu, _ := a.laterBusy.LoadOrStore(u.ID, &sync.Mutex{}) // or one that waits would be made twice
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	now := time.Now()
	out := make([]laterResult, 0, len(all))
	all = append(a.laterWaiting(u.ID), all...)
	// In the order they were made.
	slices.SortStableFunc(all, func(x, y laterItem) int { return int(min(max(x.At-y.At, -1), 1)) })

	a.laterOnce.Do(func() { a.laterMux = a.handler() })
	a.st.db.Exec(`DELETE FROM later_taken WHERE taken_at<? AND NOT EXISTS(SELECT 1 FROM later_wait w WHERE w.user_id=later_taken.user_id AND w.id=later_taken.id)`, now.Add(-laterKeep).Unix())
	a.st.db.Exec(`DELETE FROM later_stamp WHERE at<?`, now.Add(-laterKeep).UnixMilli())
	took := func(ch laterItem, outcome string) {
		if ch.waited {
			a.st.db.Exec(`UPDATE later_taken SET outcome=? WHERE user_id=? AND id=?`, outcome, u.ID, ch.ID)
			a.st.db.Exec(`DELETE FROM later_wait WHERE user_id=? AND id=?`, u.ID, ch.ID)
			return
		}
		a.st.db.Exec(`INSERT OR IGNORE INTO later_taken(user_id,id,at,outcome,taken_at) VALUES(?,?,?,?,?)`, u.ID, ch.ID, ch.At, outcome, now.Unix())
		out = append(out, laterResult{ch.ID, outcome})
	}
	away := map[string]bool{} // what Plex couldn't be asked now: what comes after it waits as well, so the order stays
	wait := func(ch laterItem) {
		away[ch.Path] = true
		if ch.waited {
			return
		}
		if _, err := a.st.db.Exec(`INSERT OR REPLACE INTO later_wait(user_id,id,at,path,body,device,agent) VALUES(?,?,?,?,?,?,?)`, u.ID, ch.ID, ch.At, ch.Path, string(ch.Body), ch.device, ch.agent); err != nil {
			log.Printf("later: %v", err)
			out = append(out, laterResult{ch.ID, "again"})
			return
		}
		took(ch, "kept")
	}
	when := func(ch laterItem) string { return time.UnixMilli(ch.At).Local().Format("Jan 2 15:04") }
	for _, ch := range all {
		if !laterID.MatchString(ch.ID) {
			out = append(out, laterResult{ch.ID, "refused"})
			continue
		}
		var had string
		if !ch.waited && a.st.db.QueryRow(`SELECT outcome FROM later_taken WHERE user_id=? AND id=?`, u.ID, ch.ID).Scan(&had) == nil {
			out = append(out, laterResult{ch.ID, "had"})
			continue
		}
		target, ok := laterWaits(ch.laterChange)
		if !ok {
			took(ch, "refused")
			a.remember("later", u.Name, fmt.Sprintf("%s sent a change made offline (%s) that can't wait for the server, so it was left out.", ch.device, ch.Path), false)
			continue
		}
		if ch.At < now.Add(-laterKeep).UnixMilli() || a.stampOf(u.ID, target) > ch.At {
			took(ch, "older")
			note := fmt.Sprintf("%s sent a change made offline on %s (%s). Something newer was there already, so it was left out.", ch.device, when(ch), laterSays(ch.laterChange))
			a.remember("clash", u.Name, note, false)
			log.Printf("later: clash for %s: %s", u.Name, note)
			continue
		}
		if away[ch.Path] {
			wait(ch)
			continue
		}
		run, body := context.WithValue(context.WithoutCancel(ctx), laterAtKey{}, ch.At), ch.Body
		if ch.waited {
			run, body = context.WithValue(run, laterUserKey{}, u), laterOnlyOnce(body)
		}
		r, err := http.NewRequestWithContext(run, ch.Method, "/api/"+ch.Path, bytes.NewReader(body))
		if err != nil {
			took(ch, "refused")
			continue
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("User-Agent", ch.agent)
		if ch.cookie != nil {
			r.AddCookie(ch.cookie)
		}
		r.RemoteAddr = ch.addr
		w := &laterReply{code: 200, h: http.Header{}}
		a.laterMux.ServeHTTP(w, r)
		var gone plexAway
		switch {
		case w.code == 200:
			took(ch, "done")
		case errors.As(w.err, &gone):
			wait(ch)
		case w.code >= 400 && w.code < 500 && w.code != 401 && w.code != 423 && w.code != 429:
			took(ch, "refused")
			var said struct{ Error string }
			json.Unmarshal(w.b.Bytes(), &said)
			a.remember("later", u.Name, fmt.Sprintf("%s sent a change made offline on %s (%s). It couldn't be made: %s", ch.device, when(ch), laterSays(ch.laterChange), said.Error), false)
		case !ch.waited:
			log.Printf("later: %s for %s: %v", ch.Path, u.Name, w.err)
			out = append(out, laterResult{ch.ID, "again"})
		}
	}
	return out
}

// laterOnlyOnce: Plex may have made a change and gone away before saying so.
// Titles added again are only added when they aren't in the list by now.
func laterOnlyOnce(body json.RawMessage) json.RawMessage {
	var in map[string]any
	if json.Unmarshal(body, &in) != nil || in["op"] != "add" {
		return body
	}
	in["once"] = true
	b, _ := json.Marshal(in)
	return b
}

// laterSays names a change in a few plain words, for the Activity history.
func laterSays(ch laterChange) string {
	switch {
	case ch.Path == "progress":
		return "where a title was left"
	case strings.HasPrefix(ch.Path, "watched/"):
		return "watched or not"
	case strings.HasPrefix(ch.Path, "rate/"):
		return "a rating"
	case ch.Path == "pref":
		var in struct{ Key string }
		json.Unmarshal(ch.Body, &in)
		return "the setting " + in.Key
	}
	return "a list edit"
}
