package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// One device's changes made with no server, and what the server said to each.
type laterDevice struct {
	t       *testing.T
	do      func(string, string, any) (int, string)
	name    string
	clock   time.Duration // how wrong the device's clock is
	n       int
	changes []m
}

// made: the device made a change some time ago and kept it.
func (d *laterDevice) made(ago time.Duration, path string, body any) string {
	d.n++
	id := fmt.Sprintf("%s-change-%04d", d.name, d.n)
	d.changes = append(d.changes, m{"id": id, "at": time.Now().Add(d.clock - ago).UnixMilli(), "method": "POST", "path": path, "body": body})
	return id
}

// send: the server answers again, and everything kept is sent.
func (d *laterDevice) send() map[string]string {
	d.t.Helper()
	code, body := d.do("POST", "/api/later", m{"now": time.Now().Add(d.clock).UnixMilli(), "device": d.name, "changes": d.changes})
	if code != 200 {
		d.t.Fatal("later answered ", code, body)
	}
	var r struct{ Results []laterResult }
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		d.t.Fatal(err, body)
	}
	if len(r.Results) != len(d.changes) {
		d.t.Fatalf("%d changes sent, %d answered: %s", len(d.changes), len(r.Results), body)
	}
	out := map[string]string{}
	for _, x := range r.Results {
		out[x.ID] = x.Outcome
	}
	return out
}

func listKeys(t *testing.T, do func(string, string, any) (int, string), id int64) []string {
	t.Helper()
	code, body := do("GET", fmt.Sprintf("/api/list/%d", id), nil)
	if code != 200 {
		t.Fatal(code, body)
	}
	var l struct{ Cards []struct{ Key string } }
	json.Unmarshal([]byte(body), &l)
	out := []string{}
	for _, c := range l.Cards {
		out = append(out, c.Key)
	}
	return out
}

// Two devices change things with the server stopped. Each change arrives
// once, in the order it was made, and where both changed the same thing the
// newest wins and the other is written down as a clash.
func TestLaterTwoDevices(t *testing.T) {
	a, f, u, do := setup(t)
	code, body := do("POST", "/api/lists/new", m{"name": "Road trip", "kind": "fixed", "keys": []string{"1"}})
	if code != 200 {
		t.Fatal(code, body)
	}
	var made struct{ ID int64 }
	json.Unmarshal([]byte(body), &made)
	edit := fmt.Sprintf("list/%d/edit", made.ID)
	rating := func(key string) (r float64) {
		a.st.db.QueryRow(`SELECT rating FROM state WHERE user_id=? AND key=?`, u.ID, key).Scan(&r)
		return r
	}
	view := func(key string) viewState { v, _ := a.st.viewOf(u.ID, key); return v }
	prefs := func() (p map[string]any) { json.Unmarshal(a.prefs(u), &p); return p }

	phone, mac := &laterDevice{t: t, do: do, name: "phone"}, &laterDevice{t: t, do: do, name: "mac", clock: time.Hour} // the Mac's clock is an hour fast
	// The phone, earlier.
	pWatched := phone.made(50*time.Minute, "watched/1", m{"watched": true})
	pRate := phone.made(40*time.Minute, "rate/2", m{"rating": 6})
	pPlace := phone.made(30*time.Minute, "progress", m{"key": "3", "session": "abcdef0012345678", "state": "stopped", "time": 60000, "duration": 6000000})
	pAdd := phone.made(29*time.Minute, edit, m{"op": "add", "keys": []string{"2"}})
	pTheme := phone.made(28*time.Minute, "pref", m{"key": "theme", "value": "forest"})
	// Out of order on purpose: made later, kept first.
	pRate3b := phone.made(10*time.Minute, "rate/3", m{"rating": 4})
	pRate3a := phone.made(20*time.Minute, "rate/3", m{"rating": 7})
	// The Mac, after the phone.
	mRate := mac.made(15*time.Minute, "rate/2", m{"rating": 9})
	mUnwatched := mac.made(5*time.Minute, "watched/1", m{"watched": false})
	mPosters := mac.made(4*time.Minute, "pref", m{"key": "posters", "value": 150})
	mAdd := mac.made(3*time.Minute, edit, m{"op": "add", "keys": []string{"3"}})

	// The Mac reaches the server first.
	got := mac.send()
	for _, id := range []string{mRate, mUnwatched, mPosters, mAdd} {
		if got[id] != "done" {
			t.Errorf("%s: %s", id, got[id])
		}
	}
	if rating("2") != 9 || view("1").views != 0 || prefs()["posters"] != 150.0 {
		t.Errorf("after the Mac: rating %v, views %d, settings %v", rating("2"), view("1").views, prefs())
	}
	// Then the phone, whose changes to the same things are older.
	got = phone.send()
	want := map[string]string{pWatched: "older", pRate: "older", pPlace: "done", pAdd: "done", pTheme: "done", pRate3a: "done", pRate3b: "done"}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s: %s, not %s", id, got[id], w)
		}
	}
	if rating("2") != 9 {
		t.Errorf("the older rating won: %v", rating("2"))
	}
	if view("1").views != 0 {
		t.Error("the older \"watched\" won")
	}
	// Something only the phone changed arrives as well: it had seen film 4, before anyone else touched it.
	solo := &laterDevice{t: t, do: do, name: "tablet"}
	seen, unseen := solo.made(9*time.Minute, "watched/4", m{"watched": true}), solo.made(8*time.Minute, "watched/4", m{"watched": false})
	again := solo.made(7*time.Minute, "watched/4", m{"watched": true})
	if got := solo.send(); got[seen] != "done" || got[unseen] != "done" || got[again] != "done" || view("4").views != 1 {
		t.Errorf("watched, not watched, watched again: %v, views %d", got, view("4").views)
	}
	placed := func() int {
		return strings.Count(strings.Join(f.log, "\n"), "/:/timeline?X-Plex-Session-Identifier=abcdef0012345678&duration=6000000&key=%2Flibrary%2Fmetadata%2F3&ratingKey=3&state=stopped&time=60000")
	}
	if placed() != 1 {
		t.Errorf("where film 3 was left reached Plex %d times:\n%s", placed(), strings.Join(f.log, "\n"))
	}
	if rating("3") != 4 {
		t.Errorf("two ratings made in turn, kept the other way round: the last made is 4, and it says %v", rating("3"))
	}
	if p := prefs(); p["theme"] != "forest" || p["posters"] != 150.0 {
		t.Errorf("each device changed one setting: %v", p)
	}
	if k := strings.Join(listKeys(t, do, made.ID), ","); k != "1,3,2" && k != "1,2,3" {
		t.Errorf("the list: %s", k)
	}
	clashes := 0
	for _, n := range a.history() {
		if n.Kind == "clash" {
			clashes++
			if !strings.Contains(n.What, "phone") {
				t.Errorf("the clash doesn't say which device: %s", n.What)
			}
		}
	}
	if clashes != 2 {
		t.Errorf("%d clashes written down, not 2", clashes)
	}

	// The phone never heard the answer and sends everything again: nothing happens twice.
	got = phone.send()
	for id := range want {
		if got[id] != "had" {
			t.Errorf("sent again, %s: %s", id, got[id])
		}
	}
	if k := listKeys(t, do, made.ID); len(k) != 3 {
		t.Errorf("sent twice, the list: %v", k)
	}
	if rating("3") != 4 || rating("2") != 9 || placed() != 1 {
		t.Error("sending again changed something")
	}
	n := 0
	for _, x := range a.history() {
		if x.Kind == "clash" {
			n++
		}
	}
	if n != clashes {
		t.Errorf("sending again wrote %d more clashes", n-clashes)
	}
}

