package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Making and changing playlists and collections. A list lives either only in
// Frontarr, or on Plex, where every Plex app shows it. A list on Plex is
// always changed there first and then copied back, so the two never differ.

const plexLibrary = "/com.plexapp.plugins.library"

var plexTypes = map[string]string{"movie": "1", "show": "2", "season": "3", "episode": "4", "artist": "8", "album": "9", "track": "10"}

func (a *app) machine(p *plexClient) string {
	if p.mark == "" {
		return a.st.kv("machine_id")
	}
	var id string
	a.st.db.QueryRow(`SELECT machine_id FROM servers WHERE id=?`, strings.Trim(p.mark, "s_")).Scan(&id)
	return id
}

func (a *app) itemsURI(p *plexClient, keys []string) string {
	return "server://" + a.machine(p) + plexLibrary + "/library/metadata/" + strings.Join(keys, ",")
}

type pick struct {
	key, guid, title, typ, section string
	year                           int
}

// picks looks the chosen titles up, so only what this person can see is added.
func (a *app) picks(u *user, keys []string) ([]pick, error) {
	if len(keys) > 500 {
		return nil, bad("Add up to 500 titles at a time.")
	}
	var out []pick
	for _, k := range keys {
		var p pick
		err := a.st.db.QueryRow(`SELECT i.key,ifnull(i.guid,''),i.title,i.type,i.section,ifnull(i.year,0) FROM items i JOIN state s ON s.key=i.key AND s.user_id=? WHERE i.key=?`, u.ID, k).Scan(&p.key, &p.guid, &p.title, &p.typ, &p.section, &p.year)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// spread turns a show into its episodes and an album into its tracks, as Plex
// does for playlists, because a playlist is something to play through.
func (a *app) spread(u *user, ps []pick) ([]pick, error) {
	var out []pick
	for _, p := range ps {
		if !slices.Contains([]string{"show", "season", "artist", "album"}, p.typ) {
			out = append(out, p)
			continue
		}
		rows, err := a.st.db.Query(`SELECT i.key,ifnull(i.guid,''),i.title,i.type,i.section,ifnull(i.year,0) FROM items i JOIN state s ON s.key=i.key AND s.user_id=?1 LEFT JOIN items pa ON pa.key=i.parent_key
 WHERE (i.show_key=?2 OR i.parent_key=?2) AND i.type IN('episode','track') ORDER BY pa.year*(i.type='track'),i.season=0,i.parent_key*(i.type='track'),i.season,i.episode`, u.ID, p.key)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var x pick
			if err := rows.Scan(&x.key, &x.guid, &x.title, &x.typ, &x.section, &x.year); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, x)
		}
		rows.Close()
	}
	return out, nil
}

func audio(t string) bool { return t == "artist" || t == "album" || t == "track" }

// onePlace checks that Plex can hold these together, and returns its server.
func (a *app) onePlace(u *user, kind string, ps []pick) (*plexClient, error) {
	if len(ps) == 0 {
		return nil, bad("Plex needs at least one title in a new list. Add one, or keep the list only in Frontarr.")
	}
	for _, p := range ps[1:] {
		switch {
		case markRE.FindString(p.key) != markRE.FindString(ps[0].key):
			return nil, bad("Plex can't mix titles from different servers. Keep this list only in Frontarr.")
		case kind == "fixed" && audio(p.typ) != audio(ps[0].typ):
			return nil, bad("Plex can't mix video and music in one playlist. Keep this list only in Frontarr.")
		case kind == "collection" && (p.typ != ps[0].typ || p.section != ps[0].section):
			return nil, bad("A Plex collection holds one kind of title from one library. Keep this one only in Frontarr.")
		}
	}
	return a.plexFor(u, ps[0].key)
}

// said explains Plex's refusal in terms of lists.
func said(err error) error {
	if errors.Is(err, errUnauthorized) {
		return httpErr{403, "Plex didn't allow that. Only a server's owner can change its collections."}
	}
	return err
}

// create asks Plex for a new list and returns its key.
func created(ctx context.Context, p *plexClient, path string, q url.Values) (string, error) {
	var r struct {
		MediaContainer container `json:"MediaContainer"`
	}
	if err := p.call(ctx, "POST", path, q, &r); err != nil {
		return "", said(err)
	}
	if len(r.MediaContainer.Metadata) == 0 || r.MediaContainer.Metadata[0].RatingKey == "" {
		return "", errors.New("Plex didn't say whether the list was made. Look in Plex before trying again")
	}
	return p.mark + r.MediaContainer.Metadata[0].RatingKey, nil
}

