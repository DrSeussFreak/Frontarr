package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Plex can take seconds over Continue watching. Home shows its last answer,
// with what happened since, and doesn't wait.
func TestContinueWithSlowPlex(t *testing.T) {
	a, f, _, call := setup(t)
	row := func() string {
		_, b := call("GET", "/api/home", nil)
		var d struct{ Rows []row }
		json.Unmarshal([]byte(b), &d)
		for _, r := range d.Rows {
			if r.Title == "Continue watching" {
				return " " + keysOf(r.Cards) + " "
			}
		}
		return ""
	}
	a.st.db.Exec(`UPDATE state SET views=0,"offset"=0,last_viewed=0 WHERE user_id=7`)
	if got := row(); !strings.Contains(got, "2012") {
		t.Fatalf("Plex's row should show: %q", got)
	}
	slow := make(chan struct{})
	f.mu.Lock()
	f.slowDeck = slow
	f.mu.Unlock()
	t.Cleanup(func() { close(slow) })
	start := time.Now()
	if got := row(); !strings.Contains(got, "2012") {
		t.Errorf("with Plex slow, its last answer should show: %q", got)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("Home waited %v for Plex", took)
	}
	later := time.Now().Unix() + 60
	a.st.db.Exec(`UPDATE state SET "offset"=60000,last_viewed=? WHERE user_id=7 AND key='3012'`, later)
	if got := row(); !strings.Contains(got, "3012") || !strings.Contains(got, "2012") {
		t.Errorf("a title started since should be there at once: %q", got)
	}
	a.st.db.Exec(`UPDATE state SET views=1,"offset"=0,last_viewed=? WHERE user_id=7 AND key='3012'`, later)
	if code, b := call("DELETE", "/api/continue/2012", nil); code != 200 {
		t.Fatal(code, b)
	}
	if got := row(); strings.Contains(got, "2012") || strings.Contains(got, "3012") {
		t.Errorf("a title seen to the end, or taken off, should go at once: %q", got)
	}
}
