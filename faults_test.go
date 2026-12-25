package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// plexList makes a playlist that lives on Plex, with film 1 in it.
func plexList(t *testing.T, a *app, f *fakePlex, u *user) (id int64, key string) {
	t.Helper()
	f.mu.Lock()
	key = "950"
	f.playlists = append(f.playlists, m{"ratingKey": key, "type": "playlist", "title": "On Plex", "playlistType": "video", "smart": false})
	f.contents[key] = []string{"1"}
	f.mu.Unlock()
	id, err := a.copyBack(t.Context(), a.plex(u), u, "fixed", key)
	if err != nil {
		t.Fatal(err)
	}
	return id, key
}

func onPlexNow(f *fakePlex, key string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.contents[key], ",")
}

func plexDown(f *fakePlex, down bool) {
	f.mu.Lock()
	f.down = down
	f.mu.Unlock()
}

// Plex is down when a change made offline is sent: the server keeps it,
// the device may forget it, and it is made once Plex is back.
func TestLaterKeptWhilePlexIsDown(t *testing.T) {
	a, f, u, do := setup(t)
	id, key := plexList(t, a, f, u)
	edit := fmt.Sprintf("list/%d/edit", id)
	d := &laterDevice{t: t, do: do, name: "phone"}
	add := d.made(3*time.Minute, edit, m{"op": "add", "keys": []string{"2"}})
	gone := d.made(2*time.Minute, edit, m{"op": "remove", "item": m{"key": "1"}})
	theme := d.made(time.Minute, "pref", m{"key": "theme", "value": "forest"})
	plexDown(f, true)
	got := d.send()
	if got[add] != "kept" || got[gone] != "kept" || got[theme] != "done" {
		t.Fatalf("with Plex down: %v", got)
	}
	for range 10 { // more often than the apps try before they give up
		a.laterAgain(u)
	}
	if got := d.send(); got[add] != "had" || got[gone] != "had" {
		t.Errorf("sent again: %v", got)
	}
	for _, n := range a.history() {
		if n.Kind == "error" || n.Kind == "later" {
			t.Errorf("waiting fills the history: %+v", n)
		}
	}
	plexDown(f, false)
	a.laterAgain(u)
	if k := onPlexNow(f, key); k != "2" {
		t.Errorf("Plex is back and the list there is %q, not 2", k)
	}
	a.laterAgain(u)
	d.send()
	if k := onPlexNow(f, key); k != "2" {
		t.Errorf("made twice: %q", k)
	}
	if n := len(a.laterWaiting(u.ID)); n != 0 {
		t.Errorf("%d still wait", n)
	}
}

// What waited follows the same rule as the rest: something newer wins.
func TestLaterKeptThenNewer(t *testing.T) {
	a, f, u, do := setup(t)
	id, key := plexList(t, a, f, u)
	d := &laterDevice{t: t, do: do, name: "phone"}
	d.made(time.Minute, fmt.Sprintf("list/%d/edit", id), m{"op": "rename", "name": "From the phone"})
	plexDown(f, true)
	d.send()
	plexDown(f, false)
	if c, b := do("POST", fmt.Sprintf("/api/list/%d/edit", id), m{"op": "rename", "name": "From here"}); c != 200 {
		t.Fatal(c, b)
	}
	a.laterAgain(u)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, l := range f.playlists {
		if l["ratingKey"] == key && l["title"] != "From here" {
			t.Errorf("the older name won: %v", l["title"])
		}
	}
}

// A real no from Plex still ends it, at once or after the wait, and says so.
func TestLaterRefusalEnds(t *testing.T) {
	for _, code := range []int{400, 403} {
		a, f, u, do := setup(t)
		id, _ := plexList(t, a, f, u)
		edit := fmt.Sprintf("list/%d/edit", id)
		no := func(w http.ResponseWriter, r *http.Request) bool {
			if r.Method == "PUT" {
				http.Error(w, "no", code)
				return true
			}
			return false
		}
		f.mu.Lock()
		f.extra = no
		f.mu.Unlock()
		d := &laterDevice{t: t, do: do, name: "phone"}
		now := d.made(time.Minute, edit, m{"op": "add", "keys": []string{"2"}})
		if got := d.send(); got[now] != "refused" {
			t.Errorf("Plex said %d: %v", code, got)
		}
		plexDown(f, true)
		d2 := &laterDevice{t: t, do: do, name: "tablet"}
		wait := d2.made(time.Minute, edit, m{"op": "add", "keys": []string{"3"}})
		if got := d2.send(); got[wait] != "kept" {
			t.Errorf("down: %v", got)
		}
		plexDown(f, false)
		a.laterAgain(u)
		if n := len(a.laterWaiting(u.ID)); n != 0 {
			t.Errorf("Plex said %d and %d still wait", code, n)
		}
		said := 0
		for _, n := range a.history() {
			if n.Kind == "later" && !n.OK {
				said++
			}
		}
		if said != 2 {
			t.Errorf("%d refusals in the history, not 2", said)
		}
	}
}