func listPath(kind, key string) string {
	if kind == "collection" {
		return "/library/collections/" + url.PathEscape(key)
	}
	return "/playlists/" + url.PathEscape(key)
}

func listContents(kind, key string) string {
	if kind == "collection" {
		return listPath(kind, key) + "/children"
	}
	return listPath(kind, key) + "/items"
}

func sourceOf(kind string) string {
	if kind == "collection" {
		return kind
	}
	return "plex"
}

// copyBack reads one plain list from Plex again.
func (a *app) copyBack(ctx context.Context, p *plexClient, u *user, kind, key string) (int64, error) {
	mc, err := p.get(ctx, listPath(kind, key), nil)
	if err != nil {
		return 0, err
	}
	if len(mc.Metadata) == 0 {
		return 0, errNotFound
	}
	items, err := a.copier.listItems(ctx, p, listContents(kind, key))
	if err != nil && !errors.Is(err, errNotFound) {
		return 0, err
	}
	return a.keepList(u, kind, key, mc.Metadata[0].Title, "", "", items)
}

// keepList stores a list that is now the same here and on Plex.
func (a *app) keepList(u *user, kind, key, name, filter, rules string, items []plexItem) (int64, error) {
	a.st.db.Exec(`UPDATE lists SET edited=0,hidden=0 WHERE user_id=? AND source=? AND source_key=?`, u.ID, sourceOf(kind), key)
	if err := a.copier.saveList(u, kind, key, name, filter, rules, "", items); err != nil {
		return 0, err
	}
	var id int64
	err := a.st.db.QueryRow(`SELECT id FROM lists WHERE user_id=? AND source=? AND source_key=?`, u.ID, sourceOf(kind), key).Scan(&id)
	return id, err
}

func listName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 200 {
		return "", bad("Give the list a name.")
	}
	return s, nil
}

