package main

import (
	"encoding/json"
	"testing"
)

// How a person arranged the menu (which group an entry was moved into, and the
// groups' order) is theirs, the same on every device, and a reset clears it.
func TestMenuArrangement(t *testing.T) {
	a, _, _, mac := setup(t)
	phone, guest := asUser(t, a, 7), asUser(t, a, 8)
	side := func(do func(string, string, any) (int, string)) string {
		var me struct{ Prefs map[string]json.RawMessage }
		_, b := do("GET", "/api/me", nil)
		json.Unmarshal([]byte(b), &me)
		return string(me.Prefs["side"])
	}
	// An older saved state, an order only, is kept as it is.
	mac("POST", "/api/pref", map[string]any{"key": "side", "value": m{"order": []string{"lib3", "lib1"}}})
	if v := side(phone); v != `{"order":["lib3","lib1"]}` {
		t.Fatal("an old saved order:", v)
	}
	// A film library moved under TV, and TV put before Movies, on one device: the other has it.
	want := `{"groups":["tv","movies"],"into":{"lib1":"tv"},"order":["lib2","lib1","lib3"]}`
	mac("POST", "/api/pref", map[string]any{"key": "side", "value": m{"order": []string{"lib2", "lib1", "lib3"}, "into": m{"lib1": "tv"}, "groups": []string{"tv", "movies"}}})
	if v := side(phone); v != want {
		t.Fatal("on a second device:", v)
	}
	if v := side(mac); v != want {
		t.Fatal("after a reload:", v)
	}
	if v := side(guest); v != "" {
		t.Fatal("another person's menu is their own:", v)
	}
	// A whole save from the other device keeps it too.
	phone("POST", "/api/prefs", map[string]any{"theme": "paper", "side": m{"into": m{"lib1": "tv", "dvr": "photos"}, "groups": []string{"tv", "movies"}}})
	if v := side(mac); v != `{"groups":["tv","movies"],"into":{"dvr":"photos","lib1":"tv"}}` {
		t.Fatal("saved whole:", v)
	}
	// Reset: back the way it came, everywhere.
	mac("POST", "/api/pref", map[string]any{"key": "side", "value": m{}})
	if v := side(phone); v != `{}` {
		t.Fatal("reset:", v)
	}
}