// Plex took the change but went away before the list was read back: it is
// made, so it isn't sent again.
func TestLaterNotTwiceWhenReadingBackFails(t *testing.T) {
	a, f, u, do := setup(t)
	id, key := plexList(t, a, f, u)
	took := false
	f.mu.Lock()
	f.extra = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == "PUT" {
			took = true
			return false
		}
		if took {
			http.Error(w, "down", 503)
		}
		return took
	}
	f.mu.Unlock()
	d := &laterDevice{t: t, do: do, name: "phone"}
	add := d.made(time.Minute, fmt.Sprintf("list/%d/edit", id), m{"op": "add", "keys": []string{"2"}})
	if got := d.send(); got[add] != "done" {
		t.Errorf("%v", got)
	}
	f.mu.Lock()
	f.extra = nil
	f.mu.Unlock()
	a.laterAgain(u)
	if k := onPlexNow(f, key); k != "1,2" {
		t.Errorf("the list on Plex: %q", k)
	}
}

// With the lock on, everything that deletes or changes settings asks for the
// PIN again, whichever way an app asks for it.
func TestLockAsksBeforeEveryDelete(t *testing.T) {
	r := newLockRig(t)
	d := r.device(7)
	d.want(200, "POST", "/api/lock/set", m{"kind": "pin", "secret": "2468"})
	d.back(provedFor + 1)
	ask := `"confirm":true`
	for _, x := range []struct {
		path string
		body any
	}{
		{"/api/list/1/edit", m{"op": "delete"}},
		{"/api/list/1/edit", m{"OP": "delete"}}, // read as the page itself reads it
		{"/api/list/+1/edit", m{"op": "delete"}},
		{"/api/list/1/edit", m{"op": "mirror", "on": false}},
		{"/api/arr/do", m{"app": "radarr", "do": "delete", "id": 1, "files": true}},
		{"/api/arr/queue/remove", m{"app": "radarr", "id": 1}},
		{"/api/arr/prefs", m{}},
		{"/api/unrecord", m{"sub": "1"}},
		{"/api/dvr/people", m{"id": 8, "may": true}},
		{"/api/watches", m{"direct": false}},
		{"/api/refresh/1", m{}},
		{"/api/lock/key/remove", m{"id": "x"}},
	} {
		if c, b := d.ask("POST", x.path, x.body); c != 423 || !strings.Contains(b, ask) {
			t.Errorf("%s %v: %d %.120s", x.path, x.body, c, b)
		}
	}
	// What people do all day doesn't ask, and the body still arrives.
	b := d.want(200, "POST", "/api/lists/new", m{"name": "Mine", "kind": "fixed", "keys": []string{"1"}})
	var l struct{ ID int64 }
	json.Unmarshal([]byte(b), &l)
	edit := fmt.Sprintf("/api/list/%d/edit", l.ID)
	d.want(200, "POST", edit, m{"op": "add", "keys": []string{"2"}}, `"added":1`)
	d.want(200, "POST", edit, m{"op": "remove", "item": m{"key": "1"}})
	d.want(200, "POST", edit, m{"op": "rename", "name": "Ours"})
	if c, b := d.ask("POST", "/api/arr/do", m{"app": "radarr", "do": "search", "id": 1}); c == 423 {
		t.Error("searching asks:", b)
	}
	d.want(423, "POST", edit, m{"op": "delete"}, ask)
	d.want(200, "POST", "/api/lock/unlock", m{"secret": "2468"})
	d.want(200, "POST", edit, m{"op": "delete"})
}

