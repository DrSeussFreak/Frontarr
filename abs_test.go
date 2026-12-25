package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeShelf stands in for BackTrackarr's Audiobookshelf pass-through.
type fakeShelf struct {
	sync.Mutex
	got      []string // person method path body
	progress map[string]m
	noPlay   bool
}

func (f *fakeShelf) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.Lock()
	defer f.Unlock()
	if r.Header.Get("Authorization") != "Bearer k" {
		w.WriteHeader(401)
		return
	}
	who := r.Header.Get("X-Frontarr-Person")
	var body bytes.Buffer
	body.ReadFrom(r.Body)
	p := strings.TrimPrefix(r.URL.Path, "/api/audiobookshelf")
	f.got = append(f.got, who+" "+r.Method+" "+p+" "+strings.TrimSpace(body.String()))
	owner := who == "owner"
	if r.Method != "GET" && !owner {
		w.WriteHeader(403)
		return
	}
	book := m{"id": "li_book", "libraryId": "lib1", "mediaType": "book", "media": m{
		"metadata": m{"title": "The Hobbit", "authorName": "J.R.R. Tolkien", "narratorName": "Andy Serkis", "publishedYear": "1937",
			"description": "<p>In a hole &amp; so on.</p>", "series": []m{{"id": "se_1", "name": "Middle-earth", "sequence": "1"}}},
		"duration":   600.0,
		"chapters":   []m{{"start": 0, "end": 300, "title": "An Unexpected Party"}, {"start": 300, "end": 600, "title": "Roast Mutton"}},
		"tracks":     []m{{"index": 1, "startOffset": 0, "duration": 300, "contentUrl": "/api/items/li_book/file/ino1"}, {"index": 2, "startOffset": 300, "duration": 300, "contentUrl": "/s/item/li_book/two.mp3"}},
		"audioFiles": []m{{"ino": "ino1", "index": 1}, {"ino": "ino2", "index": 2}}}}
	pod := m{"id": "li_pod", "libraryId": "lib2", "mediaType": "podcast", "media": m{"metadata": m{"title": "Cast", "author": "Someone"},
		"episodes": []m{{"id": "ep1", "title": "Old", "publishedAt": 1000000, "audioFile": m{"ino": "e1", "duration": 100}}, {"id": "ep2", "title": "New", "publishedAt": 2000000, "episode": "2", "audioFile": m{"ino": "e2", "duration": 200}}}}}
	switch {
	case p == "":
		json.NewEncoder(w).Encode(m{"connected": true, "saves_place": owner})
	case p == "/libraries":
		json.NewEncoder(w).Encode(m{"libraries": []m{{"id": "lib1", "name": "Books", "mediaType": "book"}, {"id": "lib2", "name": "Podcasts", "mediaType": "podcast"}}})
	case p == "/libraries/lib1/items":
		json.NewEncoder(w).Encode(m{"results": []m{book}, "total": 1})
	case p == "/libraries/lib1/series":
		json.NewEncoder(w).Encode(m{"results": []m{{"id": "se_1", "name": "Middle-earth", "books": []m{book}}}, "total": 1})
	case p == "/series/se_1":
		json.NewEncoder(w).Encode(m{"id": "se_1", "name": "Middle-earth"})
	case p == "/items/li_book":
		json.NewEncoder(w).Encode(book)
	case p == "/items/li_pod":
		json.NewEncoder(w).Encode(pod)
	case p == "/me":
		var l []m
		for _, v := range f.progress {
			l = append(l, v)
		}
		json.NewEncoder(w).Encode(m{"mediaProgress": l, "bookmarks": []m{{"libraryItemId": "li_book", "title": "Riddles", "time": 420}}})
	case p == "/items/li_book/cover":
		w.Header().Set("Content-Type", "image/webp")
		io.WriteString(w, "PIC"+r.URL.Query().Get("width"))
	case p == "/items/li_book/file/ino1":
		w.Header().Set("Content-Type", "audio/mpeg")
		if r.Header.Get("Range") == "bytes=1-2" {
			w.Header().Set("Content-Range", "bytes 1-2/5")
			w.WriteHeader(206)
			io.WriteString(w, "BC")
			return
		}
		io.WriteString(w, "ABCDE")
	case p == "/items/li_book/play" && !f.noPlay:
		json.NewEncoder(w).Encode(m{"id": "ps_1"})
	case p == "/session/ps_1/sync", p == "/session/ps_1/close":
		var in struct{ CurrentTime, Duration float64 }
		json.Unmarshal(body.Bytes(), &in)
		f.progress["li_book"] = m{"libraryItemId": "li_book", "currentTime": in.CurrentTime, "duration": in.Duration, "progress": in.CurrentTime / in.Duration, "lastUpdate": 5000}
		json.NewEncoder(w).Encode(m{})
	case strings.HasPrefix(p, "/me/progress/") && r.Method == "PATCH":
		var in m
		json.Unmarshal(body.Bytes(), &in)
		in["libraryItemId"] = strings.TrimPrefix(p, "/me/progress/")
		f.progress[in["libraryItemId"].(string)] = in
		json.NewEncoder(w).Encode(m{})
	default:
		w.WriteHeader(404)
	}
}

