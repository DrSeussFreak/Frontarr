package main

import (
	"encoding/json"
	"slices"
	"time"
)

// Smart playlists made in Frontarr can mix films, series, seasons and
// episodes, keep an order of their own, hide what's watched, and leave single
// titles out. Each person's place in any playlist or collection is kept too,
// so Play carries on where they were.
//
// list_order keeps every title a list ever showed, also those that stopped
// matching for a while, so a title that comes back takes its old place.
// list_out holds titles left out by hand. list_place is per person.

const placeTables = `
CREATE TABLE IF NOT EXISTS list_order(list_id INT, pos INT, key TEXT, PRIMARY KEY(list_id,key)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS list_out(list_id INT, key TEXT, at INT, PRIMARY KEY(list_id,key)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS list_place(user_id INT, list_id INT, key TEXT, at INT, since INT, PRIMARY KEY(user_id,list_id)) WITHOUT ROWID;`

// mixedKinds are what a "films and TV together" playlist can hold.
var mixedKinds = []string{"movie", "show", "season", "episode"}

// smartView is a smart list as it's shown: in its order, without what's
// left out or (with Unwatched) watched.
type smartView struct {
	Keys    []string // everything shown
	Cards   []card   // the first of them, as many as asked for
	Out     []card   // left out by hand, in their places
	Watched int      // hidden by "Only unwatched"
}

// keyOfSeries is what keeps a title next to its series.
func keyOfSeries(c card) string {
	if c.Type == "show" {
		return c.Key
	}
	return c.ShowKey
}

// placeNew puts titles that matched for the first time into the kept order.
func placeNew(kept []string, fresh []card, at string, series map[string]string) []string {
	var add []string
	for _, c := range fresh {
		add = append(add, c.Key)
	}
	switch at {
	case "start":
		return append(add, kept...)
	case "series":
		out := slices.Clone(kept)
		for _, c := range fresh {
			s, n := keyOfSeries(c), -1
			if s != "" {
				for i, k := range out {
					if series[k] == s || k == s {
						n = i
					}
				}
			}
			if n < 0 {
				out = append(out, c.Key)
			} else {
				out = slices.Insert(out, n+1, c.Key)
			}
		}
		return out
	}
	return append(slices.Clone(kept), add...)
}

func (s *store) smartView(userID int64, l *list, sm *smart, most int) (smartView, error) {
	var v smartView
	base := *sm
	base.Limit = 0
	own := sm.Sort == "own"
	if own {
		base.Sort, base.Desc, base.Then = "show", false, ""
	}
	// Only what deciding needs is read for every title, so a list of tens of
	// thousands is quick; the cards are read for the few that are asked for.
	q, args, err := base.from(userID)
	if err != nil {
		return v, err
	}
	rows, err := s.db.Query(`SELECT i.key,i.type,ifnull(i.show_key,''),s.offset,s.views,i.leaf_count,s.viewed_leaves`+q+base.order(), args...)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	var all []card
	for rows.Next() {
		var c card
		var views, leaves, seen int
		if err := rows.Scan(&c.Key, &c.Type, &c.ShowKey, &c.Offset, &views, &leaves, &seen); err != nil {
			return v, err
		}
		if c.Watched = views > 0; c.Type == "show" || c.Type == "season" {
			c.Watched = leaves > 0 && seen >= leaves
		}
		all = append(all, c)
	}
	if err := rows.Err(); err != nil {
		return v, err
	}
	out := map[string]bool{}
	if l != nil && l.ID > 0 {
		rows, err := s.db.Query(`SELECT key FROM list_out WHERE list_id=?`, l.ID)
		if err != nil {
			return v, err
		}
		for rows.Next() {
			var k string
			rows.Scan(&k)
			out[k] = true
		}
		rows.Close()
	}
	if own && l != nil && l.ID > 0 {
		var kept []string
		rows, err := s.db.Query(`SELECT key FROM list_order WHERE list_id=? ORDER BY pos`, l.ID)
		if err != nil {
			return v, err
		}
		for rows.Next() {
			var k string
			rows.Scan(&k)
			kept = append(kept, k)
		}
		rows.Close()
		byKey, series, had := map[string]card{}, map[string]string{}, map[string]bool{}
		for _, k := range kept {
			had[k] = true
		}
		var fresh []card
		for _, c := range all {
			byKey[c.Key] = c
			series[c.Key] = keyOfSeries(c)
			if !had[c.Key] {
				fresh = append(fresh, c)
			}
		}
		if len(fresh) > 0 {
			kept = placeNew(kept, fresh, sm.NewAt, series)
			if err := s.keepOrder(l.ID, kept); err != nil {
				return v, err
			}
		}
		all = all[:0]
		for _, k := range kept {
			if c, ok := byKey[k]; ok {
				all = append(all, c)
			}
		}
	}
	var left []string
	for _, c := range all {
		switch {
		case out[c.Key]:
			left = append(left, c.Key)
		case sm.Unwatched && c.Watched && c.Offset == 0:
			v.Watched++
		default:
			v.Keys = append(v.Keys, c.Key)
		}
	}
	if sm.Limit > 0 && len(v.Keys) > sm.Limit {
		v.Keys = v.Keys[:sm.Limit]
	}
	if v.Cards, err = s.cardsByKeys(userID, v.Keys[:min(most, len(v.Keys))]); err != nil {
		return v, err
	}
	v.Out, err = s.cardsByKeys(userID, left)
	return v, err
}

