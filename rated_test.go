package main

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRatingsMadeElsewhereShowAtOnce(t *testing.T) {
	old := ratedSettle
	ratedSettle = 0
	defer func() { ratedSettle = old }()
	a, f, _, _, listen := liveSetup(t)
	owner := a.owner()
	pages := listen(owner.ID)
	a.st.setKV("backtrackarr_back", hashToken("fr_secret"))
	plexSays := func(key string, v any) {
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, it := range f.find([]string{key}) {
			it["userRating"] = v
		}
	}
	say := func(method, path, key, body string) int {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		return w.Code
	}
	rating := func(key string) (v float64) {
		a.st.db.QueryRow(`SELECT rating FROM state WHERE user_id=? AND key=?`, owner.ID, key).Scan(&v)
		return v
	}
	shown := func(key string) {
		t.Helper()
		for {
			if n := next(t, pages, "state"); slices.Contains(n.Keys, key) {
				return
			}
		}
	}

	plexSays("4", 7.5)
	if c := say("POST", "/api/changed", "fr_secret", `{"key":"4","what":"rating"}`); c != 200 {
		t.Fatal(c)
	}
	shown("4")
	if v := rating("4"); v != 7.5 {
		t.Error("the rating here is", v)
	}
	plexSays("4", 0) // cleared
	say("POST", "/api/changed", "fr_secret", `{"key":"4","what":"rating"}`)
	shown("4")
	if v := rating("4"); v != 0 {
		t.Error("a cleared rating is still here:", v)
	}

	// One waiting to go to Plex is newer than what Plex has.
	a.st.db.Exec(`UPDATE state SET rating=9 WHERE user_id=? AND key='4'`, owner.ID)
	a.st.db.Exec(`INSERT INTO outbox(user_id,key,kind,value,at) VALUES(?,'4','rating',9,?)`, owner.ID, time.Now().Unix())
	a.readRating(t.Context(), owner, "4")
	if v := rating("4"); v != 9 {
		t.Error("the waiting rating was undone:", v)
	}

	// The key opens nothing else that changes something, and only it opens this.
	for _, c := range []struct {
		path, key, body string
		want            int
	}{
		{"/api/changed", "wrong", `{"key":"4","what":"rating"}`, 401},
		{"/api/rate/4", "fr_secret", `{"rating":1}`, 401},
		{"/api/watched/4", "fr_secret", `{"watched":true}`, 401},
		{"/api/changed", "fr_secret", `{"key":"../x","what":"rating"}`, 400},
		{"/api/changed", "fr_secret", `{"key":"4","what":"watched"}`, 400},
	} {
		if got := say("POST", c.path, c.key, c.body); got != c.want {
			t.Errorf("%s with %s: %d, want %d", c.path, c.body, got, c.want)
		}
	}
}
