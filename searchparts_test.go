package main

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"
)

// The search goes through the titles in parts side by side. What it finds,
// and in which order, is what one plain query over everything gives, for
// each person their own.
func TestSearchInPartsFindsTheSame(t *testing.T) {
	a, _, u, _ := setup(t)
	const plain = `SELECT i.key FROM items i JOIN state s ON s.key=i.key AND s.user_id=?1 WHERE i.type IN('movie','show','episode','artist','album','track') AND
 (i.title LIKE ?2 ESCAPE '\' OR (i.type IN('movie','show') AND i.key IN(SELECT t.key FROM tags t WHERE t.kind IN('actor','director') AND t.value LIKE ?3 ESCAPE '\')))
 ORDER BY i.title LIKE ?3 ESCAPE '\' DESC, i.type IN('episode','track'), i.sort_title, i.key`
	words := strings.Fields("the The Stone garden Hill harbour house Piano park moon Älv éclair 100% under_score zebra 7 a night")
	types := []string{"movie", "show", "season", "episode", "artist", "album", "track", "track", "episode"}
	r := rand.New(rand.NewSource(3))
	tx, err := a.st.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := range 4000 {
		title := words[r.Intn(len(words))] + " " + words[r.Intn(len(words))]
		var sorted any = strings.TrimPrefix(title, "The ")
		if i%97 == 0 {
			sorted = nil
		}
		k := fmt.Sprint("sp", i)
		if _, err := tx.Exec(`INSERT INTO items(key,section,type,title,sort_title) VALUES(?,'1',?,?,?)`, k, types[r.Intn(len(types))], title, sorted); err != nil {
			t.Fatal(err)
		}
		if i%3 > 0 {
			tx.Exec(`INSERT INTO state(user_id,key,views) VALUES(?,?,0)`, u.ID, k)
		}
		if i%3 < 2 {
			tx.Exec(`INSERT INTO state(user_id,key,views) VALUES(99,?,0)`, k)
		}
		if i%50 == 0 {
			tx.Exec(`INSERT INTO tags(key,kind,value) VALUES(?,'actor','Stone Harper')`, k)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for _, who := range []int64{u.ID, 99, 12345} {
		for _, q := range []string{"the", "st", "stone", "h", "p", "a", "100%", "_", "7", "älv", "É", "night", "nothing like it"} {
			e := likeEscape(q)
			want, err := a.st.keys(plain, who, "%"+e+"%", e+"%")
			if err != nil {
				t.Fatal(err)
			}
			got, err := a.st.searchKeys(who, q)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, want) {
				t.Errorf("person %d, %q: %d found in parts, %d by the plain query, or in another order", who, q, len(got), len(want))
			}
			if who == 12345 && len(got) > 0 {
				t.Errorf("%q finds titles for someone who has none", q)
			}
		}
	}
}

// Your year is read a quarter at a time: a play on the first or last second
// of a quarter is counted once, and one outside the year isn't.
func TestYearQuartersMeet(t *testing.T) {
	a, _, _, do := setup(t)
	year := time.Now().Year() - 1
	n := 0
	play := func(at time.Time) {
		n++
		a.st.db.Exec(`INSERT INTO plays VALUES(?,1,'m1','movie','Film A','',0,0,?)`, fmt.Sprint("q", n), at.Unix())
	}
	for q := range 5 {
		at := time.Date(year, time.Month(1+3*q), 1, 0, 0, 0, 0, time.Local)
		play(at)
		play(at.Add(-time.Second))
	}
	_, b := do("GET", fmt.Sprint("/api/year?year=", year), nil)
	if !strings.Contains(b, `"movies":8,`) || !strings.Contains(b, `"months":[1,0,1,1,0,1,1,0,1,1,0,1]`) {
		t.Fatal(b)
	}
}
