package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

type wholeAnswer struct {
	View  string
	Total int
	Cards []card
	Keys  []string
}

// bigLibrary adds a film library with n made-up titles, a music library of
// the same size, a playlist holding every film and a smart list of them all.
func bigLibrary(t *testing.T, a *app, n int) (playlist, smartList int64) {
	t.Helper()
	tx, err := a.st.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	ex := func(q string, args ...any) {
		if _, err := tx.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	ex(`INSERT OR REPLACE INTO sections(id,title,type) VALUES('91','Big films','movie'),('92','Big music','artist')`)
	ex(`INSERT INTO lists(id,user_id,kind,name,source,source_key,hidden) VALUES(30001,7,'fixed','Everything','own','',0)`)
	ex(`INSERT INTO lists(id,user_id,kind,name,source,source_key,hidden,rules) VALUES(30002,7,'smart','All big films','own','',0,'{"type":"movie","match":"all","rules":[{"field":"title","op":"contains","value":"made-up"}],"sort":"title","unwatched":true}')`)
	film, _ := tx.Prepare(`INSERT INTO items(key,section,type,title,sort_title,year,show_key,show_title,season,episode,added_at,thumb,art,duration,leaf_count,resolution,vcodec) VALUES(?,?,?,?,?,?,'','',0,0,?,?,'',5400000,0,'','')`)
	state, _ := tx.Prepare(`INSERT INTO state(user_id,key,views,"offset",last_viewed,rating,viewed_leaves) VALUES(7,?,?,0,0,0,0)`)
	in, _ := tx.Prepare(`INSERT INTO list_items(list_id,pos,key,type) VALUES(30001,?,?,'movie')`)
	r := rand.New(rand.NewPCG(1, 2))
	for i := range n {
		for _, x := range []struct{ sec, typ, base string }{{"91", "movie", "6"}, {"92", "artist", "7"}} {
			k := fmt.Sprintf("%s%06d", x.base, i)
			title := fmt.Sprintf("%c%c made-up %d", 'A'+rune(r.IntN(26)), 'a'+rune(r.IntN(26)), i)
			if _, err := film.Exec(k, x.sec, x.typ, title, title, 1950+i%75, i, "/library/metadata/"+k+"/thumb/1"); err != nil {
				t.Fatal(err)
			}
			if _, err := state.Exec(k, i%5/4); err != nil {
				t.Fatal(err)
			}
			if x.typ == "movie" {
				if _, err := in.Exec(i, k); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	a.st.setKV("sections:7", `[{"id":"1","title":"Films","type":"movie","kind":"movie"},{"id":"91","title":"Big films","type":"movie","kind":"movie"},{"id":"92","title":"Big music","type":"artist","kind":"artist"}]`)
	return 30001, 30002
}

// A list is told whole, its parts fit together, and what's hidden isn't counted.
func TestWholeLists(t *testing.T) {
	a, _, _, do := setup(t)
	get := func(path string) (int, wholeAnswer) {
		t.Helper()
		code, b := do("GET", path, nil)
		var w wholeAnswer
		json.Unmarshal([]byte(b), &w)
		return code, w
	}
	bigLibrary(t, a, 730)
	for _, path := range []string{"/api/items?type=movie&section=91&sort=title&whole=1&marks=1", "/api/search?q=made-up&whole=1", "/api/list/30001?whole=1", "/api/list/30002?whole=1", "/api/ask?q=films&whole=1"} {
		code, w := get(path)
		if code != 200 || w.View == "" || len(w.Cards) != min(wholeFirst, w.Total) {
			t.Fatal(path, code, w.Total, len(w.Cards))
		}
		var all []string
		for off := 0; off < w.Total; off += 100 {
			code, p := get(fmt.Sprintf("/api/whole/%s?offset=%d&limit=100", w.View, off))
			if code != 200 || p.Total != w.Total || len(p.Cards) != min(100, w.Total-off) {
				t.Fatal(path, off, code, p.Total, len(p.Cards))
			}
			for _, c := range p.Cards {
				all = append(all, c.Key)
			}
		}
		if s := slices.Compact(slices.Sorted(slices.Values(all))); len(s) != w.Total {
			t.Error(path, "a title twice or missing", len(s), w.Total)
		}
	}
	_, w := get("/api/items?type=movie&section=91&sort=title&whole=1")
	if w.Total != 730 {
		t.Error("every film", w.Total)
	}
	if _, w := get("/api/list/30002?whole=1"); w.Total != 584 { // a fifth is watched
		t.Error("only unwatched ones", w.Total)
	}
	_, keys := do("GET", "/api/whole/"+w.View+"/keys?from=700&to=9999", nil)
	if strings.Count(keys, `"key"`) != 30 || !strings.Contains(keys, `"type":"movie"`) {
		t.Error("the last keys", keys)
	}
	// The lists page counts a list with an order or switch of its own whole too.
	if _, b := do("GET", "/api/lists", nil); !strings.Contains(b, `"count":584`) {
		t.Error("the whole count on the lists page")
	}
	// The same title twice in a playlist: which one it is comes with it.
	a.st.db.Exec(`INSERT INTO list_items(list_id,pos,key,type) SELECT 30001,9000,key,type FROM list_items WHERE list_id=30001 AND pos=3`)
	if _, w := get("/api/list/30001?whole=1"); w.Total != 731 {
		t.Error("twice counts twice", w.Total)
	} else if _, p := get("/api/whole/" + w.View + "?offset=730&limit=1"); len(p.Cards) != 1 || p.Cards[0].Nth != 1 {
		t.Error("the second one", p.Cards)
	}
	// Something gone, somebody else, or a list never heard of: ask again.
	guest := asUser(t, a, 8)
	if code, _ := guest("GET", "/api/whole/"+w.View+"?offset=0", nil); code != 410 {
		t.Error("another person's list", code)
	}
	a.st.db.Exec(`DELETE FROM items WHERE key=?`, w.Cards[5].Key)
	if code, _ := get("/api/whole/" + w.View + "?offset=0&limit=100"); code != 410 {
		t.Error("a title is gone", code)
	}
	if code, _ := get("/api/whole/" + w.View + "?offset=200&limit=100"); code != 200 {
		t.Error("the rest still fits", code)
	}
	if code, _ := get("/api/whole/nonsense"); code != 410 {
		t.Error("unknown list", code)
	}
	// Photos come the same way, with every year there is.
	if _, b := do("GET", "/api/photos?section=8&flat=1&whole=1&year=1999", nil); !strings.Contains(b, `"view"`) || strings.Contains(b, `"years":[]`) {
		t.Error("photos", b)
	}
}

// Titles in a hidden library aren't in the length of anything.
func TestWholeListsHideTheLength(t *testing.T) {
	a, _, _, _ := setup(t)
	bigLibrary(t, a, 300)
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(m{"user": "guest", "hidden_libraries": []string{"91"}})
	}))
	t.Cleanup(bt.Close)
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	a.st.db.Exec(`CREATE TEMP TABLE st8 AS SELECT * FROM state WHERE user_id=7; UPDATE st8 SET user_id=8; INSERT INTO state SELECT * FROM st8`)
	a.st.db.Exec(`UPDATE lists SET user_id=8 WHERE id IN (30001,30002)`)
	a.st.db.Exec(`INSERT INTO list_items(list_id,pos,key,type) VALUES(30001,-1,'1','movie')`)
	a.st.setKV("sections:8", a.st.kv("sections:7"))
	a.st.setKV("homelists:8", `[30001]`)
	guest := asUser(t, a, 8)
	total := func(path string) int {
		_, b := guest("GET", path, nil)
		w := wholeAnswer{Total: -1}
		json.Unmarshal([]byte(b), &w)
		return w.Total
	}
	if n := total("/api/search?q=made-up&whole=1"); n != 300 { // the music, not the films
		t.Error("search", n)
	}
	if n := total("/api/list/30001?whole=1"); n != 1 {
		t.Error("playlist", n)
	}
	if n := total("/api/list/30002?whole=1"); n != 0 {
		t.Error("smart list", n)
	}
	if _, b := guest("GET", "/api/lists", nil); !strings.Contains(b, `"count":1,`) || !strings.Contains(b, `"count":0,`) {
		t.Error("counts on the lists page", b)
	}
	_, b := guest("GET", "/api/home", nil)
	if strings.Contains(b, `"total":305`) || strings.Contains(b, `"total":301`) {
		t.Error("lengths of Home's rows", b)
	}
}

// 50,000 titles: opening a list and jumping anywhere in it stay quick.
func TestWholeListsAreQuick(t *testing.T) {
	a, _, _, do := setup(t)
	const n = 50_000
	bigLibrary(t, a, n)
	limit := func(d time.Duration) time.Duration { return d * 6 } // a busy build machine
	for path, most := range map[string]time.Duration{
		"/api/items?type=movie&section=91&sort=title&whole=1&marks=1": 500 * time.Millisecond,
		"/api/items?type=artist&section=92&sort=title&whole=1":        400 * time.Millisecond,
		"/api/search?q=made-up&whole=1":                               700 * time.Millisecond,
		"/api/list/30001?whole=1":                                     900 * time.Millisecond,
		"/api/list/30002?whole=1":                                     1200 * time.Millisecond,
	} {
		start := time.Now()
		_, b := do("GET", path, nil)
		open := time.Since(start)
		var w wholeAnswer
		json.Unmarshal([]byte(b), &w)
		if w.Total < 40_000 {
			t.Fatal(path, w.Total)
		}
		var parts []time.Duration
		for i := range 200 {
			s := time.Now()
			if code, _ := do("GET", fmt.Sprintf("/api/whole/%s?offset=%d&limit=100", w.View, i*7919%w.Total), nil); code != 200 {
				t.Fatal(path, code)
			}
			parts = append(parts, time.Since(s))
		}
		slices.Sort(parts)
		t.Logf("%-62s %d titles: opened in %v (%d KB), a part anywhere in %v, slowest of 200 %v", path, w.Total, open.Round(time.Millisecond), len(b)/1024, parts[100].Round(10*time.Microsecond), parts[199].Round(10*time.Microsecond))
		if open > limit(most) || parts[190] > limit(20*time.Millisecond) {
			t.Error("too slow:", path, open, parts[190])
		}
	}
}
