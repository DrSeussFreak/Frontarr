package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// No page waits for Plex or BackTrackarr once either has answered: these
// tests hold their answers back and time the pages. And what is shown from
// memory meanwhile is never older than what the person did last.

// quickly asks up to five times and fails if every try took too long, so a
// busy computer doesn't fail the test but a page that always waits does. The
// first try may not take as long as the pages wait for a first answer either.
func quickly(t *testing.T, what string, ask func() (int, string)) string {
	t.Helper()
	const most = 150 * time.Millisecond
	best, body := time.Hour, ""
	for try := range 5 {
		start := time.Now()
		code, b := ask()
		if took := time.Since(start); try == 0 && took > plexRowFirst*3/4 {
			t.Errorf("%s waited %v the first time", what, took)
		}
		if code != 200 {
			t.Fatalf("%s: %d %s", what, code, b)
		}
		best, body = min(best, time.Since(start)), b
		if best < most {
			return body
		}
	}
	t.Errorf("%s took %v at best: is it waiting for another server?", what, best)
	return body
}

// holdDeck makes Plex's Continue watching answer only once the test ends or
// the returned function is called.
func (f *fakePlex) holdDeck(t *testing.T) (free func()) {
	slow, open := make(chan struct{}), true
	f.mu.Lock()
	f.slowDeck = slow
	f.mu.Unlock()
	free = func() {
		if open {
			open = false
			f.mu.Lock()
			f.slowDeck = nil
			f.mu.Unlock()
			close(slow)
		}
	}
	t.Cleanup(free)
	return free
}

var quickPages = []string{"/api/home", "/api/upnext", "/api/home/row?title=" + url.QueryEscape("Up next"), "/api/home/row?title=" + url.QueryEscape("New movies"), "/api/search?q=e", "/api/search?q=e&whole=1", "/api/me"}

func TestPagesDontWaitForPlex(t *testing.T) {
	a, f, u, call := setup(t)
	call("GET", "/api/home", nil) // Plex has answered once
	a.saving.Wait()
	free := f.holdDeck(t)
	pages := func(when string) {
		for _, p := range quickPages {
			quickly(t, when+p, func() (int, string) { return call("GET", p, nil) })
		}
	}
	pages("")
	// Nor with an answer from days ago, or after a restart.
	r := a.rowOf(u)
	r.mu.Lock()
	r.at -= 3 * plexRowOld
	r.mu.Unlock()
	pages("old answer: ")
	b, err := newApp(a.st, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { free(); b.saving.Wait() })
	tok, _ := a.st.newSession(7)
	h := b.handler()
	got := quickly(t, "Home after a restart", func() (int, string) {
		q := httptest.NewRequest("GET", "/api/home", nil)
		q.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		return w.Code, w.Body.String()
	})
	if !strings.Contains(got, `"key":"2012"`) {
		t.Error("after a restart Plex's last answer should show")
	}
}

// contRow is the keys in Continue watching on Home.
func contRow(t *testing.T, call func(method, path string, body any) (int, string)) string {
	t.Helper()
	var d struct{ Rows []row }
	json.Unmarshal([]byte(quickly(t, "/api/home", func() (int, string) { return call("GET", "/api/home", nil) })), &d)
	for _, r := range d.Rows {
		if r.Title == "Continue watching" {
			return " " + keysOf(r.Cards) + " "
		}
	}
	return ""
}

// What the person marks shows on the very next look, also when Plex's answer
// was asked for before that and comes in after it.
func TestMarkedShowsAtOnce(t *testing.T) {
	for _, watched := range []bool{true, false} {
		t.Run(fmt.Sprint("watched=", watched), func(t *testing.T) {
			_, f, _, call := setup(t)
			if got := contRow(t, call); !strings.Contains(got, " 2012 ") {
				t.Fatalf("2012 should be there to begin with: %q", got)
			}
			free := f.holdDeck(t)
			contRow(t, call) // Plex is asked, and is slow
			if code, b := call("POST", "/api/watched/2012", m{"watched": watched}); code != 200 {
				t.Fatal(code, b)
			}
			if got := contRow(t, call); strings.Contains(got, " 2012 ") {
				t.Errorf("marked, and still there: %q", got)
			}
			// Plex now has it off its row; the answer to the older question is let go.
			f.mu.Lock()
			f.offDeck = append(f.offDeck, "2012")
			f.mu.Unlock()
			free()
			for range 20 {
				if got := contRow(t, call); strings.Contains(got, " 2012 ") {
					t.Fatalf("it came back: %q", got)
				}
			}
		})
	}
}

