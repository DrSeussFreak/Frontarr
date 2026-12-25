package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Several copies of an app, each used in full, with the keys left in
// BackTrackarr: every call goes through it, to the copy it names.
func TestArrFullThroughBackTrackarr(t *testing.T) {
	a, _, _, do := setup(t)
	var key, tmdb string
	a.st.db.QueryRow(`SELECT key,tmdb FROM items WHERE type='movie' AND tmdb<>'' LIMIT 1`).Scan(&key, &tmdb)
	if key == "" {
		t.Fatal("no film to test with")
	}
	var mu sync.Mutex
	var seen []string
	var saved []m
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(401)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/api/arr/shared" {
			if r.Method == "POST" {
				var in m
				json.Unmarshal(body, &in)
				saved = append(saved, in)
				io.WriteString(w, `{"ok":true,"changed":true}`)
				return
			}
			if r.URL.Query().Get("keys") != "0" {
				t.Error("the keys were asked for")
			}
			json.NewEncoder(w).Encode(m{"proxy": true, "apps": []m{
				{"kind": "radarr", "name": "radarr", "url": "http://r1", "slot": "RADARR"},
				{"kind": "radarr", "name": "radarr 4k", "url": "http://r2", "slot": "RADARR_2"},
				{"kind": "bazarr", "name": "bazarr", "url": "http://b1", "slot": "BAZARR"}}})
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, "/api/frontarr/arr/")
		if !ok {
			w.WriteHeader(404)
			return
		}
		slot, path, _ := strings.Cut(rest, "/")
		seen = append(seen, r.Method+" "+slot+" /"+path+"?"+r.URL.RawQuery+" "+string(body))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case path == "qualityprofile":
			io.WriteString(w, `[{"id":1,"name":"HD"},{"id":6,"name":"Ultra-HD"}]`)
		case path == "rootfolder":
			io.WriteString(w, `[{"id":1,"path":"/movies4k"}]`)
		case path == "movie" && slot == "RADARR" && r.URL.Query().Get("tmdbId") == tmdb:
			io.WriteString(w, `[{"id":4,"title":"A film","tmdbId":`+tmdb+`,"monitored":true,"qualityProfileId":1,"hasFile":true,"movieFile":{"size":2147483648,"quality":{"quality":{"name":"Bluray-1080p"}}}}]`)
		case path == "movie":
			io.WriteString(w, `[]`)
		case path == "movie/4" && r.Method == "GET":
			io.WriteString(w, `{"id":4,"title":"A film","monitored":true,"qualityProfileId":1,"kept":"yes"}`)
		case path == "movie/4", path == "command", path == "queue/9":
			io.WriteString(w, `{}`)
		case path == "release" && r.Method == "GET":
			io.WriteString(w, `[{"guid":"g1","indexerId":2,"title":"A.Film.2160p","indexer":"Idx","size":1073741824,"age":3,"quality":{"quality":{"name":"WEBDL-2160p"}},"rejected":true,"rejections":["Not wanted in profile"]},{"guid":"g2","indexerId":2,"title":"A.Film.1080p","rejected":false,"rejections":[]}]`)
		case path == "release":
			io.WriteString(w, `{}`)
		case path == "queue" && slot == "RADARR_2":
			io.WriteString(w, `{"totalRecords":1,"records":[{"id":9,"title":"B.Film.2160p","status":"downloading","size":100,"sizeleft":25,"timeleft":"00:10:00","movie":{"title":"B film","year":2024,"tmdbId":1}}]}`)
		case path == "queue":
			io.WriteString(w, `{"totalRecords":0,"records":[]}`)
		case path == "movies" && r.Method == "GET":
			io.WriteString(w, `{"data":[{"title":"The Quiet Tram","radarrId":4,"missing_subtitles":[{"name":"English","code2":"en","code3":"eng","forced":false,"hi":false}],"subtitles":[{"name":"Dutch","code2":"nl"}]}]}`)
		case path == "providers/movies":
			w.WriteHeader(500)
			io.WriteString(w, `"Movie file not found. Path mapping issue?"`)
		case path == "movies/subtitles":
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
			io.WriteString(w, `{"message":"NotFound"}`)
		}
	}))
	defer bt.Close()
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	a.st.setKV("arrs_given", "1")
	arrShare.forget()
	t.Cleanup(arrShare.forget)
	last := func() string { mu.Lock(); defer mu.Unlock(); return seen[len(seen)-1] }

	_, b := do("GET", "/api/arr/apps", nil)
	if !strings.Contains(b, `"name":"radarr-2"`) || !strings.Contains(b, `"title":"Radarr 4k"`) || !strings.Contains(b, `"name":"radarr","kind":"radarr","title":"Radarr","canAdd":true,"queue":true,"default":true`) {
		t.Fatal(b)
	}
	// The title's page: in the first Radarr, not in the second, one subtitle missing.
	code, b := do("GET", "/api/arr/title/"+key, nil)
	var ti struct {
		Kind, Term string
		Apps       []arrIn
		Subs       []arrSubInfo
	}
	json.Unmarshal([]byte(b), &ti)
	if code != 200 || len(ti.Apps) != 2 || !ti.Apps[0].Have || ti.Apps[0].ID != 4 || ti.Apps[1].Have || len(ti.Apps[1].Folders) != 1 || ti.Term != "tmdb:"+tmdb {
		t.Fatal(code, b)
	}
	if strings.Join(ti.Apps[0].Facts, ",") != "Bluray-1080p,2.0 GB" || len(ti.Subs) != 1 || ti.Subs[0].Kind != "movie" || len(ti.Subs[0].Missing) != 1 || ti.Subs[0].Missing[0]["code"] != "en" {
		t.Fatal(b)
	}
	// Monitoring keeps the rest of the record.
	if code, b := do("POST", "/api/arr/do", m{"app": "radarr", "do": "monitor", "id": 4, "on": false}); code != 200 || !strings.Contains(last(), `PUT RADARR /movie/4`) || !strings.Contains(last(), `"monitored":false`) || !strings.Contains(last(), `"kept":"yes"`) {
		t.Fatal(code, b, last())
	}
	if do("POST", "/api/arr/do", m{"app": "radarr", "do": "profile", "id": 4, "profile": 6}); !strings.Contains(last(), `"qualityProfileId":6`) {
		t.Fatal(last())
	}
	if do("POST", "/api/arr/do", m{"app": "radarr", "do": "search", "id": 4}); !strings.Contains(last(), `POST RADARR /command? {"movieIds":[4],"name":"MoviesSearch"}`) {
		t.Fatal(last())
	}
	if do("POST", "/api/arr/do", m{"app": "radarr", "do": "delete", "id": 4, "files": true}); !strings.Contains(last(), `DELETE RADARR /movie/4?deleteFiles=true`) {
		t.Fatal(last())
	}
	// By hand: the ones the app would take come first.
	if _, b := do("GET", "/api/arr/releases?app=radarr&id=4", nil); strings.Index(b, `"guid":"g2"`) > strings.Index(b, `"guid":"g1"`) || !strings.Contains(b, "Not wanted in profile") || !strings.Contains(b, `"size":"1.0 GB"`) {
		t.Fatal(b)
	}
	if do("POST", "/api/arr/grab", m{"app": "radarr", "guid": "g1", "indexerId": 2}); !strings.Contains(last(), `POST RADARR /release? {"guid":"g1","indexerId":2}`) {
		t.Fatal(last())
	}
	// The queue of every copy together, or of one; and taking one out.
	if _, b := do("GET", "/api/arr/list/queue", nil); !strings.Contains(b, `"app":"radarr-2"`) || !strings.Contains(b, `"done":0.75`) || !strings.Contains(b, `"title":"B film"`) {
		t.Fatal(b)
	}
	if _, b := do("GET", "/api/arr/list/queue?app=radarr", nil); strings.Contains(b, "B film") {
		t.Fatal(b)
	}
	if do("POST", "/api/arr/queue/remove", m{"app": "radarr-2", "id": 9, "blocklist": true}); !strings.Contains(last(), `DELETE RADARR_2 /queue/9?blocklist=true&removeFromClient=true`) {
		t.Fatal(last())
	}
	// Subtitles through Bazarr. What it says is wrong is passed on, with a code no proxy replaces.
	if code, b := do("GET", "/api/arr/subs/find?app=bazarr&kind=movie&id=4", nil); code != 424 || !strings.Contains(b, "Bazarr: Movie file not found") {
		t.Fatal(code, b)
	}
	if code, b := do("POST", "/api/arr/subs", m{"app": "bazarr", "kind": "movie", "id": 4, "lang": "en"}); code != 200 || !strings.Contains(last(), `PATCH BAZARR /movies/subtitles?forced=false&hi=false&language=en&radarrid=4`) {
		t.Fatal(code, b, last())
	}
	// Where a new title goes: chosen per app and per library.
	var sec string
	a.st.db.QueryRow(`SELECT section FROM items WHERE key=?`, key).Scan(&sec)
	do("POST", "/api/arr/prefs", m{"def": m{"radarr": "radarr-2"}, "order": []string{"radarr-2", "radarr"}})
	if _, b := do("GET", "/api/arr/apps", nil); strings.Index(b, `"radarr-2"`) > strings.Index(b, `"name":"radarr"`) || !strings.Contains(b, `"name":"radarr-2","kind":"radarr","title":"Radarr 4k","canAdd":true,"queue":true,"default":true`) {
		t.Fatal(b)
	}
	do("POST", "/api/arr/prefs", m{"lib": m{sec: "radarr"}})
	_, b = do("GET", "/api/arr/title/"+key, nil)
	ti.Apps = nil
	json.Unmarshal([]byte(b), &ti)
	if ti.Apps[0].Name != "radarr-2" || ti.Apps[0].Default || !ti.Apps[1].Default {
		t.Fatal("the library's own choice didn't win:", b)
	}
	// Another copy, renamed, removed: all kept in BackTrackarr, by its place.
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"appName":"Lidarr"}`) }))
	defer fake.Close()
	if code, b := do("POST", "/api/arr/connect", m{"name": "lidarr-2", "url": fake.URL, "key": "lk", "title": "Lidarr Hifi"}); code != 200 || saved[len(saved)-1]["slot"] != "LIDARR_2" || saved[len(saved)-1]["name"] != "Lidarr Hifi" || saved[len(saved)-1]["key"] != "lk" {
		t.Fatal(code, b, saved)
	}
	if code, b := do("POST", "/api/arr/connect", m{"name": "radarr-2", "url": ""}); code != 200 || saved[len(saved)-1]["slot"] != "RADARR_2" || saved[len(saved)-1]["remove"] != true {
		t.Fatal(code, b, saved)
	}
	if code, _ := do("POST", "/api/arr/connect", m{"name": "radarr", "url": "http://elsewhere", "key": ""}); code != 400 {
		t.Fatal("a new address was taken without its key:", code)
	}
	if code, _ := do("POST", "/api/arr/connect", m{"name": "radarr", "url": "http://r1", "key": "", "title": "Films HD"}); code != 200 || saved[len(saved)-1]["name"] != "Films HD" || saved[len(saved)-1]["key"] != "" {
		t.Fatal("not renamed:", code, saved)
	}
	// No key of any app is kept here.
	if kv := a.st.kv("arrs"); strings.Contains(kv, `"key":"`) && !strings.Contains(kv, `"key":""`) {
		t.Fatal("a key was kept:", kv)
	}
}

