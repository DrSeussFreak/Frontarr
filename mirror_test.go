package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func init() { mirrorInline = true }

func TestPlexMirror(t *testing.T) {
	a, f, u, do := setup(t)
	code, b := do("POST", "/api/lists", m{"name": "Comedy night", "rules": m{"type": "mixed", "kinds": []string{"movie", "show"}, "match": "all", "rules": []m{{"field": "genre", "op": "is", "value": "Comedy"}}, "sort": "own"}})
	var r struct{ ID int64 }
	json.Unmarshal([]byte(b), &r)
	if code != 200 || r.ID == 0 {
		t.Fatalf("%d %s", code, b)
	}
	edit := fmt.Sprintf("/api/list/%d/edit", r.ID)
	ed := func(body m) {
		t.Helper()
		if code, b := do("POST", edit, body); code != 200 {
			t.Fatalf("%v: %d %s", body, code, b)
		}
	}
	copyOf := func() (string, string) {
		t.Helper()
		k := a.st.mirrorOf(r.ID).PlexKey
		for _, l := range f.playlists {
			if l["ratingKey"] == k {
				return l["title"].(string), strings.Join(f.contents[k], ",")
			}
		}
		return "", ""
	}
	holds := func(want string) {
		t.Helper()
		if title, keys := copyOf(); title != "Comedy night (Frontarr)" || keys != want {
			t.Errorf("Plex holds %q: %s, want %s", title, keys, want)
		}
	}
	// Made straight away, with whole series as their episodes.
	holds("1,3,5,3011,3012")
	ed(m{"op": "move", "item": m{"key": "30"}, "next": m{"key": "1"}})
	holds("3011,3012,1,3,5")
	ed(m{"op": "out", "item": m{"key": "3"}})
	holds("3011,3012,1,5")
	ed(m{"op": "back", "item": m{"key": "3"}})
	holds("3011,3012,1,3,5")

	ls, _ := a.st.userLists(u.ID, "id=?", r.ID)
	sync := func() {
		t.Helper()
		if err := a.syncMirror(context.Background(), u, ls[0], true); err != nil {
			t.Fatal(err)
		}
	}
	// Changed in Plex: put back, and said.
	k := a.st.mirrorOf(r.ID).PlexKey
	f.contents[k] = []string{"5", "2", "1"}
	sync()
	holds("3011,3012,1,3,5")
	if !strings.Contains(a.st.mirrorOf(r.ID).Note, "changed in Plex") {
		t.Errorf("note: %q", a.st.mirrorOf(r.ID).Note)
	}
	// Copying from Plex doesn't bring it back as a second list.
	if err := a.copier.copy(context.Background(), u, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.st.userLists(u.ID, "name LIKE '%Frontarr%'"); len(got) != 0 {
		t.Errorf("the Plex copy came back as %d lists", len(got))
	}
	// Never one Frontarr didn't make, even with the same name.
	f.playlists = append(f.playlists, m{"ratingKey": "777", "type": "playlist", "title": "Comedy night (Frontarr)", "playlistType": "video"})
	f.contents["777"] = []string{"2"}
	sync()
	if strings.Join(f.contents["777"], ",") != "2" {
		t.Error("touched a playlist it didn't make")
	}
	// Deleted in Plex: asked, not made again.
	f.playlists = slices.DeleteFunc(f.playlists, func(l m) bool { return l["ratingKey"] == k })
	sync()
	_, b = do("GET", fmt.Sprintf("/api/list/%d", r.ID), nil)
	var page struct{ Mirror map[string]any }
	json.Unmarshal([]byte(b), &page)
	if page.Mirror["gone"] != true {
		t.Errorf("after a delete in Plex: %v", page.Mirror)
	}
	sync()
	if a.st.mirrorOf(r.ID).PlexKey != k {
		t.Error("made it again without asking")
	}
	ed(m{"op": "remake"})
	holds("3011,3012,1,3,5")
	// The switch turns it off and takes the copy away.
	k = a.st.mirrorOf(r.ID).PlexKey
	ed(m{"op": "mirror", "on": false})
	if slices.ContainsFunc(f.playlists, func(l m) bool { return l["ratingKey"] == k }) || a.st.mirrorOf(r.ID).PlexKey != "" {
		t.Error("switched off, the copy is still on Plex")
	}
	ed(m{"op": "mirror", "on": true})
	holds("3011,3012,1,3,5")
	// Deleting the list deletes its copy.
	k = a.st.mirrorOf(r.ID).PlexKey
	if code, b := do("DELETE", fmt.Sprintf("/api/list/%d", r.ID), m{}); code != 200 {
		t.Fatal(code, b)
	}
	if slices.ContainsFunc(f.playlists, func(l m) bool { return l["ratingKey"] == k }) {
		t.Error("the list is deleted, its copy isn't")
	}
}