// BackTrackarr's key opens the two pages BackTrackarr reads and its word that a
// rating changed, and nothing else.
func TestBackTrackarrKeyReadsOnlyItsPages(t *testing.T) {
	a, _, _, _ := setup(t)
	a.st.setKV("backtrackarr_back", hashToken("fr_secret"))
	h := a.handler()
	src := ""
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if !strings.HasSuffix(f, "_test.go") {
			b, _ := os.ReadFile(f)
			src += string(b)
		}
	}
	n := 0
	for _, x := range regexp.MustCompile(`HandleFunc\("([A-Z]+) (/[^"]*)", (?:a\.api\(true|o\()`).FindAllStringSubmatch(src, -1) {
		p := regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(x[2], "1")
		r := httptest.NewRequest(x[1], p, strings.NewReader("{}"))
		r.Header.Set("Authorization", "Bearer fr_secret")
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second) // one that opens may never end
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r.WithContext(ctx))
		cancel()
		n++
		if x[1] == "GET" && p == "/api/activity" {
			if w.Code != 200 || !strings.Contains(w.Body.String(), `"streams"`) {
				t.Errorf("BackTrackarr can't read what is playing: %d %.100s", w.Code, w.Body.String())
			}
		} else if x[1] == "POST" && p == "/api/changed" {
			if w.Code != 400 { // let in, and told that it said nothing
				t.Errorf("BackTrackarr can't say that a rating changed: %d", w.Code)
			}
		} else if w.Code != 401 {
			t.Errorf("%s %s opens with BackTrackarr's key: %d %.100s", x[1], p, w.Code, w.Body.String())
		}
	}
	if n < 150 {
		t.Error("only", n, "addresses tried")
	}
}

// Every kind of line in the Activity history has a name in every app.
func TestActivityKindsHaveNames(t *testing.T) {
	kinds := map[string]bool{}
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if b, _ := os.ReadFile(f); !strings.HasSuffix(f, "_test.go") {
			for _, x := range regexp.MustCompile(`a\.remember\("([a-z]+)"`).FindAllStringSubmatch(string(b), -1) {
				kinds[x[1]] = true
			}
		}
	}
	if len(kinds) < 7 {
		t.Fatal("found only", kinds)
	}
	for file, form := range map[string]string{"web/app.js": `['%s', '`, "apps/apple/Frontarr/Activity.swift": `("%s", "`, "apps/android/app/src/main/java/com/drseussfreak/frontarr/Activity.kt": `"%s" to "`} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for k := range kinds {
			if !strings.Contains(string(b), fmt.Sprintf(form, k)) {
				t.Errorf("%s has no name for %q", file, k)
			}
		}
	}
}

