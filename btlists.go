package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BackTrackarr's watchlist and lists, kept here as the owner's lists with
// source "backtrackarr" (source_key is BackTrackarr's list id, "0" for its
// watchlist). They live in BackTrackarr. A change made here is applied to the
// copy at once, kept in bt_outbox with the time it was made, and sent until
// BackTrackarr takes it; BackTrackarr applies each change once and lets the
// newest change to a title win. The lists are read again at start and every
// few minutes, so each side catches up after the other was off.

const btSource = "backtrackarr"

type btItem struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Year  int    `json:"year,omitempty"`
	IMDB  string `json:"imdb,omitempty"`
	TMDB  int    `json:"tmdb,omitempty"`
	TVDB  int    `json:"tvdb,omitempty"`
}

type btEvent struct {
	Op string `json:"op"`
	At int64  `json:"at"`
	btItem
}

var btListsMu sync.Mutex

func (a *app) owner() *user {
	us, _ := a.st.users()
	for _, u := range us {
		if u.Owner {
			return u
		}
	}
	return nil
}

func (a *app) btListsOften() {
	time.Sleep(30 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		err := a.btListsSync(ctx)
		if err != nil {
			log.Printf("BackTrackarr lists: %v", err)
		}
		ran("btlists", err)
		cancel()
		time.Sleep(5 * time.Minute)
	}
}

// btQueue keeps one change for BackTrackarr and sends what's waiting.
func (a *app) btQueue(list string, op string, it btItem) error {
	body, _ := json.Marshal(btEvent{op, time.Now().Unix(), it})
	if _, err := a.st.db.Exec(`INSERT INTO bt_outbox(bt_list,body) VALUES(?,?)`, list, string(body)); err != nil {
		return err
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		btListsMu.Lock()
		defer btListsMu.Unlock()
		a.btFlush(ctx)
	}()
	return nil
}

// btFlush sends the waiting changes in the order they were made. It stops at
// the first one BackTrackarr can't be reached for, so the order is kept.
func (a *app) btFlush(ctx context.Context) {
	b := a.btk()
	if b.URL == "" {
		return
	}
	rows, err := a.st.db.Query(`SELECT id,bt_list,body FROM bt_outbox ORDER BY id`)
	if err != nil {
		return
	}
	type row struct {
		id         int64
		list, body string
	}
	var rs []row
	for rows.Next() {
		var r row
		if rows.Scan(&r.id, &r.list, &r.body) == nil {
			rs = append(rs, r)
		}
	}
	rows.Close()
	for _, r := range rs {
		var e btEvent
		json.Unmarshal([]byte(r.body), &e)
		var out map[string]any
		err := b.send(ctx, "POST", "/api/frontarr/lists/"+r.list+"/items", nil, e, &out)
		var he httpErr
		if err != nil && !(errors.As(err, &he) && he.code == 400) {
			return // not answering: try again later
		}
		if err != nil {
			log.Printf("BackTrackarr didn't take a list change: %v", err)
		}
		a.st.db.Exec(`DELETE FROM bt_outbox WHERE id=?`, r.id)
	}
}

