package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Every mark of the strip starts exactly where the list says, for each sort and both directions.
func TestListMarks(t *testing.T) {
	a, _, owner, do := setup(t)
	// A library of its own, with awkward titles: lower case, digits, marks that
	// sort between Z and a, an accent, and gaps in the alphabet.
	names := []string{"Alpha", "avalanche", "Zebra", "zulu", "9 to 5", "_underscore", "[rec]", "Élan", "Mango", "mile", "Quartz", "", "Beta", "22 Bridges"}
	for i, n := range names {
		key := fmt.Sprint("m", i)
		added := time.Date(2024+i%3, time.Month(1+i%12), 5, 0, 0, 0, 0, time.UTC).Unix()
		var rating any = float64(i%10) + 0.5
		if i%5 == 0 {
			rating, added = nil, 0
		}
		if _, err := a.st.db.Exec(`INSERT INTO items(key,section,type,title,sort_title,year,rating,added_at,released,guid,summary,studio,content_rating,audience,duration,updated_at,thumb,art,show_key,show_title,season,episode,leaf_count,resolution,vcodec,size,imdb,tmdb,tvdb) VALUES(?,?,?,?,?,?,?,?,?,'','','','',0,0,0,'','','','',0,0,0,'','',0,'','','')`, key, "marks", "movie", n, n, 1990+i%4, rating, added, fmt.Sprintf("%d-03-01", 2000+i%3)); err != nil {
			t.Fatal(err)
		}
		if _, err := a.st.db.Exec(`INSERT INTO state(user_id,key,views,offset,last_viewed,rating,viewed_leaves,run) VALUES(?,?,0,0,0,NULL,0,0)`, owner.ID, key); err != nil {
			t.Fatal(err)
		}
	}
	a.st.db.Exec(`INSERT INTO sections VALUES('marks','Marks','movie')`)
	type page struct {
		Total int
		Cards []card
		Marks []listMark
	}
	for _, sort := range []string{"title", "year", "rating", "added", "released"} {
		for _, desc := range []string{"", "1"} {
			var d page
			code, b := do("GET", "/api/items?section=marks&type=movie&marks=1&sort="+sort+"&desc="+desc, nil)
			json.Unmarshal([]byte(b), &d)
			if code != 200 || d.Total != len(names) || len(d.Marks) == 0 {
				t.Fatal(sort, desc, code, b)
			}
			at, sum := 0, 0
			for _, m := range d.Marks {
				if m.At < at {
					t.Errorf("%s %s: %q starts at %d, before the mark ahead of it (%d)", sort, desc, m.Label, m.At, at)
				}
				at = m.At
				sum += m.Count
				if sort == "title" && m.Count > 0 && m.Label != "#" {
					for _, c := range d.Cards[m.At : m.At+m.Count] {
						if c.Title == "" || !strings.EqualFold(c.Title[:1], m.Label) {
							t.Errorf("title %s: %q holds %q", desc, m.Label, c.Title)
						}
					}
					if m.At > 0 && d.Cards[m.At-1].Title != "" && strings.EqualFold(d.Cards[m.At-1].Title[:1], m.Label) {
						t.Errorf("title %s: %q starts too late", desc, m.Label)
					}
				}
			}
			if sort == "title" {
				if len(d.Marks) != 27 || sum != len(names)-1 { // Élan sorts after Z and has no mark
					t.Errorf("title %s: %d marks holding %d: %+v", desc, len(d.Marks), sum, d.Marks)
				}
				first := map[string]string{"": "#", "1": "Z"}[desc]
				if d.Marks[0].Label != first {
					t.Errorf("title %s starts with %q", desc, d.Marks[0].Label)
				}
				for _, m := range d.Marks {
					if m.Label == "C" && (m.Count != 0 || (desc == "" && d.Cards[m.At].Title != "Mango") || (desc == "1" && d.Cards[m.At].Title != "Beta")) {
						t.Errorf("title %s: the empty C: %+v", desc, m)
					}
				}
			} else if sum != len(names) {
				t.Errorf("%s %s: marks hold %d of %d: %+v", sort, desc, sum, len(names), d.Marks)
			}
		}
	}
	// A sort with nothing to mark gives an empty strip, not an error.
	var d page
	code, b := do("GET", "/api/items?section=marks&type=movie&marks=1&sort=runtime", nil)
	json.Unmarshal([]byte(b), &d)
	if code != 200 || d.Marks == nil || len(d.Marks) != 0 {
		t.Error(code, b)
	}
	// Filters count: only what the list holds.
	code, b = do("GET", "/api/items?section=marks&type=movie&marks=1&sort=year&rules="+`%7B%22match%22%3A%22all%22%2C%22rules%22%3A%5B%7B%22field%22%3A%22year%22%2C%22op%22%3A%22is%22%2C%22value%22%3A%221990%22%7D%5D%7D`, nil)
	json.Unmarshal([]byte(b), &d)
	if code != 200 || len(d.Marks) != 1 || d.Marks[0].Label != "1990" || d.Marks[0].Count != d.Total {
		t.Error(code, b)
	}
}
