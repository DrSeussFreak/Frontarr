package main

import (
	"bytes"
	"net/http/httptest"
	"testing"
)

// Two copies of Radarr both call themselves "Radarr"; the address one sends
// says which it is. Without it, the name it gives is what shows.
func TestHookNamesTheCopy(t *testing.T) {
	a, _, _, _ := setup(t)
	a.st.setKV("arrs", `{"radarr":{"url":"http://films.example:7878"},"radarr-2":{"url":"http://films.example:7879/kids/","title":"Kids films"}}`)
	a.st.setKV("hook_in", "made-up")
	for _, c := range []struct{ body, want string }{
		{`{"eventType":"Test","instanceName":"Radarr","applicationUrl":"http://films.example:7879/kids"}`, "Kids films"},
		{`{"eventType":"Test","instanceName":"Radarr","applicationUrl":"http://FILMS.example:7878/"}`, "Radarr"},
		{`{"eventType":"Test","instanceName":"Radarr 4K","applicationUrl":""}`, "Radarr 4K"},
		{`{"eventType":"Test","instanceName":"Radarr 4K","applicationUrl":"http://elsewhere.example"}`, "Radarr 4K"},
		{`{"eventType":"Test"}`, "Another app"},
	} {
		r := httptest.NewRequest("POST", "/hook/made-up", bytes.NewBufferString(c.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		a.hooks.mu.Lock()
		got := ""
		if n := len(a.hooks.came); n > 0 {
			got = a.hooks.came[0].Name
		}
		a.hooks.mu.Unlock()
		if w.Code != 204 || got != c.want {
			t.Errorf("%s: %d %q, want %q", c.body, w.Code, got, c.want)
		}
	}
}

// The name BackTrackarr gives an app shows as it was typed.
func TestArrTitleKeepsTheName(t *testing.T) {
	for in, want := range map[string]string{"radarr": "Radarr", "Kids films": "Kids films", "4K films": "4K films", "élan": "Élan", "": ""} {
		if got := arrTitle(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
