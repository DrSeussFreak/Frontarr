package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// The menu's folded groups are one person's, the same on every device.
func TestMenuShut(t *testing.T) {
	a, _, _, mac := setup(t)
	phone, guest := asUser(t, a, 7), asUser(t, a, 8)
	shut := func(do func(string, string, any) (int, string)) string {
		var me struct{ Prefs map[string]json.RawMessage }
		_, b := do("GET", "/api/me", nil)
		json.Unmarshal([]byte(b), &me)
		return string(me.Prefs["menuShut"])
	}
	fold := func(at int64, ids ...string) map[string]any { return map[string]any{"at": at, "shut": ids} }
	if v := shut(mac); v != "" {
		t.Fatal("nothing is kept to begin with:", v)
	}
	// A device carries up what it kept for itself; the first to report wins.
	mac("POST", "/api/pref", map[string]any{"key": "menuShut", "value": fold(1, "manage", "yours")})
	phone("POST", "/api/pref", map[string]any{"key": "menuShut", "value": fold(1, "lists")})
	if v := shut(phone); v != `{"at":1,"shut":["manage","yours"]}` {
		t.Fatal("carried up once:", v)
	}
	// Round trip: folded on one device, read on the other.
	mac("POST", "/api/prefs", map[string]any{"theme": "paper", "menuShut": fold(2000, "manage")})
	if v := shut(phone); v != `{"at":2000,"shut":["manage"]}` {
		t.Fatal("the phone sees the Mac's fold:", v)
	}
	// The phone still remembers older folds and saves all its settings: the newer folds stay, its other setting is kept.
	phone("POST", "/api/prefs", map[string]any{"theme": "plum", "menuShut": fold(1500, "lists")})
	phone("POST", "/api/prefs", map[string]any{"theme": "plum"})
	_, b := mac("GET", "/api/me", nil)
	if v := shut(mac); v != `{"at":2000,"shut":["manage"]}` || !strings.Contains(b, `"theme":"plum"`) {
		t.Fatal("older folds don't come back:", v, b)
	}
	if code, _ := phone("POST", "/api/pref", map[string]any{"key": "menuShut", "value": fold(1900)}); code != 200 || shut(mac) != `{"at":2000,"shut":["manage"]}` {
		t.Fatal("an older single change is left out:", shut(mac))
	}
	// A newer one from either wins, and both read the same.
	phone("POST", "/api/pref", map[string]any{"key": "menuShut", "value": fold(3000, "tv", "manage")})
	if x, y := shut(mac), shut(phone); x != y || x != `{"at":3000,"shut":["tv","manage"]}` {
		t.Fatal("both devices agree:", x, y)
	}
	// Another person's menu is their own.
	if v := shut(guest); v != "" {
		t.Fatal("one person's folds are not another's:", v)
	}
	guest("POST", "/api/prefs", map[string]any{"menuShut": fold(9000, "discover")})
	if x, y := shut(mac), shut(guest); x != `{"at":3000,"shut":["tv","manage"]}` || y != `{"at":9000,"shut":["discover"]}` {
		t.Fatal("two people stay apart:", x, y)
	}
}
