package main

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"
)

// Up next: what is due next for this person, worked out from their own
// watch history (the copy of Plex's, which every Plex app writes to), not
// from a list's order.
//
//   - Half-watched films and episodes are Continue watching's, with their
//     series: a title is never in both rows.
//   - For each series being watched, the next episode not seen yet:
//     after the one watched last, skipping any seen since in any app.
//     Specials are never "next" by themselves. A series seen to the end isn't
//     in the row; started again, the player and its Play button go on with the
//     next one of the new round.
//   - New episodes of a series that was followed, a new season of a finished
//     one included, come up when they arrive.
//   - Film series (collections of films): the next film by year after the
//     one watched last.
//
// One entry per series. "Not now" takes one off until something newer
// happens there: it's played again, or a new episode arrives. Hidden
// libraries are taken out by the filter every answer passes through.

// seen is one title with this person's history of it.
type seen struct {
	key, typ, show      string
	season, episode     int
	year                int
	views               int
	offset, last, added int64
}

func (s seen) watched() bool { return s.views > 0 }

const seenCols = `i.key,i.type,ifnull(i.show_key,''),ifnull(i.season,0),ifnull(i.episode,0),ifnull(i.year,0),ifnull(s.views,0),ifnull(s.offset,0),ifnull(s.last_viewed,0),ifnull(i.added_at,0)`