// An answer from Plex that differs from what was shown is told to the pages
// that are open; one that doesn't is not.
func TestPagesHearOfPlexsNewRow(t *testing.T) {
	a, f, _, call := setup(t)
	contRow(t, call)
	a.saving.Wait()
	l := &listener{user: 7, ch: make(chan notice, 8)}
	other := &listener{user: 8, ch: make(chan notice, 8)}
	a.live.mu.Lock()
	a.live.subs[l], a.live.subs[other] = struct{}{}, struct{}{}
	a.live.mu.Unlock()
	contRow(t, call)
	a.saving.Wait()
	if len(l.ch) != 0 {
		t.Error("told of a change that wasn't one")
	}
	f.mu.Lock()
	f.offDeck = append(f.offDeck, "2012")
	f.mu.Unlock()
	contRow(t, call)
	a.saving.Wait()
	if len(l.ch) != 1 || (<-l.ch).What != "state" {
		t.Error("the open page should hear that the row changed")
	}
	if len(other.ch) != 0 {
		t.Error("somebody else heard of it")
	}
}

// The libraries BackTrackarr hides: known at once after a restart, with
// BackTrackarr silent, and no page waits for it.
func TestHiddenDoesntWaitForBackTrackarr(t *testing.T) {
	a, _, _, _ := setup(t)
	hold := make(chan struct{})
	silent := false
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if silent {
			<-hold
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(m{"version": "9", "hidden_libraries": []string{"1"}})
	}))
	t.Cleanup(bt.Close)
	t.Cleanup(func() { close(hold) })
	b, _ := json.Marshal(m{"url": bt.URL, "key": "good"})
	a.st.setKV("backtrackarr", string(b))
	a.st.setKV("sections:8", a.st.kv("sections:7"))
	a.st.db.Exec(`INSERT INTO state(user_id,key,views,"offset",last_viewed,rating,viewed_leaves) SELECT 8,key,0,0,0,0,0 FROM items`)
	var film string
	a.st.db.QueryRow(`SELECT key FROM items WHERE section='1' AND type='movie' LIMIT 1`).Scan(&film)
	if film == "" {
		t.Fatal("no film in library 1 to hide")
	}
	guest := asUser(t, a, 8)
	guest("GET", "/api/home", nil)
	guest("GET", "/api/me", nil)
	a.saving.Wait()

	silent = true
	btkNames.Lock()
	btkNames.url = "" // as after a restart
	btkNames.Unlock()
	hiddenLibs.Lock()
	clear(hiddenLibs.by) // as after a restart
	hiddenLibs.Unlock()
	for _, p := range quickPages {
		got := quickly(t, "guest "+p, func() (int, string) { return guest("GET", p, nil) })
		if strings.Contains(got, `"key":"`+film+`"`) {
			t.Errorf("%s shows a film from a hidden library", p)
		}
	}
	if code, _ := guest("GET", "/api/title/"+film, nil); code != 403 {
		t.Error("a hidden film opens:", code)
	}
}

// Search, Up next and New TV look through indexes only. The titles themselves are
// more than the database keeps in memory, and reading them all from disk is
// what made these pages slow on a small server.
func TestQuickPagesUseIndexes(t *testing.T) {
	a, _, _, _ := setup(t)
	for name, want := range map[string]string{"items_find": "items(type,title,sort_title,key)", "items_played": "items(key,duration,show_key)", "items_find_main": "items(sort_title,key,type,title) WHERE type IN('movie','show','artist','album')", "items_find_parts": "items(sort_title,key,type,title) WHERE type IN('episode','track')", "items_next": "items(show_key,type,added_at,season,episode,key,year)", "items_brief": "items(key,type,show_key,season,episode,year,added_at)"} {
		var sql string
		a.st.db.QueryRow(`SELECT sql FROM sqlite_master WHERE name=?`, name).Scan(&sql)
		if !strings.HasSuffix(sql, want) {
			t.Errorf("%s is %q, want it on %s", name, sql, want)
		}
	}
	plans := map[string]string{"up next, long history": dueQuery(true), "up next, short history": dueQuery(false), "new TV": newTVQuery(` AND ` + theirs("i.key"))}
	for i, q := range searchParts {
		plans[fmt.Sprint("search part ", i)] = q
	}
	for what, q := range plans {
		search := strings.HasPrefix(what, "search")
		args := []any{7, 1, 1}
		switch {
		case search:
			args = []any{7, "%a%", "a%", "a"}
			if what != "search part 0" {
				args = args[:3]
			}
		case what == "new TV":
			args = []any{7}
		}
		rows, err := a.st.db.Query(`EXPLAIN QUERY PLAN `+q, args...)
		if err != nil {
			t.Fatal(what, err)
		}
		n := 0
		for rows.Next() {
			var x, y, z int
			var plan string
			rows.Scan(&x, &y, &z, &plan)
			n++
			if search && strings.Contains(plan, "TEMP B-TREE FOR ORDER BY") {
				t.Errorf("%s sorts what it found: %s", what, plan)
			}
			if f := strings.Fields(plan); len(f) > 1 && (f[1] == "i" || f[1] == "e") && !strings.Contains(plan, "COVERING INDEX") {
				t.Errorf("%s reads whole titles: %s", what, plan)
			}
		}
		rows.Close()
		if n == 0 {
			t.Error(what, "has no plan")
		}
	}
}

