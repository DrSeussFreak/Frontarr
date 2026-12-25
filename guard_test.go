package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// plexGave makes these people's copies hold everything in the copy, as after
// Plex gave them every title.
func plexGave(a *app, ids ...int64) {
	for _, id := range ids {
		a.st.db.Exec(`INSERT OR IGNORE INTO state(user_id,key,views,offset,last_viewed,rating,viewed_leaves,run) SELECT ?,key,0,0,0,0,0,0 FROM items`, id)
	}
}

// A restricted member of the Plex Home, as Plex treats one. Of the stand-in's
// five libraries only Films and Series are shared with them; nothing rated R
// or TV-MA is given to them; nothing labelled "Grown-ups" either.
//
// kidPlex answers the member's sign-in as Plex does: with the owner's answer,
// less everything those limits take away. The copy and every page ask Plex as
// the member, so this is all they ever get from it.
type kidPlex struct{ f *fakePlex }

const kidToken = "kid-token"

var kidOut bool // Plex no longer accepts the member

var (
	kidLibraries = map[string]bool{"1": true, "2": true}
	// What the limits keep from the member: by rating, by label, and the
	// libraries not shared (music, audiobooks).
	kidDenied = []string{"8106", "8107", "8140", "81401", "814011", "814012", "60", "601", "6011", "6012", "6013", "70", "701", "7011", "7012", "7013"}
	// Names nobody may show the member, anywhere.
	// What only they carry counts as well: a genre, a network, a label, a
	// player in the cast.
	kidDeniedNames = []string{"Cellar Door Nine", "Ledger Nights", "Velvet Hatchet", "Hatchet Hour", "The Tin Larks", "Mara Quill", "Volume One", "Horror", "Late Channel", "Grown-ups", "Ivo Dusk"}
	kidDeniedPath  = regexp.MustCompile(`/library/(metadata|parts)/(` + strings.Join(kidDenied, "|") + `)(/|$|[^0-9])`)
)

func (k kidPlex) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Plex-Token") != kidToken && r.URL.Query().Get("X-Plex-Token") != kidToken {
		k.f.ServeHTTP(w, r)
		return
	}
	p := r.URL.Path
	if kidOut {
		http.Error(w, "no", 401)
		return
	}
	if m := regexp.MustCompile(`^/library/sections/(\d+)`).FindStringSubmatch(p); m != nil && !kidLibraries[m[1]] {
		http.Error(w, "not shared", 404)
		return
	}
	if r.Method != "GET" && kidDeniedPath.MatchString(p+"?"+r.URL.RawQuery) {
		http.Error(w, "not yours", 404)
		return
	}
	// The owner's answer, then the limits.
	r2 := r.Clone(r.Context())
	r2.Header.Set("X-Plex-Token", "server-token")
	rec := httptest.NewRecorder()
	k.f.ServeHTTP(rec, r2)
	var v any
	if json.Unmarshal(rec.Body.Bytes(), &v) != nil {
		if kidDeniedPath.MatchString(p) {
			http.Error(w, "not yours", 404)
			return
		}
		for h, vs := range rec.Header() {
			w.Header()[h] = vs
		}
		w.WriteHeader(rec.Code)
		w.Write(rec.Body.Bytes())
		return
	}
	v = kidLimit(v)
	if mc, ok := v.(map[string]any)["MediaContainer"].(map[string]any); ok {
		if md, had := mc["Metadata"].([]any); had {
			if len(md) == 0 && strings.HasPrefix(p, "/library/metadata/") {
				http.Error(w, "not yours", 404)
				return
			}
			if _, ok := mc["totalSize"]; ok {
				mc["totalSize"], mc["size"] = len(md), len(md)
			}
		}
	}
	w.WriteHeader(rec.Code)
	json.NewEncoder(w).Encode(v)
}

