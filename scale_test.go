package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// scaleLibrary fills the copy with n titles in the mix of a real library: 5%
// films, then shows, seasons and episodes, and artists, albums and songs, with
// descriptions, people and genres, two people's states, and five years of plays.
func scaleLibrary(t *testing.T, a *app, n int) {
	t.Helper()
	words := strings.Fields("the The stone garden river star lost winter a night house dance of sun dune part love song man woman last first road city king queen blue red harbour moon piano")
	r := rand.New(rand.NewPCG(5, 6))
	about := strings.Repeat("Words about the title, as long as they usually are. ", 7)
	tx, err := a.st.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	prep := func(q string) func(args ...any) {
		s, err := tx.Prepare(q)
		if err != nil {
			t.Fatal(err)
		}
		return func(args ...any) {
			if _, err := s.Exec(args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	item := prep(`INSERT INTO items(key,section,type,guid,title,sort_title,year,summary,studio,content_rating,rating,duration,added_at,released,thumb,art,show_key,show_title,season,episode,leaf_count,resolution,vcodec,size,parent_key)
 VALUES(?,?,?,?,?,?,?,?,'Studio','PG',7,?,?,'2001-02-03',?,'',?,?,?,?,?,'1080','h264',4000000000,?)`)
	state := prep(`INSERT INTO state(user_id,key,views,offset,last_viewed,rating,viewed_leaves) VALUES(?,?,?,0,?,0,0)`)
	tagged := prep(`INSERT OR IGNORE INTO tags(key,kind,value) VALUES(?,?,?)`)
	play := prep(`INSERT INTO plays(history_key,account,key,type,title,show_title,season,episode,viewed_at) VALUES(?,?,?,?,?,?,1,1,?)`)
	now := time.Now().Unix()
	made, plays := 0, 0
	add := func(sec, typ, show, showTitle, parent string, season, ep, leaves int) string {
		k := strconv.Itoa(50_000_000 + made)
		made++
		title := ""
		for range 1 + r.IntN(4) {
			title += words[r.IntN(len(words))] + " "
		}
		title += strconv.Itoa(r.IntN(999))
		text := about
		if typ == "track" || typ == "season" {
			text = ""
		}
		item(k, sec, typ, "plex://"+typ+"/"+k, title, strings.TrimPrefix(title, "The "), 1950+r.IntN(75), text, 2400000, now-int64(r.IntN(2000))*86400, "/library/metadata/"+k+"/thumb/1", show, showTitle, season, ep, leaves, parent)
		seen := r.IntN(4) / 3
		state(7, k, seen, int64(seen)*(now-int64(r.IntN(1500))*86400))
		state(99, k, 0, 0)
		if typ == "movie" || typ == "show" || typ == "artist" {
			tagged(k, "genre", "Genre "+strconv.Itoa(r.IntN(30)))
			if typ != "artist" {
				for range 12 {
					tagged(k, "actor", words[r.IntN(len(words))]+" Person "+strconv.Itoa(r.IntN(n/20+10)))
				}
			}
		}
		if (typ == "movie" || typ == "episode" || typ == "track") && seen == 1 {
			plays++
			play("scale"+strconv.Itoa(plays), 1, k, typ, title, showTitle, now-int64(r.IntN(1800*86400)))
		}
		return k
	}
	for made < n {
		for range 5 {
			add("91", "movie", "", "", "", 0, 0, 0)
		}
		show := add("93", "show", "", "", "", 0, 0, 40)
		for s := 1; s <= 2; s++ {
			season := add("93", "season", show, "Show "+show, show, s, 0, 20)
			for e := 1; e <= 20; e++ {
				add("93", "episode", show, "Show "+show, season, s, e, 0)
			}
		}
		artist := add("92", "artist", "", "", "", 0, 0, 0)
		for range 4 {
			album := add("92", "album", artist, "Artist "+artist, artist, 0, 0, 12)
			for e := 1; e <= 12; e++ {
				add("92", "track", artist, "Artist "+artist, album, 0, e, 0)
			}
		}
	}
	for _, x := range []string{`('91','Big films','movie')`, `('92','Big music','artist')`, `('93','Big series','show')`} {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO sections(id,title,type) VALUES` + x); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(`INSERT INTO lists(id,user_id,kind,name,source,source_key,hidden,rules) VALUES(30002,7,'smart','Unseen','own','',0,'{"type":"movie","match":"all","rules":[{"field":"title","op":"contains","value":"star"}],"sort":"title"}')`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	a.st.setKV("sections:7", `[{"id":"91","title":"Big films","type":"movie","kind":"movie"},{"id":"92","title":"Big music","type":"artist","kind":"artist"},{"id":"93","title":"Big series","type":"show","kind":"show"}]`)
	t.Logf("%d titles, %d plays", made, plays)
}

// TestScale times the main pages on a very large made-up library:
//
//	FRONTARR_SCALE=250000 GOMAXPROCS=1 go test -run 'TestScale$' -v -timeout 30m
//
// GOMAXPROCS=1 stands for the one core of the published Docker files.
func TestScale(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("FRONTARR_SCALE"))
	if n == 0 {
		t.Skip("only on request")
	}
	a, _, _, do := setup(t)
	start := time.Now()
	scaleLibrary(t, a, n)
	var pages, size int64
	a.st.db.QueryRow(`PRAGMA page_count`).Scan(&pages)
	a.st.db.QueryRow(`PRAGMA page_size`).Scan(&size)
	t.Logf("made in %v, %d MB on disk, %d core(s)", time.Since(start).Round(time.Second), pages*size>>20, runtime.GOMAXPROCS(0))
	peak := func() int64 {
		var u syscall.Rusage
		syscall.Getrusage(syscall.RUSAGE_SELF, &u)
		if runtime.GOOS == "darwin" {
			return int64(u.Maxrss) >> 20
		}
		return int64(u.Maxrss) >> 10
	}
	year := time.Now().Year() - 1
	paths := []string{"/api/home", "/api/items?type=movie&section=91&sort=title&whole=1&marks=1", "/api/items?type=show&section=93&sort=title&whole=1&marks=1", "/api/items?type=artist&section=92&sort=title&whole=1",
		"/api/search?q=dune+part&whole=1", "/api/search?q=the&whole=1", "/api/search?q=a&whole=1", "/api/search?q=zzzz&whole=1", "/api/title/50000000", "/api/lists", "/api/list/30002?whole=1", fmt.Sprint("/api/year?year=", year)}
	if more := os.Getenv("FRONTARR_SCALE_PAGES"); more != "" {
		paths = append(paths, strings.Fields(more)...)
	}
	for _, p := range paths {
		var took []time.Duration
		code, body := 0, ""
		for range 3 {
			s := time.Now()
			code, body = do("GET", p, nil)
			took = append(took, time.Since(s))
		}
		first := took[0]
		slices.Sort(took)
		t.Logf("%-62s %d first %6d ms, then %6d ms, %5d KB, peak %d MB", p, code, first.Milliseconds(), took[0].Milliseconds(), len(body)>>10, peak())
	}
}