func (f *fakeShelf) last() string {
	f.Lock()
	defer f.Unlock()
	if len(f.got) == 0 {
		return ""
	}
	return f.got[len(f.got)-1]
}

// Audiobookshelf comes through BackTrackarr: lists, a book with chapters and
// files, covers and sound with ranges, and the owner's place written back the
// way Audiobookshelf wants it.
func TestAudiobookshelfThroughBackTrackarr(t *testing.T) {
	a, _, _, do := setup(t)
	if code, b := do("GET", "/api/abs", nil); code != 200 || !strings.Contains(b, `"connected":false`) {
		t.Fatal("not paired:", code, b)
	}
	f := &fakeShelf{progress: map[string]m{}}
	bt := httptest.NewServer(f)
	t.Cleanup(bt.Close)
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	absStates.Lock()
	absStates.m = map[int64]absState{}
	absStates.Unlock()

	code, b := do("GET", "/api/abs", nil)
	if code != 200 || !strings.Contains(b, `"savesPlace":true`) || !strings.Contains(b, `"kind":"podcast"`) {
		t.Fatal("status:", code, b)
	}
	if code, b = do("GET", "/api/abs/library/lib1", nil); code != 200 || !strings.Contains(b, `"title":"The Hobbit"`) || !strings.Contains(b, `"series":"Middle-earth #1"`) || !strings.Contains(b, `"pages":1`) {
		t.Fatal("library:", code, b)
	}
	if code, b = do("GET", "/api/abs/library/lib1/series", nil); code != 200 || !strings.Contains(b, `"cover":"li_book"`) {
		t.Fatal("series list:", code, b)
	}
	if code, b = do("GET", "/api/abs/series/lib1/se_1", nil); code != 200 || !strings.Contains(b, `"name":"Middle-earth"`) || !strings.Contains(b, `"series":"Book 1"`) {
		t.Fatal("series:", code, b)
	}
	if !strings.Contains(f.got[len(f.got)-2], "/libraries/lib1/items") {
		t.Fatal("series asked", f.got)
	}

	var page shelfPage
	code, b = do("GET", "/api/abs/item/li_book", nil)
	if json.Unmarshal([]byte(b), &page); code != 200 || len(page.Chapters) != 2 || len(page.Tracks) != 2 || page.Tracks[0].Ino != "ino1" || page.Tracks[1].Ino != "ino2" || page.Tracks[1].Start != 300 {
		t.Fatal("book:", code, b)
	}
	if page.Description != "In a hole & so on." || len(page.Bookmarks) != 1 || page.Bookmarks[0].Time != 420 || !page.SavesPlace || page.Year != "1937" {
		t.Fatalf("book details: %+v", page)
	}
	code, b = do("GET", "/api/abs/item/li_pod", nil)
	if json.Unmarshal([]byte(b), &page); code != 200 || page.Kind != "podcast" || len(page.Parts) != 2 || page.Parts[0].Title != "New" || page.Parts[0].Ino != "e2" || page.Parts[0].Number != "Episode 2" {
		t.Fatal("podcast:", code, b)
	}

	if code, b = do("GET", "/api/abs/cover/li_book?w=300", nil); code != 200 || b != "PIC300" {
		t.Fatal("cover:", code, b)
	}
	if code, b = do("GET", "/img?k=poster&p=abs:li_book", nil); code != 200 || b != "PIC400" {
		t.Fatal("cover for the apps:", code, b)
	}
	if code, _ = do("GET", "/img?k=poster&p=abs:../me", nil); code != 404 {
		t.Fatal("a made-up cover:", code)
	}
	r := httptest.NewRequest("GET", "/api/abs/audio/li_book/ino1", nil)
	r.Header.Set("Range", "bytes=1-2")
	tok, _ := a.st.newSession(7)
	r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if w.Code != 206 || w.Body.String() != "BC" || w.Header().Get("Content-Range") != "bytes 1-2/5" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Fatal("sound:", w.Code, w.Body.String(), w.Header())
	}
	for _, bad := range []string{"/api/abs/item/..%2Fme", "/api/abs/audio/li_book/a.b", "/api/abs/library/x%20y"} {
		if code, _ := do("GET", bad, nil); code == 200 {
			t.Error(bad, "was let through")
		}
	}

	// Listening opens a session in Audiobookshelf, keeps it in step, closes it.
	code, b = do("POST", "/api/abs/place", m{"item": "li_book", "state": "playing", "time": 120, "duration": 600, "device": "Chrome"})
	if code != 200 || !strings.Contains(b, `"session":"ps_1"`) || !strings.Contains(f.last(), `owner POST /session/ps_1/sync {"currentTime":120`) {
		t.Fatal("start:", code, b, f.last())
	}
	if !strings.Contains(f.got[len(f.got)-2], "POST /items/li_book/play") || !strings.Contains(f.got[len(f.got)-2], `"deviceName":"Frontarr · Chrome"`) {
		t.Fatal("play asked:", f.got[len(f.got)-2])
	}
	do("POST", "/api/abs/place", m{"item": "li_book", "session": "ps_1", "state": "playing", "time": 130, "duration": 600, "listened": 10})
	if !strings.Contains(f.last(), `"timeListened":10`) {
		t.Fatal("sync:", f.last())
	}
	code, b = do("POST", "/api/abs/place", m{"item": "li_book", "session": "ps_1", "state": "stopped", "time": 150, "duration": 600, "listened": 20})
	if code != 200 || !strings.Contains(b, `"session":""`) || !strings.Contains(f.last(), "POST /session/ps_1/close") {
		t.Fatal("stop:", code, b, f.last())
	}
	// And the place comes back: the page, the list and Continue all have it.
	if _, b = do("GET", "/api/abs/item/li_book", nil); !strings.Contains(b, `"at":150`) || !strings.Contains(b, `"progress":0.25`) {
		t.Fatal("place read back:", b)
	}
	if _, b = do("GET", "/api/abs/continue", nil); !strings.Contains(b, `"id":"li_book"`) || !strings.Contains(b, `"at":150`) {
		t.Fatal("continue:", b)
	}
	// No session to be had (an old Audiobookshelf, or it was closed): the
	// place is written itself.
	f.noPlay = true
	if code, b = do("POST", "/api/abs/place", m{"item": "li_book", "state": "playing", "time": 300, "duration": 600}); code != 200 || !strings.Contains(f.last(), `PATCH /me/progress/li_book {"currentTime":300,"duration":600,"isFinished":false,"progress":0.5}`) {
		t.Fatal("place by hand:", code, b, f.last())
	}
	do("POST", "/api/abs/place", m{"item": "li_pod", "episode": "ep2", "state": "finished"})
	if !strings.Contains(f.last(), `PATCH /me/progress/li_pod/ep2 {"isFinished":true}`) {
		t.Fatal("finished:", f.last())
	}
	if code, _ = do("POST", "/api/abs/place", m{"item": "../x", "state": "playing"}); code == 200 {
		t.Fatal("a made-up item was written")
	}
}

