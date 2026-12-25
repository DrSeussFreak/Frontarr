package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/url"
	"strconv"
	"time"
)

// Tracking goes both ways. What happens here is sent to Plex at once, or kept
// and sent when Plex is back. What happens in other Plex apps is read when
// Plex says so (live.go), and every two minutes whether it says so or not.

const trackEvery = 2 * time.Minute

// sendLater keeps something Plex couldn't be told now. Only the newest of
// each kind matters for one title.
func (a *app) sendLater(u *user, key, kind string, value float64, err error) bool {
	if err == nil || errors.Is(err, errNotFound) || errors.Is(err, errUnauthorized) {
		return false
	}
	_, dberr := a.st.db.Exec(`INSERT INTO outbox(user_id,key,kind,value,at) VALUES(?,?,?,?,?) ON CONFLICT(user_id,key,kind) DO UPDATE SET value=excluded.value,at=excluded.at`,
		u.ID, key, kind, value, time.Now().Unix())
	if dberr != nil {
		log.Printf("keep for later: %v", dberr)
	}
	return dberr == nil
}

// deliver sends what was kept, oldest first. It stops at the first sign that
// Plex is still away, and reports whether anything for p is left.
func (a *app) deliver(ctx context.Context, p *plexClient, u *user) (left bool) {
	rows, err := a.st.db.Query(`SELECT key,kind,value,at FROM outbox WHERE user_id=? ORDER BY at`, u.ID)
	if err != nil {
		return true
	}
	type entry struct {
		key, kind string
		value     float64
		at        int64
	}
	var es []entry
	for rows.Next() {
		var e entry
		if rows.Scan(&e.key, &e.kind, &e.value, &e.at) == nil && markRE.FindString(e.key) == p.mark {
			es = append(es, e)
		}
	}
	rows.Close()
	for _, e := range es {
		it, err := p.item(ctx, e.key)
		// Watched somewhere else since then: that is newer, so it wins.
		stale := err == nil && e.kind != "rating" && int64(it.LastViewedAt) > e.at
		if err == nil && !stale {
			q := url.Values{"key": {e.key}, "identifier": {"com.plexapp.plugins.library"}}
			switch e.kind {
			case "rating":
				q.Set("rating", strconv.FormatFloat(e.value, 'f', -1, 64))
				if err = p.call(ctx, "PUT", "/:/rate", q, nil); err == nil {
					a.btkChanged(u, e.key, "rating")
				}
			case "watched":
				act := "/:/unscrobble"
				if e.value > 0 {
					act = "/:/scrobble"
				}
				err = p.call(ctx, "GET", act, q, nil)
			case "progress":
				if it.Duration > 0 && e.value >= float64(it.Duration)*.9 {
					err = p.call(ctx, "GET", "/:/scrobble", q, nil)
					if err == nil { // watched away from home. Dated now, as Plex dates it, so both are one play.
						a.tellWatched(u, e.key, "later", "Frontarr", int64(e.value), int64(it.Duration))
					}
				} else {
					q.Set("time", strconv.FormatInt(int64(e.value), 10))
					q.Set("state", "stopped")
					err = p.call(ctx, "GET", "/:/progress", q, nil)
				}
			}
		}
		if err != nil && !errors.Is(err, errNotFound) {
			if time.Since(time.Unix(e.at, 0)) < 30*24*time.Hour {
				return true
			}
		}
		// Unless it changed again meanwhile, it's done.
		a.st.db.Exec(`DELETE FROM outbox WHERE user_id=? AND key=? AND kind=? AND at=?`, u.ID, e.key, e.kind, e.at)
		a.refresh(ctx, u, e.key)
	}
	return false
}