func (s *store) keepOrder(id int64, keys []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM list_order WHERE list_id=?`, id); err != nil {
		return err
	}
	for i, k := range keys {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO list_order(list_id,pos,key) VALUES(?,?,?)`, id, i, k); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// smartEdit changes a smart list's order, what's left out, and its switches.
func (a *app) smartEdit(c *call, l *list, op string, item, next spot, after, on bool, at string) (any, error) {
	var sm smart
	if err := json.Unmarshal(l.Rules, &sm); err != nil {
		return nil, err
	}
	save := func() error {
		b, _ := json.Marshal(sm)
		_, err := a.st.db.Exec(`UPDATE lists SET rules=?,edited=source<>'own',updated_at=? WHERE id=?`, string(b), time.Now().Unix(), l.ID)
		return err
	}
	switch op {
	case "out":
		_, err := a.st.db.Exec(`INSERT OR REPLACE INTO list_out(list_id,key,at) VALUES(?,?,?)`, l.ID, item.Key, time.Now().Unix())
		return map[string]bool{"ok": true}, err
	case "back":
		_, err := a.st.db.Exec(`DELETE FROM list_out WHERE list_id=? AND key=?`, l.ID, item.Key)
		return map[string]bool{"ok": true}, err
	case "unwatched":
		sm.Unwatched = on
		return map[string]bool{"ok": true}, save()
	case "newAt":
		if at != "start" && at != "series" {
			at = ""
		}
		sm.NewAt = at
		return map[string]bool{"ok": true}, save()
	case "move":
		if sm.Sort != "own" {
			// Moving a title makes the order your own, starting from what's shown.
			v, err := a.st.smartView(c.u.ID, l, &sm, 0)
			if err != nil {
				return nil, err
			}
			keys := v.Keys
			for _, x := range v.Out {
				keys = append(keys, x.Key)
			}
			if err := a.st.keepOrder(l.ID, keys); err != nil {
				return nil, err
			}
			sm.Sort, sm.Desc, sm.Then = "own", false, ""
			if err := save(); err != nil {
				return nil, err
			}
		} else if _, err := a.st.smartView(c.u.ID, l, &sm, 0); err != nil { // takes in new matches first
			return nil, err
		}
		var kept []string
		rows, err := a.st.db.Query(`SELECT key FROM list_order WHERE list_id=? ORDER BY pos`, l.ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var k string
			rows.Scan(&k)
			kept = append(kept, k)
		}
		rows.Close()
		kept, ok := moveKey(kept, item.Key, next.Key, after)
		if !ok {
			return nil, bad("That title isn't in this list any more.")
		}
		return map[string]bool{"ok": true}, a.st.keepOrder(l.ID, kept)
	}
	return nil, bad("This list fills itself. Change its rules instead.")
}

// moveKey moves key before (or after) next. An empty next is the end.
func moveKey(keys []string, key, next string, after bool) ([]string, bool) {
	i := slices.Index(keys, key)
	if i < 0 {
		return keys, false
	}
	keys = slices.Delete(slices.Clone(keys), i, i+1)
	if next == "" {
		return append(keys, key), true
	}
	j := slices.Index(keys, next)
	if j < 0 {
		return keys, false
	}
	if after {
		j++
	}
	return slices.Insert(keys, j, key), true
}

// ---- carrying on where you were ----

type place struct {
	Key   string
	At    int64
	Since int64
}

func (a *app) placeIn(u *user, listID int64) place {
	var p place
	a.st.db.QueryRow(`SELECT key,at,since FROM list_place WHERE user_id=? AND list_id=?`, u.ID, listID).Scan(&p.Key, &p.At, &p.Since)
	return p
}

// played remembers what was last played from a list. Shuffle doesn't move it.
func (a *app) played(u *user, listID int64, key string) {
	a.st.db.Exec(`INSERT INTO list_place(user_id,list_id,key,at,since) VALUES(?,?,?,?,0) ON CONFLICT(user_id,list_id) DO UPDATE SET key=excluded.key,at=excluded.at`, u.ID, listID, key, time.Now().Unix())
}