// Someone who isn't the owner listens too, but their place stays in
// Frontarr: Audiobookshelf's one account is the owner's.
func TestAudiobookshelfPlaceOfAGuest(t *testing.T) {
	a, _, _, _ := setup(t)
	f := &fakeShelf{progress: map[string]m{}}
	bt := httptest.NewServer(f)
	t.Cleanup(bt.Close)
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	absStates.Lock()
	absStates.m = map[int64]absState{}
	absStates.Unlock()
	tok, _ := a.st.newSession(8)
	hs := a.handler()
	do := func(method, path string, body any) (int, string) {
		j, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(j))
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		w := httptest.NewRecorder()
		hs.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if code, b := do("GET", "/api/abs", nil); code != 200 || !strings.Contains(b, `"savesPlace":false`) || !strings.Contains(b, `"connected":true`) {
		t.Fatal("status:", code, b)
	}
	if code, b := do("POST", "/api/abs/place", m{"item": "li_book", "state": "playing", "time": 200, "duration": 600}); code != 200 {
		t.Fatal("guest place:", code, b)
	}
	f.Lock()
	for _, g := range f.got {
		if !strings.Contains(g, " GET ") {
			t.Error("a guest's place went to Audiobookshelf:", g)
		}
		if !strings.HasPrefix(g, "Guest ") {
			t.Error("asked as someone else:", g)
		}
	}
	f.Unlock()
	if _, b := do("GET", "/api/abs/item/li_book", nil); !strings.Contains(b, `"at":200`) || !strings.Contains(b, `"savesPlace":false`) || strings.Contains(b, "Riddles") {
		t.Fatal("guest's page:", b)
	}
	// Bedtime stops a child's books too.
	old := bedClock
	t.Cleanup(func() { bedClock = old })
	bedClock = func() time.Time { return time.Date(2026, 12, 22, 21, 0, 0, 0, time.Local) }
	a.st.setKV("bedtimes", `{"8":{"from":"20:00","to":"07:00"}}`)
	if code, b := do("GET", "/api/abs/audio/li_book/ino1", nil); code != 403 || !strings.Contains(b, "bedtime") {
		t.Fatal("played past bedtime:", code, b)
	}
	do("POST", "/api/abs/place", m{"item": "li_book", "state": "unfinished"})
	if _, b := do("GET", "/api/abs/item/li_book", nil); strings.Contains(b, `"at":200`) {
		t.Fatal("started over, but the place is still there:", b)
	}
}

