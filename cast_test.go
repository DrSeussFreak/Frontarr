package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A Chromecast gets an address with a ticket: it opens that one title without
// signing in, and nothing else; and it ends with the person's sign-in.
func TestCast(t *testing.T) {
	a, _, _, do := setup(t)
	hs := a.handler()
	open := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		hs.ServeHTTP(w, httptest.NewRequest(method, path, nil)) // no cookie: it's the Chromecast
		return w
	}
	const s1, s2 = "aaaaaaaa-0000-0000-0000-000000000001", "aaaaaaaa-0000-0000-0000-000000000002"
	start := func(key, session, quality string) (out struct {
		URL, Picture, Mime string
		Direct             bool
	}) {
		t.Helper()
		code, b := do("POST", "/api/cast/"+key, m{"session": session, "quality": quality})
		if code != 200 || strings.Contains(b, "token") || json.Unmarshal([]byte(b), &out) != nil {
			t.Fatal("cast:", code, b)
		}
		return out
	}

	// Nobody signed in can't make one.
	w := httptest.NewRecorder()
	hs.ServeHTTP(w, httptest.NewRequest("POST", "/api/cast/1", strings.NewReader(`{"session":"`+s1+`"}`)))
	if w.Code != 401 {
		t.Fatal("cast without signing in:", w.Code)
	}

	// A file every Chromecast plays goes as it is.
	one := start("1", s1, "")
	if !one.Direct || one.Mime != "video/mp4" || !strings.HasPrefix(one.URL, "/cast/") {
		t.Fatalf("%+v", one)
	}
	if w := open("GET", one.URL); w.Code != 200 || w.Body.String() != "0123456789" || w.Header().Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("the film:", w.Code, w.Body, w.Header())
	}
	if w := open("OPTIONS", one.URL); w.Code != 204 || w.Header().Get("Access-Control-Allow-Headers") == "" {
		t.Error("asking first:", w.Code)
	}
	if one.Picture == "" || open("GET", one.Picture).Code != 200 {
		t.Error("the poster:", one.Picture)
	}

	// Only that file, that way.
	base := one.URL[:strings.Index(one.URL, "/stream/")]
	for _, p := range []string{base + "/stream/library/parts/9/1/file.mkv", base + "/api/me", base + "/api/home", base + "/", base + "/stream/library/parts/1/1/../../9/1/file.mkv",
		one.URL + "?save=x", strings.Replace(one.URL, base, "/cast/nope", 1), "/stream/library/parts/1/1/file.mp4"} {
		if w := open("GET", p); w.Code == 200 {
			t.Error("opened with a ticket for something else:", p, w.Body)
		}
	}
	if open("POST", one.URL).Code == 200 {
		t.Error("a ticket is only for looking")
	}

	// Converted: the list, and the pieces of that player's stream only.
	two := start("1", s2, "720")
	if two.Direct || two.Mime != "application/x-mpegURL" || !strings.Contains(two.URL, "start.m3u8") {
		t.Fatalf("%+v", two)
	}
	tk := strings.Split(two.URL, "/")[2]
	k, _ := casts.get(tk)
	for p, want := range map[string]bool{
		"/stream/video/:/transcode/universal/session/" + s2 + "/base/00001.ts": true,
		"/stream/video/:/transcode/universal/session/" + s1 + "/base/00001.ts": false,
		"/stream/video/:/transcode/universal/start.m3u8":                       false,
		"/stream/library/parts/1/1/file.mp4":                                   false,
	} {
		if k.opens(p, "") != want {
			t.Error(p, "opens:", !want)
		}
	}

	// The same player again: the older address ends. So does a day-old one.
	three := start("1", s1, "")
	if open("GET", one.URL).Code == 200 || open("GET", three.URL).Code != 200 {
		t.Error("a new address should end the one before")
	}
	casts.mu.Lock()
	id := strings.Split(three.URL, "/")[2]
	old := casts.m[id]
	old.at = time.Now().Add(-castLasts - time.Minute)
	casts.m[id] = old
	casts.mu.Unlock()
	if open("GET", three.URL).Code == 200 {
		t.Error("a day-old address still opens")
	}

	// Signing out ends it.
	four := start("1", s1, "")
	if code, b := do("POST", "/api/logout", m{}); code != 200 {
		t.Fatal(code, b)
	}
	if w := open("GET", four.URL); w.Code != http.StatusNotFound {
		t.Error("still opens after signing out:", w.Code)
	}
}
