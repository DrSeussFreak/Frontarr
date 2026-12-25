package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMetaMore(t *testing.T) {
	a, f, _, do := setup(t)
	defer func(d []time.Duration) { recopyAfter = d }(recopyAfter)
	recopyAfter = nil
	wrote := func(want string) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return slices.Contains(f.log, want)
	}
	last := func() string { f.mu.Lock(); defer f.mu.Unlock(); return f.log[len(f.log)-1] }
	// Tags, dates, files and which pictures a film has.
	code, b := do("GET", "/api/meta/1", nil)
	if code != 200 || !strings.Contains(b, `{"id":"genre","label":"Genres","tags":[{"tag":"Comedy"},{"tag":"Drama"}],"locked":false}`) ||
		!strings.Contains(b, `{"id":"actor","label":"Cast","tags":[{"tag":"Ana Star","role":"Lead"}],"locked":false,"roles":true}`) ||
		!strings.Contains(b, `"id":"originallyAvailableAt"`) || !strings.Contains(b, `"pictures":["poster","art","logo"]`) || !strings.Contains(b, `"name":"path.mp4"`) || strings.Contains(b, "/secret") {
		t.Fatal(code, b)
	}
	// A whole list is set and locked; names left out are taken away.
	if code, b := do("POST", "/api/meta/1/tags", m{"field": "genre", "tags": []m{{"tag": " Drama "}, {"tag": "Sci-Fi & Fantasy"}, {"tag": "drama"}}}); code != 200 ||
		!wrote("PUT /library/sections/1/all?genre.locked=1&genre%5B0%5D.tag.tag=Drama&genre%5B1%5D.tag.tag=Sci-Fi+%26+Fantasy&genre%5B%5D.tag.tag-=Comedy&id=1&type=1") {
		t.Error("genres:", code, b, last())
	}
	if code, _ := do("POST", "/api/meta/1/tags", m{"field": "actor", "tags": []m{{"tag": "Bo Lane", "role": "Captain"}}}); code != 200 ||
		!wrote("PUT /library/sections/1/all?actor.locked=1&actor%5B0%5D.tag.tag=Bo+Lane&actor%5B0%5D.tagging.text=Captain&actor%5B%5D.tag.tag-=Ana%2520Star&id=1&type=1") {
		t.Error("cast:", last())
	}
	if code, _ := do("POST", "/api/meta/1/tags", m{"field": "genre", "unlock": true}); code != 200 || !wrote("PUT /library/sections/1/all?genre.locked=0&id=1&type=1") {
		t.Error("unlock:", last())
	}
	if code, _ := do("POST", "/api/meta/1/tags", m{"field": "mood", "tags": []m{{"tag": "x"}}}); code != 400 {
		t.Error("a film has no moods", code)
	}
	// Dates.
	if code, _ := do("POST", "/api/meta/1", m{"values": m{"originallyAvailableAt": "1994-06-24"}}); code != 200 || !wrote("PUT /library/sections/1/all?id=1&originallyAvailableAt.locked=1&originallyAvailableAt.value=1994-06-24&type=1") {
		t.Error("date:", last())
	}
	if code, _ := do("POST", "/api/meta/1", m{"values": m{"originallyAvailableAt": "24/06/1994"}}); code != 400 {
		t.Error("bad date", code)
	}
	// A picture from a link; never one on the home network.
	if code, _ := do("POST", "/api/meta/1/link?kind=logo", m{"url": "https://example.com/logo.png"}); code != 200 || !wrote("POST /library/metadata/1/clearLogos  0") {
		t.Error("logo link:", last())
	}
	for _, u := range []string{"http://192.168.1.5/x.jpg", "http://localhost/x.jpg", "file:///etc/passwd", "https://nas.local/x.jpg", "http://127.0.0.1:32400/x", "https://plex/x.jpg"} {
		if code, _ := do("POST", "/api/meta/1/link?kind=poster", m{"url": u}); code != 400 {
			t.Error("private link allowed:", u, code)
		}
	}
	// Analyse.
	if code, _ := do("POST", "/api/meta/1/analyze", m{}); code != 200 {
		t.Error("analyze", code)
	}
	// A file that isn't the title's can't be deleted.
	n := len(f.log)
	if code, _ := do("POST", "/api/meta/1/deletefile", m{"media": 12345}); code != 400 || len(f.log) != n {
		t.Error("deleting another file", code)
	}
	// Several at once: words and tags added and taken away; never titles, never two kinds.
	if code, b := do("POST", "/api/meta/batch", m{"keys": []string{"1", "2"}, "values": m{"contentRating": "PG"}, "add": m{"label": []string{"Family"}}, "remove": m{"genre": []string{"Drama"}}}); code != 200 ||
		!wrote("PUT /library/sections/1/all?contentRating.locked=1&contentRating.value=PG&genre.locked=1&genre%5B%5D.tag.tag-=Drama&id=1%2C2&label.locked=1&label%5B0%5D.tag.tag=Family&type=1") {
		t.Error("batch:", code, b, last())
	}
	if code, _ := do("POST", "/api/meta/batch", m{"keys": []string{"1", "2"}, "values": m{"title": "Same"}}); code != 400 {
		t.Error("batch title", code)
	}
	if code, _ := do("POST", "/api/meta/batch", m{"keys": []string{"1", "2011"}, "values": m{"contentRating": "PG"}}); code != 400 {
		t.Error("batch two kinds", code)
	}
	// Only the owner.
	a.st.db.Exec(`UPDATE users SET owner=0`)
	n = len(f.log)
	for _, x := range []string{"/api/meta/1/tags", "/api/meta/1/link", "/api/meta/1/analyze", "/api/meta/1/deletefile", "/api/meta/batch"} {
		if code, _ := do("POST", x, m{"field": "genre", "tags": []m{{"tag": "x"}}, "url": "https://example.com/a.jpg", "keys": []string{"1"}, "values": m{"contentRating": "R"}}); code != 403 {
			t.Error(x, code)
		}
	}
	if len(f.log) != n {
		t.Error("somebody else changed Plex:", f.log[n:])
	}
}