// btListsSync sends what's waiting, then copies every list again.
func (a *app) btListsSync(ctx context.Context) error {
	btListsMu.Lock()
	defer btListsMu.Unlock()
	u := a.owner()
	if a.btk().URL == "" || u == nil {
		return nil
	}
	a.btFlush(ctx)
	var got struct {
		Lists []struct {
			ID    int64    `json:"id"`
			Name  string   `json:"name"`
			Items []btItem `json:"items"`
		} `json:"lists"`
	}
	if err := a.btk().call(ctx, "GET", "/api/frontarr/lists", nil, &got); err != nil {
		return err
	}
	waiting := a.btWaiting()
	seen := []string{}
	for _, l := range got.Lists {
		key := strconv.FormatInt(l.ID, 10)
		seen = append(seen, key)
		name, kind := l.Name, "collection"
		if l.ID == 0 {
			name, kind = "BackTrackarr watchlist", "watchlist"
		}
		items := l.Items
		for _, e := range waiting[key] { // not taken yet: shown as made here
			items = slices.DeleteFunc(items, func(x btItem) bool { return sameTitle(x, e.btItem) })
			if e.Op == "add" {
				items = append(items, e.btItem)
			}
		}
		slices.Reverse(items) // newest first, as BackTrackarr shows them
		var id int64
		err := a.st.db.QueryRow(`SELECT id FROM lists WHERE user_id=? AND source=? AND source_key=?`, u.ID, btSource, key).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			r, err := a.st.db.Exec(`INSERT INTO lists(user_id,name,kind,source,source_key,updated_at) VALUES(?,?,?,?,?,?)`, u.ID, name, kind, btSource, key, time.Now().Unix())
			if err != nil {
				return err
			}
			id, _ = r.LastInsertId()
		} else if err != nil {
			return err
		}
		a.st.db.Exec(`UPDATE lists SET name=?,kind=? WHERE id=? AND (name<>? OR kind<>?)`, name, kind, id, name, kind)
		ps := a.btPicks(items)
		have, err := a.listPicks(id)
		if err != nil {
			return err
		}
		if !slices.EqualFunc(ps, have, func(x, y pick) bool {
			return x.key == y.key && x.title == y.title && x.year == y.year && x.typ == y.typ
		}) {
			if err := a.putItems(id, ps); err != nil {
				return err
			}
		}
	}
	js, _ := json.Marshal(seen)
	// A list deleted in BackTrackarr goes here too.
	return a.st.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM list_items WHERE list_id IN (SELECT id FROM lists WHERE user_id=? AND source=? AND source_key NOT IN (SELECT value FROM json_each(?)))`, u.ID, btSource, string(js)); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM lists WHERE user_id=? AND source=? AND source_key NOT IN (SELECT value FROM json_each(?))`, u.ID, btSource, string(js))
		return err
	})
}

func (a *app) btWaiting() map[string][]btEvent {
	out := map[string][]btEvent{}
	rows, err := a.st.db.Query(`SELECT bt_list,body FROM bt_outbox ORDER BY id`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var l, body string
		var e btEvent
		if rows.Scan(&l, &body) == nil && json.Unmarshal([]byte(body), &e) == nil {
			out[l] = append(out[l], e)
		}
	}
	return out
}

func sameTitle(x, y btItem) bool {
	return x.Kind == y.Kind && strings.EqualFold(strings.TrimSpace(x.Title), strings.TrimSpace(y.Title)) && (x.Year == y.Year || x.Year == 0 || y.Year == 0)
}

// btPicks finds each title in the library: by its outside ids, else by name
// and year. One that isn't there is kept by name and shown as not in the library.
func (a *app) btPicks(items []btItem) []pick {
	out := []pick{}
	for _, it := range items {
		p := pick{title: it.Title, year: it.Year, typ: it.Kind}
		tmdb, tvdb := "", ""
		if it.TMDB > 0 {
			tmdb = strconv.Itoa(it.TMDB)
		}
		if it.TVDB > 0 {
			tvdb = strconv.Itoa(it.TVDB)
		}
		err := a.st.db.QueryRow(`SELECT key,ifnull(guid,''),title,ifnull(year,0) FROM items WHERE type=?1 AND ((?2<>'' AND imdb=?2) OR (?3<>'' AND tmdb=?3) OR (?4<>'' AND tvdb=?4)) LIMIT 1`, it.Kind, it.IMDB, tmdb, tvdb).Scan(&p.key, &p.guid, &p.title, &p.year)
		if err != nil {
			a.st.db.QueryRow(`SELECT key,ifnull(guid,''),title,ifnull(year,0) FROM items WHERE type=?1 AND title=?2 COLLATE NOCASE AND (?3=0 OR year BETWEEN ?3-1 AND ?3+1) ORDER BY year=?3 DESC LIMIT 1`, it.Kind, it.Title, it.Year).Scan(&p.key, &p.guid, &p.title, &p.year)
		}
		if p.key == "" {
			p.title, p.year = it.Title, it.Year
		}
		out = append(out, p)
	}
	return out
}

// btItemOf is what BackTrackarr needs to know a title from this library.
func (a *app) btItemOf(p pick) btItem {
	it := btItem{Kind: p.typ, Title: p.title, Year: p.year}
	if p.key != "" {
		var tmdb, tvdb string
		a.st.db.QueryRow(`SELECT ifnull(imdb,''),ifnull(tmdb,''),ifnull(tvdb,'') FROM items WHERE key=?`, p.key).Scan(&it.IMDB, &tmdb, &tvdb)
		it.TMDB, _ = strconv.Atoi(tmdb)
		it.TVDB, _ = strconv.Atoi(tvdb)
	}
	return it
}

