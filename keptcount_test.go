package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Home's counts are kept, and never told wrong: a title that comes, goes,
// changes library or is taken from someone is counted at once.
func TestKeptCounts(t *testing.T) {
	a, _, _, _ := setup(t)
	bigLibrary(t, a, 40)
	films := func(user int64, section string) int {
		t.Helper()
		n, err := a.count(`SELECT count(*) FROM items i WHERE `+theirs("i.key")+` AND i.type='movie' AND i.section=?`, user, section)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	gen := func() (n int) { a.st.db.QueryRow(`SELECT n FROM have_gen`).Scan(&n); return }
	do := func(q string, args ...any) {
		t.Helper()
		if _, err := a.st.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	if n, m := films(7, "91"), films(8, "91"); n != 40 || m != 0 {
		t.Fatal(n, m)
	}
	// Watching, a new name and the copy's own writing of what it has already
	// leave the counts as they are.
	before := gen()
	do(`UPDATE state SET views=views+1,last_viewed=5 WHERE user_id=7`)
	do(`UPDATE items SET title='New name',added_at=77 WHERE key='6000001'`)
	do(`INSERT INTO state(user_id,key,views) VALUES(7,'6000001',3) ON CONFLICT(user_id,key) DO UPDATE SET views=3`)
	if gen() != before {
		t.Error("counted again for nothing")
	}
	for _, x := range []struct {
		what, q string
		want    int
	}{
		{"a film gone", `DELETE FROM items WHERE key='6000001'`, 39},
		{"taken from this person", `DELETE FROM state WHERE user_id=7 AND key='6000002'`, 38},
		{"moved to another library", `UPDATE items SET section='1' WHERE key='6000003'`, 37},
		{"given back", `INSERT INTO state(user_id,key,views) VALUES(7,'6000002',0)`, 38},
		{"a new film", `INSERT INTO items(key,section,type,title) VALUES('6999999','91','movie','New')`, 38}, // nobody may see it yet
		{"and its person", `INSERT INTO state(user_id,key,views) VALUES(7,'6999999',0)`, 39},
	} {
		do(x.q)
		if n := films(7, "91"); n != x.want {
			t.Errorf("%s: %d, want %d", x.what, n, x.want)
		}
	}
	do(`INSERT INTO state(user_id,key,views) VALUES(8,'6000005',0)`)
	if n := films(8, "91"); n != 1 {
		t.Error("someone else's count", n)
	}
}

func TestMemoryLimit(t *testing.T) {
	d := t.TempDir()
	for name, text := range map[string]string{"limit": "536870912\n", "max": "max\n", "v1none": "9223372036854771712\n"} {
		os.WriteFile(filepath.Join(d, name), []byte(text), 0o600)
	}
	p := func(n string) string { return filepath.Join(d, n) }
	if n := memoryLimit(p("missing"), p("limit")); n != 512<<20 {
		t.Error(n)
	}
	if n := memoryLimit(p("max"), p("v1none"), p("missing")); n != 0 {
		t.Error(n)
	}
}
