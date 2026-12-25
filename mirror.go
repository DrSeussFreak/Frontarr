package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Keeping a smart playlist on Plex. Plex can't hold films and TV together,
// an own order, or "Only unwatched", so Frontarr keeps the playlist and an
// ordinary Plex playlist with the same titles in the same order (the user
// agreed to this on December 12; one switch per playlist turns it off).
//
// Frontarr only ever touches a Plex playlist it made itself: its key is
// remembered here, and nothing is ever looked up by name. Changes made in
// Plex are put back, and Frontarr says so. A copy deleted in Plex isn't made
// again until the person says so.

const mirrorTable = `
CREATE TABLE IF NOT EXISTS list_mirror(list_id INTEGER PRIMARY KEY, plex_key TEXT DEFAULT '', keys TEXT DEFAULT '', title TEXT DEFAULT '', at INT DEFAULT 0, checked INT DEFAULT 0, off INT DEFAULT 0, state TEXT DEFAULT '', note TEXT DEFAULT '');`

const mirrorSummary = "Managed by Frontarr. Changes made in Plex are replaced. Edit it in Frontarr."

// mirrorEvery is how often mirrored playlists are looked at; Plex itself is
// asked at most every mirrorCheck unless the titles changed.
var mirrorEvery, mirrorCheck = time.Minute, 10 * time.Minute

var mirrorMu sync.Mutex // one change to Plex playlists at a time

type mirror struct {
	PlexKey string
	Keys    string
	Title   string
	At      int64
	Checked int64
	Off     bool
	State   string // "", or "gone": deleted in Plex, waiting for an answer
	Note    string
}

func (s *store) mirrorOf(id int64) mirror {
	var m mirror
	s.db.QueryRow(`SELECT plex_key,keys,title,at,checked,off,state,note FROM list_mirror WHERE list_id=?`, id).Scan(&m.PlexKey, &m.Keys, &m.Title, &m.At, &m.Checked, &m.Off, &m.State, &m.Note)
	return m
}

