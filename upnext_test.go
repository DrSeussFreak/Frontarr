package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func ep(key string, season, episode, views int, last int64) seen {
	return seen{key: key, typ: "episode", show: "s", season: season, episode: episode, views: views, last: last}
}

func film(key string, year, views int, last int64) seen {
	return seen{key: key, typ: "movie", year: year, views: views, last: last}
}

func keyAt(xs []seen, n int) string {
	if n < 0 {
		return "none"
	}
	return xs[n].key
}

func TestNextEpisode(t *testing.T) {
	cases := []struct {
		name  string
		eps   []seen
		after string
		want  string
	}{
		{"goes on after the one watched last", []seen{ep("1", 1, 1, 1, 10), ep("2", 1, 2, 1, 20), ep("3", 1, 3, 0, 0)}, "", "3"},
		{"order is by season and episode, not by the list", []seen{ep("3", 1, 3, 0, 0), ep("1", 1, 1, 1, 10), ep("4", 2, 1, 0, 0), ep("2", 1, 2, 1, 20)}, "", "3"},
		{"next season", []seen{ep("1", 1, 1, 1, 10), ep("2", 1, 2, 1, 20), ep("4", 2, 1, 0, 0)}, "", "4"},
		{"specials are never next by themselves", []seen{ep("1", 1, 1, 1, 10), ep("0", 0, 1, 0, 0), ep("2", 1, 2, 0, 0)}, "", "2"},
		{"after a special, back to the series", []seen{ep("1", 1, 1, 1, 10), ep("0", 0, 1, 0, 0), ep("2", 1, 2, 0, 0)}, "0", "2"},
		{"a skipped episode stays skipped", []seen{ep("1", 1, 1, 1, 10), ep("2", 1, 2, 0, 0), ep("3", 1, 3, 1, 20), ep("4", 1, 4, 0, 0)}, "", "4"},
		{"seen in another app since is skipped", []seen{ep("1", 1, 1, 1, 10), ep("2", 1, 2, 0, 0), ep("3", 1, 3, 1, 30)}, "1", "2"},
		{"seen elsewhere after the one just finished", []seen{ep("1", 1, 1, 1, 10), ep("2", 1, 2, 1, 50), ep("3", 1, 3, 0, 0)}, "1", "3"},
		{"the end is the end", []seen{ep("1", 1, 1, 1, 10), ep("2", 1, 2, 1, 20)}, "", "none"},
		{"a new episode of a finished series", []seen{ep("1", 1, 1, 1, 10), ep("2", 1, 2, 1, 20), ep("5", 2, 1, 0, 0)}, "", "5"},
		{"watched again: the next of the new round", []seen{ep("1", 1, 1, 2, 90), ep("2", 1, 2, 1, 20), ep("3", 1, 3, 1, 30)}, "", "2"},
		{"watched again, just finished one", []seen{ep("1", 1, 1, 2, 90), ep("2", 1, 2, 1, 20), ep("3", 1, 3, 1, 30)}, "2", "3"},
		{"nothing watched yet", []seen{ep("1", 1, 1, 0, 0)}, "", "none"},
	}
	for _, c := range cases {
		if got := keyAt(c.eps, nextEpisode(c.eps, c.after, 100)); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestStartEpisode(t *testing.T) {
	half := ep("2", 1, 2, 0, 30)
	half.offset = 5000
	cases := []struct {
		name string
		eps  []seen
		want string
	}{
		{"half-watched first", []seen{ep("1", 1, 1, 1, 10), half, ep("3", 1, 3, 0, 0)}, "2"},
		{"next due", []seen{ep("1", 1, 1, 1, 10), ep("2", 1, 2, 0, 0)}, "2"},
		{"never watched: the first, not a special", []seen{ep("0", 0, 1, 0, 0), ep("2", 1, 2, 0, 0), ep("1", 1, 1, 0, 0)}, "1"},
		{"all seen: from the start", []seen{ep("2", 1, 2, 1, 20), ep("1", 1, 1, 1, 10)}, "1"},
	}
	for _, c := range cases {
		if got := keyAt(c.eps, startEpisode(c.eps)); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestNextInList(t *testing.T) {
	// A playlist with a film series out of order, and episodes mixed in.
	items := []seen{film("f3", 2005, 0, 0), ep("e2", 1, 2, 0, 0), film("f1", 2001, 1, 10), film("other", 2010, 0, 0), film("f2", 2003, 0, 0), ep("e1", 1, 1, 0, 0)}
	series := func(k string) []string {
		if strings.HasPrefix(k, "f") {
			return []string{"f1", "f2", "f3"}
		}
		return nil
	}
	if got := keyAt(items, nextInList(items, "f1", 100, series)); got != "f2" {
		t.Errorf("after the first film of a series: got %s, want f2", got)
	}
	if got := keyAt(items, nextInList(items, "", 0, series)); got != "f2" {
		t.Errorf("Play on the list: got %s, want f2", got)
	}
	if got := keyAt(items, nextInList(items, "e1", 100, series)); got != "e2" {
		t.Errorf("after an episode: got %s, want e2 (the next one, wherever it is)", got)
	}
	if got := keyAt(items, nextInList(items, "other", 100, series)); got != "f2" {
		t.Errorf("an ordinary film: got %s, want the next line not seen, f2", got)
	}
	end := []seen{film("f1", 2001, 1, 10), film("x", 2000, 0, 0)}
	if got := keyAt(end, nextInList(end, "x", 100, series)); got != "none" {
		t.Errorf("the last line: got %s, want none", got)
	}
	half := film("other", 2010, 0, 50)
	half.offset = 1000
	if got := keyAt([]seen{items[0], half, items[2]}, nextInList([]seen{items[0], half, items[2]}, "", 0, series)); got != "other" {
		t.Errorf("Play with a half-watched title: got %s, want it resumed", got)
	}
	fresh := []seen{ep("e3", 1, 3, 0, 0), film("f3", 2005, 0, 0), ep("e2", 1, 2, 0, 0), film("f1", 2001, 0, 0)}
	if got := keyAt(fresh, nextInList(fresh, "", 0, series)); got != "e2" {
		t.Errorf("a list never started, beginning with an episode: got %s, want the earliest one, e2", got)
	}
	if got := keyAt(fresh[1:], nextInList(fresh[1:], "", 0, series)); got != "f1" {
		t.Errorf("a list never started, beginning with a film of a series: got %s, want the first film, f1", got)
	}
}

func TestUpNextOnHome(t *testing.T) {
	a, _, u, call := setup(t)
	now := time.Now().Unix()
	// Second Shift: the first episode watched; the second is due. (Lanternfish
	// is in Plex's Continue watching, so it stays out of Up next.)
	a.st.db.Exec(`UPDATE state SET views=1,"offset"=0,last_viewed=? WHERE user_id=7 AND key='3011'`, now-3600)
	a.st.db.Exec(`UPDATE state SET views=0,"offset"=0,last_viewed=0 WHERE user_id=7 AND key IN ('2011','2012','2013','3012')`)
	rows := func() map[string][]card {
		_, b := call("GET", "/api/home", nil)
		var d struct{ Rows []row }
		json.Unmarshal([]byte(b), &d)
		out := map[string][]card{}
		for _, r := range d.Rows {
			out[r.Title] = r.Cards
		}
		if _, ok := out["Shows with new episodes"]; ok {
			t.Error("Shows with new episodes should be gone: Up next has them")
		}
		// Never the same title, or the same series, in both rows.
		for _, x := range out["Up next"] {
			for _, y := range out["Continue watching"] {
				if x.Key == y.Key || x.ShowKey != "" && x.ShowKey == y.ShowKey {
					t.Errorf("%s is in Continue watching and Up next", x.Key)
				}
			}
		}
		return out
	}
	home := func() []card { return rows()["Up next"] }
	a.st.setKV("prefs:7", `{"home":{"order":["New movies","Continue watching","Music"]}}`)
	up := home()
	if v := a.st.kv("prefs:7"); !strings.Contains(v, `"order":["New movies","New TV","Continue watching","Up next","Music"]`) {
		t.Error("Up next should come right after Continue watching in the saved order:", v)
	}
	if !strings.Contains(keysOf(up), "3012") || strings.Contains(keysOf(up), "3011") {
		t.Fatalf("Up next should have the next episode, not the one watched: %s", keysOf(up))
	}
	_, b := call("GET", "/api/title/30", nil)
	if !strings.Contains(b, `"next":{"key":"3012"`) {
		t.Errorf("the series' Play button should start the next episode: %.300s", b)
	}
	// Not now: off until something newer happens there.
	if code, b := call("DELETE", "/api/upnext/3012", nil); code != 200 {
		t.Fatal(code, b)
	}
	if strings.Contains(keysOf(home()), "3012") {
		t.Error("Not now should take it off")
	}
	a.st.db.Exec(`UPDATE state SET last_viewed=? WHERE user_id=7 AND key='3011'`, now+60)
	if !strings.Contains(keysOf(home()), "3012") {
		t.Error("watching the series again should bring it back")
	}
	// Half-watched: the episode is Continue watching's, and its series
	// stays out of Up next, also once it's taken off Continue.
	a.st.db.Exec(`UPDATE state SET "offset"=60000,last_viewed=? WHERE user_id=7 AND key='3012'`, now+120)
	if strings.Contains(keysOf(home()), "30") {
		t.Error("a series with an episode half-watched belongs to Continue watching")
	}
	a.st.db.Exec(`INSERT INTO continue_hidden(user_id,key,at,plex) VALUES(7,'3012',?,0)`, now+200)
	if strings.Contains(keysOf(home()), "30") {
		t.Error("taken off Continue, it shouldn't come back through Up next")
	}
	// A series seen to the end isn't due again, whichever one was watched last.
	a.st.db.Exec(`DELETE FROM continue_hidden`)
	a.st.db.Exec(`UPDATE state SET views=1,"offset"=0,last_viewed=? WHERE user_id=7 AND key IN (SELECT key FROM items WHERE show_key='30' AND type='episode')`, now-7200)
	a.st.db.Exec(`UPDATE state SET last_viewed=? WHERE user_id=7 AND key='3011'`, now-3600)
	for _, c := range home() {
		if c.ShowKey == "30" {
			t.Errorf("%s is already watched, so it isn't up next", c.Key)
		}
	}
	// Two people: each has their own Up next.
	a.st.db.Exec(`CREATE TEMP TABLE st8 AS SELECT * FROM state WHERE user_id=7; UPDATE st8 SET user_id=8,views=0,"offset"=0,last_viewed=0; INSERT INTO state SELECT * FROM st8`)
	a.st.db.Exec(`UPDATE state SET views=1,last_viewed=? WHERE user_id=8 AND key='2011'`, now)
	us, _ := a.st.users()
	guest := us[1]
	if cs, err := a.upNext(guest, time.Now(), nil); err != nil || keysOf(cs) != "2012" {
		t.Errorf("the second person's Up next should be only their own next episode: %v %s", err, keysOf(cs))
	}
	// Nothing watched, nothing up next.
	a.st.db.Exec(`UPDATE state SET views=0,"offset"=0,last_viewed=0 WHERE user_id=7`)
	if cs, err := a.upNext(u, time.Now(), nil); err != nil || len(cs) != 0 {
		t.Errorf("nothing watched, nothing up next: %v %s", err, keysOf(cs))
	}
}