// Both ways to the series that are due find the same ones, and what is kept
// of them is worked out again after any change.
func TestDueShows(t *testing.T) {
	a, _, u, _ := setup(t)
	now, rnd := time.Now(), rand.New(rand.NewSource(1))
	a.st.db.Exec(`DELETE FROM state; DELETE FROM items`)
	ago := func(days int) int64 { return now.AddDate(0, 0, -days).Unix() }
	for s := range 120 {
		seenTo, last, added := rnd.Intn(7), rnd.Intn(800), rnd.Intn(300)
		for e := range 6 {
			k := fmt.Sprintf("%d", 1000+s*10+e)
			a.st.db.Exec(`INSERT INTO items(key,section,type,title,show_key,season,episode,year,added_at) VALUES(?,'4','episode',?,?,?,?,2000,?)`, k, k, fmt.Sprint("9", s), min(e, 1), e, ago(added+rnd.Intn(30)))
			views, offset, at := 0, 0, int64(0)
			if e < seenTo {
				views, at = 1, ago(last)
			} else if rnd.Intn(8) == 0 {
				offset, at = 5000, ago(rnd.Intn(800))
			}
			a.st.db.Exec(`INSERT INTO state(user_id,key,views,"offset",last_viewed,rating,viewed_leaves) VALUES(7,?,?,?,?,0,0)`, k, views, offset, at)
		}
	}
	year, lately := now.Add(-keepWatching).Unix(), now.Add(-newArrival).Unix()
	one, err1 := a.dueShowsFrom(u, year, lately, true)
	two, err2 := a.dueShowsFrom(u, year, lately, false)
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	if len(one) < 10 || len(one) > 110 {
		t.Fatalf("%d series due: the made-up history tells nothing", len(one))
	}
	if len(one) != len(two) {
		t.Errorf("%d series one way, %d the other", len(one), len(two))
	}
	for k, eps := range one {
		if len(eps) != 6 || len(two[k]) != 6 {
			t.Errorf("series %s: %d and %d episodes, want 6", k, len(eps), len(two[k]))
		}
	}

	left := func() (n int) {
		shows, err := a.dueShows(u, now)
		if err != nil {
			t.Fatal(err)
		}
		return len(shows)
	}
	was := left()
	var show string
	for show = range one {
		break
	}
	a.st.db.Exec(`UPDATE state SET views=1 WHERE key IN(SELECT key FROM items WHERE show_key=?)`, show)
	if got := left(); got != was-1 {
		t.Errorf("a series just seen to the end is still due: %d, want %d", got, was-1)
	}
	a.st.db.Exec(`UPDATE state SET last_viewed=? WHERE key IN(SELECT key FROM items WHERE show_key=?)`, now.Unix(), show)
	a.st.db.Exec(`INSERT INTO items(key,section,type,title,show_key,season,episode,added_at) VALUES('99999','4','episode','New',?,1,9,?)`, show, now.Unix())
	a.st.db.Exec(`INSERT INTO state(user_id,key,views,"offset",last_viewed,rating,viewed_leaves) VALUES(7,'99999',0,0,0,0,0)`)
	if got := left(); got != was {
		t.Errorf("a new episode didn't bring its series back: %d, want %d", got, was)
	}
}
