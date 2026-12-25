package main

import (
	"encoding/json"
	"fmt"
	"testing"
)

// A new list never gets a deleted list's number, and so none of what was kept
// under it: its order, what was left out of it, its Plex switch, its place.
func TestNewListTakesNothingFromADeletedOne(t *testing.T) {
	a, _, u, do := setup(t)
	make := func(name string) (id int64) {
		c, b := do("POST", "/api/lists", m{"name": name, "kind": "smart", "rules": m{"type": "movie", "match": "all", "rules": []m{{"field": "decade", "op": "is", "value": "1990"}}}})
		var r struct{ ID int64 }
		json.Unmarshal([]byte(b), &r)
		if c != 200 || r.ID == 0 {
			t.Fatal(c, b)
		}
		return r.ID
	}
	old := make("Old")
	a.st.keepOrder(old, []string{"2", "1"})
	a.st.db.Exec(`INSERT INTO list_out VALUES(?,'1',1)`, old)
	a.st.keepMirror(old, mirror{Off: true})
	a.startOver(u, old)
	if c, b := do("DELETE", fmt.Sprintf("/api/list/%d", old), nil); c != 200 {
		t.Fatal(c, b)
	}
	id := make("New")
	if id == old {
		t.Errorf("the new list got the deleted one's number, %d", id)
	}
	for _, table := range []string{"list_order", "list_out", "list_place"} {
		var n int
		a.st.db.QueryRow(`SELECT count(*) FROM `+table+` WHERE list_id=?`, id).Scan(&n)
		if n != 0 {
			t.Errorf("the new list starts with %d rows in %s", n, table)
		}
	}
	if a.st.mirrorOf(id).Off {
		t.Error("the new list starts with its Plex copy switched off")
	}
}

// A database from before is changed over once: every list stays as it was,
// and numbering goes on above anything a deleted list left behind.
func TestOldListsGetNewNumbering(t *testing.T) {
	dir := t.TempDir()
	open := func() *store {
		st, err := openStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	st := open()
	for _, q := range []string{
		`DROP TABLE lists`,
		`CREATE TABLE lists(id INTEGER PRIMARY KEY, user_id INT, name TEXT, kind TEXT, source TEXT, source_key TEXT, rules TEXT DEFAULT '', plex TEXT DEFAULT '', note TEXT DEFAULT '',
 edited INT DEFAULT 0, hidden INT DEFAULT 0, updated_at INT)`,
		`CREATE UNIQUE INDEX lists_source ON lists(user_id,source,source_key) WHERE source<>'own'`,
		listGenTable,
		`INSERT INTO lists VALUES(3,7,'Mine','smart','own','','{"a":1}','p','n',1,1,99),(5,7,'Theirs','fixed','plex','950','','','',0,0,98)`,
		`INSERT INTO list_items VALUES(5,0,'1','g','T',2000,'movie')`,
		`INSERT INTO list_out VALUES(12,'1',1)`, // left by a deleted list
	} {
		if _, err := st.db.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	all := func(st *store) (s string) {
		st.db.QueryRow(`SELECT group_concat(x,'/') FROM (SELECT id||user_id||name||kind||source||source_key||rules||plex||note||edited||hidden||updated_at x FROM lists ORDER BY id)`).Scan(&s)
		return s
	}
	was := all(st)
	st.db.Close()
	for i := range 2 { // the second start changes nothing
		st = open()
		if got := all(st); got != was || got == "" {
			t.Fatalf("start %d: %s, not %s", i+1, got, was)
		}
		if i == 0 {
			st.db.Close()
		}
	}
	defer st.db.Close()
	add := `INSERT INTO lists(user_id,name,kind,source,source_key) VALUES(7,'New','fixed',?,?)`
	gen := st.listGen()
	r, err := st.db.Exec(add, "own", "")
	if err != nil {
		t.Fatal(err)
	}
	if id, _ := r.LastInsertId(); id <= 12 {
		t.Errorf("the new list got number %d, which was used before", id)
	}
	if st.listGen() == gen {
		t.Error("a new list isn't noticed by the lists page any more")
	}
	if _, err := st.db.Exec(add, "plex", "950"); err == nil {
		t.Error("the same Plex list can be there twice")
	}
	var n int
	st.db.QueryRow(`SELECT count(*) FROM list_items WHERE list_id=5`).Scan(&n)
	if n != 1 {
		t.Error("a list lost its titles")
	}
}