// btEdit changes a list kept in BackTrackarr: here at once, there as soon as
// it answers. Titles keep the order they were added, newest first.
func (a *app) btEdit(c *call, l *list, op string, keys []string, item spot, title string, year int) (any, error) {
	if c.u.ID != a.ownerID() {
		return nil, httpErr{403, "Only the owner changes BackTrackarr's lists."}
	}
	btListsMu.Lock() // a copy being read now can't undo this change
	defer btListsMu.Unlock()
	have, err := a.listPicks(l.ID)
	if err != nil {
		return nil, err
	}
	switch op {
	case "add":
		ps, err := a.picks(c.u, keys)
		if err != nil {
			return nil, err
		}
		added, already := 0, 0
		var add []pick
		for _, p := range ps {
			if p.typ != "movie" && p.typ != "show" {
				return nil, bad("BackTrackarr's lists hold movies and shows.")
			}
			if slices.ContainsFunc(append(have, add...), func(h pick) bool { return h.key == p.key || sameTitle(a.btItemOf(h), a.btItemOf(p)) }) {
				already++
				continue
			}
			add = append(add, p)
			added++
		}
		if err := a.putItems(l.ID, append(slices.Clone(add), have...)); err != nil {
			return nil, err
		}
		for _, p := range add {
			if err := a.btQueue(l.Key, "add", a.btItemOf(p)); err != nil {
				return nil, err
			}
		}
		return map[string]int64{"id": l.ID, "added": int64(added), "already": int64(already)}, nil
	case "remove", "drop":
		at := -1
		if op == "remove" {
			if at, err = item.in(len(have), func(i int) string { return have[i].key }); err != nil {
				return nil, err
			}
		} else {
			at = slices.IndexFunc(have, func(h pick) bool { return h.key == "" && strings.EqualFold(h.title, title) && h.year == year })
			if at < 0 {
				return nil, bad("That title isn't on the list any more.")
			}
		}
		x := have[at]
		if err := a.putItems(l.ID, slices.Delete(have, at, at+1)); err != nil {
			return nil, err
		}
		return map[string]int64{"id": l.ID}, a.btQueue(l.Key, "remove", a.btItemOf(x))
	case "move":
		return nil, bad("BackTrackarr keeps its lists in the order titles were added.")
	}
	return nil, bad("Rename or delete this list in BackTrackarr.")
}

func (a *app) ownerID() int64 {
	if u := a.owner(); u != nil {
		return u.ID
	}
	return -1
}

// btNewList makes a list in BackTrackarr and copies it here.
func (a *app) btNewList(c *call, name string, keys []string) (any, error) {
	if !c.u.Owner {
		return nil, httpErr{403, "Only the owner makes lists in BackTrackarr."}
	}
	ps, err := a.picks(c.u, keys)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		if p.typ != "movie" && p.typ != "show" {
			return nil, bad("BackTrackarr's lists hold movies and shows.")
		}
	}
	var made struct {
		ID int64 `json:"id"`
	}
	if err := a.btk().send(c.r.Context(), "POST", "/api/frontarr/lists", nil, map[string]string{"name": name}, &made); err != nil {
		return nil, err
	}
	key := strconv.FormatInt(made.ID, 10)
	var id int64
	if err := a.st.db.QueryRow(`SELECT id FROM lists WHERE user_id=? AND source=? AND source_key=?`, c.u.ID, btSource, key).Scan(&id); err != nil {
		r, err := a.st.db.Exec(`INSERT INTO lists(user_id,name,kind,source,source_key,updated_at) VALUES(?,?,'collection',?,?,?)`, c.u.ID, name, btSource, key, time.Now().Unix())
		if err != nil {
			return nil, err
		}
		id, _ = r.LastInsertId()
	}
	l := &list{ID: id, Name: name, Kind: "collection", Source: btSource, Key: key}
	if len(keys) > 0 {
		if _, err := a.btEdit(c, l, "add", keys, spot{}, "", 0); err != nil {
			return nil, err
		}
	}
	return map[string]int64{"id": id}, nil
}
