package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// Explore comes from BackTrackarr, asked as the person looking. Frontarr
// adds where a title is in that person's own libraries: a title in a library
// hidden from someone stays in the list but never says it is here. Posters
// only ever come from the services' own picture servers. A film finished in
// Frontarr is reported to BackTrackarr once, and not at all when the owner
// turned that off.
func TestExploreAndSentWatches(t *testing.T) {
	a, _, _, owner := setup(t)
	var mu sync.Mutex
	var got []string // person method path body
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		who := r.Header.Get("X-Frontarr-Person")
		var body bytes.Buffer
		body.ReadFrom(r.Body)
		got = append(got, who+" "+r.Method+" "+r.URL.RequestURI()+" "+strings.TrimSpace(body.String()))
		switch r.URL.Path {
		case "/api/me":
			if who == "owner" || who == "" {
				json.NewEncoder(w).Encode(m{"user": "admin", "admin": true})
			} else {
				json.NewEncoder(w).Encode(m{"user": "guest", "can": []string{"library"}, "hidden_libraries": []string{"2"}})
			}
		case "/api/explore/sources":
			json.NewEncoder(w).Encode(m{"sources": []m{{"id": "tmdb", "label": "TMDB", "ready": true}}, "seerr": true})
		case "/api/explore":
			if r.URL.Query().Get("kind") == "show" {
				json.NewEncoder(w).Encode(m{"items": []m{{"source": "tmdb", "kind": "show", "title": "Lanternfish", "year": 2020}}})
				return
			}
			json.NewEncoder(w).Encode(m{"more": true, "items": []m{
				{"source": "tmdb", "kind": "movie", "title": "In the library", "tmdb": 1, "poster": "https://image.tmdb.org/t/p/w342/a.jpg", "on_watchlist": true},
				{"source": "tmdb", "kind": "movie", "title": "Not here", "tmdb": 99999, "poster": "https://evil.example/a.jpg"},
				{"source": "tmdb", "kind": "movie", "title": "Local", "tmdb": 99998, "poster": "http://127.0.0.1/a.jpg"}}})
		case "/api/explore/scores":
			json.NewEncoder(w).Encode(m{"scores": []m{{"source": "imdb", "label": "IMDb", "value": "8.7"}}})
		case "/api/explore/request":
			if who != "owner" {
				w.WriteHeader(403)
				return
			}
			json.NewEncoder(w).Encode(m{"ok": true, "message": "Requested."})
		case "/api/explore/watchlist":
			json.NewEncoder(w).Encode(m{"ok": true, "changed": true})
		case "/api/frontarr/lists":
			json.NewEncoder(w).Encode(m{"lists": []m{}})
		case "/api/sync/status":
			json.NewEncoder(w).Encode(m{"services": []m{{"name": "trakt", "label": "Trakt", "connected": true}}, "mine_sent": who == "owner"})
		case "/api/sync/trakt/retry":
			json.NewEncoder(w).Encode(m{"ok": true, "retrying": 2})
		case "/api/frontarr/watched":
			json.NewEncoder(w).Encode(m{"ok": true, "result": "recorded"})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(bt.Close)
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	asked := func(part string) (n int, last string) {
		mu.Lock()
		defer mu.Unlock()
		for _, g := range got {
			if strings.Contains(g, part) {
				n, last = n+1, g
			}
		}
		return
	}
	type title struct {
		Title    string `json:"title"`
		Poster   string `json:"poster"`
		LibKey   string `json:"lib_key"`
		OnWL     bool   `json:"on_watchlist"`
		LibThumb string `json:"lib_thumb"`
	}
	list := func(do func(string, string, any) (int, string), q string) []title {
		t.Helper()
		code, b := do("GET", "/api/explore?"+q, nil)
		var out struct {
			Items []title
			More  bool
		}
		if code != 200 || json.Unmarshal([]byte(b), &out) != nil {
			t.Fatal("explore:", q, code, b)
		}
		return out.Items
	}

	if code, b := owner("GET", "/api/explore/sources", nil); code != 200 || !strings.Contains(b, `"TMDB"`) {
		t.Fatal("sources:", code, b)
	}
	films := list(owner, "source=tmdb&list=trending&kind=movie")
	if len(films) != 3 || films[0].LibKey != "1" || !films[0].OnWL || films[1].LibKey != "" {
		t.Fatalf("films: %+v", films)
	}
	if want := "/api/explore/img?u=" + url.QueryEscape("https://image.tmdb.org/t/p/w342/a.jpg"); films[0].Poster != want || films[1].Poster != "" || films[2].Poster != "" {
		t.Fatalf("posters: %+v", films)
	}
	if code, _ := owner("GET", "/api/explore?source=tmdb&list=trending&kind=album", nil); code != 400 {
		t.Error("a made-up kind went through:", code)
	}
	for _, u := range []string{"https://evil.example/a.jpg", "http://image.tmdb.org/a.jpg", "https://user@image.tmdb.org/a.jpg", "https://127.0.0.1/a.jpg", "file:///etc/passwd", ""} {
		if code, _ := owner("GET", "/api/explore/img?u="+url.QueryEscape(u), nil); code != 404 {
			t.Errorf("a picture from %q was fetched: %d", u, code)
		}
	}
	r := httptest.NewRequest("GET", "/api/explore/img?u="+url.QueryEscape("https://image.tmdb.org/t/p/w342/a.jpg"), nil)
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if w.Code != 401 {
		t.Error("a picture without signing in:", w.Code)
	}

	// A show in "Series" (library 2): the owner is told it is here; the
	// guest, from whom that library is hidden, sees it as any other title.
	a.st.setKV("sections:8", a.st.kv("sections:7"))
	guest := asUser(t, a, 8)
	if s := list(owner, "source=tmdb&list=trending&kind=show"); len(s) != 1 || s[0].LibKey != "20" {
		t.Fatalf("the owner's shows: %+v", s)
	}
	s := list(guest, "source=tmdb&list=trending&kind=show")
	if len(s) != 1 || s[0].Title != "Lanternfish" || s[0].LibKey != "" || s[0].LibThumb != "" {
		t.Fatalf("the guest's shows: %+v", s)
	}
	if _, last := asked("GET /api/explore?"); !strings.HasPrefix(last, "Guest ") {
		t.Fatal("asked as:", last)
	}

	// Scores for a library title go by its ids; asking, and the watchlist.
	if code, b := owner("GET", "/api/explore/scores?key=1", nil); code != 200 || !strings.Contains(b, "8.7") {
		t.Fatal("scores:", code, b)
	}
	if _, last := asked("/api/explore/scores"); !strings.Contains(last, "kind=movie") || !strings.Contains(last, "tmdb=1") {
		t.Fatal("scores asked with:", last)
	}
	if code, b := owner("POST", "/api/explore/request", m{"kind": "movie", "title": "Not here", "tmdb": 99999}); code != 200 || !strings.Contains(b, "Requested") {
		t.Fatal("request:", code, b)
	}
	if code, _ := guest("POST", "/api/explore/request", m{"kind": "movie", "title": "Not here", "tmdb": 99999}); code != 403 {
		t.Error("the guest's request should be BackTrackarr's to refuse:", code)
	}
	if code, _ := owner("POST", "/api/explore/request", m{"kind": "album", "title": "x"}); code != 400 {
		t.Error("a made-up kind was asked for:", code)
	}
	if code, _ := owner("POST", "/api/explore/watchlist", m{"op": "add", "kind": "movie", "title": "Not here", "year": 2024, "tmdb": 99999}); code != 200 {
		t.Fatal("watchlist:", code)
	}
	if _, last := asked("POST /api/explore/watchlist"); !strings.HasPrefix(last, "owner ") || !strings.Contains(last, `"op":"add"`) || !strings.Contains(last, `"tmdb":99999`) {
		t.Fatal("watchlist sent as:", last)
	}
	if code, _ := owner("POST", "/api/explore/watchlist", m{"op": "wipe", "kind": "movie", "title": "x"}); code != 400 {
		t.Error("a made-up watchlist change went through:", code)
	}

	// Where watches go.
	if code, b := owner("GET", "/api/watches", nil); code != 200 || !strings.Contains(b, `"Trakt"`) || !strings.Contains(b, `"direct":true`) || !strings.Contains(b, `"reported"`) {
		t.Fatal("watches:", code, b)
	}
	if code, b := guest("GET", "/api/watches", nil); code != 200 || strings.Contains(b, `"reported"`) || !strings.Contains(b, `"mine_sent":false`) {
		t.Fatal("the guest's watches:", code, b)
	}
	if code, _ := guest("POST", "/api/watches", m{"direct": false}); code != 403 {
		t.Error("the guest changed the owner's choice:", code)
	}
	if code, b := owner("POST", "/api/watches/trakt/retry", nil); code != 200 || !strings.Contains(b, `"retrying":2`) {
		t.Fatal("retry:", code, b)
	}
	if code, _ := owner("POST", "/api/watches/..%2Fme/retry", nil); code == 200 {
		t.Error("a made-up service name went through")
	}

	// A film played to the end: BackTrackarr is told once, with what it
	// needs to match the play Plex reports.
	wait := func(want int) string {
		t.Helper()
		for i := 0; i < 100; i++ {
			if n, last := asked("POST /api/frontarr/watched"); n >= want {
				return last
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("BackTrackarr wasn't told %d times", want)
		return ""
	}
	sess := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	owner("POST", "/api/progress", m{"key": "1", "session": sess, "state": "playing", "time": 3000000, "duration": 6000000})
	if n, _ := asked("POST /api/frontarr/watched"); n != 0 {
		t.Fatal("half a film was reported")
	}
	owner("POST", "/api/progress", m{"key": "1", "session": sess, "state": "playing", "time": 5700000, "duration": 6000000})
	told := wait(1)
	var sent btkWatched
	if json.Unmarshal([]byte(told[strings.Index(told, "{"):]), &sent) != nil || sent.Person != "owner" || sent.Kind != "movie" || sent.Title == "" ||
		sent.IDs["tmdb"] != float64(1) || sent.SectionID != "1" || sent.Progress != 95 {
		t.Fatalf("told: %s", told)
	}
	if strings.HasPrefix(told, "owner ") || strings.HasPrefix(told, "Owner ") {
		t.Fatal("the report must go with the pairing key alone, naming the person in its body:", told)
	}
	for i := 0; i < 50; i++ { // let the answer land
		watchesTally.Lock()
		done := watchesTally.Recorded > 0
		watchesTally.Unlock()
		if done {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	owner("POST", "/api/progress", m{"key": "1", "session": sess, "state": "stopped", "time": 5900000, "duration": 6000000})
	time.Sleep(150 * time.Millisecond)
	if n, _ := asked("POST /api/frontarr/watched"); n != 1 {
		t.Fatal("one play was reported", n, "times")
	}

	// Turned off: nothing is reported.
	if code, _ := owner("POST", "/api/watches", m{"direct": false}); code != 200 {
		t.Fatal("turning it off:", code)
	}
	owner("POST", "/api/progress", m{"key": "3", "session": "bbbbbbbb-bbbb-cccc-dddd-eeeeeeeeeeee", "state": "stopped", "time": 5900000, "duration": 6000000})
	time.Sleep(150 * time.Millisecond)
	if n, _ := asked("POST /api/frontarr/watched"); n != 1 {
		t.Fatal("a play was reported with reporting off")
	}
}

// Every script the page loads carries its version, so none is kept old.
func TestEveryScriptHasAVersion(t *testing.T) {
	static, _ := fs.Sub(webFiles, "web")
	for _, part := range strings.Split(string(versionedIndex(static)), `<script src="`)[1:] {
		if name := part[:strings.Index(part, `"`)]; !strings.Contains(name, ".js?v=") {
			t.Error(name, "has no version")
		}
	}
}