// newList makes a plain playlist ("fixed") or collection.
func (a *app) newList(c *call) (any, error) {
	var in struct {
		Name, Kind string
		Keys       []string
		Plex       bool
		Where      string // "backtrackarr": made in BackTrackarr and copied here
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	name, err := listName(in.Name)
	if err != nil {
		return nil, err
	}
	if in.Kind != "fixed" && in.Kind != "collection" {
		return nil, bad("Choose a playlist or a collection.")
	}
	if in.Where == btSource {
		return a.btNewList(c, name, in.Keys)
	}
	ps, err := a.picks(c.u, in.Keys)
	if err != nil {
		return nil, err
	}
	if !in.Plex {
		if in.Kind == "fixed" {
			if ps, err = a.spread(c.u, ps); err != nil {
				return nil, err
			}
		}
		r, err := a.st.db.Exec(`INSERT INTO lists(user_id,name,kind,source,source_key,updated_at) VALUES(?,?,?,'own','',?)`, c.u.ID, name, in.Kind, time.Now().Unix())
		if err != nil {
			return nil, err
		}
		id, _ := r.LastInsertId()
		return map[string]int64{"id": id}, a.putItems(id, ps)
	}
	p, err := a.onePlace(c.u, in.Kind, ps)
	if err != nil {
		return nil, err
	}
	q := url.Values{"title": {name}, "smart": {"0"}, "uri": {a.itemsURI(p, in.Keys)}}
	path := "/playlists"
	if in.Kind == "collection" {
		path = "/library/collections"
		q.Set("type", plexTypes[ps[0].typ])
		q.Set("sectionId", ps[0].section)
	} else {
		q.Set("type", map[bool]string{true: "audio", false: "video"}[audio(ps[0].typ)])
	}
	key, err := created(c.r.Context(), p, path, q)
	if err != nil {
		return nil, err
	}
	id, err := a.copyBack(c.r.Context(), p, c.u, in.Kind, key)
	return map[string]int64{"id": id}, err
}

func (a *app) putItems(id int64, ps []pick) error {
	return a.st.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM list_items WHERE list_id=?`, id); err != nil {
			return err
		}
		for i, p := range ps {
			if _, err := tx.Exec(`INSERT INTO list_items VALUES(?,?,?,?,?,?,?)`, id, i, p.key, p.guid, p.title, p.year, p.typ); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`UPDATE lists SET updated_at=? WHERE id=?`, time.Now().Unix(), id)
		return err
	})
}

func (a *app) listPicks(id int64) (out []pick, err error) {
	rows, err := a.st.db.Query(`SELECT key,ifnull(guid,''),ifnull(title,''),ifnull(type,''),ifnull(year,0) FROM list_items WHERE list_id=? ORDER BY pos`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p pick
		if err := rows.Scan(&p.key, &p.guid, &p.title, &p.typ, &p.year); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// spot names one row of a list. A playlist may hold a title more than once,
// so it is the key and which of its appearances.
type spot struct {
	Key string
	Nth int
}

func (s spot) in(n int, key func(int) string) (int, error) {
	seen := 0
	for i := range n {
		if key(i) == s.Key {
			if seen == s.Nth {
				return i, nil
			}
			seen++
		}
	}
	return 0, httpErr{409, "The list has changed. Open it again."}
}

// editList adds, removes, moves, renames and deletes.
func (a *app) editList(c *call) (any, error) {
	l, err := a.oneList(c)
	if err != nil {
		return nil, err
	}
	var in struct {
		Op, Name string
		Keys     []string
		Item     spot
		Next     spot // what it goes before, or after
		After    bool
		Once     bool // add only titles not in the list yet
		Title    string
		Year     int    // drop: a title that isn't in the library, by name
		On       bool   // unwatched: the switch
		At       string // newAt: where new matches go
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if l.Source == btSource {
		return a.btEdit(c, l, in.Op, in.Keys, in.Item, in.Title, in.Year)
	}
	if l.Kind == "watchlist" {
		return nil, bad("The watchlist is changed in Plex.")
	}
	if in.Op == "played" { // music, which plays without asking the server
		a.played(c.u, l.ID, in.Item.Key)
		return map[string]bool{"ok": true}, nil
	}
	if in.Op == "startover" {
		return map[string]bool{"ok": true}, a.startOver(c.u, l.ID)
	}
	if len(l.Rules) > 0 && (in.Op == "mirror" || in.Op == "remake") {
		return a.mirrorEdit(c, l, in.Op, in.On)
	}
	if len(l.Rules) > 0 && slices.Contains([]string{"move", "out", "back", "unwatched", "newAt"}, in.Op) {
		r, err := a.smartEdit(c, l, in.Op, in.Item, in.Next, in.After, in.On, in.At)
		if err == nil {
			a.mirrorSoon(c.u, l.ID)
		}
		return r, err
	}
	ctx := c.r.Context()
	smartList := len(l.Rules) > 0 || l.Plex != ""
	if smartList && (in.Op == "add" || in.Op == "remove" || in.Op == "move") {
		return nil, bad("This list fills itself. Change its rules instead.")
	}
	onPlex := l.Source != "own" && !l.Edited
	var p *plexClient
	if onPlex || in.Op == "delete" && l.Source != "own" {
		if p, err = a.plexFor(c.u, l.Key); err != nil {
			return nil, err
		}
	}
	path := listPath(l.Kind, l.Key)
	switch in.Op {
	case "rename":
		name, err := listName(in.Name)
		if err != nil {
			return nil, err
		}
		if onPlex {
			if err := a.renameOnPlex(ctx, p, l, name); err != nil {
				return nil, err
			}
		}
		_, err = a.st.db.Exec(`UPDATE lists SET name=? WHERE id=?`, name, l.ID)
		a.mirrorSoon(c.u, l.ID)
		return map[string]int64{"id": l.ID}, err
	case "delete":
		if l.Source != "own" {
			if err := p.call(ctx, "DELETE", path, nil, nil); err != nil && !errors.Is(err, errNotFound) {
				return nil, said(err)
			}
		}
		return map[string]int64{"id": l.ID}, a.st.tx(func(tx *sql.Tx) error {
			if _, err := tx.Exec(`DELETE FROM list_items WHERE list_id=?`, l.ID); err != nil {
				return err
			}
			_, err := tx.Exec(`DELETE FROM lists WHERE id=?`, l.ID)
			return err
		})
	case "add":
		ps, err := a.picks(c.u, in.Keys)
		if err != nil {
			return nil, err
		}
		if len(ps) == 0 {
			return nil, bad("Choose something to add.")
		}
		if onPlex {
			from, err := a.onePlace(c.u, l.Kind, ps)
			if err != nil {
				return nil, err
			}
			if from.mark != p.mark {
				return nil, bad("That title is on another server, so Plex can't add it to this list.")
			}
		}
		// What is in the list now, by key.
		var have []pick
		if !onPlex {
			if have, err = a.listPicks(l.ID); err != nil {
				return nil, err
			}
		} else if in.Once {
			items, err := a.copier.listItems(ctx, p, listContents(l.Kind, l.Key))
			if err != nil && !errors.Is(err, errNotFound) {
				return nil, err
			}
			for _, it := range items {
				have = append(have, pick{key: it.RatingKey})
			}
		}
		there := map[string]bool{}
		for _, h := range have {
			there[h.key] = true
		}
		// A collection holds each title once; with Once, so does a playlist.
		skip := in.Once || l.Kind == "collection"
		var add []pick
		added, already := 0, 0
		for _, x := range ps {
			parts := []pick{x}
			if l.Kind == "fixed" && (!onPlex || in.Once) {
				if parts, err = a.spread(c.u, parts); err != nil {
					return nil, err
				}
				if len(parts) == 0 {
					parts = []pick{x}
				}
			}
			n := 0
			for _, y := range parts {
				if skip && there[y.key] {
					continue
				}
				if skip {
					there[y.key] = true
				}
				add = append(add, y)
				n++
			}
			if n > 0 {
				added++
			} else {
				already++
			}
		}
		res := map[string]int64{"id": l.ID, "added": int64(added), "already": int64(already)}
		if len(add) == 0 {
			return res, nil
		}
		if !onPlex {
			return res, a.putItems(l.ID, append(have, add...))
		}
		keys := in.Keys
		if in.Once || l.Kind == "collection" {
			keys = nil
			for _, y := range add {
				keys = append(keys, y.key)
			}
		}
		if err := p.call(ctx, "PUT", path+"/items", url.Values{"uri": {a.itemsURI(p, keys)}}, nil); err != nil {
			return nil, said(err)
		}
		_, err = a.copyBack(ctx, p, c.u, l.Kind, l.Key)
		return res, tookIt(ctx, err)
	case "remove", "move":
		if !onPlex {
			have, err := a.listPicks(l.ID)
			if err != nil {
				return nil, err
			}
			key := func(i int) string { return have[i].key }
			at, err := in.Item.in(len(have), key)
			if err != nil {
				return nil, err
			}
			to := 0
			if in.Op == "move" {
				if to, err = in.Next.in(len(have), key); err != nil {
					return nil, err
				}
			}
			x := have[at]
			have = slices.Delete(have, at, at+1)
			if in.Op == "move" {
				if to > at {
					to--
				}
				if in.After {
					to++
				}
				have = slices.Insert(have, to, x)
			}
			return map[string]int64{"id": l.ID}, a.putItems(l.ID, have)
		}
		items, err := a.copier.listItems(ctx, p, listContents(l.Kind, l.Key))
		if err != nil {
			return nil, err
		}
		key := func(i int) string { return items[i].RatingKey }
		// In a playlist each row has its own number; in a collection the
		// title's own key is used.
		row := func(i int) string {
			if l.Kind == "collection" {
				return items[i].RatingKey
			}
			return strconv.FormatInt(int64(items[i].RowID), 10)
		}
		at, err := in.Item.in(len(items), key)
		if err != nil {
			return nil, err
		}
		one := path + "/items/" + url.PathEscape(row(at))
		if in.Op == "remove" {
			err = p.call(ctx, "DELETE", one, nil, nil)
		} else {
			to, err2 := in.Next.in(len(items), key)
			if err2 != nil {
				return nil, err2
			}
			if !in.After {
				to--
				if to == at {
					to--
				}
			}
			q := url.Values{}
			if to >= 0 {
				q.Set("after", row(to))
			}
			if l.Kind == "collection" {
				// Plex only keeps a hand-made order when asked to.
				if err := p.call(ctx, "PUT", "/library/metadata/"+url.PathEscape(l.Key)+"/prefs", url.Values{"collectionSort": {"2"}}, nil); err != nil {
					return nil, said(err)
				}
			}
			err = p.call(ctx, "PUT", one+"/move", q, nil)
		}
		if err != nil {
			return nil, said(err)
		}
	default:
		return nil, bad("Frontarr doesn't know how to do that to a list.")
	}
	id, err := a.copyBack(ctx, p, c.u, l.Kind, l.Key)
	return map[string]int64{"id": id}, tookIt(ctx, err)
}

func (a *app) renameOnPlex(ctx context.Context, p *plexClient, l *list, name string) error {
	if l.Kind != "collection" {
		return said(p.call(ctx, "PUT", listPath(l.Kind, l.Key), url.Values{"title": {name}}, nil))
	}
	it, err := p.item(ctx, l.Key)
	if err != nil {
		return err
	}
	return said(p.call(ctx, "PUT", "/library/sections/"+strconv.Itoa(int(it.SectionID))+"/all", url.Values{"type": {"18"}, "id": {l.Key}, "title.value": {name}, "title.locked": {"1"}}, nil))
}

// saveSmart keeps a list's rules, here or on Plex too. On Plex it is only
// saved when Plex finds exactly the same titles with the translated rules.
func (a *app) saveSmart(c *call) (any, error) {
	var in struct {
		ID    int64
		Name  string
		Kind  string
		Plex  bool
		Rules smart
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	name, err := listName(in.Name)
	if err != nil {
		return nil, err
	}
	if in.Kind == "" {
		in.Kind = "smart"
	}
	if in.Kind != "smart" && in.Kind != "collection" {
		return nil, bad("Choose a playlist or a collection.")
	}
	if err := checkSmart(&in.Rules); err != nil {
		return nil, err
	}
	var old *list
	if in.ID != 0 {
		ls, err := a.st.userLists(c.u.ID, "id=?", in.ID)
		if err != nil {
			return nil, err
		}
		if len(ls) == 0 || len(ls[0].Rules) == 0 {
			return nil, httpErr{404, "That list doesn't exist."}
		}
		old, in.Kind = ls[0], ls[0].Kind
	}
	b, _ := json.Marshal(in.Rules)
	now := time.Now().Unix()
	if !in.Plex {
		if old != nil {
			// Changing a list copied from Plex only here makes it yours:
			// copies stop changing it.
			_, err := a.st.db.Exec(`UPDATE lists SET name=?,rules=?,edited=source<>'own',note='',updated_at=? WHERE id=?`, name, string(b), now, old.ID)
			a.mirrorSoon(c.u, old.ID)
			return map[string]int64{"id": old.ID}, err
		}
		r, err := a.st.db.Exec(`INSERT INTO lists(user_id,name,kind,source,source_key,rules,updated_at) VALUES(?,?,?,'own','',?,?)`, c.u.ID, name, in.Kind, string(b), now)
		if err != nil {
			return nil, err
		}
		id, _ := r.LastInsertId()
		a.mirrorSoon(c.u, id)
		return map[string]int64{"id": id}, nil
	}
	ctx := c.r.Context()
	p, section, filter, items, err := a.toPlex(ctx, c.u, in.Kind, &in.Rules)
	if err != nil {
		return nil, httpErr{409, "Plex can't hold these rules: " + err.Error() + ". Change them, or save the list only in Frontarr."}
	}
	content := "server://" + a.machine(p) + plexLibrary + p.strip(filter)
	if old != nil && old.Source != "own" {
		if markRE.FindString(old.Key) != p.mark {
			return nil, bad("This list is on another server than its new library.")
		}
		if err := p.call(ctx, "PUT", listPath(in.Kind, old.Key)+"/items", url.Values{"uri": {content}}, nil); err != nil {
			return nil, said(err)
		}
		if name != old.Name {
			if err := a.renameOnPlex(ctx, p, old, name); err != nil {
				return nil, err
			}
		}
		id, err := a.keepList(c.u, in.Kind, old.Key, name, content, string(b), items)
		return map[string]int64{"id": id}, err
	}
	q := url.Values{"title": {name}, "smart": {"1"}, "uri": {content}}
	path := "/playlists"
	if in.Kind == "collection" {
		path = "/library/collections"
		q.Set("type", plexTypes[in.Rules.Type])
		q.Set("sectionId", section)
	} else {
		q.Set("type", map[bool]string{true: "audio", false: "video"}[audio(in.Rules.Type)])
	}
	key, err := created(ctx, p, path, q)
	if err != nil {
		return nil, err
	}
	id, err := a.keepList(c.u, in.Kind, key, name, content, string(b), items)
	if err == nil && old != nil {
		_, err = a.st.db.Exec(`DELETE FROM lists WHERE id=?`, old.ID) // it lives on Plex now
	}
	return map[string]int64{"id": id}, err
}

// toPlex writes rules as a Plex filter and proves that Plex finds the same
// titles. The reason it can't is written to follow a colon.
func (a *app) toPlex(ctx context.Context, u *user, kind string, sm *smart) (p *plexClient, section, filter string, items []plexItem, err error) {
	fail := func(f string, v ...any) (*plexClient, string, string, []plexItem, error) {
		return nil, "", "", nil, fmt.Errorf(f, v...)
	}
	if kind == "smart" && !slices.Contains([]string{"movie", "episode", "track"}, sm.Type) {
		return fail("a Plex playlist holds movies, episodes or tracks")
	}
	if plexTypes[sm.Type] == "" {
		return fail("it has to show one kind of title")
	}
	var secs []map[string]string
	json.Unmarshal([]byte(a.st.kv(fmt.Sprintf("sections:%d", u.ID))), &secs)
	rules, want := sm.Rules, ""
	if sm.Match != "any" || len(rules) == 1 {
		rules = nil
		for _, r := range sm.Rules {
			if r.Field == "library" && r.Op == "is" && want == "" {
				want = r.Value
			} else {
				rules = append(rules, r)
			}
		}
	}
	secType := map[string]string{"movie": "movie", "show": "show", "season": "show", "episode": "show"}[sm.Type]
	if secType == "" {
		secType = "artist"
	}
	for _, s := range secs {
		if s["type"] != secType || (want != "" && !strings.EqualFold(s["title"], want)) {
			continue
		}
		if section != "" {
			return fail("Plex looks in one library, so add a rule that says which library")
		}
		section = s["id"]
	}
	if section == "" {
		return fail("there's no library for it")
	}
	if p, err = a.plexFor(u, section); err != nil {
		return fail("its server isn't connected")
	}
	prefix := ""
	if secType != "movie" {
		prefix = sm.Type + "."
	}
	w := plexWriter{ctx: ctx, p: p, section: section, typ: sm.Type, prefix: prefix}
	parts := []string{"type=" + plexTypes[sm.Type]}
	s, err := plexOrder(sm)
	if err != nil {
		return fail("%w", err)
	}
	parts = append(parts, "sort="+url.QueryEscape(s))
	if sm.Limit > 0 {
		parts = append(parts, "limit="+strconv.Itoa(sm.Limit))
	}
	body, err := w.group(sm.Match, rules)
	if err != nil {
		return fail("%w", err)
	}
	if body != "" {
		parts = append(parts, body)
	}
	filter = "/library/sections/" + p.strip(section) + "/all?" + strings.Join(parts, "&")
	if items, err = plexLive(ctx, p, filter); err != nil {
		return fail("Plex didn't accept them (%w)", err)
	}
	if err = a.copier.sameAs(u, sm, items); err != nil {
		return fail("%s", strings.Replace(err.Error(), "the translated rules", "Frontarr", 1))
	}
	return p, p.strip(section), filter, items, nil
}

type plexWriter struct {
	ctx         context.Context
	p           *plexClient
	section     string
	typ, prefix string
}

func (w *plexWriter) group(match string, rules []rule) (string, error) {
	var parts []string
	for _, r := range rules {
		var s string
		var err error
		if r.Match != "" || len(r.Rules) > 0 {
			if s, err = w.group(r.Match, r.Rules); err == nil {
				s = "push=1&" + s + "&pop=1"
			}
		} else {
			s, err = w.one(r)
		}
		if err != nil {
			return "", err
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, map[bool]string{true: "&or=1&", false: "&and=1&"}[match == "any"]), nil
}

// plexNames is plexRules the other way round.
var plexNames = func() map[string]string {
	out := map[string]string{}
	for k, v := range plexRules {
		if k != "unwatchedLeaves" {
			out[v] = k
		}
	}
	return out
}()

func (w *plexWriter) one(r rule) (string, error) {
	name, ok := plexNames[r.Field]
	if !ok {
		return "", fmt.Errorf("it has no %q filter", r.Field)
	}
	prefix, typ := w.prefix, w.typ
	if r.Scope != "" {
		prefix, typ = r.Scope+".", r.Scope
	}
	if typ == "show" && r.Field == "watched" {
		name = "unwatchedLeaves"
	}
	say := func(op, v string) (string, error) {
		return url.QueryEscape(prefix+name+op) + "=" + url.QueryEscape(v), nil
	}
	no := fmt.Errorf("it can't compare %q with %q", r.Field, r.Op)
	v := strings.TrimSpace(r.Value)
	switch smartFields[r.Field].kind {
	case "yesno":
		yes := v == "yes"
		if r.Field == "watched" {
			yes = !yes
		}
		return say("", map[bool]string{true: "1", false: "0"}[yes])
	case "number":
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return "", err
		}
		step := 1.0 // the smallest difference, so "at least 5" is "more than 4"
		if u, ok := plexUnits[r.Field]; ok {
			n *= u
		} else if r.Field == "rating" || r.Field == "audienceRating" || r.Field == "myRating" {
			step = .01
		}
		num := func(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }
		switch r.Op {
		case "at least":
			return say(">>", num(n-step))
		case "more than":
			return say(">>", num(n))
		case "at most":
			return say("<<", num(n+step))
		case "less than":
			return say("<<", num(n))
		case "is":
			return say("", num(n))
		case "is not":
			return say("!", num(n))
		}
	case "date":
		if strings.HasSuffix(r.Op, "in the last") {
			m := agoRE.FindStringSubmatch(strings.ToLower(v))
			if m == nil {
				return "", no
			}
			unit := "d"
			if m[2] != "" {
				unit = m[2][:1]
			}
			if unit == "m" {
				unit = "mon"
			}
			return say(map[bool]string{true: "<<", false: ">>"}[strings.HasPrefix(r.Op, "not")], "-"+m[1]+unit)
		}
		return say(map[string]string{"after": ">>", "before": "<<"}[r.Op], v)
	case "text":
		op, ok := map[string]string{"contains": "", "not contains": "!", "is": "=", "is not": "!=", "starts with": "<"}[r.Op]
		if !ok {
			return "", no
		}
		return say(op, v)
	default:
		op, ok := map[string]string{"is": "", "is not": "!"}[r.Op]
		if !ok {
			return "", no
		}
		mc, err := w.p.get(w.ctx, "/library/sections/"+url.PathEscape(w.section)+"/"+url.PathEscape(name), url.Values{"type": {plexTypes[typ]}})
		if err != nil {
			return "", fmt.Errorf("its list of %s couldn't be read", name)
		}
		for _, d := range mc.Directory {
			k := d.Key[strings.LastIndex(d.Key, "/")+1:]
			if strings.EqualFold(d.Title, v) || strings.EqualFold(k, v) {
				if u, err := url.PathUnescape(k); err == nil {
					k = u
				}
				return say(op, k)
			}
		}
		return "", fmt.Errorf("it doesn't know the %s %q", name, v)
	}
	return "", no
}

func plexOrder(sm *smart) (string, error) {
	var out []string
	for _, x := range []struct {
		by   string
		desc bool
	}{{sm.Sort, sm.Desc}, {sm.Then, sm.ThenDesc}} {
		if x.by == "" {
			continue
		}
		name := ""
		for k, v := range plexSorts {
			if v == x.by {
				name = k
			}
		}
		if x.by == "show" {
			name = map[bool]string{true: "artist.titleSort,album.titleSort,album.index", false: "show.titleSort,season.index:nullsLast,episode.index:nullsLast"}[audio(sm.Type)]
		}
		if name == "" {
			return "", fmt.Errorf("it can't sort by %q", x.by)
		}
		if x.desc {
			first, rest, more := strings.Cut(name, ",")
			if name = first + ":desc"; more {
				name += "," + rest
			}
		}
		out = append(out, name)
	}
	if len(out) == 0 {
		return "titleSort", nil
	}
	return strings.Join(out, ","), nil
}
