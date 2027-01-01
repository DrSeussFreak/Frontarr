package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"testing"
)

func TestPlainBio(t *testing.T) {
	for _, c := range [][3]string{
		{"artist", `a female R\&B group`, `a female R&B group`},
		{"album", `\*NSYNC\'s second \(and best\) album\.`, `*NSYNC's second (and best) album.`},
		{"artist", `one \\ stays`, `one \ stays`},
		{"artist", `no marks at all`, `no marks at all`},
		{"artist", `C:\music`, `C:\music`},
		{"movie", `a shrug \_ in a film`, `a shrug \_ in a film`},
	} {
		if got := plainBio(c[0], c[1]); got != c[2] {
			t.Errorf("%s %q became %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// The artist's page and the copy on a device both get the plain text.
func TestBioWithoutBackslashes(t *testing.T) {
	a, _, u, do := setup(t)
	if _, err := a.st.db.Exec(`INSERT INTO items(key,section,type,title,sort_title,summary,thumb,art,show_key,show_title,season,episode,duration,added_at,leaf_count,resolution,vcodec) VALUES('bio1','1','artist','Made Up','Made Up',?,'','','','',0,0,0,0,0,'','')`, `soft R\&B`); err != nil {
		t.Fatal(err)
	}
	a.st.db.Exec(`INSERT INTO state(user_id,key,views,offset,last_viewed,rating,viewed_leaves,run) VALUES(?,'bio1',0,0,0,0,0,0)`, u.ID)
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	json.NewEncoder(zw).Encode(map[string]any{"ratingKey": "bio1", "type": "artist", "title": "Made Up", "summary": `soft R\&B`})
	zw.Close()
	if _, err := a.st.db.Exec(`INSERT INTO details VALUES('bio1',?)`, buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	_, body := do("GET", "/api/title/bio1", nil)
	var page struct{ Summary string }
	if json.Unmarshal([]byte(body), &page); page.Summary != "soft R&B" {
		t.Errorf("the page says %q", page.Summary)
	}
	rows, err := a.st.db.Query(`SELECT `+syncTitleCols+` FROM items i JOIN state s ON s.key=i.key AND s.user_id=? WHERE i.key='bio1'`, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("nothing for the device's copy")
	}
	if x, err := scanSyncTitle(rows); err != nil || x.Summary != "soft R&B" {
		t.Errorf("the device's copy says %q %v", x.Summary, err)
	}
}
