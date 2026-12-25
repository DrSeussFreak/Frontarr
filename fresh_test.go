package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A person who pulls a page down, or presses Refresh, gets what is true now:
// the answers the server keeps ready to be quick are set aside for that one.

// asking gives a way to ask as the owner, with the apps' "refresh" header or without.
func asking(t *testing.T, a *app) func(path string, fresh bool) string {
	tok, _ := a.st.newSession(7)
	hs := a.handler()
	return func(path string, fresh bool) string {
		r := httptest.NewRequest("GET", path, bytes.NewReader(nil))
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		if fresh {
			r.Header.Set("X-Frontarr-Fresh", "1")
		}
		w := httptest.NewRecorder()
		hs.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
}

// The lists page is kept ready, and something watched doesn't make it be
// worked out again at once. A refresh does.
func TestRefreshWorksTheListsPageOutAgain(t *testing.T) {
	a, _, _, _ := setup(t)
	ask := asking(t, a)
	before := ask("/api/lists", false)
	// A film or episode shown on the lists page.
	var key string
	var ls []struct{ Cards []card }
	json.Unmarshal([]byte(before), &ls)
	for _, l := range ls {
		for _, c := range l.Cards {
			if key == "" && !c.Watched && (c.Type == "movie" || c.Type == "episode") {
				key = c.Key
			}
		}
	}
	if key == "" {
		t.Fatal("no unwatched film or episode on the lists page to try with")
	}
	// Watched in another Plex app: only the person's state moves, no list does.
	if _, err := a.st.db.Exec(`UPDATE state SET views=1 WHERE user_id=7 AND key=?`, key); err != nil {
		t.Fatal(err)
	}
	if ask("/api/lists", false) != before {
		t.Fatal("the page kept ready was expected to answer; if it no longer does, this test has nothing to show")
	}
	fresh := ask("/api/lists", true)
	if fresh == before {
		t.Fatalf("after a refresh the lists page should show %s as watched; it is the kept page still", key)
	}
	// And that answer is the one kept from here on.
	if ask("/api/lists", false) != fresh {
		t.Fatal("the fresh answer wasn't kept for the next one")
	}
}

// Home doesn't wait for Plex's Continue watching when it has an earlier
// answer. A refresh waits for the new one.
func TestRefreshWaitsForPlexContinue(t *testing.T) {
	a, f, _, _ := setup(t)
	ask := asking(t, a)
	row := func(fresh bool) string {
		var d struct{ Rows []row }
		json.Unmarshal([]byte(ask("/api/home", fresh)), &d)
		for _, r := range d.Rows {
			if r.Title == "Continue watching" {
				return " " + keysOf(r.Cards) + " "
			}
		}
		return ""
	}
	a.st.db.Exec(`UPDATE state SET views=0,"offset"=0,last_viewed=0 WHERE user_id=7`)
	if got := row(false); !strings.Contains(got, "2012") {
		t.Fatalf("Plex's row should show: %q", got)
	}
	// In another Plex app 2012 was taken off Continue watching. Plex now takes most of a second to say so.
	slowly := func() {
		slow := make(chan struct{})
		f.mu.Lock()
		f.offDeck = append(f.offDeck, "2012")
		f.slowDeck = slow
		f.mu.Unlock()
		time.AfterFunc(600*time.Millisecond, func() { close(slow) })
	}
	slowly()
	if got := row(false); !strings.Contains(got, "2012") {
		t.Fatalf("without a refresh Home shows Plex's last answer and doesn't wait: %q", got)
	}
	a.saving.Wait() // that late answer is in: 2012 is off the row the server holds
	// It is back on Plex's row, and again Plex is slow to say so.
	f.mu.Lock()
	f.offDeck = nil
	f.mu.Unlock()
	slowly2 := make(chan struct{})
	f.mu.Lock()
	f.slowDeck = slowly2
	f.mu.Unlock()
	time.AfterFunc(600*time.Millisecond, func() { close(slowly2) })
	start := time.Now()
	if got := row(true); !strings.Contains(got, "2012") {
		t.Fatalf("a refresh should wait for Plex's new answer: %q", got)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("the refresh waited %v", took)
	}
}