// The same book in Plex is found by title and author, and shown once; Plex's
// other audiobooks come after.
func TestAudiobookshelfAndPlexTwins(t *testing.T) {
	for _, x := range []struct {
		t1, a1, t2, a2 string
		same           bool
	}{
		{"The Hobbit", "J.R.R. Tolkien", "Hobbit (Unabridged)", "J. R. R. Tolkien", true},
		{"It", "Stephen King", "It", "Stephen King, Someone Else", true},
		{"It", "Stephen King", "It", "Another Person", false},
		{"It", "Stephen King", "It", "", false},
		{"Dune", "Frank Herbert", "Dune Messiah", "Frank Herbert", false},
	} {
		if absSameBook(x.t1, x.a1, x.t2, x.a2) != x.same {
			t.Errorf("%v", x)
		}
	}
	a, _, _, do := setup(t)
	f := &fakeShelf{progress: map[string]m{}}
	bt := httptest.NewServer(f)
	t.Cleanup(bt.Close)
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	absStates.Lock()
	absStates.m = map[int64]absState{}
	absStates.Unlock()
	fresh := func() { absTitles.Lock(); clear(absTitles.at); absTitles.Unlock() }
	fresh()
	if _, b := do("GET", "/api/abs/library/lib1?plex=1", nil); !strings.Contains(b, `"plexOnly":[{"key":"701"`) || strings.Contains(b, `"plex":"701"`) {
		t.Fatal("a different book:", b)
	}
	if _, err := a.st.db.Exec(`UPDATE items SET title='Hobbit (Unabridged)', show_title='J. R. R. Tolkien' WHERE key='701'`); err != nil {
		t.Fatal(err)
	}
	fresh()
	if _, b := do("GET", "/api/abs/library/lib1?plex=1", nil); !strings.Contains(b, `"plex":"701"`) || !strings.Contains(b, `"plexOnly":[]`) {
		t.Fatal("the same book:", b)
	}
	if _, b := do("GET", "/api/abs/item/li_book", nil); !strings.Contains(b, `"plex":"701"`) {
		t.Fatal("its page:", b)
	}
}
