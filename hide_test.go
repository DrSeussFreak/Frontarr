package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// A library BackTrackarr hides from someone never shows for them: no answer
// of the API mentions its titles, and opening one is refused. The owner
// still sees everything.
func TestHiddenLibraryNeverAppears(t *testing.T) {
	a, _, _, owner := setup(t)
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Frontarr-Person") == "owner" {
			json.NewEncoder(w).Encode(m{"user": "admin", "admin": true})
			return
		}
		switch r.URL.Path {
		case "/api/me":
			json.NewEncoder(w).Encode(m{"user": "guest", "can": []string{"requests"}, "hidden_libraries": []string{"2"}})
		case "/api/requests":
			json.NewEncoder(w).Encode(m{"items": []m{}})
		case "/api/backtrackarr/recs", "/api/recs":
			json.NewEncoder(w).Encode(m{"items": []m{}})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(bt.Close)
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	// The guest has everything the owner has, but "Series" (library 2) is hidden.
	if _, err := a.st.db.Exec(`CREATE TEMP TABLE st8 AS SELECT * FROM state WHERE user_id=7; UPDATE st8 SET user_id=8; INSERT INTO state SELECT * FROM st8`); err != nil {
		t.Fatal(err)
	}
	a.st.db.Exec(`UPDATE state SET "offset"=60000,last_viewed=strftime('%s','now') WHERE key IN ('2011','1')`)
	a.st.setKV("sections:8", a.st.kv("sections:7"))
	guest := asUser(t, a, 8)

	hidden := regexp.MustCompile(`(?i)Lanternfish|Second Shift|"Series"|#/library/2"|"(key|showKey|parentKey)":"(20|30|20\d|30\d|20\d\d|30\d\d)"|/library/metadata/(20|30|20\d|30\d|20\d\d|30\d\d)/`)
	if _, b := owner("GET", "/api/search?q=Lantern", nil); !strings.Contains(b, "Lanternfish") {
		t.Fatal("the owner should find the show; the test would prove nothing:", b)
	}
	if _, b := guest("GET", "/api/search?q=Harbour", nil); !strings.Contains(b, "Harbour Lights") {
		t.Fatal("the guest should still find films:", b)
	}
	gets := []string{"/api/me", "/api/home", "/api/search?q=Lantern", "/api/search?q=Chapter", "/api/search?q=a", "/api/ask?q=shows",
		"/api/items?type=show&section=1", "/api/items?type=episode&section=1", "/api/items?type=movie&section=1", "/api/lists", "/api/lists?kind=collection",
		"/api/lists/play?kind=fixed", "/api/smart/values?field=library", "/api/smart/values?field=genre", "/api/notifications?since=0", "/api/year",
		"/api/folders", "/api/checkup", "/api/backtrackarr/recs?kind=show", "/api/center", "/api/requests", "/api/copy", "/api/people", "/api/title/1", "/api/more/1",
		"/api/photos?section=8", "/api/guide", "/api/recordings", "/api/bedtime", "/api/servers", "/api/activity"}
	seen := 0
	for _, p := range gets {
		code, b := guest("GET", p, nil)
		if code >= 500 {
			continue
		}
		seen++
		if m := hidden.FindString(b); m != "" {
			t.Errorf("GET %s (%d) mentions %q: %.300s", p, code, m, b)
		}
	}
	if seen < 20 {
		t.Fatalf("only %d answers checked", seen)
	}
	smart := m{"type": "episode", "match": "all", "rules": []m{}, "sort": "title"}
	if code, b := guest("POST", "/api/smart/preview", smart); code < 500 && hidden.MatchString(b) {
		t.Errorf("smart preview: %.300s", b)
	}
	// Opening anything in it is refused.
	for _, p := range []string{"/api/title/20", "/api/title/2011", "/api/title/201", "/api/more/30", "/api/items?type=show&section=2", "/api/photos?key=20",
		"/img?p=/library/metadata/20/thumb/1", "/stream/video/:/transcode/universal/start.m3u8?path=%2Flibrary%2Fmetadata%2F2011", "/api/subtitles/2011"} {
		if code, b := guest("GET", p, nil); code != 403 {
			t.Errorf("GET %s: %d %.200s", p, code, b)
		}
	}
	for _, p := range []string{"/api/play/2011", "/api/download/2011", "/api/watched/20", "/api/rate/20"} {
		if code, _ := guest("POST", p, m{}); code != 403 {
			t.Errorf("POST %s: %d", p, code)
		}
	}
	// The owner still opens it.
	if code, b := owner("GET", "/api/title/20", nil); code != 200 || !strings.Contains(b, "Lanternfish") {
		t.Errorf("owner: %d %.200s", code, b)
	}
}
