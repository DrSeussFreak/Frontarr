package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Two people on two devices at once: what one of them saves never shows up
// with the other.
func TestTwoPeopleAtOnce(t *testing.T) {
	a, _, _, _ := setup(t)
	hs := a.handler()
	device := func(id int64) func(method, path string, body any) (int, string) {
		tok, _ := a.st.newSession(id)
		return func(method, path string, body any) (int, string) {
			b, _ := json.Marshal(body)
			r := httptest.NewRequest(method, path, bytes.NewReader(b))
			r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
			w := httptest.NewRecorder()
			hs.ServeHTTP(w, r)
			return w.Code, w.Body.String()
		}
	}
	owner, guest := device(7), device(8)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			owner("POST", "/api/prefs", m{"theme": "owner-theme", "sidebar": []string{"owner-only"}})
		}()
		go func() {
			defer wg.Done()
			guest("POST", "/api/prefs", m{"theme": "guest-theme"})
		}()
	}
	wg.Wait()
	if c, b := owner("POST", "/api/lists/new", m{"name": "Owner's own list", "kind": "fixed"}); c != 200 {
		t.Fatal(c, b)
	}
	owner("DELETE", "/api/upnext/1", nil)
	owner("DELETE", "/api/continue/1", nil)

	_, ob := owner("GET", "/api/me", nil)
	_, gb := guest("GET", "/api/me", nil)
	if !strings.Contains(ob, "owner-theme") || strings.Contains(ob, "guest-theme") {
		t.Error("the owner's settings:", ob)
	}
	if !strings.Contains(gb, "guest-theme") || strings.Contains(gb, "owner-theme") || strings.Contains(gb, "owner-only") {
		t.Error("the guest's settings:", gb)
	}
	if _, b := owner("GET", "/api/lists", nil); !strings.Contains(b, "Owner's own list") {
		t.Error("the owner lost the list:", b)
	}
	if _, b := guest("GET", "/api/lists", nil); strings.Contains(b, "Owner's own list") {
		t.Error("the guest sees the owner's list:", b)
	}
	var mine, theirs int
	a.st.db.QueryRow(`SELECT count(*) FROM continue_hidden WHERE user_id=7`).Scan(&mine)
	a.st.db.QueryRow(`SELECT count(*) FROM continue_hidden WHERE user_id=8`).Scan(&theirs)
	if mine == 0 || theirs != 0 {
		t.Error("Not now and taking off Continue watching:", mine, theirs)
	}
	// Watched and progress come from each person's own Plex record.
	var leak int
	a.st.db.QueryRow(`SELECT count(*) FROM state WHERE user_id=8`).Scan(&leak)
	if leak != 0 {
		t.Error("the guest has the owner's watched and progress:", leak)
	}
}
