package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fakeLive is the stand-in Plex's side of the live events.
type fakeLive struct {
	mu     sync.Mutex
	conns  []*websocket.Conn
	dials  int
	refuse bool     // a server, or a proxy before it, that doesn't offer them
	asked  []string // how it was asked each time: the address, with anything after "?"
}

func (l *fakeLive) serve(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	l.dials++
	l.asked = append(l.asked, r.URL.String())
	refuse := l.refuse
	l.mu.Unlock()
	if refuse {
		http.Error(w, "no such thing", 404)
		return
	}
	if r.Header.Get("X-Plex-Token") != "server-token" {
		http.Error(w, "no", 401)
		return
	}
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	l.mu.Lock()
	l.conns = append(l.conns, c)
	l.mu.Unlock()
	<-c.CloseRead(context.Background()).Done()
}

func (l *fakeLive) count() (dials, open int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.dials, len(l.conns)
}

// say sends one message as Plex words it.
func (l *fakeLive) say(t *testing.T, kind, list string, entries ...m) {
	t.Helper()
	b, _ := json.Marshal(m{"NotificationContainer": m{"type": kind, "size": len(entries), list: entries}})
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.conns) == 0 {
		t.Fatal("nobody is listening to Plex")
	}
	for _, c := range l.conns {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		c.Write(ctx, websocket.MessageText, b)
		cancel()
	}
}

// drop cuts every connection without a goodbye, as a restart of Plex does.
func (l *fakeLive) drop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, c := range l.conns {
		c.CloseNow()
	}
	l.conns = nil
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("never happened: " + what)
}

