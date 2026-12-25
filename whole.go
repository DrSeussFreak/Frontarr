package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Whole lists. No list in the apps ends in "Show more": an app is told the
// full length at once and asks for the titles around what's on screen.
//
// An app asks a page the usual way with whole=1. The order of the whole list
// (only the keys) is worked out once and kept here for a while; the answer has
// "view", its name, "total" and the first cards. More come from
// GET /api/whole/{view}?offset=…&limit=…, which only looks up those few, so
// the 40,000th title is as quick as the first, and the parts always fit
// together. When a kept list is too old, or something in it is gone, the
// answer is 410 and the app asks the page again.
//
// Libraries hidden from the person are taken out before anything is counted,
// so the length says nothing about them.

const (
	wholeFirst = 100 // cards sent with the page itself
	wholeMost  = 500 // cards in one later part
	wholeIdle  = 30 * time.Minute
	wholeKept  = 1_000_000 // keys kept for everyone together; the longest unused goes first
	pickMost   = 5000      // keys given at once, for "Select all"
)

type wholeView struct {
	user   int64
	hidden string // the libraries hidden when this was made
	used   time.Time
	keys   []string
	nth    map[int]int // which appearance a repeated title is, by place
	photos []photo     // a photo library, instead of keys
}

func (v *wholeView) len() int { return max(len(v.keys), len(v.photos)) }

type wholeViews struct {
	mu sync.Mutex
	by map[string]*wholeView
}

var errStale = httpErr{http.StatusGone, "This list has changed. Loading it again."}

func hiddenMark(libs map[string]bool) string {
	return strings.Join(slices.Sorted(maps.Keys(libs)), ",")
}

func (w *wholeViews) keep(v *wholeView) string {
	b := make([]byte, 12)
	rand.Read(b)
	id := hex.EncodeToString(b)
	v.used = time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.by == nil {
		w.by = map[string]*wholeView{}
	}
	n := v.len()
	for k, x := range w.by {
		if time.Since(x.used) > wholeIdle {
			delete(w.by, k)
		} else {
			n += x.len()
		}
	}
	for n > wholeKept && len(w.by) > 0 {
		old := ""
		for k, x := range w.by {
			if old == "" || x.used.Before(w.by[old].used) {
				old = k
			}
		}
		n -= w.by[old].len()
		delete(w.by, old)
	}
	w.by[id] = v
	return id
}

func (w *wholeViews) get(id string, user int64) *wholeView {
	w.mu.Lock()
	defer w.mu.Unlock()
	v := w.by[id]
	if v == nil || v.user != user || time.Since(v.used) > wholeIdle {
		return nil
	}
	v.used = time.Now()
	return v
}

func wantsWhole(r *http.Request) bool { return r.URL.Query().Get("whole") == "1" }

// withoutHidden takes out titles in libraries hidden from the person.
func (a *app) withoutHidden(u *user, keys []string) ([]string, error) {
	libs := a.hiddenFor(u)
	if len(libs) == 0 || len(keys) == 0 {
		return keys, nil
	}
	js, _ := json.Marshal(keys)
	ls, _ := json.Marshal(slices.Collect(maps.Keys(libs)))
	gone, err := a.st.keys(`SELECT i.key FROM json_each(?1) j CROSS JOIN items i ON i.key=j.value LEFT JOIN items p ON p.key=i.show_key
 WHERE i.section IN (SELECT value FROM json_each(?2)) OR p.section IN (SELECT value FROM json_each(?2))`, string(js), string(ls))
	if err != nil || len(gone) == 0 {
		return keys, err
	}
	out := map[string]bool{}
	for _, k := range gone {
		out[k] = true
	}
	return slices.DeleteFunc(slices.Clone(keys), func(k string) bool { return out[k] }), nil
}

