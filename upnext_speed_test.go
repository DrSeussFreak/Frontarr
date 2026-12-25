package main

import (
	"fmt"
	"testing"
	"time"
)

// A big library: 400 series (120 episodes each), 3,000 films in 300
// collections, most of it watched long ago, and 500 titles half-watched.
func TestUpNextIsQuick(t *testing.T) {
	a, _, u, _ := setup(t)
	now := time.Now()
	tx, err := a.st.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	do := func(q string, args ...any) {
		if _, err := tx.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	item := func(key, typ, show string, season, episode, year int) {
		do(`INSERT INTO items(key,section,type,title,sort_title,year,show_key,season,episode,added_at,thumb,art,show_title,duration,leaf_count,resolution,vcodec) VALUES(?,'1',?,?,?,?,?,?,?,?,'','','',0,0,'','')`, key, typ, key, key, year, show, season, episode, now.AddDate(-2, 0, 0).Unix())
	}
	seen := func(key string, views, offset int, at time.Time) {
		do(`INSERT INTO state(user_id,key,views,"offset",last_viewed,rating,viewed_leaves) VALUES(7,?,?,?,?,0,0)`, key, views, offset, at.Unix())
	}
	for s := range 400 {
		show := fmt.Sprintf("s%d", s)
		item(show, "show", "", 0, 0, 2000)
		for e := range 120 {
			k := fmt.Sprintf("s%de%d", s, e)
			item(k, "episode", show, 1+e/20, 1+e%20, 2000)
			if e < 100 {
				off := 0
				if e == 50 {
					off = 5000 // left half-watched, and moved on since
				}
				seen(k, 1, off, now.AddDate(0, 0, -s*3).Add(time.Duration(e-200)*time.Minute))
			} else {
				seen(k, 0, 0, time.Unix(0, 0))
			}
		}
	}
	for f := range 3000 {
		k := fmt.Sprintf("f%d", f)
		item(k, "movie", "", 0, 0, 1990+f%10)
		seen(k, f%2, (f%30)/29*5000, now.AddDate(0, 0, -f/10))
		if f%10 == 0 {
			do(`INSERT INTO lists(id,user_id,kind,name,source,source_key,hidden) VALUES(?,7,'collection',?,'plex',?,0)`, 10000+f/10, k, "c"+k)
		}
		do(`INSERT INTO list_items(list_id,pos,key) VALUES(?,?,?)`, 10000+f/10, f%10, k)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	cs, err := a.upNext(u, now, nil)
	took := time.Since(start)
	if err != nil || len(cs) == 0 {
		t.Fatal(err, len(cs))
	}
	t.Logf("%d titles in %v", len(cs), took.Round(time.Millisecond))
	if took > 2*time.Second {
		t.Errorf("Up next took %v: Home waits for it", took)
	}
}