func scanSeen(rows *sql.Rows, err error) ([]seen, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []seen
	for rows.Next() {
		var x seen
		if err := rows.Scan(&x.key, &x.typ, &x.show, &x.season, &x.episode, &x.year, &x.views, &x.offset, &x.last, &x.added); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func byEpisode(a, b seen) int {
	return cmp.Or(cmp.Compare(a.season, b.season), cmp.Compare(a.episode, b.episode))
}

// nextEpisode picks what comes after `after` in one series (episodes in
// any order). With no `after`, it goes on from the one watched last. It
// gives -1 when nothing is due.
func nextEpisode(eps []seen, after string, now int64) int {
	idx := make([]int, 0, len(eps))
	for i, e := range eps {
		if e.season > 0 {
			idx = append(idx, i)
		}
	}
	slices.SortFunc(idx, func(a, b int) int { return byEpisode(eps[a], eps[b]) })
	pos, at := -1, int64(0)
	for p, i := range idx {
		if after != "" && eps[i].key == after {
			pos, at = p, now
			break
		}
		if after == "" && (eps[i].watched() || eps[i].offset > 0) && eps[i].last >= at {
			pos, at = p, eps[i].last
		}
	}
	if pos < 0 {
		// A special just played, or nothing yet: go on from the regular
		// episode watched last.
		if after != "" {
			if p := nextEpisode(eps, "", now); p >= 0 {
				return p
			}
		}
		return -1
	}
	again := true // every regular episode seen at least once: a new round
	for _, i := range idx {
		if !eps[i].watched() && eps[i].key != eps[idx[pos]].key {
			again = false
			break
		}
	}
	for _, i := range idx[pos+1:] {
		e := eps[i]
		if e.last >= at && e.last > 0 {
			continue // seen since, here or in another app
		}
		if !e.watched() || again {
			return i
		}
	}
	return -1
}

// startEpisode is for the Play button on a series: half-watched first, then
// the next one due, then the first not seen, then the very first.
func startEpisode(eps []seen) int {
	var latest int64
	half := -1
	for i, e := range eps {
		if e.watched() {
			latest = max(latest, e.last)
		}
		if e.offset > 0 && (half < 0 || e.last > eps[half].last) {
			half = i
		}
	}
	if half >= 0 && eps[half].last >= latest {
		return half
	}
	if n := nextEpisode(eps, "", 0); n >= 0 {
		return n
	}
	// Nothing due: the first not seen, else the very first (specials last).
	first, firstAny := -1, -1
	for i, e := range eps {
		if e.season > 0 && (firstAny < 0 || byEpisode(e, eps[firstAny]) < 0) {
			firstAny = i
		}
		if e.season > 0 && !e.watched() && (first < 0 || byEpisode(e, eps[first]) < 0) {
			first = i
		}
	}
	if first >= 0 {
		return first
	}
	if firstAny >= 0 {
		return firstAny
	}
	if len(eps) > 0 {
		return 0
	}
	return -1
}

// nextInList picks what to play from a playlist or collection. With
// `after` it's what follows that title; without, it's for the Play button.
// series gives, for a film, the other films of its film series. It gives
// -1 at the end.
func nextInList(items []seen, after string, now int64, series func(string) []string) int {
	if len(items) == 0 {
		return -1
	}
	pos, at := -1, int64(0)
	if after == "" {
		// Half-watched first.
		for i, x := range items {
			if x.offset > 0 && (pos < 0 || x.last > items[pos].last) {
				pos = i
			}
		}
		if pos >= 0 {
			newer := slices.ContainsFunc(items, func(y seen) bool { return y.watched() && y.last > items[pos].last })
			if !newer {
				return pos
			}
		}
		pos = -1
		for i, x := range items {
			if x.watched() && x.last > at {
				pos, at = i, x.last
			}
		}
		if pos < 0 {
			return firstOf(items, series)
		}
	} else {
		pos = slices.IndexFunc(items, func(x seen) bool { return x.key == after })
		if pos < 0 {
			return -1
		}
		at = now
	}
	x := items[pos]
	// An episode: the next one of its series that's in the list.
	if x.typ == "episode" {
		var eps []seen
		var where []int
		for i, y := range items {
			if y.typ == "episode" && y.show == x.show {
				eps, where = append(eps, y), append(where, i)
			}
		}
		if n := nextEpisode(eps, x.key, at); n >= 0 {
			return where[n]
		}
	}
	// A film of a film series: the next film of it by year that's in the list.
	if x.typ == "movie" && series != nil {
		mates := series(x.key)
		again := !slices.ContainsFunc(items, func(y seen) bool { return y.key != x.key && slices.Contains(mates, y.key) && !y.watched() })
		best := -1
		for i, y := range items {
			if y.typ != "movie" || y.key == x.key || !slices.Contains(mates, y.key) || y.year < x.year || y.year == x.year && i < pos ||
				y.last >= at && y.last > 0 || y.watched() && !again {
				continue
			}
			if best < 0 || y.year < items[best].year {
				best = i
			}
		}
		if best >= 0 {
			return best
		}
	}
	// Otherwise the next line not seen yet, skipping what was seen elsewhere.
	all := !slices.ContainsFunc(items, func(y seen) bool { return !y.watched() && y.key != x.key })
	for i := pos + 1; i < len(items); i++ {
		y := items[i]
		if y.last >= at && y.last > 0 {
			continue
		}
		if !y.watched() || all {
			return i
		}
	}
	return -1
}

// firstOf is where a list nobody started begins: its first line, but an
// episode or a film of a series starts with the earliest one of it there.
func firstOf(items []seen, series func(string) []string) int {
	x, best := items[0], 0
	var mates []string
	if x.typ == "movie" && series != nil {
		mates = series(x.key)
	}
	for i, y := range items {
		if y.watched() {
			continue
		}
		if x.typ == "episode" && y.typ == "episode" && y.show == x.show && y.season > 0 && (items[best].season == 0 || byEpisode(y, items[best]) < 0) ||
			len(mates) > 0 && y.typ == "movie" && slices.Contains(mates, y.key) && y.year < items[best].year {
			best = i
		}
	}
	return best
}

// ---- reading the history ----

func (a *app) showEpisodes(u *user, show string) ([]seen, error) {
	return scanSeen(a.st.db.Query(`SELECT `+seenCols+` FROM items i CROSS JOIN state s ON s.key=i.key AND s.user_id=? WHERE i.show_key=? AND i.type='episode'`, u.ID, show))
}

func (a *app) listSeen(u *user, l *list) ([]seen, error) {
	cs, _, err := a.st.listCards(u.ID, l, playMost)
	if err != nil {
		return nil, err
	}
	var keys []any
	for _, c := range cs {
		switch c.Type {
		case "movie", "episode", "track":
			keys = append(keys, c.Key)
		case "show", "season":
			// A whole series or season plays its episodes, in order.
			col := "show_key"
			if c.Type == "season" {
				col = "parent_key"
			}
			rows, err := a.st.db.Query(`SELECT key FROM items WHERE `+col+`=? AND type='episode' AND `+theirs("items.key")+` ORDER BY season=0,season,episode`, c.Key, u.ID)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var k string
				rows.Scan(&k)
				if !slices.Contains(keys, any(k)) {
					keys = append(keys, k)
				}
			}
			rows.Close()
		}
	}
	return a.seenByKeys(u, keys)
}

func (a *app) seenByKeys(u *user, keys []any) ([]seen, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	return scanSeen(a.st.db.Query(`SELECT `+seenCols+` FROM json_each(?) j CROSS JOIN items i ON i.key=j.value CROSS JOIN state s ON s.key=i.key AND s.user_id=? ORDER BY j.key`, jsonList(keys), u.ID))
}

// filmSeries gives, for a film, the films sharing a film series with it: a
// collection of films only, small enough to be a series.
func (a *app) filmSeries(u *user) func(string) []string {
	var mates map[string][]string
	return func(key string) []string {
		if mates == nil {
			mates = a.filmMates(u)
		}
		return mates[key]
	}
}

// filmMates gives each film the films of its collections, reading every
// collection once. Only small collections of nothing but films count.
func (a *app) filmMates(u *user) map[string][]string {
	mates := map[string][]string{}
	rows, err := a.st.db.Query(`SELECT x.list_id,ifnull(i.key,''),ifnull(i.type,'') FROM lists l JOIN list_items x ON x.list_id=l.id LEFT JOIN items i ON i.key=x.key
 WHERE l.user_id=? AND l.kind='collection' AND l.hidden=0 ORDER BY x.list_id,x.pos`, u.ID)
	if err != nil {
		return mates
	}
	defer rows.Close()
	var list int64
	var films []string
	lines, only := 0, true
	flush := func() {
		if only && lines >= 2 && lines <= 40 {
			for _, f := range films {
				for _, m := range films {
					if !slices.Contains(mates[f], m) {
						mates[f] = append(mates[f], m)
					}
				}
			}
		}
		films, lines, only = nil, 0, true
	}
	for rows.Next() {
		var id int64
		var k, typ string
		if rows.Scan(&id, &k, &typ) != nil {
			continue
		}
		if id != list {
			flush()
			list = id
		}
		lines++
		if k != "" { // else it isn't in the library any more
			films, only = append(films, k), only && typ == "movie"
		}
	}
	flush()
	return mates
}

// ---- Up next ----

const (
	upNextMost   = 40
	keepWatching = 365 * 24 * time.Hour // a series not watched for a year drops off…
	longHistory  = 4000                 // titles watched in that year: see dueShows
	newArrival   = 90 * 24 * time.Hour  // …unless a new episode came since
)

type upEntry struct {
	key, group string
	when       int64
}

// watchGenTable counts every change to what anyone watched and to the
// episodes there are, whoever makes it. While the number stands still, the
// series worked out below still hold.
const watchGenTable = `
CREATE TABLE IF NOT EXISTS watch_gen(n INT);
INSERT INTO watch_gen SELECT 0 WHERE NOT EXISTS(SELECT 1 FROM watch_gen);
CREATE TRIGGER IF NOT EXISTS state_gen_i AFTER INSERT ON state BEGIN UPDATE watch_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS state_gen_u AFTER UPDATE ON state WHEN old.views IS NOT new.views OR old.offset IS NOT new.offset OR old.last_viewed IS NOT new.last_viewed OR old.key IS NOT new.key OR old.user_id IS NOT new.user_id
 BEGIN UPDATE watch_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS state_gen_d AFTER DELETE ON state BEGIN UPDATE watch_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS items_gen_i AFTER INSERT ON items WHEN new.type='episode' BEGIN UPDATE watch_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS items_gen_u AFTER UPDATE ON items WHEN 'episode' IN(old.type,new.type) AND (old.type IS NOT new.type OR old.key IS NOT new.key OR old.show_key IS NOT new.show_key
 OR old.season IS NOT new.season OR old.episode IS NOT new.episode OR old.added_at IS NOT new.added_at) BEGIN UPDATE watch_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS items_gen_d AFTER DELETE ON items WHEN old.type='episode' BEGIN UPDATE watch_gen SET n=n+1; END;`

type keptDue struct {
	gen   int64
	at    time.Time
	shows map[string][]seen // only read, never changed
}

const dueKept = 10 * time.Minute // "in the last year" moves on by itself

// dueShows gives the episodes of every series that can have something next:
// with a regular episode not seen yet, and watched in the last year or with a
// new episode since. There are few of those, however long the history is, and
// everything about them comes from indexes (see quickIndexes).
func (a *app) dueShows(u *user, now time.Time) (map[string][]seen, error) {
	// The number is read first: a change made meanwhile only means that this
	// is worked out once more.
	var gen int64
	if err := a.st.db.QueryRow(`SELECT n FROM watch_gen`).Scan(&gen); err != nil {
		return nil, err
	}
	if v, ok := a.due.Load(u.ID); ok {
		if k := v.(*keptDue); k.gen == gen && now.Sub(k.at).Abs() < dueKept {
			return k.shows, nil
		}
	}
	year, lately := now.Add(-keepWatching).Unix(), now.Add(-newArrival).Unix()
	// Two ways to the same series. For someone who watched little lately, look
	// from that; for someone with a long history, from what isn't seen yet.
	var seenLately int
	if err := a.st.db.QueryRow(`SELECT count(*) FROM (SELECT 1 FROM state INDEXED BY state_seen WHERE user_id=? AND views>0 AND last_viewed>=? LIMIT ?)`, u.ID, year, longHistory).Scan(&seenLately); err != nil {
		return nil, err
	}
	shows, err := a.dueShowsFrom(u, year, lately, seenLately == longHistory)
	if err == nil {
		a.due.Store(u.ID, &keptDue{gen, now, shows})
	}
	return shows, err
}

// dueQuery is the episodes of those series, and of a few more that dueShowsFrom
// leaves out: ?1 is the person, ?2 a year ago, ?3 when episodes stop being new.
func dueQuery(fromUnseen bool) string {
	which := `SELECT DISTINCT e.show_key FROM state t INDEXED BY state_unseen CROSS JOIN items e INDEXED BY items_brief ON e.key=t.key WHERE t.user_id=?1 AND t.views=0 AND e.type='episode' AND e.season>0`
	having := `(t.views>0 OR t.offset>0)`
	if !fromUnseen {
		which = `SELECT e.show_key FROM state t INDEXED BY state_seen CROSS JOIN items e INDEXED BY items_brief ON e.key=t.key WHERE t.user_id=?1 AND t.views>0 AND t.last_viewed>=?2 AND e.type='episode'
  UNION SELECT e.show_key FROM state t INDEXED BY state_half CROSS JOIN items e INDEXED BY items_brief ON e.key=t.key WHERE t.user_id=?1 AND t.offset>0 AND t.last_viewed>=?2 AND e.type='episode'
  UNION SELECT show_key FROM items INDEXED BY items_added WHERE type='episode' AND added_at>?3`
		having = `t.views=0 AND e.season>0`
	}
	return `SELECT ` + seenCols + ` FROM (` + which + `) n CROSS JOIN items i INDEXED BY items_next ON i.show_key=n.show_key AND i.type='episode' CROSS JOIN state s ON s.key=i.key AND s.user_id=?1
 WHERE ?2>=0 AND ?3>=0 AND EXISTS(SELECT 1 FROM items e INDEXED BY items_next CROSS JOIN state t ON t.user_id=?1 AND t.key=e.key WHERE e.show_key=n.show_key AND e.type='episode' AND ` + having + `)`
}

func (a *app) dueShowsFrom(u *user, year, lately int64, fromUnseen bool) (map[string][]seen, error) {
	all, err := scanSeen(a.st.db.Query(dueQuery(fromUnseen), u.ID, year, lately))
	if err != nil {
		return nil, err
	}
	shows := map[string][]seen{}
	for _, e := range all {
		shows[e.show] = append(shows[e.show], e)
	}
	for k, eps := range shows {
		started, recent, fresh := false, false, false
		for _, e := range eps {
			begun := e.watched() || e.offset > 0
			started = started || begun
			recent = recent || begun && e.last >= year
			fresh = fresh || e.added > lately
		}
		if !recent && !(fresh && started) {
			delete(shows, k)
		}
	}
	return shows, nil
}

// cont is the Continue watching row, whose titles and series stay out.
func (a *app) upNext(u *user, now time.Time, cont []card) ([]card, error) {
	hidden := a.continueHidden(u)
	off := func(group string, when int64) bool { h, ok := hidden[group]; return ok && h.at >= when }
	var out []upEntry
	have := map[string]bool{}
	add := func(e upEntry) {
		if !have[e.group] && !have[e.key] && !off(e.group, e.when) && !off(e.key, e.when) {
			have[e.group], have[e.key] = true, true
			out = append(out, e)
		}
	}
	for _, c := range cont {
		have[c.Key] = true
		if c.ShowKey != "" {
			have[c.ShowKey] = true
		}
	}
	shows, err := a.dueShows(u, now)
	if err != nil {
		return nil, err
	}
	// What's half-watched belongs to Continue watching, and so does its
	// series, unless more of it was watched since: a title is never in both
	// rows. Taken off Continue, it stays out of Up next too until played again.
	half, err := scanSeen(a.st.db.Query(`SELECT `+seenCols+` FROM state s INDEXED BY state_half CROSS JOIN items i ON i.key=s.key WHERE s.user_id=? AND s.offset>0 AND i.type IN('movie','episode')`, u.ID))
	if err != nil {
		return nil, err
	}
	for _, x := range half {
		have[x.key] = true
		if x.typ == "episode" && x.show != "" && !slices.ContainsFunc(shows[x.show], func(e seen) bool { return e.watched() && e.last > x.last }) {
			have[x.show] = true
		}
	}
	var rest []upEntry
	for show, eps := range shows {
		// Only what isn't seen yet. A series seen to the end stays away: a new
		// round goes on by itself in the player and with its Play button.
		n := nextEpisode(eps, "", now.Unix())
		if n < 0 || eps[n].watched() {
			continue
		}
		var last int64
		for _, e := range eps {
			last = max(last, e.last)
		}
		e := eps[n]
		fresh := e.added > last && now.Sub(time.Unix(e.added, 0)) < newArrival
		if !fresh && now.Sub(time.Unix(last, 0)) > keepWatching {
			continue
		}
		rest = append(rest, upEntry{e.key, show, max(last, e.added)})
	}
	// Film series.
	films, err := scanSeen(a.st.db.Query(`SELECT `+seenCols+` FROM items i INDEXED BY items_find CROSS JOIN state s ON s.key=i.key AND s.user_id=? WHERE i.type='movie' AND s.views>0 AND s.last_viewed>? ORDER BY s.last_viewed DESC LIMIT 200`, u.ID, now.Add(-keepWatching).Unix()))
	if err != nil {
		return nil, err
	}
	series, done := a.filmSeries(u), map[string]bool{}
	for _, f := range films {
		mates := series(f.key)
		if len(mates) < 2 || done[mates[0]] {
			continue
		}
		done[mates[0]] = true // newest watched film of the series only
		var ks []any
		for _, m := range mates {
			ks = append(ks, m)
		}
		ms, err := a.seenByKeys(u, ks)
		if err != nil {
			return nil, err
		}
		slices.SortStableFunc(ms, func(x, y seen) int { return cmp.Compare(x.year, y.year) })
		if n := nextInList(ms, f.key, f.last, series); n >= 0 && !ms[n].watched() {
			rest = append(rest, upEntry{ms[n].key, ms[n].key, f.last})
		}
	}
	slices.SortStableFunc(rest, func(x, y upEntry) int { return cmp.Or(cmp.Compare(y.when, x.when), cmp.Compare(x.key, y.key)) })
	for _, e := range rest {
		add(e)
	}
	keys := []string{}
	for _, e := range out {
		if len(keys) < upNextMost {
			keys = append(keys, e.key)
		}
	}
	return a.st.cardsByKeys(u.ID, keys)
}

// upNextPlace puts Up next right after Continue watching in this person's
// saved order of Home's rows, once, so every app shows it there.
func (a *app) upNextPlace(u *user) { a.rowPlace(u, "Continue watching", "Up next") }

// rowPlace puts a row that is new to Frontarr right after another in an order
// of Home rows this person saved before it existed, once. With no saved order
// the rows come as built, and a row already in the order stays where it is.
func (a *app) rowPlace(u *user, after, row string) {
	var p map[string]any
	if json.Unmarshal(a.prefs(u), &p) != nil {
		return
	}
	h, _ := p["home"].(map[string]any)
	order, _ := h["order"].([]any)
	i := slices.Index(order, any(after))
	if i < 0 || slices.Contains(order, any(row)) {
		return
	}
	h["order"] = slices.Insert(order, i+1, any(row))
	if b, err := json.Marshal(p); err == nil {
		a.st.setKV(fmt.Sprintf("prefs:%d", u.ID), string(b))
	}
}

// ---- the API ----

func (a *app) upNextAPI(c *call) (any, error) {
	cont, _ := a.continueWatching(c)
	cs, err := a.upNext(c.u, time.Now(), cont)
	return map[string]any{"cards": cs}, err
}

// notNow takes an entry off Up next until something newer happens there.
func (a *app) notNow(c *call) (any, error) {
	key := c.r.PathValue("key")
	if !keyRE.MatchString(key) {
		return nil, errNotFound
	}
	var typ, show string
	if err := a.st.db.QueryRow(`SELECT type,ifnull(show_key,'') FROM items WHERE key=?`, key).Scan(&typ, &show); err != nil {
		return nil, errNotFound
	}
	keys := []string{key}
	if typ == "episode" && show != "" {
		keys = append(keys, show) // the whole series, not only this episode
	}
	at := time.Now().Unix()
	for _, k := range keys {
		if _, err := a.st.db.Exec(`INSERT INTO continue_hidden(user_id,key,at,plex) VALUES(?,?,?,0) ON CONFLICT(user_id,key) DO UPDATE SET at=excluded.at`, c.u.ID, k, at); err != nil {
			return nil, err
		}
	}
	return map[string]any{"done": true}, nil
}

// whatNext is what plays after `key` ends: in a list if it came from one,
// otherwise the next episode of its series. nil at the end.
func (a *app) whatNext(u *user, key, typ, show string, from int64) (*card, error) {
	var items []seen
	var err error
	now := time.Now().Unix()
	n := -1
	switch {
	case from > 0:
		ls, err2 := a.st.userLists(u.ID, "id=?", from)
		if err2 != nil || len(ls) == 0 {
			return nil, err2
		}
		if items, err = a.listSeen(u, ls[0]); err != nil {
			return nil, err
		}
		items = afresh(items, a.placeIn(u, from).Since)
		n = nextInList(items, key, now, a.filmSeries(u))
	case typ == "episode":
		if items, err = a.showEpisodes(u, show); err != nil {
			return nil, err
		}
		n = nextEpisode(items, key, now)
	}
	if n < 0 {
		return nil, nil
	}
	cs, err := a.st.cardsByKeys(u.ID, []string{items[n].key})
	if err != nil || len(cs) == 0 {
		return nil, err
	}
	return &cs[0], nil
}

// startFor is what a Play button on a series or list starts with.
func (a *app) startFor(u *user, items []seen, list bool) *card {
	var n int
	if list {
		n = nextInList(items, "", 0, a.filmSeries(u))
	} else {
		n = startEpisode(items)
	}
	if n < 0 || n >= len(items) {
		return nil
	}
	cs, err := a.st.cardsByKeys(u.ID, []string{items[n].key})
	if err != nil || len(cs) == 0 {
		return nil
	}
	return &cs[0]
}

func jsonList(keys []any) string {
	b := []byte{'['}
	for i, k := range keys {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendQuote(b, k.(string))
	}
	return string(append(b, ']'))
}
