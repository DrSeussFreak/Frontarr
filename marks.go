package main

import (
	"slices"
	"strings"
	"time"
)

// The strip beside a long list: letters for a list by title, years, ratings
// or months for other sorts. Each mark says how many titles it has and where
// in the list it starts, so an app can jump straight there without loading
// everything before it.

type listMark struct {
	Label string `json:"label"`
	Count int    `json:"count"`
	At    int    `json:"at"` // titles before this mark, in the list's own order
}

// markKinds says how each sort is cut into marks. The cut always follows the
// sort itself, so marks come in the list's order and their places are exact.
var markKinds = map[string]string{
	"": "letter", "title": "letter", "show": "letter",
	"year": "year", "released": "year4",
	"rating": "whole", "audienceRating": "whole", "myRating": "whole", "imdb": "whole", "tmdb": "whole",
	"added": "month", "updated": "month", "lastWatched": "month", "lastRated": "month",
}

const alphabet = "#ABCDEFGHIJKLMNOPQRSTUVWXYZ"

func (a *app) marks(uid int64, sm *smart, section string) ([]listMark, error) {
	kind, ok := markKinds[sm.Sort]
	if !ok {
		return []listMark{}, nil
	}
	col := "i.sort_title"
	if c := smartSorts[sm.Sort]; len(c) > 0 {
		col = c[0]
	}
	var cut string
	switch kind {
	case "letter":
		// NOCASE puts "_" and "[" before the letters, so lower() is what agrees with the sort.
		c := "lower(substr(coalesce(" + col + ",''),1,1))"
		cut = "CASE WHEN " + c + "<'a' THEN '#' WHEN " + c + "<='z' THEN upper(" + c + ") ELSE '~' END"
	case "year":
		cut = "coalesce(" + col + ",0)"
	case "year4":
		cut = "substr(coalesce(" + col + ",''),1,4)"
	case "whole":
		cut = "CASE WHEN " + col + " IS NULL THEN -1 ELSE CAST(" + col + " AS INT) END"
	case "month":
		cut = "CASE WHEN coalesce(" + col + ",0)<=0 THEN '' ELSE strftime('%Y-%m'," + col + ",'unixepoch') END"
	}
	q, args, err := sm.from(uid)
	if err != nil {
		return nil, err
	}
	// An aggregate loses the column's own way of comparing, so it is named again.
	same := ""
	if kind == "letter" {
		same = " COLLATE NOCASE"
	}
	by := "min(" + col + ")" + same
	if sm.Desc {
		by = "max(" + col + ")" + same + " DESC"
	}
	rows, err := a.st.db.Query(`SELECT `+cut+`, count(*)`+q+` AND i.section=? GROUP BY 1 ORDER BY `+by, append(args, section)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, at := []listMark{}, 0
	for rows.Next() {
		var l string
		var n int
		if err := rows.Scan(&l, &n); err != nil {
			return nil, err
		}
		out = append(out, listMark{l, n, at})
		at += n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	switch kind {
	case "letter":
		return letterMarks(out, sm.Desc, at), nil
	case "month":
		if len(out) > 36 { // too many months for a strip: years instead
			var years []listMark
			for _, m := range out {
				y := m.Label
				if len(y) > 4 {
					y = y[:4]
				}
				if n := len(years); n > 0 && years[n-1].Label == y {
					years[n-1].Count += m.Count
				} else {
					years = append(years, listMark{y, m.Count, m.At})
				}
			}
			out = years
		}
		for i, m := range out {
			if t, err := time.Parse("2006-01", m.Label); err == nil {
				out[i].Label = t.Format("Jan 2006")
			}
		}
	case "whole":
		for i, m := range out {
			if m.Label != "-1" {
				out[i].Label = m.Label + "+"
			}
		}
	}
	for i, m := range out {
		if m.Label == "" || m.Label == "0" || m.Label == "-1" {
			out[i].Label = "None"
		}
	}
	return out, nil
}

// letterMarks gives every letter, also those with nothing (the strip dims
// them), in the list's order. Titles that start with a letter outside A to Z
// sort after Z: they count in the list but have no mark of their own.
func letterMarks(got []listMark, desc bool, total int) []listMark {
	have := map[string]listMark{}
	for _, m := range got {
		have[m.Label] = m
	}
	order := strings.Split(alphabet, "")
	if desc {
		slices.Reverse(order)
	}
	// A letter with nothing starts where the one after it does.
	next := total
	if m, ok := have["~"]; ok && !desc {
		next = m.At
	}
	out := make([]listMark, len(order))
	for i := len(order) - 1; i >= 0; i-- {
		m, ok := have[order[i]]
		if !ok {
			m = listMark{order[i], 0, next}
		}
		out[i], next = m, m.At
	}
	return out
}
