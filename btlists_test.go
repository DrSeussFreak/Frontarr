package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// BackTrackarr's watchlist and lists are copied here, changes made here reach
// it once each, and a change made while it was off is sent when it's back.
func TestBackTrackarrLists(t *testing.T) {
	a, _, _, ask := setup(t)
	var key, tmdb, title string
	a.st.db.QueryRow(`SELECT key,tmdb,title FROM items WHERE type='movie' AND tmdb<>'' LIMIT 1`).Scan(&key, &tmdb, &title)
	var key2 string
	a.st.db.QueryRow(`SELECT key FROM items WHERE type='movie' AND key<>? LIMIT 1`, key).Scan(&key2)
	if key == "" || key2 == "" {
		t.Fatal("the test library needs two movies")
	}
	n, _ := strconv.Atoi(tmdb)
	var mu sync.Mutex
	off := false
	var events []btEvent
	lists := map[int64][]btItem{0: {{Kind: "movie", Title: "Elsewhere", Year: 1999}, {Kind: "movie", Title: "x", TMDB: n}}, 4: {}}
	names := map[int64]string{4: "Weekend"}
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if off {
			w.WriteHeader(503)
			return
		}
		switch {
		case r.URL.Path == "/api/frontarr/lists" && r.Method == "GET":
			out := []map[string]any{}
			for _, id := range []int64{0, 4, 5} {
				if items, ok := lists[id]; ok {
					out = append(out, map[string]any{"id": id, "name": names[id], "items": items})
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"lists": out})
		case r.URL.Path == "/api/frontarr/lists" && r.Method == "POST":
			lists[5], names[5] = []btItem{}, "Made here"
			json.NewEncoder(w).Encode(map[string]int64{"id": 5})
		case strings.HasPrefix(r.URL.Path, "/api/frontarr/lists/"):
			id, _ := strconv.ParseInt(strings.Split(r.URL.Path, "/")[4], 10, 64)
			var e btEvent
			json.NewDecoder(r.Body).Decode(&e)
			if e.At == 0 || e.At > time.Now().Unix() {
				t.Error("no time on", e)
			}
			events = append(events, e)
			kept := []btItem{}
			for _, x := range lists[id] {
				if !sameTitle(x, e.btItem) {
					kept = append(kept, x)
				}
			}
			if e.Op == "add" {
				kept = append(kept, e.btItem)
			}
			lists[id] = kept
			json.NewEncoder(w).Encode(map[string]bool{"ok": true})
		}
	}))
	defer bt.Close()
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	ctx := context.Background()
	if err := a.btListsSync(ctx); err != nil {
		t.Fatal(err)
	}
	ls, _ := a.st.userLists(7, "source='backtrackarr'")
	if len(ls) != 2 {
		t.Fatalf("lists copied: %d", len(ls))
	}
	var wl, wk int64
	a.st.db.QueryRow(`SELECT id FROM lists WHERE source='backtrackarr' AND source_key='0' AND kind='watchlist'`).Scan(&wl)
	a.st.db.QueryRow(`SELECT id FROM lists WHERE source='backtrackarr' AND source_key='4'`).Scan(&wk)
	if _, b := ask("GET", "/api/list/"+strconv.FormatInt(wl, 10), nil); !strings.Contains(b, `"key":"`+key+`"`) || !strings.Contains(b, "Elsewhere") {
		t.Fatal("watchlist copy:", b)
	}
	edit := func(id int64, body map[string]any) (int, string) {
		return ask("POST", "/api/list/"+strconv.FormatInt(id, 10)+"/edit", body)
	}
	wait := func(want int) {
		for i := 0; i < 50; i++ {
			mu.Lock()
			got := len(events)
			mu.Unlock()
			if got >= want {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("events: want %d", want)
	}
	if c, b := edit(wk, map[string]any{"op": "add", "keys": []string{key2}}); c != 200 || !strings.Contains(b, `"added":1`) {
		t.Fatal(c, b)
	}
	wait(1)
	if c, b := edit(wk, map[string]any{"op": "add", "keys": []string{key2}}); c != 200 || !strings.Contains(b, `"already":1`) {
		t.Fatal("added twice:", c, b)
	}
	if c, _ := edit(wk, map[string]any{"op": "move", "item": map[string]any{"key": key2}}); c != 400 {
		t.Error("moved in a list BackTrackarr keeps in order")
	}
	// BackTrackarr is off: the change shows here and waits.
	mu.Lock()
	off = true
	mu.Unlock()
	if c, b := edit(wl, map[string]any{"op": "drop", "title": "Elsewhere", "year": 1999}); c != 200 {
		t.Fatal(c, b)
	}
	time.Sleep(100 * time.Millisecond)
	if err := a.btListsSync(ctx); err == nil {
		t.Error("off, but read")
	}
	var waiting int
	a.st.db.QueryRow(`SELECT count(*) FROM bt_outbox`).Scan(&waiting)
	if _, b := ask("GET", "/api/list/"+strconv.FormatInt(wl, 10), nil); waiting != 1 || strings.Contains(b, "Elsewhere") {
		t.Fatal("waiting change:", waiting, b)
	}
	mu.Lock()
	off = false
	mu.Unlock()
	if err := a.btListsSync(ctx); err != nil {
		t.Fatal(err)
	}
	a.st.db.QueryRow(`SELECT count(*) FROM bt_outbox`).Scan(&waiting)
	mu.Lock()
	if waiting != 0 || len(events) != 2 || events[1].Op != "remove" || events[1].Title != "Elsewhere" || len(lists[0]) != 1 {
		t.Fatal("catching up:", waiting, events, lists[0])
	}
	mu.Unlock()
	// A list made here is made there; one deleted there goes here.
	if c, b := ask("POST", "/api/lists/new", map[string]any{"name": "Made here", "kind": "collection", "keys": []string{key}, "where": "backtrackarr"}); c != 200 {
		t.Fatal(c, b)
	}
	wait(3)
	mu.Lock()
	delete(lists, 4)
	mu.Unlock()
	if err := a.btListsSync(ctx); err != nil {
		t.Fatal(err)
	}
	if ls, _ = a.st.userLists(7, "source='backtrackarr'"); len(ls) != 2 || ls[0].Name == "Weekend" && ls[1].Name == "Weekend" {
		t.Fatal("after deleting there:", len(ls))
	}
	if c, _ := ask("POST", "/api/list/"+strconv.FormatInt(wl, 10)+"/edit", map[string]any{"op": "add", "keys": []string{a.anyShowEpisode()}}); c != 400 {
		t.Error("an episode went onto BackTrackarr's watchlist")
	}
}

func (a *app) anyShowEpisode() (k string) {
	a.st.db.QueryRow(`SELECT key FROM items WHERE type='episode' LIMIT 1`).Scan(&k)
	return
}
