package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Each Home row can have its own poster size, filters and sorting, chosen
// next to the row and kept per person in prefs.home.rows, by the row's name.
// The size is only drawn by the apps; the filters and sorting are worked out
// here, so every device shows the same row.

type rowOpt struct {
	Size      string `json:"size,omitempty"` // s, m, l or xl
	Sort      string `json:"sort,omitempty"` // "" keeps the row's own order
	Desc      bool   `json:"desc,omitempty"`
	Unwatched bool   `json:"unwatched,omitempty"`
	Genre     string `json:"genre,omitempty"`
	Decade    string `json:"decade,omitempty"`
	Library   string `json:"library,omitempty"` // a section id
}

// rowSorts are the sorts a Home row offers.
var rowSorts = []string{"added", "title", "year", "released", "audienceRating", "lastWatched", "runtime"}

func (o rowOpt) shaped() bool {
	return o.Sort != "" || o.Unwatched || o.Genre != "" || o.Decade != "" || o.Library != ""
}

func (o rowOpt) check() error {
	if o.Size != "" && !slices.Contains([]string{"s", "m", "l", "xl"}, o.Size) {
		return bad("That size isn't one of the four.")
	}
	if o.Sort != "" && !slices.Contains(rowSorts, o.Sort) {
		return bad("A row can't be sorted that way.")
	}
	if o.Decade != "" {
		if n, err := strconv.Atoi(o.Decade); err != nil || n%10 != 0 || n < 1880 || n > 2100 {
			return bad("That decade isn't one.")
		}
	}
	if len(o.Genre) > 80 || len(o.Library) > 40 {
		return bad("That filter is too long.")
	}
	return nil
}

// rowOpts reads every row's choices from this person's settings.
func (a *app) rowOpts(u *user) map[string]rowOpt {
	var p struct {
		Home struct {
			Rows map[string]rowOpt `json:"rows"`
		} `json:"home"`
	}
	json.Unmarshal(a.prefs(u), &p)
	return p.Home.Rows
}

