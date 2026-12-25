package main

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// A change to one list asks again only about that list, so the page doesn't
// take seconds after every change by anybody.
func TestOnlyChangedListsAreAskedAgain(t *testing.T) {
	a, _, u, do := setup(t)
	type row struct {
		ID    int64
		Name  string
		Count int
	}
	page := func() map[string]row {
		_, b := do("GET", "/api/lists", nil)
		var rs []row
		if err := json.Unmarshal([]byte(b), &rs); err != nil {
			t.Fatal(err, b)
		}
		out := map[string]row{}
		for _, r := range rs {
			out[r.Name] = r
		}
		return out
	}
	add := func(name, kind, rules string, keys ...string) int64 {
		r, err := a.st.db.Exec(`INSERT INTO lists(user_id,name,kind,source,source_key,rules) VALUES(?,?,?,'own','',?)`, u.ID, name, kind, rules)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		for i, k := range keys {
			a.st.db.Exec(`INSERT INTO list_items(list_id,pos,key) VALUES(?,?,?)`, id, i, k)
		}
		return id
	}
	one := add("One", "fixed", "", "1")
	add("Two", "fixed", "", "1", "3")
	pile := add("Pile", "collection", "", "1")
	add("In the pile", "smart", `{"type":"movie","match":"all","rules":[{"match":"any","rules":[{"field":"collection","op":"is","value":"Pile"}]}]}`)
	if p := page(); p["One"].Count != 1 || p["Two"].Count != 2 || p["In the pile"].Count != 1 {
		t.Fatal("the lists are wrong to begin with:", p)
	}
	// Mark every kept answer, so one worked out again can be told apart.
	v, _ := listsKept.Load(fmt.Sprintf("%p|%d", a, u.ID))
	k := v.(*keptLists)
	mark := func() {
		k.mu.Lock()
		defer k.mu.Unlock()
		k.at = time.Now()
		for id, m := range k.made {
			m.Count = 77
			k.made[id] = m
		}
	}
	mark()
	a.st.db.Exec(`INSERT INTO list_items(list_id,pos,key) VALUES(?,1,'3')`, one)
	if p := page(); p["One"].Count != 2 || p["Two"].Count != 77 {
		t.Error("a title added to One:", p["One"], p["Two"])
	}
	mark()
	a.st.db.Exec(`DELETE FROM list_items WHERE list_id=? AND key='3'`, one)
	if p := page(); p["One"].Count != 1 || p["Two"].Count != 77 {
		t.Error("a title taken out of One:", p["One"], p["Two"])
	}
	mark()
	a.st.db.Exec(`INSERT INTO list_items(list_id,pos,key) VALUES(?,1,'3')`, pile)
	if p := page(); p["Pile"].Count != 2 || p["In the pile"].Count != 2 || p["Two"].Count != 77 {
		t.Error("a smart list that looks inside Pile:", p["Pile"], p["In the pile"], p["Two"])
	}
	mark()
	a.st.db.Exec(`UPDATE lists SET name='First' WHERE id=?`, one)
	if p := page(); p["First"].Count != 1 || p["One"].ID != 0 || p["Two"].Count != 77 {
		t.Error("One was renamed:", p["First"], p["One"], p["Two"])
	}
	mark()
	a.st.db.Exec(`INSERT INTO lists(user_id,name,kind,source,source_key) VALUES(8,'Theirs','fixed','own','')`)
	if p := page(); p["Theirs"].ID != 0 || p["Two"].Count != 77 || p["First"].Count != 77 {
		t.Error("somebody else made a list:", p["Theirs"], p["Two"], p["First"])
	}
	mark()
	a.st.db.Exec(`DELETE FROM lists WHERE id=?`, one)
	if p := page(); p["First"].ID != 0 || p["Two"].Count != 77 {
		t.Error("One was deleted:", p["First"], p["Two"])
	}
	// Asked to refresh: everything is worked out.
	if out, err := a.keptListsPage(u, true); err != nil {
		t.Fatal(err)
	} else {
		for _, e := range out {
			if e.Count == 77 {
				t.Error("a refresh showed what was kept:", e.Name)
			}
		}
	}
	// A library hidden a moment ago may not show in what was kept.
	mark()
	k.mu.Lock()
	k.hid = "9" // made when other libraries were hidden
	k.mu.Unlock()
	if p := page(); p["Two"].Count != 2 {
		t.Error("kept from before the hidden libraries changed:", p["Two"])
	}
}
