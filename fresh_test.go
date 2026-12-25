package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Refresh Frontarr reads Plex again and asks BackTrackarr; it never asks Plex to scan.
func TestRefreshFrontarr(t *testing.T) {
	a, f, u, do := setup(t)
	var mu sync.Mutex
	var plexCalls, btCalls []string
	f.mu.Lock()
	f.extra = func(w http.ResponseWriter, r *http.Request) bool {
		mu.Lock()
		plexCalls = append(plexCalls, r.Method+" "+r.URL.Path)
		mu.Unlock()
		return false
	}
	f.mu.Unlock()
	answer := 202 // what BackTrackarr says to the ask
	left := 1     // asks it still answers "running" to
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path != "/api/frontarr/refresh" {
			json.NewEncoder(w).Encode(m{})
			return
		}
		btCalls = append(btCalls, r.Method+" "+r.Header.Get("Authorization")+" "+r.Header.Get("X-Frontarr-Person"))
		jobs := []m{{"name": "archive ← plex", "state": "running"}, {"name": "archive ← sonarr/radarr", "state": "queued"}}
		switch {
		case r.Method == "GET":
			running := left > 0
			left--
			json.NewEncoder(w).Encode(m{"running": running, "finished_at": 0, "jobs": jobs})
		case answer == 202:
			w.WriteHeader(202)
			json.NewEncoder(w).Encode(m{"started": true, "running": true, "finished_at": 0, "jobs": jobs})
		case answer == 200:
			json.NewEncoder(w).Encode(m{"started": false, "running": true, "finished_at": 0, "jobs": jobs})
		case answer == 409:
			w.WriteHeader(409)
			json.NewEncoder(w).Encode(m{"error": "Neither Plex nor an app is connected here."})
		default:
			http.NotFound(w, r)
		}
	}))
	defer bt.Close()
	type state struct {
		Running                bool
		Finished               int64
		Titles, Added, Removed int
		Error                  string
		Backtrackarr           *freshBT
	}
	read := func() (s state) {
		var out struct{ State state }
		_, b := do("GET", "/api/fresh", nil)
		json.Unmarshal([]byte(b), &out)
		return out.State
	}
	run := func() state {
		t.Helper()
		if code, b := do("POST", "/api/fresh", nil); code != 200 || !strings.Contains(b, `"running":true`) {
			t.Fatal("start:", code, b)
		}
		for i := 0; i < 1000; i++ {
			if s := read(); !s.Running {
				return s
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("the refresh never ended")
		return state{}
	}
	if s := read(); s.Running || s.Finished != 0 {
		t.Fatal("nothing has run yet:", s)
	}

	// Not paired: Frontarr's own part, and nothing about BackTrackarr.
	a.continues.Store(u.ID, &plexRow{})
	f.mu.Lock()
	f.items = append(f.items, m{"ratingKey": "4711", "type": "movie", "guid": "plex://movie/4711", "title": "Just Arrived", "year": 2024, "duration": 6000000, "addedAt": time.Now().Unix(), "updatedAt": time.Now().Unix(), "librarySectionID": "1"})
	f.mu.Unlock()
	s := run()
	if s.Error != "" || s.Backtrackarr != nil || s.Added != 1 || s.Removed != 0 || s.Titles == 0 || s.Finished == 0 {
		t.Fatalf("on its own: %+v", s)
	}
	var title string
	a.st.db.QueryRow(`SELECT title FROM items WHERE key='4711'`).Scan(&title)
	if _, kept := a.continues.Load(u.ID); title != "Just Arrived" || kept {
		t.Fatal("the copy has the new title and the kept answer is gone:", title, kept)
	}
	mu.Lock()
	for _, c := range plexCalls {
		if !strings.HasPrefix(c, "GET ") || strings.Contains(c, "/refresh") || strings.Contains(c, "/analyze") {
			t.Fatal("Plex was asked to do something:", c)
		}
	}
	if len(plexCalls) == 0 {
		t.Fatal("Plex was read")
	}
	mu.Unlock()

	// Paired: BackTrackarr is asked once, and then how far it is until it's done.
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	s = run()
	if s.Backtrackarr == nil || s.Backtrackarr.State != "running" || s.Backtrackarr.Already || len(s.Backtrackarr.Jobs) != 2 || s.Added != 0 {
		t.Fatalf("BackTrackarr started: %+v %+v", s, s.Backtrackarr)
	}
	if again := read(); again.Backtrackarr.State != "running" {
		t.Fatalf("asked again too soon: %+v", again.Backtrackarr)
	}
	freshRuns.Lock()
	a.freshOf(u).btAsked = time.Time{} // as if four seconds had passed
	freshRuns.Unlock()
	if x := read(); x.Backtrackarr.State != "running" {
		t.Fatalf("still reading: %+v", x.Backtrackarr)
	}
	freshRuns.Lock()
	a.freshOf(u).btAsked = time.Time{}
	freshRuns.Unlock()
	if x := read(); x.Backtrackarr.State != "done" || x.Backtrackarr.Finished == 0 {
		t.Fatalf("done: %+v", x.Backtrackarr)
	}
	read()
	mu.Lock()
	if got := strings.Join(btCalls, ", "); got != "POST Bearer k owner, GET Bearer k owner, GET Bearer k owner" {
		t.Fatal("one ask, then only as long as it runs:", got)
	}
	btCalls = nil
	answer = 200
	mu.Unlock()

	// It was refreshing by itself already: fine.
	if s = run(); s.Backtrackarr == nil || s.Backtrackarr.State != "running" || !s.Backtrackarr.Already {
		t.Fatalf("already refreshing: %+v", s.Backtrackarr)
	}
	// Nothing connected there, and an older BackTrackarr: Frontarr's own refresh still ends well, with a line.
	mu.Lock()
	answer = 409
	mu.Unlock()
	if s = run(); s.Error != "" || s.Backtrackarr == nil || s.Backtrackarr.State != "failed" || !strings.Contains(s.Backtrackarr.Message, "Neither Plex") {
		t.Fatalf("409: %+v %+v", s, s.Backtrackarr)
	}
	mu.Lock()
	answer = 404
	mu.Unlock()
	if s = run(); s.Error != "" || s.Backtrackarr == nil || s.Backtrackarr.State != "old" || s.Backtrackarr.Message != "BackTrackarr couldn’t be refreshed: update it." {
		t.Fatalf("404: %+v %+v", s, s.Backtrackarr)
	}
	// Someone who isn't the owner refreshes their own copy; BackTrackarr isn't asked.
	mu.Lock()
	btCalls = nil
	mu.Unlock()
	guest := asUser(t, a, 8)
	guest("POST", "/api/fresh", nil)
	for i := 0; i < 1000; i++ {
		if _, b := guest("GET", "/api/fresh", nil); strings.Contains(b, `"running":false`) {
			if strings.Contains(b, "backtrackarr") {
				t.Fatal("a guest's refresh says nothing of BackTrackarr:", b)
			}
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(btCalls) != 0 {
		t.Fatal("BackTrackarr was asked for a guest:", btCalls)
	}
}
