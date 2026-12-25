package main

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestHomeRowChoices(t *testing.T) {
	_, _, _, do := setup(t)
	type part struct {
		Cards []struct{ Key string }
		Total int
	}
	keys := func(cs []struct{ Key string }) (out []string) {
		for _, c := range cs {
			out = append(out, c.Key)
		}
		return
	}
	newMovies := func() part {
		var h struct {
			Rows []struct {
				Title string
				part
			}
		}
		_, b := do("GET", "/api/home", nil)
		json.Unmarshal([]byte(b), &h)
		for _, r := range h.Rows {
			if r.Title == "New movies" {
				return r.part
			}
		}
		t.Fatal("no New movies row", b)
		return part{}
	}
	if p := newMovies(); !slices.Equal(keys(p.Cards), []string{"1", "3", "5", "2", "4"}) || p.Total != 5 {
		t.Fatal("newest first, whole length", p)
	}
	set := func(o m) part {
		o["title"] = "New movies"
		code, b := do("POST", "/api/home/row", o)
		if code != 200 {
			t.Fatal(code, b)
		}
		var r struct{ Row part }
		json.Unmarshal([]byte(b), &r)
		return r.Row
	}
	if p := set(m{"unwatched": true, "genre": "comedy", "sort": "year", "size": "xl"}); !slices.Equal(keys(p.Cards), []string{"5", "1", "3"}) || p.Total != 3 {
		t.Fatal("unwatched comedies by year", p)
	}
	if p := newMovies(); !slices.Equal(keys(p.Cards), []string{"5", "1", "3"}) {
		t.Fatal("kept for Home", p)
	}
	_, b := do("GET", "/api/me", nil)
	if !strings.Contains(b, `"size":"xl"`) {
		t.Error("the size is in the settings every device reads", b)
	}
	// The rest of a row comes as it's scrolled.
	_, b = do("GET", "/api/home/row?title="+url.QueryEscape("New movies")+"&offset=1", nil)
	var p part
	json.Unmarshal([]byte(b), &p)
	if !slices.Equal(keys(p.Cards), []string{"1", "3"}) || p.Total != 3 {
		t.Fatal("later part", b)
	}
	if p := set(m{"decade": "1990", "sort": "year", "desc": true}); !slices.Equal(keys(p.Cards), []string{"2", "1", "5"}) {
		t.Fatal("1990s, newest year first", p)
	}
	if p := set(m{"library": "2"}); len(p.Cards) != 0 {
		t.Fatal("films aren't in the TV library", p)
	}
	for _, o := range []m{{"sort": "nonsense"}, {"size": "huge"}, {"decade": "1995"}} {
		o["title"] = "New movies"
		if code, _ := do("POST", "/api/home/row", o); code != 400 {
			t.Error("should be refused", o)
		}
	}
	if p := set(m{}); len(p.Cards) != 5 {
		t.Fatal("no choices puts the row back", p)
	}
	if code, _ := do("GET", "/api/home/row?title=Nothing", nil); code != 404 {
		t.Error("unknown row")
	}
	_, b = do("GET", "/api/home/genres", nil)
	if !strings.Contains(b, `"Comedy"`) || !strings.Contains(b, `"Thriller"`) {
		t.Error(b)
	}
}
