package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestPlaceNew(t *testing.T) {
	series := map[string]string{"e1": "s", "e3": "s", "s": "s"}
	fresh := []card{{Key: "e2", Type: "episode", ShowKey: "s"}, {Key: "m9", Type: "movie"}}
	for at, want := range map[string]string{"": "e1,x,e3,y,e2,m9", "start": "e2,m9,e1,x,e3,y", "series": "e1,x,e3,e2,y,m9"} {
		if got := strings.Join(placeNew([]string{"e1", "x", "e3", "y"}, fresh, at, series), ","); got != want {
			t.Errorf("new at %q: %s, want %s", at, got, want)
		}
	}
	if got, _ := moveKey([]string{"a", "b", "c"}, "c", "a", false); strings.Join(got, ",") != "c,a,b" {
		t.Errorf("move: %v", got)
	}
	if got, _ := moveKey([]string{"a", "b", "c"}, "a", "c", true); strings.Join(got, ",") != "b,c,a" {
		t.Errorf("move after: %v", got)
	}
}

func TestCarryOn(t *testing.T) {
	half := film("b", 2001, 0, 50)
	half.offset = 900
	cases := []struct {
		name  string
		items []seen
		p     place
		want  string
		end   bool
	}{
		{"no place: Up next's logic", []seen{film("a", 2000, 0, 0), film("b", 2001, 0, 0)}, place{}, "a", false},
		{"the next after the place", []seen{film("a", 2000, 1, 10), film("b", 2001, 0, 0), film("c", 2002, 0, 0)}, place{Key: "a", At: 10}, "b", false},
		{"stopped halfway resumes that one", []seen{film("a", 2000, 0, 0), half}, place{Key: "b", At: 50}, "b", false},
		{"watched elsewhere is skipped", []seen{film("a", 2000, 1, 10), film("b", 2001, 1, 40), film("c", 2002, 0, 0)}, place{Key: "a", At: 10}, "c", false},
		{"started elsewhere comes first", []seen{film("a", 2000, 1, 10), film("c", 2002, 0, 0), half}, place{Key: "a", At: 10}, "b", false},
		{"the end", []seen{film("a", 2000, 0, 0), film("b", 2001, 1, 10)}, place{Key: "b", At: 10}, "none", true},
		{"start over forgets what was seen before", []seen{film("a", 2000, 1, 10), film("b", 2001, 1, 20)}, place{Since: 30}, "a", false},
		{"the place stays where a title was added before it", []seen{film("n", 2009, 0, 0), film("a", 2000, 1, 10), film("b", 2001, 0, 0)}, place{Key: "a", At: 10}, "b", false},
	}
	for _, c := range cases {
		n, end := carryOn(c.items, c.p, nil)
		if got := keyAt(afresh(c.items, c.p.Since), n); got != c.want || end != c.end {
			t.Errorf("%s: got %s end=%v, want %s end=%v", c.name, got, end, c.want, c.end)
		}
	}
}

func TestMixedSmartPlaylist(t *testing.T) {
	a, _, u, do := setup(t)
	code, b := do("POST", "/api/lists", m{"name": "Comedy night", "rules": m{"type": "mixed", "kinds": []string{"movie", "show"}, "match": "all", "rules": []m{{"field": "genre", "op": "is", "value": "Comedy"}}, "sort": "own"}})
	var r struct{ ID int64 }
	json.Unmarshal([]byte(b), &r)
	if code != 200 || r.ID == 0 {
		t.Fatalf("%d %s", code, b)
	}
	edit := fmt.Sprintf("/api/list/%d/edit", r.ID)
	ed := func(body m) {
		t.Helper()
		if code, b := do("POST", edit, body); code != 200 {
			t.Fatalf("%v: %d %s", body, code, b)
		}
	}
	var page struct {
		Cards  []card
		Out    []card
		Counts map[string]int
		Next   *card
		Place  string
		End    bool
	}
	holds := func(want, out string, watched int) {
		t.Helper()
		page.Out, page.Next = nil, nil
		_, b := do("GET", fmt.Sprintf("/api/list/%d", r.ID), nil)
		json.Unmarshal([]byte(b), &page)
		if keysOf(page.Cards) != want || keysOf(page.Out) != out || page.Counts["watched"] != watched {
			t.Errorf("holds %s, out %s, %d watched hidden; want %s, %s, %d", keysOf(page.Cards), keysOf(page.Out), page.Counts["watched"], want, out, watched)
		}
	}
	holds("1,3,5,30", "", 0)
	ed(m{"op": "move", "item": m{"key": "30"}, "next": m{"key": "1"}})
	holds("30,1,3,5", "", 0)
	ed(m{"op": "unwatched", "on": true})
	holds("1,3,5", "", 1) // Second Shift is watched
	ed(m{"op": "unwatched", "on": false})
	holds("30,1,3,5", "", 0) // back in its place
	ed(m{"op": "out", "item": m{"key": "3"}})
	holds("30,1,5", "3", 0)
	ed(m{"op": "back", "item": m{"key": "3"}})
	holds("30,1,3,5", "", 0)
	// A new match goes at the end; a rule for films only leaves series alone.
	code, b = do("POST", "/api/lists", m{"id": r.ID, "name": "Comedy night", "rules": m{"type": "mixed", "kinds": []string{"movie", "show"}, "match": "any", "sort": "own",
		"rules": []m{{"field": "genre", "op": "is", "value": "Comedy"}, {"field": "genre", "op": "is", "value": "Thriller", "kind": "movie"}}}})
	if code != 200 {
		t.Fatal(code, b)
	}
	holds("30,1,3,5,4", "", 0)

	// Carrying on: the place is kept per person, and Start over begins again.
	if page.Next == nil || page.Next.Key != "1" {
		t.Fatalf("Play starts with %v, want 1", page.Next)
	}
	a.played(u, r.ID, "1")
	holds("30,1,3,5,4", "", 0)
	if page.Next == nil || page.Next.Key != "3" || page.Place != "1" {
		t.Errorf("after 1, Play starts %v at %q, want 3", page.Next, page.Place)
	}
	a.st.db.Exec(`UPDATE state SET views=1,last_viewed=? WHERE key='3' AND user_id=?`, time.Now().Unix(), u.ID)
	holds("30,1,3,5,4", "", 0)
	if page.Next == nil || page.Next.Key != "5" {
		t.Errorf("3 was watched elsewhere: Play starts %v, want 5", page.Next)
	}
	a.played(u, r.ID, "4")
	holds("30,1,3,5,4", "", 0)
	if !page.End {
		t.Errorf("at the last title: next %v, want the end", page.Next)
	}
	ed(m{"op": "startover"})
	holds("30,1,3,5,4", "", 0)
	if page.End || page.Next == nil || page.Place != "" {
		t.Errorf("after Start over: next %v end %v", page.Next, page.End)
	}
}
