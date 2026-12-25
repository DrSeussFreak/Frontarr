package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Continue watching and Continue listening.
//
// Somebody can take a title off them. It stays off until it's played again,
// then comes back as normal. Plex has its own "Remove from Continue Watching",
// which Frontarr asks for too, so Plex's other apps agree; Frontarr also keeps
// its own note per person, for shared servers, for books (which Plex doesn't
// keep in its row) and for when Plex is out of reach.
//
// Music never goes into either row: only the Audiobooks library is carried
// on with. Plex calls music and books both "artist", so the library decides.

// continueHidden: key -> when it was taken off, and whether Plex took it off too.
type hiddenNote struct {
	at   int64
	plex bool
}

func (a *app) continueHidden(u *user) map[string]hiddenNote {
	out := map[string]hiddenNote{}
	rows, err := a.st.db.Query(`SELECT key,at,plex FROM continue_hidden WHERE user_id=?`, u.ID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var h hiddenNote
		if rows.Scan(&k, &h.at, &h.plex) == nil {
			out[k] = h
		}
	}
	return out
}

// libraryKinds gives the person's music and audiobook libraries.
func (a *app) libraryKinds(u *user) (music, books []string) {
	music, books = []string{}, []string{}
	for _, s := range a.sections(u) {
		switch s["kind"] {
		case "artist":
			music = append(music, s["id"])
		case "audiobook":
			books = append(books, s["id"])
		}
	}
	return
}

// notHidden is added to a query of state s and items i: what was taken off
// stays off until it's been played since.
const notHidden = ` AND NOT EXISTS(SELECT 1 FROM continue_hidden h WHERE h.user_id=s.user_id AND h.key=i.key AND h.at>=ifnull(s.last_viewed,0))`

// plexRow is Plex's Continue watching for one person, as it answered last.
// Plex can take seconds over it, so no page waits: it shows the last answer,
// with what happened since, while the next one is fetched. If that one is
// different, the pages that are open are told (live.go) and ask again.
type plexRow struct {
	mu    sync.Mutex
	at    int64 // when Plex was asked for what's in keys; 0: never answered
	keys  []plexRowItem
	busy  chan struct{} // closed when the answer being waited for is in
	err   error         // of the latest try
	marks int           // moves when the person marks something (continueMarked)
	file  sync.Mutex    // held while the row is written down
}

type plexRowItem struct {
	Key    string
	Viewed int64
	Sec    string
}

const (
	plexRowFirst = 2 * time.Second  // how long Home waits when Plex never answered yet, or for a refresh
	plexRowOld   = 24 * 60 * 60     // with Plex away, an answer older than this isn't used
	plexRowEvery = 10 * time.Minute // asked this often with nobody looking, so the answer kept is never an old one
)

// rowOf is what is kept of Plex's row for one person. After a restart, Plex's
// last answer is read back.
func (a *app) rowOf(u *user) *plexRow {
	v, ok := a.continues.Load(u.ID)
	if !ok {
		r := &plexRow{}
		var kept struct {
			At   int64
			Keys []plexRowItem
		}
		if json.Unmarshal([]byte(a.st.kv(fmt.Sprintf("continue:%d", u.ID))), &kept) == nil {
			r.at, r.keys = kept.At, kept.Keys
		}
		v, _ = a.continues.LoadOrStore(u.ID, r)
	}
	return v.(*plexRow)
}

// ask starts asking Plex, unless that's going on already. r is locked.
func (r *plexRow) ask(a *app, u *user) {
	if r.busy == nil {
		r.busy = make(chan struct{})
		a.saving.Add(1)
		go a.askContinue(u, r, r.busy)
	}
}