// liveSetup starts the listener against the stand-in Plex with short waits,
// and gives the log it wrote and a way to listen as a page does.
func liveSetup(t *testing.T) (a *app, f *fakePlex, l *fakeLive, logged *lockedBuffer, listen func(userID int64) chan notice) {
	t.Helper()
	a, f, _, _ = setup(t)
	l = &fakeLive{}
	f.ws = l.serve
	oldAfter, oldMin, oldMax, oldSettle, oldBeat := lookAfter, liveWaitMin, liveWaitMax, liveSettle, liveBeat
	lookAfter = map[string][]time.Duration{"add": {0}, "track": {0}, "arr": {0}, "live": {0}}
	liveWaitMin, liveWaitMax, liveSettle, liveBeat = 5*time.Millisecond, 20*time.Millisecond, 0, 30*time.Millisecond
	logged = &lockedBuffer{}
	log.SetOutput(logged)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	hs := httptest.NewServer(a.handler())
	t.Cleanup(func() {
		cancel()
		<-done
		hs.CloseClientConnections()
		hs.Close()
		l.drop()
		time.Sleep(50 * time.Millisecond) // looks already under way finish
		log.SetOutput(os.Stderr)
		lookAfter, liveWaitMin, liveWaitMax, liveSettle, liveBeat = oldAfter, oldMin, oldMax, oldSettle, oldBeat
	})
	listen = func(userID int64) chan notice {
		t.Helper()
		tok, err := a.st.newSession(userID)
		if err != nil {
			t.Fatal(err)
		}
		r, _ := http.NewRequestWithContext(ctx, "GET", hs.URL+"/api/events", nil)
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatal("the events line answered ", resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		got := make(chan notice, 50)
		go func() {
			defer resp.Body.Close()
			for sc := bufio.NewScanner(resp.Body); sc.Scan(); {
				var n notice
				if line, ok := strings.CutPrefix(sc.Text(), "data: "); ok && json.Unmarshal([]byte(line), &n) == nil {
					got <- n
				}
			}
			close(got)
		}()
		if n := <-got; n.What != "hello" {
			t.Fatal("the line should open with hello, got ", n)
		}
		return got
	}
	go func() { a.liveOften(ctx); close(done) }()
	return a, f, l, logged, listen
}

// next waits for a notice of one kind; others that come first are let go.
func next(t *testing.T, got chan notice, what string) notice {
	t.Helper()
	end := time.After(5 * time.Second)
	for {
		select {
		case n, ok := <-got:
			if !ok {
				t.Fatal("the line closed while waiting for " + what)
			}
			if n.What == what {
				return n
			}
		case <-end:
			t.Fatal("no notice came: " + what)
		}
	}
}

func TestLiveEventsFromPlex(t *testing.T) {
	a, f, l, logged, listen := liveSetup(t)
	set := func(key string, kv m) {
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, it := range f.find([]string{key}) {
			for k, v := range kv {
				it[k] = v
			}
		}
	}
	until(t, "listening to Plex", func() bool { _, open := l.count(); return open == 1 })
	// A second person, who has copied their library and can't see what the first watches.
	a.st.db.Exec(`UPDATE users SET copied_at=1 WHERE id=8`)
	mine, theirs := listen(7), listen(8)

	// Something is paused in another Plex app: its place is here at once.
	set("3", m{"viewOffset": 1200000, "lastViewedAt": time.Now().Unix()})
	l.say(t, "playing", "PlaySessionStateNotification", m{"sessionKey": "9", "ratingKey": "3", "viewOffset": 1200000, "state": "paused"})
	if n := next(t, mine, "state"); strings.Join(n.Keys, ",") != "3" {
		t.Error("the page should be told which title moved, got", n.Keys)
	}
	var offset int64
	if a.st.db.QueryRow(`SELECT offset FROM state WHERE user_id=7 AND key='3'`).Scan(&offset); offset != 1200000 {
		t.Error("the place from Plex isn't in the copy:", offset)
	}
	// "Still playing", every few seconds, isn't read again each time.
	reads := 0
	f.mu.Lock()
	f.extra = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/library/metadata/3" {
			reads++ // under the stand-in's lock
		}
		return false
	}
	f.mu.Unlock()
	l.say(t, "playing", "PlaySessionStateNotification", m{"sessionKey": "9", "ratingKey": "3", "state": "paused"})
	l.say(t, "playing", "PlaySessionStateNotification", m{"sessionKey": "9", "ratingKey": "3", "state": "buffering"})

	// An episode watched to the end elsewhere: the season and show go along.
	set("2012", m{"viewCount": 1, "lastViewedAt": time.Now().Unix()})
	set("20", m{"viewedLeafCount": 2})
	l.say(t, "playing", "PlaySessionStateNotification", m{"sessionKey": "10", "ratingKey": "2012", "state": "stopped"})
	if n := next(t, mine, "state"); !strings.Contains(","+strings.Join(n.Keys, ",")+",", ",2012,") || !strings.Contains(","+strings.Join(n.Keys, ",")+",", ",20,") {
		t.Error("the episode and its show should be named, got", n.Keys)
	}
	var views int
	if a.st.db.QueryRow(`SELECT views FROM state WHERE user_id=7 AND key='2012'`).Scan(&views); views != 1 {
		t.Error("watched elsewhere isn't known here")
	}

	// A new film: Plex says it is done with it, and it is here without waiting for the next copy.
	f.mu.Lock()
	f.items = append(f.items, m{"ratingKey": "771", "type": "movie", "guid": "plex://movie/771", "title": "Tin Harbour", "year": 2024, "duration": 60000,
		"addedAt": time.Now().Unix(), "updatedAt": 5, "librarySectionID": "1"})
	f.mu.Unlock()
	l.say(t, "timeline", "TimelineEntry", m{"identifier": "com.plexapp.plugins.library", "itemID": "771", "sectionID": "1", "type": 1, "state": 0},
		m{"identifier": "com.plexapp.plugins.library", "itemID": "771", "sectionID": "1", "type": 1, "state": 5})
	if n := next(t, mine, "library"); n.Section != "1" {
		t.Error("the page should be told which library, got", n)
	}
	var title string
	if a.st.db.QueryRow(`SELECT title FROM items WHERE key='771'`).Scan(&title); title != "Tin Harbour" {
		t.Error("the new film isn't in the copy")
	}

	// A title changed on Plex: its new name is here, and its page is told.
	set("1", m{"title": "Harbour Lights, Restored", "updatedAt": time.Now().Unix()})
	l.say(t, "timeline", "TimelineEntry", m{"identifier": "com.plexapp.plugins.library", "itemID": 1, "sectionID": 1, "type": 1, "state": 5})
	if n := next(t, mine, "title"); strings.Join(n.Keys, ",") != "1" {
		t.Error("the page should be told which title changed, got", n.Keys)
	}
	if a.st.db.QueryRow(`SELECT title FROM items WHERE key='1'`).Scan(&title); title != "Harbour Lights, Restored" {
		t.Error("the changed name isn't in the copy:", title)
	}

	// A scan ends: pages showing that library ask again, even with nothing new.
	l.say(t, "activity", "ActivityNotification", m{"event": "started", "Activity": m{"type": "library.update.section", "Context": m{"librarySectionID": "2"}}})
	l.say(t, "activity", "ActivityNotification", m{"event": "ended", "Activity": m{"type": "library.update.section", "Context": m{"librarySectionID": "2"}}})
	if n := next(t, mine, "library"); n.Section != "2" {
		t.Error("the page should hear the scan of library 2 ended, got", n)
	}

	// Plex restarts: the connection is made again by itself, and events count again.
	dials, _ := l.count()
	l.drop()
	until(t, "connected again", func() bool { d, open := l.count(); return d > dials && open == 1 })
	set("5", m{"viewOffset": 3000000, "lastViewedAt": time.Now().Unix()})
	l.say(t, "playing", "PlaySessionStateNotification", m{"sessionKey": "11", "ratingKey": "5", "state": "playing"})
	until(t, "the place after reconnecting", func() bool {
		a.st.db.QueryRow(`SELECT offset FROM state WHERE user_id=7 AND key='5'`).Scan(&offset)
		return offset == 3000000
	})

	// The other person heard nothing of the first one's watching.
	for {
		select {
		case n := <-theirs:
			if n.What == "state" {
				t.Error("someone else's watching was told to another person:", n)
			}
			continue
		default:
		}
		break
	}
	// The repeated "paused" and the "buffering" didn't ask Plex about the film again.
	f.mu.Lock()
	if reads != 0 {
		t.Error("a repeated event read the title again, times:", reads)
	}
	f.mu.Unlock()
	// The sign-in went in a header only, and is in no log line.
	l.mu.Lock()
	for _, u := range l.asked {
		if u != liveRoute {
			t.Error("the websocket was asked for with more than its path:", u)
		}
	}
	l.mu.Unlock()
	out := logged.String()
	if strings.Contains(out, "server-token") {
		t.Error("the sign-in is in the log:\n" + out)
	}
	if !strings.Contains(out, "Plex's live events: listening") || !strings.Contains(out, "not connected") {
		t.Error("the log should say when the connection came and went:\n" + out)
	}
}

