package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Downloads are reported to BackTrackarr, named by who has them and with
// each title's library; who sees and removes what is BackTrackarr's answer,
// asked for the person looking; someone stopped there can't download here.
func TestDownloadsThroughBackTrackarr(t *testing.T) {
	a, _, _, do := setup(t)
	// Not paired: the app is told nothing to remove, and downloads go on.
	if code, b := do("POST", "/api/offline/sync", m{"device": m{"id": "dev-1", "name": "Pixel", "app": "android"}, "full": true, "items": []m{}}); code != 200 || !strings.Contains(b, `"tracked":false`) {
		t.Fatal("not paired:", code, b)
	}
	a.st.db.Exec(`INSERT INTO items(key,type,title,show_key,show_title,guid,section) VALUES('71','show','Show','','','g-s','4'),('72','episode','Pilot','71','Show','g-e',''),('73','movie','Film','','','g-m','2')`)
	plexGave(a, 8) // Plex shares everything with the guest

	var mu sync.Mutex
	var got []string // viewer method path body
	stopped := false
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer k" || r.Header.Get("X-Frontarr-Person") != "" {
			w.WriteHeader(401)
			return
		}
		var body bytes.Buffer
		body.ReadFrom(r.Body)
		got = append(got, r.Header.Get("X-Frontarr-Viewer")+" "+r.Method+" "+r.URL.RequestURI()+" "+strings.TrimSpace(body.String()))
		switch r.URL.Path {
		case "/api/offline/sync":
			json.NewEncoder(w).Encode(m{"remove": []string{"73"}, "allowed": !stopped})
		case "/api/offline/allowed":
			json.NewEncoder(w).Encode(m{"allowed": !stopped})
		case "/api/offline":
			json.NewEncoder(w).Encode(m{"everyone": r.Header.Get("X-Frontarr-Viewer") == "owner", "items": []m{{"id": 1, "key": "73", "title": "Film"}, {"id": 2, "key": "72", "title": "Pilot"}}})
		case "/api/offline/remove":
			if r.Header.Get("X-Frontarr-Viewer") != "owner" && strings.Contains(body.String(), `"all"`) {
				w.WriteHeader(404)
				w.Write([]byte(`{"error":"That download isn't there any more."}`))
				return
			}
			json.NewEncoder(w).Encode(m{"ok": true, "count": 2})
		case "/api/offline/stop":
			stopped = true
			json.NewEncoder(w).Encode(m{"ok": true, "allowed": false})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(bt.Close)
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	last := func() string {
		mu.Lock()
		defer mu.Unlock()
		if len(got) == 0 {
			return ""
		}
		return got[len(got)-1]
	}

	// The guest's phone reports: as the guest, with each title's library
	// (an episode's is its show's), and is told what to delete.
	guest := asUser(t, a, 8)
	code, b := guest("POST", "/api/offline/sync", m{"device": m{"id": "dev-1", "name": "Pixel", "app": "android"}, "full": true,
		"items": []m{{"key": "72", "title": "Show · S1E1", "size": 10, "status": "done"}, {"key": "73", "title": "Film", "status": "downloading", "converted": true}}})
	if code != 200 || !strings.Contains(b, `"remove":["73"]`) || !strings.Contains(b, `"tracked":true`) {
		t.Fatal("sync:", code, b)
	}
	l := last()
	if !strings.HasPrefix(l, " POST /api/offline/sync ") || !strings.Contains(l, `"person":"Guest"`) || !strings.Contains(l, `"owner":false`) ||
		!strings.Contains(l, `"key":"72","title":"Show · S1E1","section":"4"`) || !strings.Contains(l, `"key":"73","title":"Film","section":"2"`) {
		t.Fatal("sent:", l)
	}
	if code, _ := guest("POST", "/api/offline/sync", m{"device": m{"id": "dev-1"}, "items": []m{{"key": "../x", "status": "done"}}}); code != 400 {
		t.Error("a made-up key went through:", code)
	}

	// Looking: the guest by name, the owner as the owner.
	if code, b := guest("GET", "/api/offline?q=film&person=x&other=1", nil); code != 200 || !strings.Contains(b, `"everyone":false`) || last() != "Guest GET /api/offline?person=x&q=film " {
		t.Fatal("guest's list:", code, b, last())
	}
	if code, b := do("GET", "/api/offline", nil); code != 200 || !strings.Contains(b, `"everyone":true`) || last() != "owner GET /api/offline " {
		t.Fatal("owner's list:", code, b, last())
	}
	// A library BackTrackarr hides from the guest doesn't show, even here.
	us, _ := a.st.users()
	for _, u := range us {
		if u.ID == 8 {
			a.keepHidden(u, []string{"2"})
		}
	}
	if _, b := guest("GET", "/api/offline", nil); strings.Contains(b, `"Film"`) || !strings.Contains(b, `"Pilot"`) {
		t.Error("a hidden library's download shown:", b)
	}

	// Removing passes BackTrackarr's own words back.
	if code, b := guest("POST", "/api/offline/remove", m{"all": true}); code != 404 || !strings.Contains(b, "isn't there any more") {
		t.Fatal("guest remove:", code, b)
	}
	if code, _ := do("POST", "/api/offline/remove", m{"person": "Guest"}); code != 200 || last() != `owner POST /api/offline/remove {"person":"Guest"}` {
		t.Fatal("owner remove:", code, last())
	}
	if code, _ := do("POST", "/api/offline/delete", m{"all": true}); code != 400 {
		t.Error("a made-up action went through:", code)
	}

	// Stopped: the guest's next download is refused before Plex is asked.
	if code, _ := do("POST", "/api/offline/stop", m{"person": "Guest", "stop": true}); code != 200 {
		t.Fatal("stop:", code)
	}
	code, b = guest("POST", "/api/download/72", m{"session": "0123456789abcdef0123"})
	if code != 403 || !strings.Contains(b, "Downloads are turned off for you") {
		t.Fatal("a stopped person downloaded:", code, b)
	}
	if !strings.Contains(last(), "/api/offline/allowed?person=Guest") {
		t.Fatal("asked:", last())
	}
	// The owner always may.
	if code, b := do("POST", "/api/download/73", m{"session": "0123456789abcdef0123"}); strings.Contains(b, "turned off") {
		t.Fatal("the owner was stopped:", code, b)
	}
}
