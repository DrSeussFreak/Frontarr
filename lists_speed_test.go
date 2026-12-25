package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// A library the size of the real one: 1,000 series with 40 episodes each
// (40,000 episodes), 8,000 films, 330 collections and 11 smart playlists
// of "episodes of shows called …, unwatched", like the ones on the real
// server. The lists page and opening one smart playlist must stay quick.
func TestListsAreQuick(t *testing.T) {
	a, _, u, do := setup(t)
	tx, err := a.st.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	ex := func(q string, args ...any) {
		if _, err := tx.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	ex(`INSERT OR REPLACE INTO sections(id,title,type) VALUES('90','TV Shows','show'),('91','Movies','movie')`)
	item := func(key, section, typ, title, show, showTitle string, season, episode int) {
		ex(`INSERT INTO items(key,section,type,title,sort_title,year,show_key,show_title,season,episode,added_at,thumb,art,duration,leaf_count,resolution,vcodec) VALUES(?,?,?,?,?,2000,?,?,?,?,0,'','',0,40,'','')`,
			key, section, typ, title, title, show, showTitle, season, episode)
		ex(`INSERT INTO state(user_id,key,views,"offset",last_viewed,rating,viewed_leaves) VALUES(7,?,?,0,0,0,0)`, key, episode%3/2)
	}
	names := []string{"Star Trek", "Stargate", "Get Smart", "Letterkenny", "The Boys", "Eureka"}
	for s := range 1000 {
		title := fmt.Sprintf("Series %d", s)
		if s < len(names)*4 {
			title = fmt.Sprintf("%s %d", names[s%len(names)], s)
		}
		show := fmt.Sprintf("sh%d", s)
		item(show, "90", "show", title, "", "", 0, 0)
		for e := range 40 {
			item(fmt.Sprintf("sh%de%d", s, e), "90", "episode", fmt.Sprintf("Episode %d", e), show, title, 1+e/10, 1+e%10)
		}
	}
	for f := range 8000 {
		k := fmt.Sprintf("film%d", f)
		item(k, "91", "movie", k, "", "", 0, 0)
		if f%24 == 0 {
			ex(`INSERT INTO lists(id,user_id,kind,name,source,source_key,hidden) VALUES(?,7,'collection',?,'plex',?,0)`, 20000+f/24, "Collection "+k, "c"+k)
		}
		ex(`INSERT INTO list_items(list_id,pos,key) VALUES(?,?,?)`, 20000+f/24, f%24, k)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var smartIDs []string
	for i, n := range append(names, "Star Trek", "Stargate", "Deep Space", "Next Generation", "Shoresy") {
		rules := fmt.Sprintf(`{"type":"episode","match":"all","rules":[{"field":"library","op":"is","value":"TV Shows"},{"field":"title","op":"contains","value":%q,"scope":"show"},{"field":"watched","op":"is","value":"no"}],"sort":"released"}`, n)
		var id int64
		if err := a.st.db.QueryRow(`INSERT INTO lists(user_id,kind,name,source,source_key,hidden,rules) VALUES(7,'smart',?,'own','',0,?) RETURNING id`, fmt.Sprintf("Smart %d", i), rules).Scan(&id); err != nil {
			t.Fatal(err)
		}
		smartIDs = append(smartIDs, fmt.Sprint(id))
	}
	_ = u
	timed := func(path string, most time.Duration) string {
		start := time.Now()
		code, b := do("GET", path, nil)
		took := time.Since(start)
		if code != 200 {
			t.Fatalf("%s: %d %s", path, code, b[:min(len(b), 200)])
		}
		t.Logf("%s: %v", path, took.Round(time.Millisecond))
		if took > most {
			t.Errorf("%s took %v (most %v)", path, took, most)
		}
		return b
	}
	b := timed("/api/lists", time.Second)
	if !strings.Contains(b, `"Smart 0"`) || !strings.Contains(b, "Collection film0") {
		t.Fatal("lists missing")
	}
	timed("/api/lists", 50*time.Millisecond) // kept ready
	// A change to a list shows on the next look, kept answer or not.
	if code, b := do("POST", "/api/lists/new", map[string]any{"name": "Fresh one", "kind": "fixed", "keys": []string{"film1"}}); code != 200 {
		t.Fatalf("new list: %d %s", code, b)
	}
	if !strings.Contains(timed("/api/lists", time.Second), `"Fresh one"`) {
		t.Error("a new list didn't show at once")
	}
	timed("/api/list/"+smartIDs[0], time.Second)
	for _, p := range []string{"/api/home", "/api/home", "/api/upnext", "/api/search?q=star", "/api/search?q=episode", "/api/items?section=91&type=movie&sort=title", "/api/items?section=90&type=show&sort=title", "/api/title/sh3", "/api/title/film7"} {
		timed(p, 2*time.Second)
	}
	// A smart playlist finds the right episodes: 4 Star Trek series, 40
	// episodes each, 7 in 10 unwatched.
	_, one := do("GET", "/api/list/"+smartIDs[0], nil)
	if !strings.Contains(one, `"total":112`) {
		t.Errorf("the Star Trek list should hold 112 episodes")
	}
}

// After a restart, Home shows Plex's last Continue watching at once instead of
// waiting for Plex or showing a short row.
func TestContinueKeptOverRestart(t *testing.T) {
	a, _, u, _ := setup(t)
	if _, _, ok := a.plexContinue(context.Background(), u, false); !ok {
		t.Fatal("no first answer")
	}
	for i := 0; a.st.kv(fmt.Sprintf("continue:%d", u.ID)) == "" && i < 100; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	before, _, _ := a.plexContinue(context.Background(), u, false)
	a.continues.Delete(u.ID) // as after a restart
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Plex hasn't answered yet
	keys, at, ok := a.plexContinue(ctx, u, false)
	if !ok || at == 0 || len(keys) != len(before) {
		t.Fatalf("after a restart: ok=%v at=%d %d keys, want %d", ok, at, len(keys), len(before))
	}
}

// Copying from Plex again with nothing new changes no list, so the lists
// page kept ready stays ready.
func TestCopyLeavesListsAlone(t *testing.T) {
	a, _, u, _ := setup(t)
	before := a.st.listGen()
	if err := a.copier.copy(context.Background(), u, true); err != nil {
		t.Fatal(err)
	}
	if after := a.st.listGen(); after != before {
		t.Errorf("a copy with nothing new changed the lists %d times", after-before)
	}
}