// shapeRow keeps the cards that pass the row's filters, in the chosen order.
// An episode goes by its series for genre, decade and library, and by itself
// for unwatched. Titles not in the copy yet can't be checked: a filter leaves
// them out, a sort puts them last.
func (a *app) shapeRow(u *user, cs []card, o rowOpt) ([]card, error) {
	if !o.shaped() || len(cs) == 0 {
		return cs, nil
	}
	keys := make([]string, len(cs))
	for i, c := range cs {
		keys[i] = c.Key
	}
	js, _ := json.Marshal(keys)
	q := `SELECT j.value FROM json_each(?) j CROSS JOIN items i ON i.key=j.value CROSS JOIN state s ON s.key=i.key AND s.user_id=?
 LEFT JOIN items b ON b.key=(CASE WHEN i.type IN('episode','season') AND i.show_key<>'' THEN i.show_key ELSE i.key END) WHERE 1`
	args := []any{string(js), u.ID}
	if o.Unwatched {
		q += ` AND NOT (CASE WHEN i.type IN('show','season') THEN i.leaf_count>0 AND s.viewed_leaves>=i.leaf_count ELSE s.views>0 END)`
	}
	if o.Genre != "" {
		q += ` AND EXISTS(SELECT 1 FROM tags t WHERE t.key IN(i.key,ifnull(b.key,'')) AND t.kind='genre' AND t.value=?)`
		args = append(args, o.Genre)
	}
	if o.Decade != "" {
		n, _ := strconv.Atoi(o.Decade)
		q += ` AND (ifnull(b.year,i.year)/10*10)=?`
		args = append(args, n)
	}
	if o.Library != "" {
		q += ` AND ifnull(b.section,i.section)=?`
		args = append(args, o.Library)
	}
	order := " ORDER BY "
	for _, col := range smartSorts[o.Sort] {
		if o.Desc {
			col += " DESC"
		}
		order += col + ","
	}
	if o.Sort == "title" || o.Sort == "" {
		order += "j.key"
	} else {
		order += "i.sort_title,j.key"
	}
	rows, err := a.st.db.Query(q+order, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	at := map[string]int{}
	for i, c := range cs {
		if _, ok := at[c.Key]; !ok {
			at[c.Key] = i
		}
	}
	out := make([]card, 0, len(cs))
	seen := map[string]bool{}
	for rows.Next() {
		var k string
		if rows.Scan(&k) == nil && !seen[k] {
			seen[k] = true
			out = append(out, cs[at[k]])
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if o.Sort != "" && !o.Unwatched && o.Genre == "" && o.Decade == "" && o.Library == "" {
		for _, c := range cs {
			if !seen[c.Key] {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// rowSrc is one Home row before it's drawn: page gives part of it in its
// own order, with the length of the whole row.
type rowSrc struct {
	title, link string
	page        func(limit, offset int) ([]card, int, error)
}

const (
	rowFirst = 30    // cards sent with Home; the rest come as the row is scrolled
	rowPage  = 60    // cards per later part
	rowAll   = 20000 // most a filtered or sorted row looks through
)

func fixed(cs []card) func(int, int) ([]card, int, error) {
	return func(limit, off int) ([]card, int, error) {
		return cs[min(off, len(cs)):min(off+limit, len(cs))], len(cs), nil
	}
}

// homeSources lists the rows of this person's Home, each worked out only
// when it's asked for. Two rows can't share a name, since people order,
// hide and set rows by name.
func (a *app) homeSources(c *call) ([]rowSrc, error) {
	var srcs []rowSrc
	add := func(title, link string, page func(int, int) ([]card, int, error)) {
		name := title
		for n := 2; slices.ContainsFunc(srcs, func(r rowSrc) bool { return r.title == title }); n++ {
			title = fmt.Sprintf("%s (%d)", name, n)
		}
		srcs = append(srcs, rowSrc{title, link, page})
	}
	// What to continue is the one thing asked of Plex, because other apps
	// change it. If Plex is slow, its last answer is shown; if it's off, the copy's.
	var cont []card
	var contErr error
	contDone := false
	getCont := func() ([]card, error) {
		if !contDone {
			cont, contErr = a.continueWatching(c)
			contDone = true
		}
		return cont, contErr
	}
	add("Continue watching", "", func(l, o int) ([]card, int, error) {
		cs, err := getCont()
		if err != nil {
			return nil, 0, err
		}
		return fixed(cs)(l, o)
	})
	// Up next, right after it, is worked out from each person's own history:
	// the next episode of each series, new episodes and the next film of a
	// film series. Nothing in Continue watching is in it.
	add("Up next", "", func(l, o int) ([]card, int, error) {
		cs, err := getCont()
		if err != nil {
			return nil, 0, err
		}
		a.upNextPlace(c.u)
		up, err := a.upNext(c.u, time.Now(), cs)
		if err != nil {
			return nil, 0, err
		}
		return fixed(up)(l, o)
	})
	hid := slices.Collect(maps.Keys(a.hiddenFor(c.u)))
	byAdded := func(where string, args ...any) func(int, int) ([]card, int, error) {
		if len(hid) > 0 { // not counted either
			b, _ := json.Marshal(hid)
			where, args = where+` AND i.section NOT IN (SELECT value FROM json_each(?))`, append(args, string(b))
		}
		return func(l, o int) ([]card, int, error) {
			var n int
			if err := a.st.db.QueryRow(`SELECT count(*) FROM items i WHERE `+theirs("i.key")+` AND `+where, append([]any{c.u.ID}, args...)...).Scan(&n); err != nil {
				return nil, 0, err
			}
			// CROSS JOIN: from the newest, not from this person's whole history.
			cs, err := a.st.cards(`SELECT `+cardCols+` FROM items i CROSS JOIN state s ON s.key=i.key AND s.user_id=? WHERE `+where+` ORDER BY i.added_at DESC LIMIT ? OFFSET ?`,
				append(append([]any{c.u.ID}, args...), l, o)...)
			return cs, n, err
		}
	}
	add("New movies", "", byAdded(`i.type='movie'`))
	a.rowPlace(c.u, "New movies", "New TV")
	add("New TV", "", a.newTV(c.u, hid))
	add("Continue listening", "", func(l, o int) ([]card, int, error) {
		cs, err := a.continueListening(c.u)
		if err != nil {
			return nil, 0, err
		}
		return fixed(cs)(l, o)
	})
	for _, sec := range a.sections(c.u) {
		if sec["type"] == "artist" {
			add("New in "+sec["title"], "#/library/"+sec["id"], byAdded(`i.section=? AND i.type='album'`, sec["id"]))
		}
	}
	ls, err := a.homeLists(c.u)
	if err != nil {
		return nil, err
	}
	for _, l := range ls {
		add(l.Name, "#/list/"+strconv.FormatInt(l.ID, 10), func(lim, o int) ([]card, int, error) {
			if len(a.hiddenFor(c.u)) > 0 {
				return a.shownPart(c.u, l, lim, o)
			}
			cs, n, err := a.st.listCards(c.u.ID, l, o+lim)
			if err != nil {
				return nil, 0, err
			}
			return cs[min(o, len(cs)):], n, nil
		})
	}
	return srcs, nil
}

// newTVQuery is every show with an episode (k) and when its newest one came
// (at): one look in an index for each show, not a walk past every episode.
func newTVQuery(where string) string {
	return `SELECT k,at FROM (SELECT i.key k,(SELECT max(e.added_at) FROM items e INDEXED BY items_next WHERE e.show_key=i.key AND e.type='episode') at FROM items i WHERE i.type='show'` + where + `) WHERE at IS NOT NULL`
}

// newTV is the "New TV" row: the shows that got an episode most lately, the
// newest first. One card for each show however many episodes came, saying
// which episode is the newest, and opening the show. It reads the copy, which
// Plex's live events keep current, so a show that arrived a minute ago with
// one episode is there. Shows in libraries this person hid are left out.
func (a *app) newTV(u *user, hid []string) func(int, int) ([]card, int, error) {
	// Only shows Plex gave this person (see guard.go) are in it or counted,
	// and the episode it names is the newest one Plex gave them.
	where, args := ` AND `+theirs("i.key"), []any{u.ID}
	if len(hid) > 0 {
		b, _ := json.Marshal(hid)
		where, args = where+` AND i.section NOT IN (SELECT value FROM json_each(?))`, append(args, string(b))
	}
	return func(l, o int) ([]card, int, error) {
		var n int
		if err := a.st.db.QueryRow(`SELECT count(*) FROM (`+newTVQuery(where)+`)`, args...).Scan(&n); err != nil {
			return nil, 0, err
		}
		rows, err := a.st.db.Query(`SELECT i.key,i.title,ifnull(i.year,0),ifnull(i.thumb,''),ifnull(i.leaf_count,0),ifnull(s.viewed_leaves,0),
 ifnull(e.season,0),ifnull(e.episode,0),ifnull(e.title,'')
 FROM (`+newTVQuery(where)+` ORDER BY at DESC,k LIMIT ? OFFSET ?) n CROSS JOIN items i ON i.key=n.k
 CROSS JOIN items e ON e.key=(SELECT x.key FROM items x INDEXED BY items_next WHERE x.show_key=n.k AND x.type='episode' AND `+theirs("x.key")+` ORDER BY x.added_at DESC,x.season DESC,x.episode DESC LIMIT 1)
 LEFT JOIN state s ON s.key=i.key AND s.user_id=? ORDER BY n.at DESC,n.k`, append(slices.Clone(args), l, o, u.ID, u.ID)...)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()
		cs := []card{}
		for rows.Next() {
			c := card{Type: "show"}
			var leaves, seen int
			var title string
			if err := rows.Scan(&c.Key, &c.Title, &c.Year, &c.Thumb, &leaves, &seen, &c.Season, &c.Episode, &title); err != nil {
				return nil, 0, err
			}
			c.Left = max(leaves-seen, 0)
			c.Watched = leaves > 0 && c.Left == 0
			c.Note = strings.TrimSuffix(fmt.Sprintf("S%d E%d · %s", c.Season, c.Episode, title), " · ")
			c.Season, c.Episode = 0, 0 // the card is the show; the note carries the episode
			cs = append(cs, c)
		}
		return cs, n, rows.Err()
	}
}

// rowPart works out part of one row with its choices applied.
func (a *app) rowPart(u *user, s rowSrc, o rowOpt, limit, offset int) ([]card, int, error) {
	if !o.shaped() {
		return s.page(limit, offset)
	}
	cs, _, err := s.page(rowAll, 0)
	if err != nil {
		return nil, 0, err
	}
	if cs, err = a.shapeRow(u, cs, o); err != nil {
		return nil, 0, err
	}
	return fixed(cs)(limit, offset)
}

// homeRow sends more of one row as it's scrolled: GET /api/home/row?title=…&offset=…
func (a *app) homeRow(c *call) (any, error) {
	q := c.r.URL.Query()
	off, _ := strconv.Atoi(q.Get("offset"))
	srcs, err := a.homeSources(c)
	if err != nil {
		return nil, err
	}
	for _, s := range srcs {
		if s.title == q.Get("title") {
			cs, n, err := a.rowPart(c.u, s, a.rowOpts(c.u)[s.title], rowPage, max(off, 0))
			if err != nil {
				return nil, err
			}
			return map[string]any{"cards": cs, "total": n}, nil
		}
	}
	return nil, errNotFound
}

// setHomeRow keeps one row's choices and sends the row as it is now:
// POST /api/home/row {title, size, sort, desc, unwatched, genre, decade, library}.
// No choices at all puts the row back as it came.
func (a *app) setHomeRow(c *call) (any, error) {
	var in struct {
		Title string `json:"title"`
		rowOpt
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.Title == "" || len(in.Title) > 300 {
		return nil, bad("Which row?")
	}
	if err := in.rowOpt.check(); err != nil {
		return nil, err
	}
	if in.Library != "" && a.sectionHidden(c.u, in.Library) {
		return nil, bad("That library isn't there.")
	}
	var p map[string]any
	if json.Unmarshal(a.prefs(c.u), &p) != nil || p == nil {
		p = map[string]any{}
	}
	h, _ := p["home"].(map[string]any)
	if h == nil {
		h = map[string]any{}
	}
	rs, _ := h["rows"].(map[string]any)
	if rs == nil {
		rs = map[string]any{}
	}
	if in.rowOpt == (rowOpt{}) {
		delete(rs, in.Title)
	} else {
		rs[in.Title] = in.rowOpt
	}
	h["rows"], p["home"] = rs, h
	b, _ := json.Marshal(p)
	if len(b) > 64<<10 {
		return nil, bad("Those settings are too large to save.")
	}
	if err := a.st.setKV(fmt.Sprintf("prefs:%d", c.u.ID), string(b)); err != nil {
		return nil, err
	}
	srcs, err := a.homeSources(c)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"prefs": json.RawMessage(b)}
	for _, s := range srcs {
		if s.title == in.Title {
			cs, n, err := a.rowPart(c.u, s, in.rowOpt, rowFirst, 0)
			if err != nil {
				return nil, err
			}
			out["row"] = row{Title: s.title, Link: s.link, Cards: cs, Total: n}
		}
	}
	return out, nil
}

// genreChoices are the genres a row can be filtered by, from the libraries
// this person can see.
func (a *app) homeGenres(c *call) (any, error) {
	hid := a.hiddenFor(c.u)
	rows, err := a.st.db.Query(`SELECT DISTINCT t.value, i.section FROM tags t JOIN items i ON i.key=t.key WHERE t.kind='genre' AND i.type IN('movie','show','artist','album') AND `+theirs("i.key")+` ORDER BY t.value COLLATE NOCASE`, c.u.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var g, sec string
		if rows.Scan(&g, &sec) == nil && !hid[sec] && (len(out) == 0 || !strings.EqualFold(out[len(out)-1], g)) {
			out = append(out, g)
		}
	}
	return out, rows.Err()
}