// keep writes the row down for after a restart, on its own time: the database
// can be busy with a copy, and no page waits for that.
func (r *plexRow) keep(a *app, u *user) {
	a.saving.Add(1)
	go func() {
		defer a.saving.Done()
		r.file.Lock() // the newest is written last
		defer r.file.Unlock()
		r.mu.Lock()
		b, err := json.Marshal(map[string]any{"At": r.at, "Keys": r.keys})
		r.mu.Unlock()
		if err == nil {
			a.st.setKV(fmt.Sprintf("continue:%d", u.ID), string(b))
		}
	}()
}

// plexContinue gives Plex's row and when it was asked for. ok is false when
// there's nothing usable, and the copy answers.
// patient: somebody asked to refresh, so the new answer is waited for.
func (a *app) plexContinue(ctx context.Context, u *user, patient bool) (keys []plexRowItem, at int64, ok bool) {
	r := a.rowOf(u)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ask(a, u)
	if patient || r.at == 0 && r.err == nil {
		busy := r.busy
		r.mu.Unlock()
		t := time.NewTimer(plexRowFirst)
		select {
		case <-busy:
		case <-t.C:
		case <-ctx.Done():
		}
		t.Stop()
		r.mu.Lock()
	}
	if r.at == 0 || r.err != nil && time.Now().Unix()-r.at >= plexRowOld {
		return nil, 0, false
	}
	return r.keys, r.at, true
}

func (a *app) askContinue(u *user, r *plexRow, done chan struct{}) {
	defer a.saving.Done()
	for {
		r.mu.Lock()
		marks := r.marks
		r.mu.Unlock()
		at := time.Now().Unix()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		mc, err := a.plex(u).get(ctx, "/hubs/continueWatching/items", nil)
		cancel()
		r.mu.Lock()
		if err == nil && r.marks != marks {
			r.mu.Unlock() // asked before the person marked something: ask again
			continue
		}
		moved := false
		if err == nil {
			keys := []plexRowItem{}
			for _, it := range mc.Metadata {
				keys = append(keys, plexRowItem{it.RatingKey, int64(it.LastViewedAt), strconv.Itoa(int(it.SectionID))})
			}
			moved = r.at > 0 && !slices.EqualFunc(keys, r.keys, func(x, y plexRowItem) bool { return x.Key == y.Key })
			r.at, r.keys = at, keys
			r.keep(a, u)
		}
		r.err, r.busy = err, nil
		close(done)
		r.mu.Unlock()
		if moved {
			a.say(notice{What: "state"}, func(id int64) bool { return id == u.ID })
		}
		return
	}
}

// continueMarked is called when the person marked a title watched or
// unwatched here. Plex's last answer is from before that: what it says of the
// title, and which episode of that series comes next, no longer holds. That
// is taken out, and Plex is asked again.
func (a *app) continueMarked(u *user, key string) {
	about, err := a.st.keys(`SELECT ?1 UNION SELECT show_key FROM items WHERE key=?1 AND show_key<>''`, key)
	if err != nil {
		about = []string{key}
	}
	r := a.rowOf(u)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.marks++
	before := len(r.keys)
	r.keys = slices.DeleteFunc(slices.Clone(r.keys), func(it plexRowItem) bool {
		if it.Key == key {
			return true
		}
		var parent, show string
		var offset int64
		a.st.db.QueryRow(`SELECT ifnull(i.parent_key,''),ifnull(i.show_key,''),ifnull(s.offset,0) FROM items i LEFT JOIN state s ON s.key=i.key AND s.user_id=? WHERE i.key=?`, u.ID, it.Key).Scan(&parent, &show, &offset)
		return parent == key || show == key || offset == 0 && show != "" && slices.Contains(about, show)
	})
	if len(r.keys) != before {
		r.keep(a, u)
	}
	r.ask(a, u)
}

// continueOften keeps everyone's row ready, so the first look of the day
// doesn't show yesterday's.
func (a *app) continueOften() {
	for time.Sleep(15 * time.Second); ; time.Sleep(plexRowEvery) {
		us, err := a.st.users()
		if err != nil {
			continue
		}
		for _, u := range us {
			if u.CopiedAt == 0 {
				continue
			}
			a.hiddenFor(u) // ready before they come, too
			r := a.rowOf(u)
			r.mu.Lock()
			r.ask(a, u)
			busy := r.busy
			r.mu.Unlock()
			<-busy // one person at a time
		}
	}
}