// A change made here while a device was away is newer than what the device
// made before it, whichever arrives last. And what may not wait is refused.
func TestLaterAgainstHere(t *testing.T) {
	a, _, u, do := setup(t)
	rating := func(key string) (r float64) {
		a.st.db.QueryRow(`SELECT rating FROM state WHERE user_id=? AND key=?`, u.ID, key).Scan(&r)
		return r
	}
	if code, b := do("POST", "/api/rate/1", m{"rating": 8}); code != 200 {
		t.Fatal(code, b)
	}
	if code, b := do("POST", "/api/prefs", m{"theme": "plum", "posters": 150}); code != 200 {
		t.Fatal(code, b)
	}
	d := &laterDevice{t: t, do: do, name: "phone"}
	old := d.made(time.Hour, "rate/1", m{"rating": 2})
	theme := d.made(time.Hour, "pref", m{"key": "theme", "value": "forest"})
	fresh := d.made(-time.Second, "rate/2", m{"rating": 5}) // "made" a moment from now: never later than now here
	got := d.send()
	if got[old] != "older" || got[theme] != "older" || got[fresh] != "done" || rating("1") != 8 || rating("2") != 5 {
		t.Errorf("%v, ratings %v and %v", got, rating("1"), rating("2"))
	}
	// All settings saved at once, with only one of them different: only that one counts as changed.
	d2 := &laterDevice{t: t, do: do, name: "tablet"}
	size := d2.made(10*time.Minute, "pref", m{"key": "posters", "value": 200})
	time.Sleep(5 * time.Millisecond)
	if code, b := do("POST", "/api/prefs", m{"theme": "night", "posters": 150}); code != 200 {
		t.Fatal(code, b)
	}
	if got := d2.send(); got[size] != "older" {
		t.Errorf("a setting changed here since: %v", got)
	}
	d3 := &laterDevice{t: t, do: do, name: "tv"}
	other := d3.made(time.Minute, "pref", m{"key": "language", "value": "es"})
	if got := d3.send(); got[other] != "done" {
		t.Errorf("a setting nobody else touched: %v", got)
	}
	var p map[string]any
	json.Unmarshal(a.prefs(u), &p)
	if p["theme"] != "night" || p["posters"] != 150.0 || p["language"] != "es" {
		t.Errorf("settings: %v", p)
	}

	// What may not wait, what isn't there, and what isn't a change at all.
	d4 := &laterDevice{t: t, do: do, name: "console"}
	playing := d4.made(time.Minute, "progress", m{"key": "1", "session": "abcdef0012345678", "state": "playing", "time": 1000, "duration": 6000000})
	signOut := d4.made(time.Minute, "logout", m{})
	bad := d4.made(time.Minute, "rate/3", m{"rating": 50})
	d4.changes = append(d4.changes, m{"id": "x", "at": 1, "method": "POST", "path": "rate/3", "body": m{"rating": 5}})
	got = d4.send()
	for _, id := range []string{playing, signOut, bad, "x"} {
		if got[id] != "refused" {
			t.Errorf("%s: %s", id, got[id])
		}
	}
	if code, _ := do("GET", "/api/me", nil); code != 200 {
		t.Error("a change sent later signed the person out")
	}
	if rating("3") != 0 {
		t.Errorf("a rating of 50 was kept: %v", rating("3"))
	}

	// Each person's ids are their own, and nobody is sent later for someone else.
	tok, _ := a.st.newSession(8)
	r := httptest.NewRequest("POST", "/api/later", strings.NewReader(`{"changes":[]}`))
	r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Error("the guest: ", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	a.handler().ServeHTTP(w, httptest.NewRequest("POST", "/api/later", strings.NewReader(`{"changes":[]}`)))
	if w.Code != 401 {
		t.Error("nobody signed in: ", w.Code)
	}
}
