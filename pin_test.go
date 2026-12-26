package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// An account known to have a PIN keeps asking for it when Plex gives no clear
// answer, and stops when Plex's list of the Home says the PIN is gone.
func TestPINStaysAsked(t *testing.T) {
	a, _, _, _ := setup(t)
	self, code := m{"id": 7, "uuid": "u-own"}, 200
	users := []m{}
	tv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v2/user":
			json.NewEncoder(w).Encode(self)
		case code != 200:
			w.WriteHeader(code)
		default:
			json.NewEncoder(w).Encode(m{"users": users})
		}
	}))
	defer tv.Close()
	old := plexTV
	plexTV = tv.URL
	defer func() { plexTV = old }()
	in := func(pin bool) []m { return []m{{"id": 7, "uuid": "u-own", "protected": pin}} }
	no := m{"id": 7, "uuid": "u-own", "protected": false}
	for _, x := range []struct {
		name  string
		was   int
		self  m
		code  int
		users []m
		want  bool
	}{
		{"known, the Home refuses", 1, m{"id": 7, "uuid": "u-own"}, 401, nil, true},
		{"known, a list without them", 1, m{"id": 7, "uuid": "u-own"}, 200, []m{}, true},
		{"known, the account says no, the Home says yes", 1, no, 200, in(true), true},
		{"known, the account says no, the Home refuses", 1, no, 401, nil, true},
		{"known, the PIN was taken off", 1, no, 200, in(false), false},
		{"known, left the Home", 1, m{"id": 7, "uuid": "u-own"}, 404, nil, false},
		{"none before, the Home refuses", 0, m{"id": 7, "uuid": "u-own"}, 401, nil, false},
		{"none before, now one", 0, m{"id": 7, "uuid": "u-own"}, 200, in(true), true},
	} {
		self, code, users = x.self, x.code, x.users
		if _, err := a.st.db.Exec(`UPDATE users SET protected=? WHERE id=7`, x.was); err != nil {
			t.Fatal(err)
		}
		me, err := a.plexSelf(context.Background(), &user{ID: 7, AccountToken: "acct"})
		if err != nil {
			t.Fatal(x.name, err)
		}
		var kept bool
		a.st.db.QueryRow(`SELECT protected FROM users WHERE id=7`).Scan(&kept)
		if *me.Protected != x.want || kept != x.want || me.UUID != "u-own" {
			t.Errorf("%s: asked %v, kept %v, want %v", x.name, *me.Protected, kept, x.want)
		}
	}
}
