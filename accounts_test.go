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

// One device, two accounts: no typing to switch, except a PIN where Plex has one.
func TestAccounts(t *testing.T) {
	a, _, _, _ := setup(t)
	down := false
	tv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-Plex-Token")
		switch {
		case down:
			w.WriteHeader(500)
		case r.URL.Path == "/api/v2/user" && tok == "acct":
			json.NewEncoder(w).Encode(m{"id": 7, "uuid": "u-own", "title": "Owner", "thumb": "https://plex.tv/own.png", "protected": true})
		case r.URL.Path == "/api/v2/user" && tok == "acct2": // doesn't say, and isn't in a Home
			json.NewEncoder(w).Encode(m{"id": 8, "uuid": "u-guest", "title": "Guest"})
		case r.URL.Path == "/api/v2/home/users/u-own/switch" && tok == "acct" && r.URL.Query().Get("pin") == "1234":
			json.NewEncoder(w).Encode(m{"id": 7, "authToken": "x"})
		case strings.HasSuffix(r.URL.Path, "/switch"):
			w.WriteHeader(401)
		default:
			w.WriteHeader(404)
		}
	}))
	defer tv.Close()
	old := plexTV
	plexTV = tv.URL
	defer func() { plexTV = old }()
	hs := a.handler()
	// A device: one cookie, as a browser keeps it.
	type device struct {
		tok string
		age int
	}
	ask := func(d *device, method, path string, body any) (int, string) {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		if d.tok != "" {
			r.AddCookie(&http.Cookie{Name: "frontarr", Value: d.tok})
		}
		w := httptest.NewRecorder()
		hs.ServeHTTP(w, r)
		for _, c := range w.Result().Cookies() {
			d.tok, d.age = c.Value, c.MaxAge
		}
		return w.Code, w.Body.String()
	}
	who := func(d *device) string {
		var x struct{ Name string }
		_, b := ask(d, "GET", "/api/me", nil)
		json.Unmarshal([]byte(b), &x)
		return x.Name
	}
	list := func(d *device) (out struct {
		Accounts   []deviceAccount
		Keep, Pick bool
	}) {
		_, b := ask(d, "GET", "/api/accounts", nil)
		if err := json.Unmarshal([]byte(b), &out); err != nil {
			t.Fatal(b)
		}
		return
	}
	tok, _ := a.st.newSession(7) // from before devices
	d := &device{tok: tok}
	if l := list(d); len(l.Accounts) != 1 || !l.Accounts[0].On || !l.Accounts[0].PIN || l.Accounts[0].Thumb == "" || l.Pick || l.Keep {
		t.Fatalf("one account: %+v", l)
	}
	// Another account signs in here, as loginCheck does.
	signIn := func(d *device, id int64) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", nil)
		if d.tok != "" {
			r.AddCookie(&http.Cookie{Name: "frontarr", Value: d.tok})
		}
		if err := a.enter(&call{w: w, r: r}, id, true); err != nil {
			t.Fatal(err)
		}
		d.tok = w.Result().Cookies()[0].Value
	}
	before := d.tok
	signIn(d, 8)
	if who(&device{tok: before}) != "" {
		t.Error("the sign-in from before still works")
	}
	if l := list(d); who(d) != "Guest" || len(l.Accounts) != 2 || !l.Pick {
		t.Fatalf("two accounts: %+v", l)
	}
	// Back to the owner: the PIN first.
	if c, b := ask(d, "POST", "/api/accounts/switch", m{"id": 7}); c != 200 || !strings.Contains(b, `"pin":true`) || who(d) != "Guest" {
		t.Fatal("no PIN asked:", c, b)
	}
	if c, _ := ask(d, "POST", "/api/accounts/switch", m{"id": 7, "pin": "1"}); c != 403 || who(d) != "Guest" {
		t.Fatal("wrong PIN let through")
	}
	if c, b := ask(d, "POST", "/api/accounts/switch", m{"id": 7, "pin": "1234"}); c != 200 || who(d) != "Owner" {
		t.Fatal("not switched:", c, b)
	}
	// Without a PIN, one tap.
	if c, b := ask(d, "POST", "/api/accounts/switch", m{"id": 8}); c != 200 || who(d) != "Guest" {
		t.Fatal("not switched:", c, b)
	}
	// Plex out of reach: nobody gets past a PIN that way.
	down = true
	if c, _ := ask(d, "POST", "/api/accounts/switch", m{"id": 7}); c != 424 || who(d) != "Guest" {
		t.Error("let into an account with a PIN while Plex was away")
	}
	down = false
	// Another device knows nothing of these.
	other := &device{}
	if l := list(other); len(l.Accounts) != 0 {
		t.Error("a stranger sees accounts")
	}
	if c, _ := ask(other, "POST", "/api/accounts/switch", m{"id": 8}); c != 403 {
		t.Error("a stranger can switch:", c)
	}
	signIn(other, 8)
	if c, _ := ask(other, "POST", "/api/accounts/switch", m{"id": 7, "pin": "1234"}); c != 403 {
		t.Error("an account used on another device can be taken:", c)
	}
	// Keep me signed in: no picker, no end, and only for that account.
	ask(d, "POST", "/api/accounts/keep", m{"on": true})
	if l := list(d); !l.Keep || l.Pick || d.age != cookieDays*86400 {
		t.Fatalf("not kept: %+v %d", l, d.age)
	}
	past := time.Now().Unix() - 5
	a.st.db.Exec(`UPDATE device_users SET until=? WHERE user_id=7`, past) // the owner's 90 days are over
	if who(d) != "Guest" {
		t.Error("kept account ended")
	}
	if l := list(d); len(l.Accounts) != 1 {
		t.Errorf("an ended account is still offered: %+v", l)
	}
	if c, _ := ask(d, "POST", "/api/accounts/switch", m{"id": 7, "pin": "1234"}); c != 403 {
		t.Error("an ended account can be switched to:", c)
	}
	ask(d, "POST", "/api/accounts/keep", m{"on": false})
	if l := list(d); l.Keep {
		t.Error("still kept")
	}
	a.st.db.Exec(`UPDATE device_users SET until=? WHERE user_id=8`, past)
	if who(d) != "" {
		t.Error("90 days never end")
	}
	// Signing out leaves the others to choose from.
	d = &device{}
	signIn(d, 7)
	signIn(d, 8)
	if c, _ := ask(d, "POST", "/api/logout", m{}); c != 200 || who(d) != "" || d.tok == "" {
		t.Fatal("sign out:", c, who(d))
	}
	if l := list(d); len(l.Accounts) != 1 || l.Accounts[0].ID != 7 || !l.Pick {
		t.Fatalf("after signing out: %+v", l)
	}
	if c, _ := ask(d, "GET", "/api/home", nil); c != 401 {
		t.Error("signed out, but still reads:", c)
	}
	if c, _ := ask(d, "POST", "/api/accounts/switch", m{"id": 7, "pin": "1234"}); c != 200 || who(d) != "Owner" {
		t.Error("can't come back after someone else signed out")
	}
	ask(d, "POST", "/api/logout", m{})
	if l := list(d); len(l.Accounts) != 0 || d.tok != "" {
		t.Errorf("the last one out leaves something: %+v", l)
	}
}