// With no live events on offer, the two-minute check does the same work, the
// pages still hear of it, and the log isn't filled with every try.
func TestLiveEventsUnavailable(t *testing.T) {
	a, f, l, logged, listen := liveSetup(t)
	l.mu.Lock()
	l.refuse = true
	l.mu.Unlock()
	l.drop()
	mine := listen(7)
	before, _ := l.count()
	until(t, "several tries", func() bool { d, _ := l.count(); return d >= before+4 })
	f.mu.Lock()
	for _, it := range f.find([]string{"3"}) {
		it["viewOffset"], it["lastViewedAt"] = 1200000, time.Now().Unix()
	}
	f.mu.Unlock()
	us, _ := a.st.users()
	if err := a.trackOnce(context.Background(), us[0]); err != nil { // what trackOften does every two minutes
		t.Fatal(err)
	}
	var offset int64
	if a.st.db.QueryRow(`SELECT offset FROM state WHERE user_id=7 AND key='3'`).Scan(&offset); offset != 1200000 {
		t.Error("the two-minute check didn't bring the place:", offset)
	}
	if n := next(t, mine, "state"); strings.Join(n.Keys, ",") != "3" {
		t.Error("the page should hear of it from the two-minute check too, got", n.Keys)
	}
	out := logged.String()
	if n := strings.Count(out, "HTTP 404"); n != 1 {
		t.Errorf("the log should say once that live events aren't offered, said it %d times:\n%s", n, out)
	}
	if strings.Contains(out, "server-token") {
		t.Error("the sign-in is in the log:\n" + out)
	}
}