// continueWatching is the row as Plex has it, less music and what was taken
// off, with what's in progress on shared servers after it.
func (a *app) continueWatching(c *call) ([]card, error) {
	music, _ := a.libraryKinds(c.u)
	hidden := a.continueHidden(c.u)
	var cont []card
	var err error
	row, at, ok := a.plexContinue(c.r.Context(), c.u, wantsFresh(c.r))
	if ok {
		// Since Plex was asked: titles part watched here or elsewhere come
		// first, and those seen to the end go.
		var keys []string
		since, done := []string{}, map[string]bool{}
		rows, err2 := a.st.db.Query(`SELECT s.key,s.offset FROM (
 SELECT key,offset,last_viewed,user_id FROM state INDEXED BY state_half WHERE user_id=?1 AND offset>0 AND last_viewed>=?2
 UNION SELECT key,offset,last_viewed,user_id FROM state INDEXED BY state_seen WHERE user_id=?1 AND views>0 AND last_viewed>=?2) s
 CROSS JOIN items i INDEXED BY items_brief ON i.key=s.key WHERE i.type IN('movie','episode')`+notHidden+` ORDER BY s.last_viewed DESC`, c.u.ID, at)
		if err2 != nil {
			return nil, err2
		}
		for rows.Next() {
			var k string
			var offset int64
			if rows.Scan(&k, &offset) != nil {
				continue
			}
			if offset > 0 {
				since = append(since, k)
			} else {
				done[k] = true
			}
		}
		rows.Close()
		// Marked here while Plex was away: until it has been told, what it says
		// of those isn't so.
		inRow := make([]string, len(row))
		for i, it := range row {
			inRow[i] = it.Key
		}
		js, _ := json.Marshal(inRow)
		untold, err2 := a.st.keys(`SELECT i.key FROM json_each(?) j CROSS JOIN items i ON i.key=j.value
 WHERE EXISTS(SELECT 1 FROM outbox o WHERE o.user_id=? AND o.kind='watched' AND o.key IN(i.key,i.parent_key,i.show_key))`, string(js), c.u.ID)
		if err2 != nil {
			return nil, err2
		}
		for _, k := range untold {
			done[k] = true
		}
		keys = append(keys, since...)
		for _, it := range row {
			if slices.Contains(music, it.Sec) || done[it.Key] || slices.Contains(since, it.Key) {
				continue
			}
			// Plex decides about its own once it took the title off, from its
			// next answer on; a note Plex didn't take holds until the title is
			// played again.
			if h, ok := hidden[it.Key]; ok && (!h.plex || h.at >= at) && h.at >= it.Viewed {
				continue
			}
			keys = append(keys, it.Key)
		}
		cont, err = a.st.cardsByKeys(c.u.ID, keys)
	}
	if !ok || err != nil {
		cont, err = a.st.cards(`SELECT `+cardCols+` FROM state s JOIN items i ON i.key=s.key WHERE s.user_id=? AND s.offset>0 AND i.type IN('movie','episode')`+notHidden+` ORDER BY s.last_viewed DESC LIMIT 30`, c.u.ID)
	}
	// Plex only knows its own; what's in progress on shared servers is added.
	if err == nil {
		var more []card
		more, err = a.st.cards(`SELECT `+cardCols+` FROM state s JOIN items i ON i.key=s.key WHERE s.user_id=? AND s.offset>0 AND i.key NOT GLOB '[0-9]*' AND i.type IN('movie','episode')`+notHidden+` ORDER BY s.last_viewed DESC LIMIT 15`, c.u.ID)
		for _, x := range more {
			if !containsCard(cont, x.Key) {
				cont = append(cont, x)
			}
		}
	}
	return cont, err
}

