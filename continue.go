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
// Plex can take seconds over it, so Home doesn't wait: it shows the last
// answer, with what happened since, while the next one is fetched.
type plexRow struct {
	mu   sync.Mutex
	at   int64 // when Plex was asked for what's in keys; 0: never answered
	keys []plexRowItem
	busy chan struct{} // closed when the answer being waited for is in
	err  error         // of the latest try
}

type plexRowItem struct {
	Key    string
	Viewed int64
	Sec    string
}

const (
	plexRowFirst = 2 * time.Second        // how long Home waits with nothing to show yet…
	plexRowAgain = 250 * time.Millisecond // …and with an earlier answer in hand
	plexRowOld   = 24 * 60 * 60           // an answer older than this isn't used
)

// plexContinue gives Plex's row and when it was asked for. ok is false when
// there's nothing usable, and the copy answers.
// patient: somebody asked to refresh, so Plex gets the longer wait even with
// an earlier answer in hand.
func (a *app) plexContinue(ctx context.Context, u *user, patient bool) (keys []plexRowItem, at int64, ok bool) {
	v, ok := a.continues.Load(u.ID)
	if !ok {
		// After a restart, Plex's last answer is read back, so Home doesn't
		// wait for Plex or show a short row.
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
	r := v.(*plexRow)
	r.mu.Lock()
	if r.busy == nil {
		r.busy = make(chan struct{})
		a.saving.Add(1)
		go a.askContinue(u, r, r.busy)
	}
	busy, wait := r.busy, plexRowFirst
	if r.at > 0 && time.Now().Unix()-r.at < plexRowOld && !patient {
		wait = plexRowAgain
	}
	r.mu.Unlock()
	t := time.NewTimer(wait)
	defer t.Stop()
	late := false
	select {
	case <-busy:
	case <-t.C:
		late = true
	case <-ctx.Done():
		late = true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.at == 0 || time.Now().Unix()-r.at >= plexRowOld || !late && r.err != nil {
		return nil, 0, false
	}
	return r.keys, r.at, true
}

func (a *app) askContinue(u *user, r *plexRow, done chan struct{}) {
	defer a.saving.Done()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	at := time.Now().Unix()
	mc, err := a.plex(u).get(ctx, "/hubs/continueWatching/items", nil)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.err, r.busy = err, nil
	if err == nil {
		keys := []plexRowItem{}
		for _, it := range mc.Metadata {
			keys = append(keys, plexRowItem{it.RatingKey, int64(it.LastViewedAt), strconv.Itoa(int(it.SectionID))})
		}
		r.at, r.keys = at, keys
		if b, err := json.Marshal(map[string]any{"At": at, "Keys": keys}); err == nil {
			a.saving.Add(1)
			go func() {
				defer a.saving.Done()
				a.st.setKV(fmt.Sprintf("continue:%d", u.ID), string(b))
			}()
		}
	}
	close(done)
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
		rows, err2 := a.st.db.Query(`SELECT s.key,s.offset FROM state s JOIN items i ON i.key=s.key WHERE s.user_id=? AND s.last_viewed>? AND (s.offset>0 OR s.views>0) AND i.type IN('movie','episode')`+notHidden+` ORDER BY s.last_viewed DESC`, c.u.ID, at)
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
