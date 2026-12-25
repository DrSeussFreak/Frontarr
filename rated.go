package main

import (
	"context"
	"log"
	"time"
)

// Plex's live events say nothing about ratings, so one made in another app
// was seen at the next two-minute look. BackTrackarr hears of ratings at once
// (Plex's webhook, or a rating given there), and passes the word on here.

var ratedSettle = 300 * time.Millisecond // a rating made here is written down first

// heardChanged is BackTrackarr saying that the owner's rating of a title
// changed in Plex. Plex is asked what it is now; nothing is taken on trust.
func (a *app) heardChanged(c *call) (any, error) {
	var in struct{ Key, What string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.What != "rating" || !keyRE.MatchString(in.Key) {
		return nil, bad("Only a rating of a title can be passed on.")
	}
	u := c.u
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if sleepCtx(ctx, ratedSettle) {
			a.readRating(ctx, u, in.Key)
		}
	}()
	return map[string]bool{"ok": true}, nil
}

// readRating takes one title's rating from Plex, and tells the open pages and
// the webhooks when it is a different one.
func (a *app) readRating(ctx context.Context, u *user, key string) {
	var waits int
	a.st.db.QueryRow(`SELECT count(*) FROM outbox WHERE user_id=? AND key=? AND kind='rating'`, u.ID, key).Scan(&waits)
	if waits > 0 {
		return // a newer one from here is on its way to Plex
	}
	p, err := a.plexFor(u, key)
	if err != nil {
		return
	}
	it, err := p.item(ctx, key)
	if err != nil {
		log.Printf("rating of %s: %v", key, err)
		return
	}
	v := max(float64(it.UserRating), 0)
	res, err := a.st.db.Exec(`UPDATE state SET rating=?1 WHERE user_id=?2 AND key=?3 AND rating<>?1`, v, u.ID, key)
	if err != nil {
		log.Printf("rating of %s: %v", key, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return
	}
	if v > 0 {
		a.tell(event{Event: "rated", Rating: v}, u, key)
	}
	a.changed(u, key)
}
