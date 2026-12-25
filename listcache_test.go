package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync"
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

// After a restart the page comes from the database: nothing that stayed the
// same is worked out again, and what changed while it was off shows.
func TestListsPageKeptOverRestart(t *testing.T) {
	a, _, u, _ := setup(t)
	id := func(name string) (id int64) {
		a.st.db.Exec(`INSERT INTO lists(user_id,name,kind,source,source_key) VALUES(?,?,'fixed','own','')`, u.ID, name)
		a.st.db.QueryRow(`SELECT id FROM lists WHERE name=?`, name).Scan(&id)
		a.st.db.Exec(`INSERT INTO list_items(list_id,pos,key) VALUES(?,0,'1')`, id)
		return
	}
	same, other := id("Same"), id("Other")
	counts := func() map[int64]int {
		out, err := a.keptListsPage(u, false)
		if err != nil {
			t.Fatal(err)
		}
		m := map[int64]int{}
		for _, e := range out {
			m[e.ID] = e.Count
			if e.ID == same && (len(e.Cards) != 1 || e.Name != "Same" || e.Group == "") {
				t.Error("not whole:", e.Name, e.Group, e.Cards)
			}
		}
		return m
	}
	counts()
	a.saving.Wait()
	restart := func() { listsKept.Delete(a.listsKey(u)) }
	// Told apart from a page worked out anew by a count nothing has.
	forge := func() {
		if r, err := a.st.db.Exec(`UPDATE lists_page SET made=json_set(made,'$."'||?||'".count',77,'$."'||?||'".count',77)`, same, other); err != nil {
			t.Fatal(err)
		} else if n, _ := r.RowsAffected(); n != 1 {
			t.Fatal("nothing was kept on disk")
		}
	}
	forge()
	restart()
	a.st.db.Exec(`INSERT INTO list_items(list_id,pos,key) VALUES(?,1,'3')`, other) // while it was off
	if c := counts(); c[same] != 77 || c[other] != 2 {
		t.Error("after a restart:", c[same], c[other], "want 77 and 2")
	}
	counts() // it counts as old, so this look refreshes it quietly
	a.saving.Wait()
	if c := counts(); c[same] != 1 || c[other] != 2 {
		t.Error("not refreshed after the first look:", c[same], c[other])
	}
	// Other libraries hidden now: nothing kept from before may show.
	a.saving.Wait()
	forge()
	a.st.db.Exec(`UPDATE lists_page SET hid='9'`)
	restart()
	if c := counts(); c[same] != 1 {
		t.Error("kept from before the hidden libraries changed:", c[same])
	}
	// A list that isn't theirs, or is gone, doesn't show even if it was kept.
	a.saving.Wait()
	a.st.db.Exec(`INSERT INTO lists(user_id,name,kind,source,source_key) VALUES(8,'Theirs','fixed','own','')`)
	a.st.db.Exec(`UPDATE lists_page SET made=json_set(made,'$."'||(SELECT id FROM lists WHERE name='Theirs')||'"',json('{"n":1,"count":5,"group":"TV","cards":[]}'))`)
	a.st.db.Exec(`DELETE FROM lists WHERE id=?`, other)
	restart()
	if out, err := a.keptListsPage(u, false); err != nil || slices.ContainsFunc(out, func(e listEntry) bool { return e.Name == "Theirs" || e.ID == other }) {
		t.Error("a list that isn't theirs, or is gone, shows:", err)
	}
	counts()
	a.saving.Wait()
	// "Refresh Frontarr" forgets it on disk too.
	a.saving.Wait()
	forge()
	a.forgetLists(u)
	if c := counts(); c[same] != 1 {
		t.Error("a forgotten page came back:", c[same])
	}
}

// Everyone who opens the page while it is being worked out waits for that one.
func TestListsPageIsWorkedOutOnce(t *testing.T) {
	a, _, u, _ := setup(t)
	a.forgetLists(u)
	v, _ := listsKept.LoadOrStore(a.listsKey(u), &keptLists{})
	k := v.(*keptLists)
	k.work.Lock() // somebody is at it
	got := make(chan []listEntry, 3)
	unlock := sync.OnceFunc(k.work.Unlock)
	defer unlock()
	for range 3 {
		go func() {
			out, _ := a.keptListsPage(u, false)
			got <- out
		}()
	}
	select {
	case <-got:
		t.Fatal("one of them didn't wait")
	case <-time.After(100 * time.Millisecond):
	}
	k.set([]listEntry{{list: &list{Name: "theirs"}}}, map[int64]madeList{}, a.st.listGen(), "", time.Now())
	unlock()
	for range 3 {
		if out := <-got; len(out) != 1 || out[0].Name != "theirs" {
			t.Error("worked out again:", len(out))
		}
	}
}
