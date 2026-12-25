package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestContinueRows(t *testing.T) {
	a, f, _, do := setup(t)
	s := "0123456789abcdef0123"
	rows := func() map[string][]string {
		t.Helper()
		_, b := do("GET", "/api/home", nil)
		var h struct{ Rows []row }
		json.Unmarshal([]byte(b), &h)
		out := map[string][]string{}
		for _, r := range h.Rows {
			for _, c := range r.Cards {
				out[r.Title] = append(out[r.Title], c.Key)
			}
		}
		return out
	}
	has := func(r map[string][]string, title, key string) bool {
		for _, k := range r[title] {
			if k == key {
				return true
			}
		}
		return false
	}
	// A song and a book part heard; Plex lists a song in its row too.
	do("POST", "/api/progress", m{"key": "6011", "session": s, "state": "stopped", "time": 50000, "duration": 200000})
	do("POST", "/api/progress", m{"key": "7012", "session": s, "state": "stopped", "time": 90000, "duration": 200000})
	r := rows()
	if !has(r, "Continue watching", "2012") || has(r, "Continue watching", "6011") {
		t.Error("Continue watching should have the episode and not the song:", r["Continue watching"])
	}
	if !has(r, "Continue listening", "701") || has(r, "Continue listening", "601") {
		t.Error("Continue listening should have the book and not the album:", r["Continue listening"])
	}
	// The title pages offer it.
	if _, b := do("GET", "/api/title/701", nil); !strings.Contains(b, `"inContinue":true`) {
		t.Error("the book's page doesn't offer Remove from Continue")
	}
	if _, b := do("GET", "/api/title/601", nil); !strings.Contains(b, `"inContinue":false`) {
		t.Error("the album's page offers Remove from Continue")
	}
	// Taken off: Plex is asked for the episode; the book is kept off here.
	if code, b := do("DELETE", "/api/continue/2012", nil); code != 200 || !strings.Contains(b, `"plex":true`) {
		t.Error("removing the episode:", code, b)
	}
	if code, _ := do("DELETE", "/api/continue/701", nil); code != 200 {
		t.Error("removing the book:", code)
	}
	if code, _ := do("DELETE", "/api/continue/..%2Fx", nil); code != 404 {
		t.Error("accepted a bad key")
	}
	f.mu.Lock()
	sent := strings.Join(f.log, "\n")
	f.mu.Unlock()
	if !strings.Contains(sent, "PUT /actions/removeFromContinueWatching?ratingKey=2012") || strings.Contains(sent, "ratingKey=701\n") {
		t.Error("Plex wasn't asked as it should be:", sent)
	}
	r = rows()
	if has(r, "Continue watching", "2012") || has(r, "Continue listening", "701") {
		t.Error("still there after Remove from Continue:", r)
	}
	if _, b := do("GET", "/api/title/701", nil); !strings.Contains(b, `"inContinue":false`) {
		t.Error("the book's page still offers Remove from Continue")
	}
	// Played again, the book comes back.
	do("POST", "/api/progress", m{"key": "7012", "session": s, "state": "playing", "time": 95000, "duration": 200000})
	do("POST", "/api/progress", m{"key": "7012", "session": s, "state": "stopped", "time": 96000, "duration": 200000})
	if r = rows(); !has(r, "Continue listening", "701") {
		t.Error("the book didn't come back after playing it:", r["Continue listening"])
	}
	// Another person's rows aren't touched.
	var n int
	a.st.db.QueryRow(`SELECT count(*) FROM continue_hidden`).Scan(&n)
	if n != 1 {
		t.Error("hidden notes:", n)
	}
}