// continueListening: books part heard, newest first. Music isn't kept here.
func (a *app) continueListening(u *user) ([]card, error) {
	_, books := a.libraryKinds(u)
	b, _ := json.Marshal(books)
	return a.st.cards(`SELECT `+cardCols+` FROM (SELECT i.parent_key k,max(l.at) t FROM listening l JOIN items i ON i.key=l.key
 WHERE l.user_id=? AND i.section IN (SELECT value FROM json_each(?)) GROUP BY 1 ORDER BY t DESC LIMIT 20) n
 JOIN items i ON i.key=n.k JOIN state s ON s.key=i.key AND s.user_id=?
 WHERE NOT EXISTS(SELECT 1 FROM continue_hidden h WHERE h.user_id=s.user_id AND h.key=i.key AND h.at>=n.t) ORDER BY n.t DESC`, u.ID, string(b), u.ID)
}

// inContinue says whether a title page offers "Remove from Continue": a film
// or episode part watched, or a book part heard, that wasn't taken off since.
func (a *app) inContinue(u *user, key, typ string) bool {
	var n int
	switch typ {
	case "movie", "episode":
		a.st.db.QueryRow(`SELECT count(*) FROM state s JOIN items i ON i.key=s.key WHERE s.user_id=? AND s.key=? AND s.offset>0`+notHidden, u.ID, key).Scan(&n)
	case "album":
		_, books := a.libraryKinds(u)
		b, _ := json.Marshal(books)
		a.st.db.QueryRow(`SELECT count(*) FROM (SELECT max(l.at) t FROM listening l JOIN items i ON i.key=l.key WHERE l.user_id=? AND i.parent_key=? AND i.section IN (SELECT value FROM json_each(?))) n
 WHERE n.t IS NOT NULL AND NOT EXISTS(SELECT 1 FROM continue_hidden h WHERE h.user_id=? AND h.key=? AND h.at>=n.t)`, u.ID, key, string(b), u.ID, key).Scan(&n)
	}
	return n > 0
}

// dropFromContinue takes a title off this person's Continue rows.
func (a *app) dropFromContinue(c *call) (any, error) {
	key := c.r.PathValue("key")
	if !keyRE.MatchString(key) {
		return nil, errNotFound
	}
	var typ string
	if err := a.st.db.QueryRow(`SELECT type FROM items WHERE key=?`, key).Scan(&typ); err != nil {
		return nil, errNotFound
	}
	// Plex's own, as Plex Web asks for it, so its other apps agree. Books
	// aren't in Plex's row, so their albums aren't sent.
	byPlex := false
	if typ != "album" {
		if p, err := a.plexFor(c.u, key); err == nil {
			ctx, cancel := context.WithTimeout(c.r.Context(), 10*time.Second)
			err = p.call(ctx, "PUT", "/actions/removeFromContinueWatching", url.Values{"ratingKey": {key}}, nil)
			cancel()
			if err != nil {
				log.Printf("remove %s from Continue watching on Plex: %v", key, err)
			}
			byPlex = err == nil
		}
	}
	if _, err := a.st.db.Exec(`INSERT INTO continue_hidden VALUES(?,?,?,?) ON CONFLICT(user_id,key) DO UPDATE SET at=excluded.at,plex=excluded.plex`,
		c.u.ID, key, time.Now().Unix(), byPlex); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "plex": byPlex}, nil
}

// playedAgain: a title played in Frontarr comes back to Continue, and so does
// the book a part of it belongs to.
func (a *app) playedAgain(u *user, key string) {
	a.st.db.Exec(`DELETE FROM continue_hidden WHERE user_id=? AND (key=? OR key=(SELECT parent_key FROM items WHERE key=? AND type='track'))`, u.ID, key, key)
}

func containsCard(cs []card, key string) bool {
	return slices.ContainsFunc(cs, func(c card) bool { return c.Key == key })
}