func kidLimit(x any) any {
	denied := func(e any) bool {
		o, ok := e.(map[string]any)
		if !ok {
			return false
		}
		for _, f := range []string{"ratingKey", "parentRatingKey", "grandparentRatingKey"} {
			if s, ok := o[f].(string); ok && slices.Contains(kidDenied, s) {
				return true
			}
		}
		if sec := fmt.Sprint(o["librarySectionID"]); o["librarySectionID"] != nil && !kidLibraries[sec] {
			return true
		}
		// A library, in the list of libraries.
		if _, lib := o["Location"]; lib && !kidLibraries[fmt.Sprint(o["key"])] {
			return true
		}
		return false
	}
	switch v := x.(type) {
	case map[string]any:
		for k, e := range v {
			v[k] = kidLimit(e)
		}
	case []any:
		out := []any{}
		for _, e := range v {
			if !denied(e) {
				out = append(out, kidLimit(e))
			}
		}
		return out
	}
	return x
}

// guardSetup is setup with a restricted member besides: both have their copy
// from Plex, each as Plex answers them.
func guardSetup(t *testing.T) (a *app, f *fakePlex, as func(id int64) func(method, path string, body any) (int, string)) {
	t.Helper()
	f = newFake()
	now := time.Now().Unix()
	media := []m{{"videoResolution": "1080", "videoCodec": "h264", "audioCodec": "aac", "container": "mp4", "Part": []m{{"id": 950, "key": "/library/parts/8106/1/file.mp4", "container": "mp4"}}}}
	f.items = append(f.items,
		m{"ratingKey": "8106", "type": "movie", "guid": "plex://movie/8106", "title": "Cellar Door Nine", "year": 2024, "contentRating": "R", "duration": 6000000, "addedAt": now - 60, "updatedAt": now - 99,
			"thumb": "/library/metadata/8106/thumb/1", "art": "/library/metadata/8106/art/1", "summary": "About Cellar Door Nine", "librarySectionID": "1", "Genre": tagsOf("Horror"), "Role": []m{{"tag": "Ivo Dusk"}}, "Guid": []m{{"id": "tmdb://8106"}}, "Media": media},
		m{"ratingKey": "8107", "type": "movie", "guid": "plex://movie/8107", "title": "Ledger Nights", "year": 2019, "contentRating": "PG", "duration": 6000000, "addedAt": now - 30, "updatedAt": now - 99,
			"thumb": "/library/metadata/8107/thumb/1", "summary": "About Ledger Nights", "librarySectionID": "1", "Genre": tagsOf("Drama"), "Label": tagsOf("Grown-ups"), "Guid": []m{{"id": "tmdb://8107"}}, "Media": media},
		m{"ratingKey": "8140", "type": "show", "guid": "plex://show/8140", "title": "Velvet Hatchet", "year": 2025, "contentRating": "TV-MA", "studio": "Late Channel", "updatedAt": 5, "addedAt": now - 50, "leafCount": 2,
			"librarySectionID": "2", "Genre": tagsOf("Horror"), "thumb": "/library/metadata/8140/thumb/1", "Guid": []m{{"id": "tvdb://8140"}}},
		m{"ratingKey": "81401", "type": "season", "title": "Season 1", "index": 1, "parentRatingKey": "8140", "updatedAt": 5, "leafCount": 2, "librarySectionID": "2"})
	for e := 1; e <= 2; e++ {
		f.items = append(f.items, m{"ratingKey": fmt.Sprint("81401", e), "type": "episode", "title": fmt.Sprint("Hatchet Hour ", e), "index": e, "parentIndex": 1, "parentRatingKey": "81401",
			"grandparentRatingKey": "8140", "grandparentTitle": "Velvet Hatchet", "duration": 1500000, "updatedAt": 5, "addedAt": now - int64(e), "librarySectionID": "2", "thumb": fmt.Sprint("/library/metadata/81401", e, "/thumb/1"), "Media": media})
	}
	// Playlists and a collection the owner made, with those titles in them.
	f.playlists = append(f.playlists, m{"ratingKey": "590", "type": "playlist", "title": "Late nights", "playlistType": "video", "smart": false})
	f.contents["590"] = []string{"8106", "8107", "1"}
	ps := httptest.NewServer(kidPlex{f})
	t.Cleanup(ps.Close)
	// Nothing here reaches plex.tv or anything else outside this test.
	old, oldTV := plexDiscover, plexTV
	plexDiscover, plexTV = ps.URL, ps.URL
	t.Cleanup(func() { plexDiscover, plexTV = old, oldTV })
	dir := t.TempDir()
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.db.Close() })
	if a, err = newApp(st, dir); err != nil {
		t.Fatal(err)
	}
	a.posters.warm = false
	t.Cleanup(a.saving.Wait)
	st.setKV("plex_url", ps.URL)
	st.setKV("machine_id", "abc")
	st.setKV("server_name", "Test server")
	st.db.Exec(`INSERT INTO users(id,name,owner,account_token,server_token) VALUES(7,'Owner',1,'acct','server-token'),(9,'Kid',0,'acct9',?)`, kidToken)
	us, _ := st.users()
	for _, u := range us {
		if err := a.copier.copy(context.Background(), u, false); err != nil {
			t.Fatal(u.Name, err)
		}
	}
	hs := a.handler()
	return a, f, func(id int64) func(method, path string, body any) (int, string) {
		tok, _ := st.newSession(id)
		return func(method, path string, body any) (int, string) {
			var rd *bytes.Reader
			if s, ok := body.(string); ok {
				rd = bytes.NewReader([]byte(s))
			} else {
				b, _ := json.Marshal(body)
				rd = bytes.NewReader(b)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			r := httptest.NewRequest(method, path, rd).WithContext(ctx)
			r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
			w := httptest.NewRecorder()
			hs.ServeHTTP(w, r)
			return w.Code, w.Body.String()
		}
	}
}