func (s *store) keepMirror(id int64, m mirror) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO list_mirror(list_id,plex_key,keys,title,at,checked,off,state,note) VALUES(?,?,?,?,?,?,?,?,?)`, id, m.PlexKey, m.Keys, m.Title, m.At, m.Checked, m.Off, m.State, m.Note)
	return err
}

// mirrored is true for the playlists Plex can't hold as they are: made in
// Frontarr, for video, and mixing kinds or keeping an order or switches.
func (s *store) mirrored(l *list) bool {
	if l.Source != "own" || l.Kind != "smart" || len(l.Rules) == 0 {
		return false
	}
	var sm smart
	if json.Unmarshal(l.Rules, &sm) != nil || audio(sm.Type) {
		return false
	}
	return sm.Type == "mixed" || s.ownWay(l, &sm)
}

// plexTitle marks the copy as Frontarr's.
func plexTitle(name string) string { return name + " (Frontarr)" }

// mirrorKeys is what the Plex copy holds: what Play all plays, from one server.
func (a *app) mirrorKeys(u *user, l *list) ([]string, error) {
	items, err := a.listSeen(u, l)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, x := range items {
		if x.typ != "track" && (len(keys) == 0 || markRE.FindString(x.key) == markRE.FindString(keys[0])) {
			keys = append(keys, x.key)
		}
	}
	return keys, nil
}

// syncMirror makes the Plex copy match the list, changing only what differs.
func (a *app) syncMirror(ctx context.Context, u *user, l *list, force bool) error {
	mirrorMu.Lock()
	defer mirrorMu.Unlock()
	m := a.st.mirrorOf(l.ID)
	if m.Off || m.State == "gone" || !a.st.mirrored(l) {
		return nil
	}
	keys, err := a.mirrorKeys(u, l)
	if err != nil {
		return err
	}
	title, now := plexTitle(l.Name), time.Now().Unix()
	joined := strings.Join(keys, ",")
	if !force && m.PlexKey != "" && joined == m.Keys && title == m.Title && now-m.Checked < int64(mirrorCheck/time.Second) {
		return nil
	}
	if len(keys) == 0 && m.PlexKey == "" {
		m.Note = "It goes on Plex once it has a title in it."
		return a.st.keepMirror(l.ID, m)
	}
	var p *plexClient
	if m.PlexKey != "" {
		p, err = a.plexFor(u, m.PlexKey)
	} else {
		p, err = a.plexFor(u, keys[0])
	}
	if err != nil {
		return err
	}
	m.Checked = now
	if m.PlexKey == "" {
		first := keys[:min(len(keys), 200)]
		key, err := created(ctx, p, "/playlists", url.Values{"title": {title}, "smart": {"0"}, "type": {"video"}, "uri": {a.itemsURI(p, first)}})
		if err != nil {
			m.Note = "Plex didn't take it: " + err.Error()
			a.st.keepMirror(l.ID, m)
			return err
		}
		m.PlexKey = key
		for i := len(first); i < len(keys); i += 200 {
			if err := p.call(ctx, "PUT", "/playlists/"+url.PathEscape(key)+"/items", url.Values{"uri": {a.itemsURI(p, keys[i:min(len(keys), i+200)])}}, nil); err != nil {
				return err
			}
		}
		p.call(ctx, "PUT", "/playlists/"+url.PathEscape(key), url.Values{"title": {title}, "summary": {mirrorSummary}}, nil)
		m.Keys, m.Title, m.At, m.Note = joined, title, now, ""
		return a.st.keepMirror(l.ID, m)
	}
	path := "/playlists/" + url.PathEscape(m.PlexKey)
	mc, err := p.get(ctx, path, nil)
	if errors.Is(err, errNotFound) || err == nil && len(mc.Metadata) == 0 {
		m.State, m.Note = "gone", "The copy on Plex was deleted in Plex."
		return a.st.keepMirror(l.ID, m)
	}
	if err != nil {
		return err
	}
	read := func() ([]string, []string, error) {
		items, err := a.copier.listItems(ctx, p, path+"/items")
		if err != nil && !errors.Is(err, errNotFound) {
			return nil, nil, err
		}
		var ks, rows []string
		for _, it := range items {
			ks, rows = append(ks, p.mark+it.RatingKey), append(rows, strconv.FormatInt(int64(it.RowID), 10))
		}
		return ks, rows, nil
	}
	cur, rows, err := read()
	if err != nil {
		return err
	}
	inPlex := strings.Join(cur, ",") != m.Keys || mc.Metadata[0].Title != m.Title
	if slices.Equal(cur, keys) && mc.Metadata[0].Title == title {
		m.Keys, m.Title = joined, title
		return a.st.keepMirror(l.ID, m)
	}
	// Out: what shouldn't be there, last first so places don't shift.
	want := map[string]int{}
	for _, k := range keys {
		want[k]++
	}
	var gone []int
	for i, k := range cur {
		if want[k] > 0 {
			want[k]--
		} else {
			gone = append(gone, i)
		}
	}
	for _, i := range slices.Backward(gone) {
		if err := p.call(ctx, "DELETE", path+"/items/"+rows[i], nil, nil); err != nil {
			return err
		}
	}
	// In: what's missing.
	var add []string
	for _, k := range keys {
		if want[k] > 0 {
			add = append(add, k)
			want[k]--
		}
	}
	for i := 0; i < len(add); i += 200 {
		if err := p.call(ctx, "PUT", path+"/items", url.Values{"uri": {a.itemsURI(p, add[i:min(len(add), i+200)])}}, nil); err != nil {
			return err
		}
	}
	// Order: each title after the one before it, where it isn't already.
	if len(gone)+len(add) > 0 {
		if cur, rows, err = read(); err != nil {
			return err
		}
	}
	for i, k := range keys {
		if i < len(cur) && cur[i] == k {
			continue
		}
		j := slices.Index(cur, k)
		if j < 0 {
			continue
		}
		q := url.Values{}
		if i > 0 {
			q.Set("after", rows[i-1])
		}
		if err := p.call(ctx, "PUT", path+"/items/"+rows[j]+"/move", q, nil); err != nil {
			return err
		}
		if cur, rows, err = read(); err != nil {
			return err
		}
	}
	if mc.Metadata[0].Title != title {
		if err := p.call(ctx, "PUT", path, url.Values{"title": {title}, "summary": {mirrorSummary}}, nil); err != nil {
			return err
		}
	}
	m.Keys, m.Title, m.At, m.Note = joined, title, now, ""
	if inPlex {
		m.Note = "It was changed in Plex, so Frontarr put it back " + time.Now().Format("January 2 at 15:04") + "."
	}
	return a.st.keepMirror(l.ID, m)
}

// mirrorSoon brings the Plex copy up to date in the background.
func (a *app) mirrorSoon(u *user, id int64) {
	run := func(f func()) { go f() }
	if mirrorInline {
		run = func(f func()) { f() }
	}
	run(func() {
		ls, err := a.st.userLists(u.ID, "id=?", id)
		if err != nil || len(ls) == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := a.syncMirror(ctx, u, ls[0], true); err != nil {
			log.Printf("keeping %q on Plex: %v", ls[0].Name, err)
		}
	})
}

// mirrorInline makes mirrorSoon wait, for tests.
var mirrorInline bool

// mirrorOften keeps every copy up to date, so watching in any app counts.
func (a *app) mirrorOften() {
	for {
		time.Sleep(mirrorEvery)
		us, err := a.st.users()
		if err != nil {
			ran("mirror", err)
			continue
		}
		var first error
		for _, u := range us {
			ls, err := a.st.userLists(u.ID, "source='own' AND kind='smart' AND rules<>''")
			if err != nil {
				continue
			}
			for _, l := range ls {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				if err := a.syncMirror(ctx, u, l, false); err != nil {
					log.Printf("keeping %q on Plex: %v", l.Name, err)
					if first == nil {
						first = errors.New("“" + l.Name + "” wasn't updated: " + err.Error())
					}
				}
				cancel()
			}
		}
		ran("mirror", first)
	}
}

// dropMirror deletes Frontarr's own copy from Plex.
func (a *app) dropMirror(ctx context.Context, u *user, id int64) error {
	mirrorMu.Lock()
	defer mirrorMu.Unlock()
	m := a.st.mirrorOf(id)
	if m.PlexKey != "" && m.State != "gone" {
		p, err := a.plexFor(u, m.PlexKey)
		if err != nil {
			return err
		}
		if err := p.call(ctx, "DELETE", "/playlists/"+url.PathEscape(m.PlexKey), nil, nil); err != nil && !errors.Is(err, errNotFound) {
			return said(err)
		}
	}
	m.PlexKey, m.Keys, m.Title, m.State, m.Note = "", "", "", "", ""
	return a.st.keepMirror(id, m)
}

// mirrorEdit answers the switch, and the question after a delete in Plex.
func (a *app) mirrorEdit(c *call, l *list, op string, on bool) (any, error) {
	m := a.st.mirrorOf(l.ID)
	switch op {
	case "mirror":
		if !on {
			if err := a.dropMirror(c.r.Context(), c.u, l.ID); err != nil {
				return nil, err
			}
			m = a.st.mirrorOf(l.ID)
		}
		m.Off, m.State = !on, ""
	case "remake": // deleted in Plex: make it again
		m.PlexKey, m.Keys, m.Title, m.State, m.Note = "", "", "", "", ""
	}
	if err := a.st.keepMirror(l.ID, m); err != nil {
		return nil, err
	}
	if !m.Off {
		if err := a.syncMirror(c.r.Context(), c.u, l, true); err != nil {
			return nil, err
		}
	}
	return map[string]bool{"ok": true}, nil
}

// mirrorInfo is what the list page says about the Plex copy.
func (a *app) mirrorInfo(l *list) map[string]any {
	if !a.st.mirrored(l) {
		return nil
	}
	m := a.st.mirrorOf(l.ID)
	return map[string]any{"on": !m.Off, "made": m.PlexKey != "", "at": m.At, "gone": m.State == "gone", "note": m.Note}
}

// isMirror tells the copy from Plex not to bring Frontarr's own copies back.
func (s *store) isMirror(key string) bool {
	var n int
	s.db.QueryRow(`SELECT count(*) FROM list_mirror WHERE plex_key=?`, key).Scan(&n)
	return n > 0
}