// The Mac's Go menu and its G keys only go to pages the Mac has.
func TestMacGoesToRealPages(t *testing.T) {
	read := func(f string) string {
		b, err := os.ReadFile("apps/apple/Frontarr/" + f)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	view := read("App.swift")
	view = view[strings.Index(view, "struct PlaceView"):]
	var to []string
	for _, x := range regexp.MustCompile(`keys\.go\("([^"]+)"\)`).FindAllStringSubmatch(read("Keyboard.swift"), -1) {
		to = append(to, x[1])
	}
	for _, x := range regexp.MustCompile(`\("[a-z]", "([a-z]+)", "`).FindAllStringSubmatch(read("KeyTable.swift"), -1) {
		to = append(to, x[1])
	}
	if len(to) < 8 {
		t.Fatal("found only", to)
	}
	for _, p := range to {
		if !regexp.MustCompile(`case [^:\n]*"` + p + `"[^:\n]*:`).MatchString(view) {
			t.Errorf("the Mac has no page %q", p)
		}
	}
}

// Connections on the web (web/arr.js replaces the one in app.js) shows the
// server's own work and the way to "Where your watches go".
func TestWebConnectionsShowsTheWork(t *testing.T) {
	b, _ := webFiles.ReadFile("web/arr.js")
	s := string(b)
	i := strings.Index(s, "return [h('h1', {}, 'Connections')")
	if i < 0 {
		t.Fatal("no Connections page")
	}
	page, _, _ := strings.Cut(s[i:], "\n")
	for _, x := range []string{"workBox()", "'#/watches'"} {
		if !strings.Contains(page, x) {
			t.Errorf("Connections doesn't show %s", x)
		}
	}
}

// A backup has the same name wherever it is saved.
func TestBackupFileName(t *testing.T) {
	a, _, u, _ := setup(t)
	tok, _ := a.st.newSession(u.ID)
	r := httptest.NewRequest("GET", "/api/backup", nil)
	r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if d := w.Header().Get("Content-Disposition"); !strings.Contains(d, `"frontarr-backup-`+time.Now().Format("2006-01-02")+`.json"`) {
		t.Error(d)
	}
}

// A backup holds a smart playlist's own order, what was left out of it by
// hand, and that it isn't to be kept on Plex.
func TestBackupKeepsSmartLists(t *testing.T) {
	a, _, u, do := setup(t)
	a.st.db.Exec(`INSERT INTO lists(id,user_id,name,kind,source,source_key,rules,updated_at) VALUES(500,?,'Mix','smart','own','','{"type":"mixed","sort":"own"}',1)`, u.ID)
	set := func(order, out string, off bool) {
		a.st.keepOrder(500, strings.Split(order, ","))
		a.st.db.Exec(`DELETE FROM list_out WHERE list_id=500`)
		if out != "" {
			a.st.db.Exec(`INSERT INTO list_out VALUES(500,?,1)`, out)
		}
		a.st.keepMirror(500, mirror{Off: off})
	}
	see := func(id int64) string {
		read := func(q string) (l []string) {
			rows, err := a.st.db.Query(q, id)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			for rows.Next() {
				var k string
				rows.Scan(&k)
				l = append(l, k)
			}
			return l
		}
		return fmt.Sprint(read(`SELECT key FROM list_order WHERE list_id=? ORDER BY pos`), read(`SELECT key FROM list_out WHERE list_id=?`), a.st.mirrorOf(id).Off)
	}
	set("3,1,2", "4", true)
	mine := see(500)
	_, file := do("GET", "/api/backup", nil)
	var f m
	json.Unmarshal([]byte(file), &f)
	if _, b := do("POST", "/api/backup/check", m{"file": f}); !strings.Contains(b, `"changes":[]`) {
		t.Error("nothing changed, and it says:", b)
	}
	set("1,2,3", "", false)
	other := see(500)
	if _, b := do("POST", "/api/backup/check", m{"file": f}); !strings.Contains(b, "“Mix” goes back") {
		t.Error("the check doesn't see it:", b)
	}
	if c, b := do("POST", "/api/backup/restore", m{"file": f}); c != 200 {
		t.Fatal(c, b)
	}
	if got := see(500); got != mine {
		t.Errorf("restored: %s, not %s", got, mine)
	}
	if c, b := do("POST", "/api/backup/undo", nil); c != 200 {
		t.Fatal(c, b)
	}
	if got := see(500); got != other {
		t.Errorf("undone: %s, not %s", got, other)
	}
	// A list that is gone comes back whole, and an older file, which doesn't
	// say, changes none of the three.
	a.st.db.Exec(`UPDATE lists SET name='Else' WHERE id=500`)
	do("POST", "/api/backup/restore", m{"file": f})
	var id int64
	a.st.db.QueryRow(`SELECT id FROM lists WHERE name='Mix'`).Scan(&id)
	if got := see(id); got != mine {
		t.Errorf("made again: %s, not %s", got, mine)
	}
	lists := f["lists"].([]any)
	i := slices.IndexFunc(lists, func(l any) bool { return l.(map[string]any)["name"] == "Mix" })
	delete(lists[i].(map[string]any), "own")
	lists[i].(map[string]any)["note"] = "older"
	do("POST", "/api/backup/restore", m{"file": f})
	if got := see(id); got != mine {
		t.Errorf("an older file changed it: %s, not %s", got, mine)
	}
}

// Pictures on the Explore page are behind the lock too.
func TestLockedExplorePictures(t *testing.T) {
	r := newLockRig(t)
	d := r.device(7)
	d.want(404, "GET", "/api/explore/img?u=https://elsewhere.test/a.jpg", nil)
	d.want(200, "POST", "/api/lock/set", m{"kind": "pin", "secret": "2468"})
	d.want(200, "POST", "/api/lock/now", m{})
	d.want(423, "GET", "/api/explore/img?u=https://elsewhere.test/a.jpg", nil, `"locked":true`)
	(&lockDevice{r, ""}).want(401, "GET", "/api/explore/img?u=https://elsewhere.test/a.jpg", nil)
}