// kidLeak says what in an answer the restricted member must never get: a
// denied title's name, its key, or its picture's address.
func kidLeak(body string) string {
	for _, n := range kidDeniedNames {
		if strings.Contains(body, n) {
			return "the name " + n
		}
	}
	if m := kidDeniedPath.FindString(body); m != "" {
		return "the address " + m
	}
	var v any
	if json.Unmarshal([]byte(body), &v) != nil {
		return ""
	}
	var walk func(field string, x any) string
	walk = func(field string, x any) string {
		switch e := x.(type) {
		case map[string]any:
			for k, c := range e {
				if s := walk(k, c); s != "" {
					return s
				}
			}
		case []any:
			for _, c := range e {
				if s := walk(field, c); s != "" {
					return s
				}
			}
		case string:
			if strings.Contains(strings.ToLower(field), "key") && slices.Contains(kidDenied, e) {
				return "the key " + e + " in " + field
			}
		}
		return ""
	}
	return walk("", v)
}

// routesInSource lists every route the server answers, read from the source,
// so a route added later is asked too without anyone remembering to.
func routesInSource(t *testing.T) (routes []string, ownerOnlyRoutes map[string]bool) {
	t.Helper()
	files, _ := filepath.Glob("*.go")
	re := regexp.MustCompile(`HandleFunc\("((?:GET|POST|DELETE|HEAD|OPTIONS) /[^"]*)",\s*(.*)`)
	ownerOnlyRoutes = map[string]bool{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, mt := range re.FindAllStringSubmatch(string(b), -1) {
			routes = append(routes, mt[1])
			if strings.Contains(mt[2], "ownerOnly(") || strings.HasPrefix(mt[2], "o(") {
				ownerOnlyRoutes[mt[1]] = true
			}
		}
	}
	if len(routes) < 150 {
		t.Fatal("the routes could not be read from the source: only", len(routes))
	}
	return routes, ownerOnlyRoutes
}

// fill puts values where a route has {names}.
func fill(pattern string, vals map[string]string, other string) string {
	return regexp.MustCompile(`\{([a-z]+)(\.\.\.)?\}`).ReplaceAllStringFunc(pattern, func(s string) string {
		name := strings.Trim(s, "{}.")
		if v, ok := vals[name]; ok {
			return v
		}
		return other
	})
}

// Plex's limits on a restricted member hold everywhere in Frontarr: nothing
// the server sends them, on any route, names, shows or counts a title Plex
// doesn't give them. The owner still gets everything.
func TestPlexLimitsHoldEverywhere(t *testing.T) { plexLimitsHold(t) }

// The same again with the filter that every answer passes through switched
// off: each page is right by itself too, so the limits don't hang on one net.
func TestEachPageKeepsPlexLimitsByItself(t *testing.T) {
	cleanOff = true
	defer func() { cleanOff = false }()
	plexLimitsHold(t)
}

