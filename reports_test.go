package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Reports come from BackTrackarr, asked as the signed-in person, so it
// decides whose plays they get. Rows of a library hidden from someone are
// left out here as well, and an old BackTrackarr is named as the reason.
func TestReportsThroughBackTrackarr(t *testing.T) {
	a, _, _, do := setup(t)
	if code, b := do("GET", "/api/reports", nil); code != 409 || !strings.Contains(b, "isn't connected") {
		t.Fatal("not paired:", code, b)
	}
	var mu sync.Mutex
	var got string
	old := false
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		who := r.Header.Get("X-Frontarr-Person")
		switch {
		case r.URL.Path == "/api/me":
			if who == "owner" {
				json.NewEncoder(w).Encode(m{"user": "admin", "admin": true})
			} else {
				json.NewEncoder(w).Encode(m{"user": "guest", "can": []string{"history"}, "hidden_libraries": []string{"9"}})
			}
		case r.URL.Path == "/api/reports" && !old:
			got = who + " " + r.URL.RawQuery
			json.NewEncoder(w).Encode(m{"from": "2026-01-01", "to": "2026-01-31", "people": []string{}, "report": m{"plays": 2,
				"libraries": []m{{"name": "Movies", "section": "1", "plays": 1}, {"name": "Kids", "section": "9", "plays": 1}}}})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(bt.Close)
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)

	code, b := do("GET", "/api/reports?from=2026-01-01&to=2026-01-31&who=Guest", nil)
	if code != 200 || !strings.Contains(b, `"Kids"`) || got != "owner from=2026-01-01&to=2026-01-31&user=Guest" {
		t.Fatal("owner:", code, b, got)
	}
	// Dates that aren't dates aren't passed on.
	if do("GET", "/api/reports?from=1;drop&to=yesterday", nil); got != "owner " {
		t.Error("bad dates were passed on:", got)
	}

	guest := asUser(t, a, 8)
	a.st.setKV("sections:8", `[{"id":"1","title":"Movies"},{"id":"9","title":"Kids"}]`)
	code, b = guest("GET", "/api/reports?who=Owner", nil)
	if code != 200 || got != "Guest user=Owner" { // BackTrackarr turns the name into the asker's own
		t.Fatal("guest:", code, b, got)
	}
	if strings.Contains(b, "Kids") || !strings.Contains(b, `"Movies"`) {
		t.Error("a hidden library's row reached the guest:", b)
	}

	old = true
	if code, b := do("GET", "/api/reports", nil); code != 404 || !strings.Contains(b, "too old for reports") {
		t.Error("old BackTrackarr:", code, b)
	}
}

// A month's report can take BackTrackarr longer than its other answers may.
func TestReportsMayTakeLonger(t *testing.T) {
	a, _, _, do := setup(t)
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(400 * time.Millisecond)
		w.Write([]byte(`{"report":{"plays":2}}`))
	}))
	t.Cleanup(bt.Close)
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	was := btkClient
	btkClient = &http.Client{Timeout: 100 * time.Millisecond}
	t.Cleanup(func() { btkClient = was })
	if code, b := do("GET", "/api/reports", nil); code != 200 || !strings.Contains(b, `"plays":2`) {
		t.Fatal("a slow report was given up on:", code, b)
	}
	if btkClientFor("/api/me") != btkClient || btkSlowClient.Timeout >= 40*time.Second {
		t.Error("only reports wait, and for less time than the apps do")
	}
}