func TestArrFullOwnerOnly(t *testing.T) {
	a, _, _, _ := setup(t)
	tok, _ := a.st.newSession(8)
	for _, p := range []string{"/api/arr/apps", "/api/arr/list/queue", "/api/arr/title/1", "/api/arr/releases?app=radarr&id=1"} {
		r := httptest.NewRequest("GET", p, nil)
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		if w.Code != 403 {
			t.Error(p, w.Code)
		}
	}
}

// Bazarr's film list has no TMDB number, and authors are Readarr's.
func TestBazarrFilmAndBooks(t *testing.T) {
	p := plexRef{Typ: "movie", Title: "A film", TMDB: "7", IMDB: "tt1"}
	for i, c := range []struct {
		m    jmap
		want bool
	}{
		{jmap{"title": "Een film", "imdbId": "tt1"}, true},
		{jmap{"title": "A film", "imdbId": "tt2"}, false},
		{jmap{"title": "A film"}, true},
		{jmap{"title": "Another"}, false},
		{jmap{"title": "A film", "tmdbId": float64(8), "imdbId": "tt1"}, false},
	} {
		if got := bazarrFilm(c.m, p); got != c.want {
			t.Errorf("%d: %v, want %v", i, got, c.want)
		}
	}
	if k := arrKindsFor("artist", true); len(k) != 1 || k[0] != "readarr" {
		t.Errorf("an author goes to %v", k)
	}
	if k := arrKindsFor("album", false); len(k) != 1 || k[0] != "lidarr" {
		t.Errorf("an album goes to %v", k)
	}
}