// keys runs a query whose rows are one text each.
func (s *store) keys(q string, args ...any) ([]string, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// whole keeps the order of a list and adds view, total and the first cards to out.
func (a *app) whole(u *user, keys []string, out map[string]any) error {
	keys, err := a.withoutHidden(u, keys)
	if err != nil {
		return err
	}
	v := &wholeView{user: u.ID, hidden: hiddenMark(a.hiddenFor(u)), keys: keys}
	seen := make(map[string]int, len(keys))
	for i, k := range keys {
		if n := seen[k]; n > 0 {
			if v.nth == nil {
				v.nth = map[int]int{}
			}
			v.nth[i] = n
		}
		seen[k]++
	}
	cs, err := a.wholeCards(u, v, 0, wholeFirst)
	if err != nil {
		return err
	}
	out["view"], out["total"], out["cards"] = a.wholes.keep(v), len(keys), cs
	return nil
}

func (a *app) wholeCards(u *user, v *wholeView, off, limit int) ([]card, error) {
	off = min(max(off, 0), len(v.keys))
	part := v.keys[off:min(off+limit, len(v.keys))]
	cs, err := a.st.cardsByKeys(u.ID, part)
	if err != nil {
		return nil, err
	}
	if len(cs) != len(part) {
		return nil, errStale
	}
	for i := range cs {
		cs[i].Nth = v.nth[off+i]
	}
	return cs, nil
}

// wholePart: GET /api/whole/{view}?offset=…&limit=…
func (a *app) wholePart(c *call) (any, error) {
	v, err := a.wholeOf(c)
	if err != nil {
		return nil, err
	}
	off, _ := strconv.Atoi(c.r.FormValue("offset"))
	limit, _ := strconv.Atoi(c.r.FormValue("limit"))
	if limit <= 0 {
		limit = wholeFirst
	}
	limit = min(limit, wholeMost)
	if v.photos != nil {
		off = min(max(off, 0), len(v.photos))
		return map[string]any{"total": len(v.photos), "cards": v.photos[off:min(off+limit, len(v.photos))]}, nil
	}
	cs, err := a.wholeCards(c.u, v, off, limit)
	if err != nil {
		return nil, err
	}
	return map[string]any{"total": len(v.keys), "cards": cs}, nil
}

// wholeKeys gives only the keys and kinds from one place to another, for choosing many
// titles at once: GET /api/whole/{view}/keys?from=…&to=…
func (a *app) wholeKeys(c *call) (any, error) {
	v, err := a.wholeOf(c)
	if err != nil {
		return nil, err
	}
	from, _ := strconv.Atoi(c.r.FormValue("from"))
	to, _ := strconv.Atoi(c.r.FormValue("to"))
	from = min(max(from, 0), len(v.keys))
	to = max(from, min(to, len(v.keys), from+pickMost))
	js, _ := json.Marshal(v.keys[from:to])
	rows, err := a.st.db.Query(`SELECT i.key,i.type FROM json_each(?) j CROSS JOIN items i ON i.key=j.value ORDER BY j.key`, string(js))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]string{}
	for rows.Next() {
		var k, typ string
		if err := rows.Scan(&k, &typ); err != nil {
			return nil, err
		}
		out = append(out, map[string]string{"key": k, "type": typ})
	}
	return map[string]any{"cards": out}, rows.Err()
}

func (a *app) wholeOf(c *call) (*wholeView, error) {
	v := a.wholes.get(c.r.PathValue("view"), c.u.ID)
	if v == nil || v.hidden != hiddenMark(a.hiddenFor(c.u)) {
		return nil, errStale
	}
	return v, nil
}

// listKeys is everything in a list, in its order.
func (s *store) listKeys(userID int64, l *list) ([]string, error) {
	if len(l.Rules) == 0 {
		return s.keys(`SELECT i.key FROM list_items li JOIN items i ON i.key=CASE WHEN li.key<>'' THEN li.key ELSE (SELECT key FROM items g WHERE g.guid=li.guid AND li.guid<>'' LIMIT 1) END
 JOIN state s ON s.key=i.key AND s.user_id=? WHERE li.list_id=? ORDER BY li.pos`, userID, l.ID)
	}
	var sm smart
	if err := json.Unmarshal(l.Rules, &sm); err != nil {
		return nil, err
	}
	if s.ownWay(l, &sm) {
		v, err := s.smartView(userID, l, &sm, 0)
		return v.Keys, err
	}
	return s.smartOrder(userID, &sm)
}

// smartOrder is every title a smart list or a filtered library holds, in order.
func (s *store) smartOrder(userID int64, sm *smart) ([]string, error) {
	q, args, err := sm.from(userID)
	if err != nil {
		return nil, err
	}
	q = `SELECT i.key` + q + sm.order()
	if sm.Limit > 0 {
		q += fmt.Sprintf(" LIMIT %d", sm.Limit)
	}
	return s.keys(q, args...)
}

// wholePhotos is a photo library or album: "years" too, for choosing one.
func (a *app) wholePhotos(u *user, ps []photo, years []string) map[string]any {
	if ps == nil {
		ps = []photo{}
	}
	v := &wholeView{user: u.ID, hidden: hiddenMark(a.hiddenFor(u)), photos: ps}
	return map[string]any{"view": a.wholes.keep(v), "total": len(ps), "cards": ps[:min(len(ps), wholeFirst)], "years": years}
}

func newestFirst(years map[string]bool) []string {
	out := slices.Sorted(maps.Keys(years))
	slices.Reverse(out)
	return out
}

// shownPart is part of a list, and its length, without hidden libraries.
func (a *app) shownPart(u *user, l *list, limit, off int) ([]card, int, error) {
	keys, err := a.st.listKeys(u.ID, l)
	if err == nil {
		keys, err = a.withoutHidden(u, keys)
	}
	if err != nil {
		return nil, 0, err
	}
	off = min(off, len(keys))
	cs, err := a.st.cardsByKeys(u.ID, keys[off:min(off+limit, len(keys))])
	return cs, len(keys), err
}
