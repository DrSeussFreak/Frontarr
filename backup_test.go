package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestBackupRestoreUndo(t *testing.T) {
	a, _, u, do := setup(t)
	a.st.setKV(fmt.Sprintf("prefs:%d", u.ID), `{"theme":"plum"}`)
	a.st.db.Exec(`INSERT INTO lists(id,user_id,name,kind,source,source_key,updated_at) VALUES(500,?,'Mine','playlist','own','',1)`, u.ID)
	a.st.db.Exec(`INSERT INTO list_items VALUES(500,0,'k1','g1','One',2000,'movie')`)
	c, file := do("GET", "/api/backup", nil)
	if c != 200 || strings.Contains(file, "token") || !strings.Contains(file, `"Mine"`) || !strings.Contains(file, `"theme":"plum"`) {
		t.Fatal(c, file)
	}
	var f map[string]any
	json.Unmarshal([]byte(file), &f)
	// Nothing changed yet: nothing to do.
	if _, b := do("POST", "/api/backup/check", m{"file": f}); !strings.Contains(b, `"changes":[]`) {
		t.Fatal(b)
	}
	// Change things, then see what restoring would do.
	a.st.setKV(fmt.Sprintf("prefs:%d", u.ID), `{"theme":"snow"}`)
	a.st.db.Exec(`DELETE FROM list_items WHERE list_id=500`)
	a.st.db.Exec(`UPDATE lists SET name='Renamed' WHERE id=500`)
	_, b := do("POST", "/api/backup/check", m{"file": f})
	if !strings.Contains(b, "settings") || !strings.Contains(b, "adds the playlist “Mine” (1 title)") {
		t.Fatal(b)
	}
	if v := a.st.kv(fmt.Sprintf("prefs:%d", u.ID)); v != `{"theme":"snow"}` {
		t.Fatal("check changed something:", v)
	}
	if c, b := do("POST", "/api/backup/restore", m{"file": f}); c != 200 || !strings.Contains(b, `"undo":true`) {
		t.Fatal(c, b)
	}
	var n int
	a.st.db.QueryRow(`SELECT count(*) FROM lists l JOIN list_items i ON i.list_id=l.id WHERE l.name='Mine'`).Scan(&n)
	if n != 1 || a.st.kv(fmt.Sprintf("prefs:%d", u.ID)) != `{"theme":"plum"}` {
		t.Fatal("not restored", n)
	}
	// Undo: the theme comes back, the added list goes, the renamed one stays.
	if c, b := do("POST", "/api/backup/undo", nil); c != 200 {
		t.Fatal(c, b)
	}
	a.st.db.QueryRow(`SELECT count(*) FROM lists WHERE name='Mine'`).Scan(&n)
	if n != 0 || a.st.kv(fmt.Sprintf("prefs:%d", u.ID)) != `{"theme":"snow"}` {
		t.Fatal("not undone", n, a.st.kv(fmt.Sprintf("prefs:%d", u.ID)))
	}
	a.st.db.QueryRow(`SELECT count(*) FROM lists WHERE name='Renamed'`).Scan(&n)
	if n != 1 {
		t.Fatal("undo removed a list it shouldn't")
	}
	if c, _ := do("POST", "/api/backup/undo", nil); c != 400 {
		t.Fatal("undo twice", c)
	}
	if c, _ := do("POST", "/api/backup/check", m{"file": m{"frontarr_backup": 9}}); c != 400 {
		t.Fatal("newer file taken", c)
	}
}