func (a *app) startOver(u *user, listID int64) error {
	_, err := a.st.db.Exec(`INSERT INTO list_place(user_id,list_id,key,at,since) VALUES(?,?,'',?,?) ON CONFLICT(user_id,list_id) DO UPDATE SET key='',at=excluded.at,since=excluded.since`, u.ID, listID, time.Now().Unix(), time.Now().Unix())
	return err
}

// afresh forgets what was seen before Start over, for this list only.
func afresh(items []seen, since int64) []seen {
	if since == 0 {
		return items
	}
	out := slices.Clone(items)
	for i := range out {
		if out[i].last < since {
			out[i].views, out[i].offset, out[i].last = 0, 0, 0
		}
	}
	return out
}

// carryOn is what Play starts in a list: the place first, then Up next's
// logic. end is true when the place is at the last title.
func carryOn(items []seen, p place, series func(string) []string) (n int, end bool) {
	items = afresh(items, p.Since)
	if p.Key != "" {
		if i := slices.IndexFunc(items, func(x seen) bool { return x.key == p.Key }); i >= 0 {
			if items[i].offset > 0 && !items[i].watched() {
				return i, false
			}
			// Half-watched elsewhere since then comes first.
			for j, x := range items {
				if x.offset > 0 && x.last > p.At {
					return j, false
				}
			}
			n = nextInList(items, p.Key, time.Now().Unix(), series)
			return n, n < 0
		}
	}
	if n = nextInList(items, "", 0, series); n >= 0 {
		return n, false
	}
	// What was watched last is at the end: the first one not seen yet.
	if n = slices.IndexFunc(items, func(x seen) bool { return !x.watched() }); n >= 0 {
		return n, false
	}
	return -1, len(items) > 0
}

// ownWay is true when a smart list needs more than its rules: an own order,
// "Only unwatched", or titles left out.
func (s *store) ownWay(l *list, sm *smart) bool {
	if sm.Sort == "own" || sm.Unwatched {
		return true
	}
	var n int
	s.db.QueryRow(`SELECT count(*) FROM list_out WHERE list_id=?`, l.ID).Scan(&n)
	return n > 0
}

// smartExtras adds what the list page shows about a smart list: what's left
// out, and how many titles are hidden or left out.
func (a *app) smartExtras(u *user, l *list, out map[string]any) error {
	var sm smart
	if err := json.Unmarshal(l.Rules, &sm); err != nil {
		return err
	}
	v, err := a.st.smartView(u.ID, l, &sm, 0)
	if err != nil {
		return err
	}
	if v.Out == nil {
		v.Out = []card{}
	}
	out["out"] = v.Out
	out["counts"] = map[string]int{"shown": len(v.Keys), "watched": v.Watched, "out": len(v.Out)}
	return nil
}

// starter is a ready-made smart playlist: one click, then change anything.
// Blank is the gap to fill in first, if any.
type starter struct {
	Name  string `json:"name"`
	Blank string `json:"blank,omitempty"`
	Rules smart  `json:"rules"`
}

func r1(field, op, value string) rule { return rule{Field: field, Op: op, Value: value} }

var starters = []starter{
	{Name: "Unwatched films", Rules: smart{Type: "movie", Match: "all", Rules: []rule{r1("watched", "is", "no")}, Sort: "added", Desc: true}},
	{Name: "Next episodes", Rules: smart{Type: "episode", Match: "all", Rules: []rule{r1("watched", "is", "no"), {Field: "inProgress", Op: "is", Value: "yes", Scope: "show"}}, Sort: "show"}},
	{Name: "Under 2 hours", Rules: smart{Type: "movie", Match: "all", Rules: []rule{r1("watched", "is", "no"), r1("runtime", "at most", "120")}, Sort: "added", Desc: true}},
	{Name: "Best rated", Rules: smart{Type: "mixed", Kinds: []string{"movie", "show"}, Match: "all", Rules: []rule{r1("audienceRating", "at least", "8")}, Sort: "audienceRating", Desc: true, Limit: 100}},
	{Name: "Added lately", Rules: smart{Type: "mixed", Kinds: []string{"movie", "show"}, Match: "all", Rules: []rule{r1("added", "in the last", "30 days")}, Sort: "added", Desc: true}},
	{Name: "90s comedies", Rules: smart{Type: "movie", Match: "all", Rules: []rule{r1("decade", "is", "1990"), r1("genre", "is", "Comedy")}, Sort: "year"}},
	{Name: "By an actor", Blank: "actor", Rules: smart{Type: "mixed", Kinds: []string{"movie", "show"}, Match: "all", Rules: []rule{r1("actor", "is", "")}, Sort: "year"}},
	{Name: "Not watched for a year", Rules: smart{Type: "mixed", Kinds: []string{"movie", "show"}, Match: "all", Rules: []rule{r1("plays", "at least", "1"), r1("lastWatched", "not in the last", "1 year")}, Sort: "lastWatched"}},
}