// The events line is for signed-in people, and ends when they sign out.
func TestLiveLineNeedsSignIn(t *testing.T) {
	a, _, _, _, listen := liveSetup(t)
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/events", nil))
	if w.Code != 401 {
		t.Error("the events line answered someone not signed in:", w.Code)
	}
	got := listen(7)
	a.st.db.Exec(`DELETE FROM sessions`)
	end := time.After(5 * time.Second)
	for {
		select {
		case _, ok := <-got:
			if !ok {
				return
			}
		case <-end:
			t.Fatal("the line stayed open after signing out")
		}
	}
}

// Watching here in Frontarr: the person's other open devices hear of it at
// once, each change once, and nobody else does.
func TestLiveWatchingHere(t *testing.T) {
	a, f, l, _, listen := liveSetup(t)
	until(t, "listening to Plex", func() bool { _, open := l.count(); return open == 1 })
	a.st.db.Exec(`UPDATE users SET copied_at=1 WHERE id=8`)
	mine, theirs := listen(7), listen(8)
	tok, _ := a.st.newSession(7)
	do := func(path string, body m) {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", path, bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(path, " answered ", w.Code, w.Body.String())
		}
	}
	quiet := func(got chan notice, why string) {
		t.Helper()
		time.Sleep(150 * time.Millisecond)
		for {
			select {
			case n := <-got:
				if n.What == "state" {
					t.Error(why, n)
				}
				continue
			default:
			}
			return
		}
	}
	s := "0a1b2c3d-0000-4000-8000-000000000000"

	// Still playing: the place here hasn't moved, so nothing is said every ten seconds.
	do("/api/progress", m{"key": "3", "session": s, "state": "playing", "time": 60000, "duration": 6000000})
	quiet(mine, "a report that moved nothing was told:")

	// Stopped here: Plex has the place, the copy here takes it, the other devices hear.
	f.mu.Lock()
	for _, it := range f.find([]string{"3"}) {
		it["viewOffset"], it["lastViewedAt"] = 900000, time.Now().Unix()
	}
	f.mu.Unlock()
	do("/api/progress", m{"key": "3", "session": s, "state": "stopped", "time": 900000, "duration": 6000000})
	if n := next(t, mine, "state"); strings.Join(n.Keys, ",") != "3" {
		t.Error("the other devices should hear which title moved, got", n.Keys)
	}
	// Plex then says the same over its own line: that isn't told a second time.
	l.say(t, "playing", "PlaySessionStateNotification", m{"sessionKey": "4", "ratingKey": "3", "state": "stopped"})
	quiet(mine, "the same stop was told twice:")

	// An episode marked watched here: it, its season and its show are named.
	do("/api/watched/2012", m{"watched": true})
	if n := next(t, mine, "state"); !strings.Contains(","+strings.Join(n.Keys, ",")+",", ",2012,") || !strings.Contains(","+strings.Join(n.Keys, ",")+",", ",20,") {
		t.Error("the episode and its show should be named, got", n.Keys)
	}
	// A whole series marked: everything under it moved, so no ids, just "ask again".
	do("/api/watched/20", m{"watched": false})
	if n := next(t, mine, "state"); len(n.Keys) != 0 {
		t.Error("a whole series should be told without ids, got", n.Keys)
	}
	quiet(theirs, "someone else's watching was told to another person:")
}