func plexLimitsHold(t *testing.T) {
	a, f, as := guardSetup(t)
	owner, kid := as(7), as(9)

	// The record itself: the member's copy holds only what Plex gave them.
	for _, k := range kidDenied {
		if a.st.has(9, k) {
			t.Fatal("the member's copy holds a title Plex doesn't give them:", k)
		}
		if !a.st.has(7, k) {
			t.Fatal("the owner's copy lacks", k)
		}
	}
	if !a.st.has(9, "1") || !a.st.has(9, "20") || !a.st.has(9, "2011") {
		t.Fatal("the member's copy lacks what Plex does give them")
	}
	if secs := asJSON(a.sections(&user{ID: 9})); strings.Contains(secs, "Music") || strings.Contains(secs, "Audiobooks") || !strings.Contains(secs, "Films") {
		t.Fatal("the member's libraries:", secs)
	}

	// Things that happened in the household, which the member's pages must
	// not retell: plays of those titles, the owner's lists, a room.
	now := time.Now().Unix()
	for i, k := range []string{"8106", "814011", "6011"} {
		var title, show string
		a.st.db.QueryRow(`SELECT title,ifnull(show_title,'') FROM items WHERE key=?`, k).Scan(&title, &show)
		a.st.db.Exec(`INSERT INTO plays VALUES(?,?,?,?,?,?,1,1,?)`, fmt.Sprint("h", i), 1, k, map[int]string{0: "movie", 1: "episode", 2: "track"}[i], title, show, now-int64(i)*3600)
		a.st.db.Exec(`INSERT INTO plays VALUES(?,?,?,?,?,?,1,1,?)`, fmt.Sprint("k", i), 9, k, map[int]string{0: "movie", 1: "episode", 2: "track"}[i], title, show, now-int64(i)*3600)
	}
	a.st.db.Exec(`UPDATE state SET views=1,last_viewed=?,offset=60000 WHERE user_id=7 AND key IN ('8106','814011')`, now)
	c, b := owner("POST", "/api/lists/new", m{"name": "Owner's late list", "kind": "fixed", "keys": []string{"8106", "8140", "1"}})
	var made struct{ ID int64 }
	if json.Unmarshal([]byte(b), &made); c != 200 || made.ID == 0 {
		t.Fatal("the owner's list:", c, b)
	}
	// A list of the member's own that names such a title (made before a limit
	// was set, say): the title stays out of it.
	a.st.db.Exec(`INSERT INTO lists(id,user_id,name,kind,source,source_key) VALUES(900,9,'Mine','fixed','own','')`)
	a.st.db.Exec(`INSERT INTO list_items VALUES(900,0,'8106','plex://movie/8106','Cellar Door Nine',2024,'movie'),(900,1,'1','plex://movie/1','Harbour Lights',1994,'movie'),(900,2,'8140','plex://show/8140','Velvet Hatchet',2025,'show')`)
	a.st.db.Exec(`INSERT INTO lists(id,user_id,name,kind,source,source_key,rules) VALUES(901,9,'Everything','smart','own','','{"type":"movie","match":"all","rules":[]}')`)
	a.forgetLists(&user{ID: 9})

	routes, ownerOnlyRoutes := routesInSource(t)
	skip := func(route string) bool {
		for _, s := range []string{"/api/events", "/api/remote/wait", "/api/login", "/hook/", "/api/logout", "/api/accounts/switch", "/api/people/switch", "/api/lock", "/api/backup/restore", "/api/move"} {
			if strings.Contains(route, s) {
				return true
			}
		}
		return false
	}
	queries := []string{"", "?section=1", "?section=2", "?section=3", "?section=5", "?q=Hatchet", "?q=Cellar", "?q=Ledger", "?q=Tin+Larks", "?q=a", "?key=8106", "?key=8140", "?key=814011", "?key=60", "?key=1",
		"?type=movie", "?type=show", "?type=episode", "?type=album", "?p=/library/metadata/8106/thumb/1&k=poster", "?p=/library/metadata/8140/thumb/1&k=poster", "?p=/library/metadata/601/thumb/1&k=poster",
		"?title=New+TV&limit=60", "?title=New+movies&limit=60", "?title=Up+next", "?title=Continue+watching", "?field=genre", "?field=title", "?field=show", "?field=studio", "?field=contentRating", "?field=label", "?field=actor", "?field=library",
		"?section=1&type=movie&sort=added&limit=500", "?section=2&type=show", "?section=2&type=episode", "?section=3&type=artist", "?section=3&type=album", "?section=5&type=track", "?section=1&type=movie&whole=1", "?section=2&type=show&whole=1",
		"?section=1&type=movie&genre=Horror", "?field=genre&type=movie", "?field=network&type=show", "?field=actor&type=movie", "?field=label&type=movie", "?field=contentRating&type=movie", "?field=show&type=episode", "?field=artist&type=track", "?field=album&type=track", "?year=" + fmt.Sprint(time.Now().Year()), "?range=all", "?days=3650", "?since=0", "?view=movies", "?genre=Horror", "?name=Ana+Star", "?person=Ana+Star"}
	ids := []string{fmt.Sprint(made.ID), "8106", "8107", "8140", "81401", "814011", "60", "601", "6011", "1", "20", "2011", "3", "5", "900", "901", "590", "movies", "shows", "episodes", "music", "all", "calendar", "missing", "queue", "history", "x"}
	asked, shown := 0, map[string]bool{}
	slow := map[string]time.Duration{}
	ask := func(who func(string, string, any) (int, string), method, path string, body any) (int, string) {
		asked++
		at := time.Now()
		c, b := who(method, path, body)
		if d := time.Since(at); d > 200*time.Millisecond {
			slow[method+" "+path] = d
		}
		return c, b
	}
	defer func() {
		for k, d := range slow {
			t.Log("slow:", k, d)
		}
	}()
	for _, route := range routes {
		method, pattern, _ := strings.Cut(route, " ")
		if skip(route) || method != "GET" {
			continue
		}
		paths := map[string]bool{}
		if strings.Contains(pattern, "{") {
			for _, id := range ids {
				paths[fill(pattern, map[string]string{}, id)] = true
			}
		} else {
			paths[pattern+map[bool]string{true: "library/parts/8106/1/file.mp4", false: ""}[pattern == "/stream/"]] = true
		}
		for p := range paths {
			for _, q := range queries {
				code, body := ask(kid, "GET", p+q, nil)
				if leak := kidLeak(body); leak != "" {
					t.Errorf("GET %s as the restricted member (%d) gave %s: %.300s", p+q, code, leak, body)
				}
				if ownerOnlyRoutes[route] && code != 403 {
					t.Errorf("GET %s is the owner's alone, but answered the member with %d", p+q, code)
				}
				// The owner is asked the same, to know the question could have shown it.
				if !shown[pattern] && !ownerOnlyRoutes[route] { // the owner's own pages aren't asked: one of them looks around the network
					if _, body := ask(owner, "GET", p+q, nil); kidLeak(body) != "" {
						shown[pattern] = true
					}
				}
			}
		}
	}
	// The questions really reach those titles: asked as the owner, the main
	// pages do show them.
	for _, must := range []string{"/api/home", "/api/home/row", "/api/items", "/api/search", "/api/title/{key}", "/api/lists", "/api/list/{id}", "/api/changes", "/api/year", "/api/more/{key}", "/api/smart/values", "/api/home/genres"} {
		if !shown[must] {
			t.Errorf("%s never showed the owner one of those titles, so asking it as the member proves nothing", must)
		}
	}

	// Every route that changes something and is the owner's alone refuses the member.
	for _, route := range routes {
		method, pattern, _ := strings.Cut(route, " ")
		if !ownerOnlyRoutes[route] || method == "GET" || skip(route) {
			continue
		}
		if code, b := ask(kid, method, fill(pattern, map[string]string{}, "1"), m{}); code != 403 {
			t.Errorf("%s is the owner's alone, but answered the member with %d %.200s", route, code, b)
		}
	}

	// Asking for a denied title outright, every way there is.
	session := "0123456789abcdef0123"
	for _, k := range []string{"8106", "8107", "8140", "81401", "814011", "601", "6011"} {
		for _, q := range [][3]any{
			{"GET", "/api/title/" + k, nil}, {"GET", "/api/more/" + k, nil}, {"GET", "/api/share/" + k, nil}, {"GET", "/api/mix/" + k, nil}, {"GET", "/api/subtitles/" + k, nil},
			{"POST", "/api/play/" + k, m{"session": session}}, {"POST", "/api/download/" + k, m{"session": session}}, {"POST", "/api/listen/" + k, m{"session": session}}, {"POST", "/api/cast/" + k, m{"session": session}},
			{"POST", "/api/watched/" + k, m{"watched": true}}, {"POST", "/api/rate/" + k, m{"rating": 8}}, {"DELETE", "/api/upnext/" + k, nil}, {"DELETE", "/api/continue/" + k, nil},
			{"POST", "/api/progress", m{"key": k, "session": session, "state": "playing", "time": 1000, "duration": 6000000}},
			{"POST", "/api/together", m{"key": k, "pos": 0, "state": "paused"}},
			{"POST", "/api/tracks", m{"key": k}}, {"POST", "/api/tracks", m{"keys": []string{k}}},
			{"POST", "/api/lists/new", m{"name": "Try " + k, "kind": "fixed", "keys": []string{k}}},
			{"POST", "/api/list/900/edit", m{"add": []string{k}}}, {"POST", "/api/list/900/edit", m{"item": m{"key": k}, "do": "add"}},
			{"GET", "/img?k=poster&p=/library/metadata/" + k + "/thumb/1", nil}, {"GET", "/img?k=art&p=/library/metadata/" + k + "/art/1", nil},
			{"POST", "/api/later", m{"device": "d", "changes": []m{{"id": "c" + k, "at": time.Now().UnixMilli(), "method": "POST", "path": "watched/" + k, "body": m{"watched": true}}}}},
		} {
			method, path := q[0].(string), q[1].(string)
			code, body := ask(kid, method, path, q[2])
			if leak := kidLeak(body); leak != "" {
				t.Errorf("%s %s as the restricted member (%d) gave %s: %.300s", method, path, code, leak, body)
			}
			if code == 200 && !strings.HasPrefix(path, "/api/later") && !strings.HasPrefix(path, "/api/tracks") {
				t.Errorf("%s %s was allowed for the restricted member: %.200s", method, path, body)
			}
		}
		var views int
		a.st.db.QueryRow(`SELECT count(*) FROM state WHERE user_id=9 AND key=?`, k).Scan(&views)
		if views != 0 {
			t.Errorf("after all that the member's copy holds %s", k)
		}
	}
	// Rules that match everything, tried and saved.
	all := m{"name": "All of it", "type": "movie", "match": "all", "rules": []m{}}
	for _, typ := range []string{"movie", "show", "episode", "album", "track", "artist"} {
		all["type"] = typ
		for _, path := range []string{"/api/smart/preview", "/api/lists"} {
			if code, body := ask(kid, "POST", path, all); kidLeak(body) != "" {
				t.Errorf("POST %s with rules for every %s (%d) gave %s: %.300s", path, typ, code, kidLeak(body), body)
			}
		}
	}
	// A picture already kept on disk for the owner is not handed to the member.
	if c, _ := owner("GET", "/img?k=poster&p=/library/metadata/8106/thumb/1", nil); c != 200 {
		t.Error("the owner's own poster:", c)
	}
	if c, _ := kid("GET", "/img?k=poster&p=/library/metadata/8106/thumb/1", nil); c == 200 {
		t.Error("a kept poster of a denied title was handed to the member")
	}
	if c, _ := kid("GET", "/img?k=poster&p=/library/metadata/1/thumb/1", nil); c != 200 {
		t.Error("the member's own poster:", c)
	}

	// What the member does get: their own libraries, whole.
	_, home := kid("GET", "/api/home", nil)
	_, films := kid("GET", "/api/items?section=1&type=movie", nil)
	_, find := kid("GET", "/api/search?q=Lantern", nil)
	if !strings.Contains(home, "Harbour Lights") || !strings.Contains(films, "Harbour Lights") || !strings.Contains(films, "Salt \\u0026 Static") || !strings.Contains(find, "Lanternfish") {
		t.Errorf("the member's own titles are missing: home %.200s films %.200s search %.200s", home, films, find)
	}
	// Counts are theirs too: five films, not seven.
	var page struct{ Total int }
	json.Unmarshal([]byte(films), &page)
	if page.Total != 5 {
		t.Errorf("the member's films are counted as %d, want 5: %.300s", page.Total, films)
	}

	// Live notices: a title Plex changed is told only to those it was given to.
	sub := &listener{user: 9, ch: make(chan notice, 8)}
	a.live.mu.Lock()
	a.live.subs[sub] = struct{}{}
	a.live.mu.Unlock()
	f.mu.Lock()
	for _, it := range f.find([]string{"8106", "1"}) {
		it["updatedAt"] = now + 5
	}
	f.mu.Unlock()
	a.liveTitles(context.Background(), []string{"8106", "1"})
	var told []string
	for len(sub.ch) > 0 {
		n := <-sub.ch
		told = append(told, n.Keys...)
	}
	if slices.Contains(told, "8106") || !slices.Contains(told, "1") {
		t.Error("live notices to the member named:", told)
	}

	// A limit set in Plex later takes effect with the member's next copy; one
	// lifted shows then too.
	kidDenied = append(kidDenied, "3")
	kidDeniedNames = append(kidDeniedNames, "Paper Comet")
	old := kidDeniedPath
	kidDeniedPath = regexp.MustCompile(`/library/(metadata|parts)/(` + strings.Join(kidDenied, "|") + `)(/|$|[^0-9])`)
	t.Cleanup(func() {
		kidDenied, kidDeniedNames, kidDeniedPath = kidDenied[:len(kidDenied)-1], kidDeniedNames[:len(kidDeniedNames)-1], old
	})
	if err := a.copier.copy(context.Background(), &user{ID: 9, Name: "Kid", ServerToken: kidToken}, false); err != nil {
		t.Fatal(err)
	}
	a.forgetLists(&user{ID: 9})
	for _, p := range []string{"/api/home", "/api/items?section=1", "/api/search?q=Comet", "/api/title/3", "/api/changes", "/api/list/900", "/api/lists"} {
		if code, body := kid("GET", p, nil); kidLeak(body) != "" {
			t.Errorf("after the limit changed in Plex, GET %s (%d) still gave %s", p, code, kidLeak(body))
		}
	}
	if _, b := owner("GET", "/api/title/3", nil); !strings.Contains(b, "Paper Comet") {
		t.Error("the owner lost a title when the member's limit changed:", b)
	}

	// Everything unshared in Plex: the member's copy empties, where it used to
	// be left as it was.
	count := func() (n int) {
		a.st.db.QueryRow(`SELECT count(*) FROM state WHERE user_id=9`).Scan(&n)
		return n
	}
	kidUser := func() *user {
		us, _ := a.st.users()
		for _, u := range us {
			if u.ID == 9 {
				return u
			}
		}
		t.Fatal("the member is gone")
		return nil
	}
	shared := kidLibraries
	kidLibraries = map[string]bool{}
	if err := a.copier.copy(context.Background(), kidUser(), false); err != nil || count() != 0 {
		t.Errorf("with nothing shared the member's copy holds %d titles (%v)", count(), err)
	}
	if _, b := kid("GET", "/api/search?q=a", nil); strings.Contains(b, `"key"`) {
		t.Error("with nothing shared the member still finds:", b)
	}
	if _, b := kid("GET", "/api/me", nil); !strings.Contains(b, `"sections":[]`) {
		t.Error("with nothing shared the member's menu still has libraries:", b)
	}
	kidLibraries = shared
	if err := a.copier.copy(context.Background(), kidUser(), false); err != nil || count() == 0 {
		t.Errorf("shared again, the member's copy holds %d titles (%v)", count(), err)
	}
	// Taken out of the Plex Home: Plex refuses them, and the copy empties.
	kidOut = true
	defer func() { kidOut = false }()
	if err := a.copier.copy(context.Background(), kidUser(), false); err == nil || count() != 0 {
		t.Errorf("refused by Plex, the member's copy holds %d titles (%v)", count(), err)
	}
	if _, b := owner("GET", "/api/title/1", nil); !strings.Contains(b, "Harbour Lights") {
		t.Error("the owner lost a title when the member left:", b)
	}
	t.Logf("%d questions asked", asked)
}