// markHere updates the copy at once, so the page is right even without Plex.
func (a *app) markHere(u *user, key string, watched bool) {
	v := 0
	if watched {
		v = 1
	}
	err := a.st.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE state SET views=CASE WHEN ?1=0 THEN 0 ELSE max(views,1) END,offset=0,last_viewed=CASE WHEN ?1=0 THEN last_viewed ELSE ?2 END,
 viewed_leaves=?1*(SELECT leaf_count FROM items i WHERE i.key=state.key) WHERE user_id=?3 AND key IN(SELECT key FROM items WHERE key=?4 OR show_key=?4 OR parent_key=?4)`, v, time.Now().Unix(), u.ID, key); err != nil {
			return err
		}
		// The season and show above an episode count again.
		for _, up := range []string{"parent_key", "show_key"} {
			if _, err := tx.Exec(`UPDATE state SET viewed_leaves=(SELECT count(*) FROM items e JOIN state es ON es.key=e.key AND es.user_id=?1 WHERE e.type='episode' AND es.views>0 AND e.`+up+`=state.key)
 WHERE user_id=?1 AND key<>?2 AND key=(SELECT `+up+` FROM items WHERE key=?2 AND type IN('episode','season')) AND EXISTS(SELECT 1 FROM items e WHERE e.type='episode' AND e.`+up+`=state.key)`, u.ID, key); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("mark %s: %v", key, err)
	}
}

// readBack fetches what was watched, started or rated lately in any app.
func (a *app) readBack(ctx context.Context, p *plexClient, u *user) error {
	mc, err := p.get(ctx, "/library/sections", nil)
	if err != nil {
		return err
	}
	above := map[string]bool{}
	var moved []string // for the pages that are open: see live.go
	type told struct {
		e   event
		key string
	}
	var news []told
	for _, sec := range mc.Directory {
		types := map[string][]string{"movie": {"1"}, "show": {"4"}, "artist": {"10"}}[sec.Type]
		if sec.Type == "show" {
			types = []string{"4", "2"} // shows too, for their ratings
		}
		for _, t := range types {
			for _, by := range []string{"lastViewedAt:desc", "lastRatedAt:desc"} {
				r, err := p.get(ctx, "/library/sections/"+sec.Key+"/all", url.Values{"type": {t}, "sort": {by}, "X-Plex-Container-Start": {"0"}, "X-Plex-Container-Size": {"60"}})
				if err != nil {
					if by == "lastRatedAt:desc" {
						continue // not every library can sort by this
					}
					return err
				}
				err = a.st.tx(func(tx *sql.Tx) error {
					for i := range r.Metadata {
						it := &r.Metadata[i]
						var views int
						var rating float64
						known := tx.QueryRow(`SELECT views,rating FROM state WHERE user_id=? AND key=?`, u.ID, it.RatingKey).Scan(&views, &rating) == nil
						if known && int(it.ViewCount) > views && it.Type != "show" && time.Since(time.Unix(int64(it.LastViewedAt), 0)) < 24*time.Hour {
							news = append(news, told{event{Event: "watched"}, it.RatingKey})
						}
						if v := float64(it.UserRating); known && v > 0 && v != rating {
							news = append(news, told{event{Event: "rated", Rating: v}, it.RatingKey})
						}
						res, err := tx.Exec(`UPDATE state SET views=?1,offset=?2,last_viewed=?3,rating=?4,viewed_leaves=?5 WHERE user_id=?6 AND key=?7
 AND (views<>?1 OR offset<>?2 OR last_viewed<>?3 OR rating<>?4 OR viewed_leaves<>?5)`, int(it.ViewCount), int64(it.ViewOffset), int64(it.LastViewedAt), float64(it.UserRating), int(it.ViewedLeaves), u.ID, it.RatingKey)
						if err != nil {
							return err
						}
						if n, _ := res.RowsAffected(); n > 0 {
							moved = append(moved, it.RatingKey)
							if it.Type == "episode" {
								above[it.ParentKey], above[it.ShowKey] = true, true
							}
						}
					}
					return nil
				})
				if err != nil {
					return err
				}
			}
		}
	}
	for _, n := range news {
		a.tell(n.e, u, n.key)
	}
	for k := range above {
		if it, err := p.item(ctx, k); err == nil {
			a.st.db.Exec(`UPDATE state SET viewed_leaves=?,last_viewed=? WHERE user_id=? AND key=?`, int(it.ViewedLeaves), int64(it.LastViewedAt), u.ID, k)
		}
	}
	a.changed(u, moved...)
	return nil
}

// The error is the first that stopped it, for the report of the server's work.
func (a *app) trackOnce(ctx context.Context, u *user) (first error) {
	a.hooks.track.Lock()
	defer a.hooks.track.Unlock()
	for _, p := range append([]*plexClient{a.plex(u)}, a.sharedClients(u)...) {
		// What's waiting goes first; until then Plex's answer would be older.
		if a.deliver(ctx, p, u) {
			if first == nil {
				first = errors.New("Plex didn't take what " + u.Name + " watched or rated here; it is kept and sent again")
			}
			continue
		}
		if err := a.readBack(ctx, p, u); err != nil {
			log.Printf("tracking for %s: %v", u.Name, err)
			if first == nil {
				first = err
			}
		}
	}
	return first
}

func (a *app) trackOften() {
	missed := 0
	for {
		time.Sleep(trackEvery)
		us, err := a.st.users()
		if err != nil {
			ran("track", err)
			continue
		}
		var first error
		for _, u := range us {
			if u.CopiedAt == 0 {
				continue // the first copy brings everything
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			if u.Owner {
				a.watchServer(ctx, u, &missed)
			}
			a.laterAgain(u)
			if err := a.trackOnce(ctx, u); err != nil && first == nil {
				first = err
			}
			cancel()
		}
		ran("track", first)
	}
}
