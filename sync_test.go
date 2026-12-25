package main

import (
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// What a device is sent by GET /api/changes.
type changesAnswer struct {
	Marker    string `json:"marker"`
	Reset     bool   `json:"reset"`
	More      bool   `json:"more"`
	Libraries []m    `json:"libraries"`
	Titles    []syncTitle
	Lists     []syncList
	Home      []syncHomeRow
	Gone      struct {
		Titles []string `json:"titles"`
		Lists  []string `json:"lists"`
	} `json:"gone"`
}

func (c changesAnswer) keys() []string {
	out := []string{}
	for _, t := range c.Titles {
		out = append(out, t.Key)
	}
	slices.Sort(out)
	return out
}

func askChanges(t *testing.T, do func(string, string, any) (int, string), since string, more ...string) changesAnswer {
	t.Helper()
	code, body := do("GET", "/api/changes?since="+since+strings.Join(more, ""), nil)
	if code != 200 {
		t.Fatal("changes answered ", code, body)
	}
	var c changesAnswer
	if err := json.Unmarshal([]byte(body), &c); err != nil {
		t.Fatal(err, body)
	}
	if c.Marker == "" {
		t.Fatal("no marker: ", body)
	}
	return c
}

// A device with nothing is sent everything, in parts; after that only what
// changed, and what went away.
func TestChangesSince(t *testing.T) {
	a, _, _, do := setup(t)
	old := syncStale
	syncStale = time.Hour // only what says it changed something makes the server compare again
	t.Cleanup(func() { syncStale = old })

	var want []string
	rows, _ := a.st.db.Query(`SELECT key FROM items WHERE type IN ` + syncTypes)
	for rows.Next() {
		var k string
		rows.Scan(&k)
		want = append(want, k)
	}
	rows.Close()
	slices.Sort(want)

	// Everything, seven at a time.
	var all changesAnswer
	marker, parts := "", 0
	for {
		c := askChanges(t, do, marker, "&limit=7")
		if parts == 0 && !c.Reset {
			t.Fatal("the first answer doesn't say to start over")
		}
		if n := len(c.Titles) + len(c.Lists); n > 7 {
			t.Fatalf("%d things in a part of seven", n)
		}
		all.Titles, all.Lists = append(all.Titles, c.Titles...), append(all.Lists, c.Lists...)
		if c.Libraries != nil {
			all.Libraries = c.Libraries
		}
		if c.Home != nil {
			all.Home = c.Home
		}
		marker = c.Marker
		if parts++; !c.More {
			break
		}
		if parts > 50 {
			t.Fatal("it never ends")
		}
	}
	if got := all.keys(); !slices.Equal(got, want) {
		t.Fatalf("titles sent:\n%v\nwant:\n%v", got, want)
	}
	if parts < 4 {
		t.Fatalf("everything came in %d parts", parts)
	}
	if len(all.Libraries) == 0 || len(all.Home) == 0 || len(all.Lists) == 0 {
		t.Fatalf("libraries %d, home rows %d, lists %d", len(all.Libraries), len(all.Home), len(all.Lists))
	}
	by := map[string]syncTitle{}
	for _, x := range all.Titles {
		by[x.Key] = x
	}
	if x := by["2"]; x.Title != "Night Orchard" || x.Views != 1 || x.Section != "1" || x.Year != 1998 || x.Thumb == "" || x.Summary == "" || x.MyRating != 8 {
		t.Errorf("a watched film: %+v", x)
	}
	if x := by["2012"]; x.Type != "episode" || x.ShowKey != "20" || x.Show != "Lanternfish" || x.Parent != "201" || x.Season != 1 || x.Episode != 2 || x.Section != "2" {
		t.Errorf("an episode: %+v", x)
	}
	if x := by["20"]; x.Leaves != 3 || x.Seen != 1 {
		t.Errorf("a series: %+v", x)
	}
	var trip *syncList
	for i, l := range all.Lists {
		if l.Name == "Road trip" {
			trip = &all.Lists[i]
		}
	}
	if trip == nil || strings.Join(trip.Keys, ",") != "4,1" || trip.Count != 2 || trip.Group != "Movies" {
		t.Errorf("a playlist: %+v", trip)
	}
	if all.Home[0].Title == "" || len(all.Home[0].Keys) == 0 {
		t.Errorf("home: %+v", all.Home)
	}
	for _, r := range all.Home {
		for _, k := range r.Keys {
			if _, ok := by[k]; !ok {
				t.Errorf("Home's %q names %s, which wasn't sent", r.Title, k)
			}
		}
	}

	// Nothing happened: nothing is sent, and the marker stays.
	code, body := do("GET", "/api/changes?since="+marker, nil)
	if c := askChanges(t, do, marker); code != 200 || c.Reset || c.More || len(c.Titles)+len(c.Lists) > 0 || c.Home != nil || c.Libraries != nil || c.Marker != marker || len(body) > 60 {
		t.Fatalf("nothing changed, yet: %s", body)
	}

	// An episode is watched: it, its season and its series, and nothing else of the library.
	if code, b := do("POST", "/api/watched/2012", m{"watched": true}); code != 200 {
		t.Fatal(code, b)
	}
	c := askChanges(t, do, marker)
	got := c.keys()
	if !slices.Contains(got, "2012") || len(got) > 3 || c.Reset {
		t.Fatalf("after watching an episode: %v reset %v", got, c.Reset)
	}
	for _, x := range c.Titles {
		if x.Key == "2012" && x.Views == 0 || x.Key != "2012" && x.Key != "201" && x.Key != "20" {
			t.Errorf("after watching an episode, sent: %+v", x)
		}
	}
	before := marker
	marker = c.Marker

	// A device that asks late, with the older marker, is sent the same again.
	if again := askChanges(t, do, before).keys(); !slices.Equal(again, got) {
		t.Fatalf("with the older marker: %v", again)
	}

	// A title's name changes, one is new and one goes: by any writer, with nobody saying so.
	a.st.tx(func(tx *sql.Tx) error {
		tx.Exec(`UPDATE items SET title='Paper Comet II' WHERE key='3'`)
		tx.Exec(`INSERT INTO items(key,section,type,guid,title,sort_title,year,thumb,art,show_key,show_title,season,episode,duration,added_at,parent_key,leaf_count) SELECT '9',section,type,'','Brand New','Brand New',2026,thumb,art,show_key,show_title,season,episode,duration,added_at,parent_key,leaf_count FROM items WHERE key='1'`)
		tx.Exec(`INSERT INTO state(user_id,key,views,offset,last_viewed,rating,viewed_leaves,run) VALUES(7,'9',0,0,0,0,0,0)`)
		tx.Exec(`DELETE FROM items WHERE key='5'`)
		tx.Exec(`DELETE FROM state WHERE key='5'`)
		return nil
	})
	if c := askChanges(t, do, marker); len(c.Titles) > 0 || len(c.Gone.Titles) > 0 {
		t.Fatalf("compared again though nothing said to: %+v", c)
	}
	a.syncDirty()
	c = askChanges(t, do, marker)
	if got = c.keys(); !slices.Equal(got, []string{"3", "9"}) || !slices.Equal(c.Gone.Titles, []string{"5"}) {
		t.Fatalf("changed %v gone %v", got, c.Gone.Titles)
	}
	marker = c.Marker

	// A list is made, changed and removed.
	code, body = do("POST", "/api/lists/new", m{"name": "For the train", "kind": "fixed", "keys": []string{"1", "3"}})
	if code != 200 {
		t.Fatal(code, body)
	}
	c = askChanges(t, do, marker)
	// (Lists made by rules that the changes above moved come along now: those are worked out less often.)
	at := slices.IndexFunc(c.Lists, func(l syncList) bool { return l.Name == "For the train" })
	if at < 0 || strings.Join(c.Lists[at].Keys, ",") != "1,3" || len(c.Titles) != 0 {
		t.Fatalf("after a new list: %+v", c)
	}
	id := c.Lists[at].ID
	marker = c.Marker
	if code, body = do("DELETE", fmt.Sprintf("/api/list/%d", id), nil); code != 200 {
		t.Fatal(code, body)
	}
	c = askChanges(t, do, marker)
	if !slices.Equal(c.Gone.Lists, []string{strconv.FormatInt(id, 10)}) || len(c.Lists) != 0 {
		t.Fatalf("after removing the list: %+v", c)
	}
	marker = c.Marker

	// A marker this server never gave, or one from after a restore: everything again, and nothing "gone".
	for _, since := range []string{"elsewhere-3", "junk", strings.Split(marker, "-")[0] + "-999999"} {
		c := askChanges(t, do, since, "&limit=5000")
		if !c.Reset || len(c.Titles) != len(want) || len(c.Gone.Titles) != 0 || c.Marker != marker {
			t.Fatalf("since %q: reset %v, %d titles, gone %v, marker %s (want %s)", since, c.Reset, len(c.Titles), c.Gone.Titles, c.Marker, marker)
		}
	}

	// Removed things aren't remembered for ever: a device from before starts over.
	oldMost := syncGoneMost
	syncGoneMost = 0
	t.Cleanup(func() { syncGoneMost = oldMost })
	a.st.db.Exec(`DELETE FROM state WHERE key='4'`)
	a.syncDirty()
	if c := askChanges(t, do, marker); !c.Reset || len(c.Gone.Titles) != 0 || slices.Contains(c.keys(), "4") {
		t.Fatalf("after the removed were forgotten: reset %v gone %v", c.Reset, c.Gone.Titles)
	}
}

// Each person is sent their own: someone else's watching changes nothing for
// them, a hidden library isn't sent, and nobody gets anything signed out.
func TestChangesAreEachPersonsOwn(t *testing.T) {
	a, _, _, do := setup(t)
	a.st.db.Exec(`INSERT INTO state(user_id,key,views,offset,last_viewed,rating,viewed_leaves,run) SELECT 8,key,0,0,0,0,0,0 FROM items WHERE section IN('1','2')`)
	a.st.setKV("sections:8", `[{"id":"1","title":"Movies","type":"movie","kind":"movie"},{"id":"2","title":"TV","type":"show","kind":"show"}]`)
	tok, _ := a.st.newSession(8)
	guest := func(method, path string, body any) (int, string) {
		r := httptest.NewRequest(method, path, nil)
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	mine, theirs := askChanges(t, do, "", "&limit=5000"), askChanges(t, guest, "", "&limit=5000")
	if len(theirs.Titles) == 0 || len(theirs.Titles) >= len(mine.Titles) {
		t.Fatalf("the guest was sent %d titles, the owner %d", len(theirs.Titles), len(mine.Titles))
	}
	for _, x := range theirs.Titles {
		if x.Section != "1" && x.Section != "2" || x.Views != 0 || x.MyRating != 0 {
			t.Errorf("the guest was sent %+v", x)
		}
	}
	if len(theirs.Libraries) != 2 {
		t.Errorf("the guest's libraries: %v", theirs.Libraries)
	}
	if code, b := do("POST", "/api/watched/1", m{"watched": true}); code != 200 {
		t.Fatal(code, b)
	}
	if c := askChanges(t, guest, theirs.Marker); len(c.Titles) != 0 {
		t.Errorf("the owner watched something and the guest was sent %v", c.keys())
	}
	if c := askChanges(t, do, mine.Marker); !slices.Contains(c.keys(), "1") {
		t.Errorf("the owner watched something and was sent %v", c.keys())
	}
	// The owner's marker is no use to the guest for reading the owner's journal.
	if c := askChanges(t, guest, mine.Marker); len(c.Titles) != 0 && !c.Reset {
		t.Errorf("the guest, with the owner's marker, was sent %v", c.keys())
	}
	// Packed for those who can unpack it.
	r := httptest.NewRequest("GET", "/api/changes?limit=5000", nil)
	r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
	r.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	var packed changesAnswer
	if zr, err := gzip.NewReader(w.Body); err != nil || w.Header().Get("Content-Encoding") != "gzip" || json.NewDecoder(zr).Decode(&packed) != nil || len(packed.Titles) != len(theirs.Titles) {
		t.Errorf("packed: %v, %d titles of %d", err, len(packed.Titles), len(theirs.Titles))
	}
	r = httptest.NewRequest("GET", "/api/changes", nil)
	w = httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if w.Code != 401 {
		t.Errorf("signed out: %d %s", w.Code, w.Body.String())
	}
}

// A big library: how long the comparing takes, and how small "nothing" is.
func TestChangesBigLibrary(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	a, _, _, do := setup(t)
	const n = 40000
	a.st.tx(func(tx *sql.Tx) error {
		for i := range n {
			k := strconv.Itoa(700000 + i)
			tx.Exec(`INSERT INTO items(key,section,type,title,sort_title,year,summary,thumb,duration,added_at) VALUES(?,'1','movie',?,?,2000,'A summary of some length, as titles have.',?,6000000,?)`, k, "Film "+k, "Film "+k, "/library/metadata/"+k+"/thumb/1", i)
			tx.Exec(`INSERT INTO state(user_id,key,views,offset,last_viewed,rating,viewed_leaves,run) VALUES(7,?,0,0,0,0,0,0)`, k)
		}
		return nil
	})
	start := time.Now()
	marker, got := "", 0
	for {
		c := askChanges(t, do, marker, "&limit=5000")
		got += len(c.Titles)
		marker = c.Marker
		if !c.More {
			break
		}
	}
	first := time.Since(start)
	if got < n {
		t.Fatalf("%d titles sent of %d", got, n)
	}
	a.st.db.Exec(`UPDATE state SET offset=5000 WHERE user_id=7 AND key='700007'`)
	a.syncDirty()
	start = time.Now()
	c := askChanges(t, do, marker)
	if len(c.Titles) != 1 || c.Titles[0].Key != "700007" || c.Titles[0].Offset != 5000 {
		t.Fatalf("one place moved: %v", c.keys())
	}
	t.Logf("%d titles: everything in %v, one change found in %v", n, first.Round(time.Millisecond), time.Since(start).Round(time.Millisecond))
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("finding one change took %v", d)
	}
}
