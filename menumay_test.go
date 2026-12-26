package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The menu leaves out what a person can't use: DVR unless the owner lets
// them record, Reports when BackTrackarr says no or doesn't know them.
func TestMenuLeavesOutWhatIsNotAllowed(t *testing.T) {
	a, _, _, do := setup(t)
	guest := asUser(t, a, 8)
	if _, b := do("GET", "/api/me", nil); !strings.Contains(b, `"dvr":true`) || !strings.Contains(b, `"reports":false`) {
		t.Fatal("owner, BackTrackarr not connected:", b)
	}
	answers := map[string]func(http.ResponseWriter){
		"may": func(w http.ResponseWriter) { json.NewEncoder(w).Encode(m{"user": "guest", "can": []string{"history"}}) },
		"may not": func(w http.ResponseWriter) {
			json.NewEncoder(w).Encode(m{"user": "guest", "can": []string{"requests"}})
		},
		"unlinked":  func(w http.ResponseWriter) { w.WriteHeader(403) },
		"no answer": func(w http.ResponseWriter) { w.WriteHeader(500) },
	}
	for _, x := range []struct{ name, want string }{{"no answer", "true"}, {"may not", "false"}, {"no answer", "false"}, {"may", "true"}, {"unlinked", "false"}} {
		bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { answers[x.name](w) }))
		a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`) // a new address, so it is asked afresh
		b := ""
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if _, b = guest("GET", "/api/me", nil); strings.Contains(b, `"reports":`+x.want) {
				break
			}
		}
		if !strings.Contains(b, `"reports":`+x.want) || !strings.Contains(b, `"dvr":false`) {
			t.Errorf("%s: want reports %s and no DVR: %s", x.name, x.want, b)
		}
		if _, b := do("GET", "/api/me", nil); !strings.Contains(b, `"reports":true`) {
			t.Errorf("%s: the owner lost Reports: %s", x.name, b)
		}
		a.saving.Wait()
		bt.Close()
	}
	a.st.setKV("dvr_others", "[8]")
	if _, b := guest("GET", "/api/me", nil); !strings.Contains(b, `"dvr":true`) {
		t.Error("let in by the owner, still no DVR:", b)
	}
}
