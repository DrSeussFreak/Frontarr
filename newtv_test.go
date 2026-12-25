package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// "New TV" on Home: the shows that got an episode most lately, one card each.
func TestNewTV(t *testing.T) {
	a, _, u, do := setup(t)
	a.st.db.Exec(`DELETE FROM items WHERE type IN ('show','season','episode')`)
	show := func(key, section, title string) {
		a.st.db.Exec(`INSERT INTO items(key,section,type,title,sort_title,leaf_count) VALUES(?,?,'show',?,?,0)`, key, section, title, title)
	}
	ep := func(key, showKey, section string, season, episode int, title string, added int64) {
		a.st.db.Exec(`INSERT INTO items(key,section,type,title,show_key,season,episode,added_at) VALUES(?,?,'episode',?,?,?,?,?)`, key, section, title, showKey, season, episode, added)
	}
	show("s1", "2", "Harbour Street")
	show("s2", "2", "The Long Field")
	show("s3", "9", "Kept Apart")
	for i := 1; i <= 12; i++ { // many new episodes of one show: still one card
		ep("s1e"+string(rune('a'+i)), "s1", "2", 1, i, "Part", int64(1000+i))
	}
	ep("s2e1", "s2", "2", 3, 4, "The Sorting Shed", 5000) // a show with one episode, the newest of all
	ep("s3e1", "s3", "9", 1, 1, "Pilot", 9000)
	// Plex gave all of these to the owner. A show it did not give them is in
	// the copy for somebody else, and is never in their row or counted.
	a.st.db.Exec(`INSERT INTO state(user_id,key,views,offset,run) SELECT 7,key,0,0,0 FROM items WHERE type IN ('show','episode')`)
	show("s4", "2", "Not For Everyone")
	ep("s4e1", "s4", "2", 1, 1, "Grown-ups Only", 99000)
	// Of a show that is theirs, an episode that is not theirs is not named.
	ep("s2e2", "s2", "2", 3, 5, "Held Back", 6000)
	row := func(hid ...string) (keys, notes []string, total int) {
		cs, n, err := a.newTV(u, hid)(60, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cs {
			if c.Type != "show" {
				t.Fatal("each card is the show:", c)
			}
			keys, notes = append(keys, c.Key), append(notes, c.Note)
		}
		return keys, notes, n
	}
	keys, notes, n := row("9")
	if !slices.Equal(keys, []string{"s2", "s1"}) || n != 2 {
		t.Fatal("two shows, the newest first, one card each, none from the hidden library:", keys, n)
	}
	if !slices.Equal(notes, []string{"S3 E4 · The Sorting Shed", "S1 E12 · Part"}) {
		t.Fatal("each says its newest episode:", notes)
	}
	if keys, _, n := row(); !slices.Equal(keys, []string{"s3", "s2", "s1"}) || n != 3 {
		t.Fatal("with nothing hidden:", keys, n)
	}
	// A later part of the row starts where the first stopped.
	if cs, n, _ := a.newTV(u, nil)(1, 1); len(cs) != 1 || cs[0].Key != "s2" || n != 3 {
		t.Fatal("the second card alone:", cs, n)
	}
	// Someone who arranged Home before this row existed gets it after New movies, once; moved, it stays moved.
	a.st.setKV("prefs:7", `{"home":{"order":["New movies","Continue watching"]}}`)
	do("GET", "/api/home", nil)
	if v := a.st.kv("prefs:7"); v != `{"home":{"order":["New movies","New TV","Continue watching","Up next"]}}` {
		t.Fatal("placed in a saved order:", v)
	}
	a.st.setKV("prefs:7", `{"home":{"order":["New TV","New movies"]}}`)
	do("GET", "/api/home", nil)
	if v := a.st.kv("prefs:7"); !strings.HasPrefix(v, `{"home":{"order":["New TV","New movies"`) {
		t.Fatal("left where it was put:", v)
	}
	a.st.setKV("prefs:7", `{}`)
	// On Home it comes right after New movies.
	var h struct {
		Rows []struct {
			Title string
			Cards []card
		}
	}
	_, b := do("GET", "/api/home", nil)
	json.Unmarshal([]byte(b), &h)
	at := slices.IndexFunc(h.Rows, func(r struct {
		Title string
		Cards []card
	}) bool {
		return r.Title == "New TV"
	})
	if at < 1 || h.Rows[at-1].Title != "New movies" || len(h.Rows[at].Cards) != 3 || h.Rows[at].Cards[0].Note != "S1 E1 · Pilot" {
		t.Fatal("New TV sits after New movies on Home:", b)
	}
}
