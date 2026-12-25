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

// Notices and requests come from BackTrackarr, asked for the signed-in
// person: the owner as BackTrackarr's owner, anyone else by their Plex name.
// BackTrackarr's answer decides; libraries it hides from someone don't show.
func TestCenterThroughBackTrackarr(t *testing.T) {
	a, _, _, do := setup(t)
	if code, b := do("GET", "/api/center", nil); code != 200 || !strings.Contains(b, `"connected":false`) {
		t.Fatal("not paired:", code, b)
	}
	var mu sync.Mutex
	var got []string // person method path body
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(401)
			return
		}
		who := r.Header.Get("X-Frontarr-Person")
		var body bytes.Buffer
		body.ReadFrom(r.Body)
		got = append(got, who+" "+r.Method+" "+r.URL.RequestURI()+" "+strings.TrimSpace(body.String()))
		if who == "Stranger" {
			w.WriteHeader(403)
			return
		}
		switch {
		case r.URL.Path == "/api/me":
			if who == "owner" {
				json.NewEncoder(w).Encode(m{"user": "admin", "admin": true, "unread_notices": 3})
			} else {
				json.NewEncoder(w).Encode(m{"user": "guest", "can": []string{"requests"}, "hidden_libraries": []string{"9"}})
			}
		case r.URL.Path == "/api/notices/center":
			if who != "owner" {
				w.WriteHeader(403)
				return
			}
			json.NewEncoder(w).Encode(m{"items": []m{{"id": 5, "title": "Heat is buffering"}}, "unread": 1})
		case strings.HasPrefix(r.URL.Path, "/api/notices/"):
			json.NewEncoder(w).Encode(m{"ok": true, "message": "Dismissed."})
		case r.URL.Path == "/api/requests" && r.Method == "GET":
			json.NewEncoder(w).Encode(m{"items": []m{}, "manage": who == "owner"})
		case r.URL.Path == "/api/requests":
			json.NewEncoder(w).Encode(m{"ok": true, "id": 1})
		case strings.HasSuffix(r.URL.Path, "/approve"):
			if who != "owner" {
				w.WriteHeader(403)
				return
			}
			json.NewEncoder(w).Encode(m{"ok": true, "message": "Approved."})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(bt.Close)
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	last := func() string {
		mu.Lock()
		defer mu.Unlock()
		if len(got) == 0 {
			return ""
		}
		return got[len(got)-1]
	}

	// The owner.
	if code, b := do("GET", "/api/center", nil); code != 200 || !strings.Contains(b, `"notices":true`) || !strings.Contains(b, `"unread":3`) || !strings.Contains(b, `"manage":true`) {
		t.Fatal("owner's center:", code, b)
	}
	if last() != "owner GET /api/me " {
		t.Fatal("asked as:", last())
	}
	if code, b := do("GET", "/api/notices?seen=1", nil); code != 200 || !strings.Contains(b, "Heat is buffering") || last() != "owner GET /api/notices/center?seen=1 " {
		t.Fatal("notices:", code, b, last())
	}
	if code, b := do("POST", "/api/notices/5", m{"do": "pause:1h"}); code != 200 || last() != `owner POST /api/notices/5 {"do":"pause:1h"}` {
		t.Fatal("pause:", code, b, last())
	}
	n := len(got)
	for _, bad := range []any{m{"do": "pause:2y"}, m{"do": "delete"}} {
		if code, _ := do("POST", "/api/notices/5", bad); code != 400 {
			t.Error("a made-up action went through:", code)
		}
	}
	if code, _ := do("POST", "/api/notices/x", m{"do": "dismiss"}); code != 400 {
		t.Error("a made-up id went through:", code)
	}
	if len(got) != n {
		t.Error("made-up actions reached BackTrackarr:", got[n:])
	}
	if code, b := do("POST", "/api/requests/4/approve", m{"answer": "ok"}); code != 200 || last() != `owner POST /api/requests/4/approve {"answer":"ok"}` {
		t.Fatal("approve:", code, b, last())
	}

	// Someone else: by their Plex name, with their own permissions.
	guest := asUser(t, a, 8)
	if code, b := guest("GET", "/api/center", nil); code != 200 || !strings.Contains(b, `"notices":false`) || !strings.Contains(b, `"requests":true`) {
		t.Fatal("guest's center:", code, b)
	}
	if last() != "Guest GET /api/me " {
		t.Fatal("asked as:", last())
	}
	if code, _ := guest("GET", "/api/notices", nil); code != 403 {
		t.Error("guest saw notices:", code)
	}
	if code, b := guest("POST", "/api/requests", m{"kind": "title", "title": "Heat (1995)"}); code != 200 || last() != `Guest POST /api/requests {"kind":"title","title":"Heat (1995)"}` {
		t.Fatal("ask:", code, b, last())
	}
	if code, _ := guest("POST", "/api/requests", m{"kind": "role", "title": "admin"}); code != 400 {
		t.Error("a made-up kind went through:", code)
	}
	if code, _ := guest("POST", "/api/requests/4/approve", nil); code != 403 {
		t.Error("guest approved:", code)
	}

	// Libraries BackTrackarr hides from the guest don't show.
	a.st.setKV("sections:8", `[{"id":"1","title":"Movies"},{"id":"9","title":"Kids"}]`)
	_, b := guest("GET", "/api/me", nil)
	if !strings.Contains(b, "Movies") || strings.Contains(b, "Kids") {
		t.Error("hidden library shown:", b)
	}
	if code, _ := guest("GET", "/api/items?type=movie&section=9", nil); code != 403 {
		t.Error("hidden library opened:", code)
	}

	// Not linked to anyone in BackTrackarr: nothing shows.
	a.st.db.Exec(`INSERT INTO users(id,name,owner,account_token,server_token) VALUES(9,'Stranger',0,'a3','t3')`)
	stranger := asUser(t, a, 9)
	if code, b := stranger("GET", "/api/center", nil); code != 200 || !strings.Contains(b, `"linked":false`) {
		t.Fatal("stranger:", code, b)
	}
}

func asUser(t *testing.T, a *app, id int64) func(method, path string, body any) (int, string) {
	t.Helper()
	tok, err := a.st.newSession(id)
	if err != nil {
		t.Fatal(err)
	}
	hs := a.handler()
	return func(method, path string, body any) (int, string) {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		w := httptest.NewRecorder()
		hs.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
}