// The queue never says "00:00:00 left": a time when the app has one, else
// nothing beside the status.
func TestTimeLeft(t *testing.T) {
	queue := func(rec string) jmap {
		var r jmap
		if err := json.Unmarshal([]byte(rec), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, c := range []struct{ what, rec, want string }{
		{"a real time", `{"status":"downloading","timeleft":"00:10:00"}`, "00:10:00"},
		{"zeros while downloading", `{"status":"downloading","timeleft":"00:00:00"}`, ""},
		{"zeros when completed", `{"status":"completed","timeleft":"00:00:00"}`, ""},
		{"empty", `{"status":"queued","timeleft":""}`, ""},
		{"missing", `{"status":"queued"}`, ""},
		{"nothing given", `{"status":"warning","timeleft":null}`, ""},
		{"over a day", `{"status":"downloading","timeleft":"1.02:03:04"}`, "1d 02:03:04"},
		{"zero days", `{"status":"downloading","timeleft":"0.02:03:04"}`, "02:03:04"},
		{"zeros with days", `{"status":"paused","timeleft":"0.00:00:00"}`, ""},
		{"parts of a second", `{"status":"downloading","timeleft":"00:04:00.5000000"}`, "00:04:00"},
		{"under a second", `{"status":"downloading","timeleft":"00:00:00.5000000"}`, ""},
		{"already past", `{"status":"downloading","timeleft":"-00:00:05"}`, ""},
	} {
		if got := timeLeft(jstr(queue(c.rec), "timeleft")); got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
		if got := timeLeft(jstr(queue(c.rec), "timeleft")) + " left"; strings.HasPrefix(got, "00:00:00") {
			t.Errorf("%s: the queue would say %q", c.what, got)
		}
	}
}
