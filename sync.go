package main

import (
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The device's own copy, for reading: GET /api/changes?since=<marker>.
//
// An app keeps on its device what one person sees here (their libraries,
// titles with their own progress, lists and Home) and shows it when no server
// answers. It asks this for what changed since the marker it was given last
// time; with no marker, or one this server doesn't know, everything is sent
// and "reset" says to start over. The answer is small when little changed.
//
// How the server knows what changed without every writer having to say so: a
// journal (the sync table) holds, per person, a fingerprint of each thing as
// it was last sent out and a number that only grows. Before answering, what
// is there now is compared with the journal; whatever differs gets the next
// number, whatever is gone is marked gone with the next number. A marker is
// just the last number a device has seen. Nothing here is ever written from
// a device: it is reading only.

const syncTable = `
CREATE TABLE IF NOT EXISTS sync(user_id INT, kind TEXT, id TEXT, sig INT, seq INT, gone INT DEFAULT 0, PRIMARY KEY(user_id,kind,id)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS sync_seq ON sync(user_id,seq);`

var (
	syncPage, syncPageMost = 2000, 5000 // things in one answer
	syncStale              = 2 * time.Minute
	syncListsFresh         = 30 * time.Second // lists made by rules are worked out again this often at most
	syncGoneMost           = 20000            // removed things remembered per person, before old devices are told to start over
)

// The kinds of thing a device keeps.
const (
	syncLibraries = "libraries" // one: the person's libraries, whole
	syncTitleKind = "title"     // a title with this person's progress; id is its key
	syncListKind  = "list"      // a list with the keys in it; id is its number
	syncHome      = "home"      // one: Home's rows, as keys
)

var syncTypes = `('movie','show','season','episode','artist','album','track')`

// syncer keeps the comparing from running more than it needs to: once after
// anything said it changed something, and otherwise every couple of minutes.
type syncer struct {
	mu   sync.Mutex
	gen  atomic.Int64 // moves whenever something may have changed
	done map[int64]syncDone
	// Working out every list takes longest (the ones made by rules look
	// through the library), so their fingerprints are kept a short while
	// unless a list itself was changed.
	lists map[int64]syncLists
}

type syncLists struct {
	gen  int64
	at   time.Time
	sigs map[syncKey]int64
}

type syncDone struct {
	gen int64
	at  time.Time
}

// syncDirty: something may have changed; the next answer compares again.
func (a *app) syncDirty() { a.sync.gen.Add(1) }

// syncTitle is a title as a device keeps it. The person's own progress rides
// along, so a mark or a new place makes the title "changed" for them only.
type syncTitle struct {
	Key           string  `json:"key"`
	Section       string  `json:"section,omitempty"`
	Type          string  `json:"type"`
	Title         string  `json:"title"`
	Sort          string  `json:"sort,omitempty"` // when it differs from the title
	Year          int     `json:"year,omitempty"`
	Thumb         string  `json:"thumb,omitempty"`
	Art           string  `json:"art,omitempty"`
	Show          string  `json:"show,omitempty"`
	ShowKey       string  `json:"showKey,omitempty"`
	Parent        string  `json:"parent,omitempty"`
	Season        int     `json:"season,omitempty"`
	Episode       int     `json:"episode,omitempty"`
	Duration      int64   `json:"duration,omitempty"`
	Added         int64   `json:"added,omitempty"`
	Summary       string  `json:"summary,omitempty"`
	Studio        string  `json:"studio,omitempty"`
	ContentRating string  `json:"contentRating,omitempty"`
	Released      string  `json:"released,omitempty"`
	Rating        float64 `json:"rating,omitempty"`
	Leaves        int     `json:"leaves,omitempty"` // episodes under a show or season
	// This person's.
	Offset   int64   `json:"offset,omitempty"`
	Views    int     `json:"views,omitempty"`
	Seen     int     `json:"seen,omitempty"` // episodes under it they watched
	Last     int64   `json:"last,omitempty"`
	MyRating float64 `json:"myRating,omitempty"`
}

const syncTitleCols = `i.key,ifnull(nullif(i.section,''),ifnull((SELECT x.section FROM items x WHERE x.key=i.show_key),'')),i.type,ifnull(i.title,''),ifnull(i.sort_title,''),ifnull(i.year,0),
 ifnull(i.thumb,''),ifnull(i.art,''),ifnull(i.show_title,''),ifnull(i.show_key,''),ifnull(i.parent_key,''),ifnull(i.season,0),ifnull(i.episode,0),ifnull(i.duration,0),ifnull(i.added_at,0),
 ifnull(i.summary,''),ifnull(i.studio,''),ifnull(i.content_rating,''),ifnull(i.released,''),ifnull(i.rating,0),ifnull(i.leaf_count,0),
 ifnull(s.offset,0),ifnull(s.views,0),ifnull(s.viewed_leaves,0),ifnull(s.last_viewed,0),ifnull(s.rating,0)`

func scanSyncTitle(r *sql.Rows) (t syncTitle, err error) {
	err = r.Scan(&t.Key, &t.Section, &t.Type, &t.Title, &t.Sort, &t.Year, &t.Thumb, &t.Art, &t.Show, &t.ShowKey, &t.Parent, &t.Season, &t.Episode, &t.Duration, &t.Added,
		&t.Summary, &t.Studio, &t.ContentRating, &t.Released, &t.Rating, &t.Leaves, &t.Offset, &t.Views, &t.Seen, &t.Last, &t.MyRating)
	if t.Sort == t.Title {
		t.Sort = ""
	}
	t.Summary = plainBio(t.Type, t.Summary)
	return t, err
}

// sig is a title's fingerprint: every field a device keeps.
func (t *syncTitle) sig(buf []byte) (int64, []byte) {
	b := buf[:0]
	for _, s := range []string{t.Key, t.Section, t.Type, t.Title, t.Sort, t.Thumb, t.Art, t.Show, t.ShowKey, t.Parent, t.Summary, t.Studio, t.ContentRating, t.Released} {
		b = append(append(b, s...), 0)
	}
	for _, n := range []int64{int64(t.Year), int64(t.Season), int64(t.Episode), t.Duration, t.Added, int64(t.Leaves), t.Offset, int64(t.Views), int64(t.Seen), t.Last} {
		b = append(strconv.AppendInt(b, n, 36), 0)
	}
	b = strconv.AppendFloat(append(strconv.AppendFloat(b, t.Rating, 'g', -1, 64), 0), t.MyRating, 'g', -1, 64)
	h := fnv.New64a()
	h.Write(b)
	return int64(h.Sum64()), b
}

func sigOf(v any) int64 {
	b, _ := json.Marshal(v)
	h := fnv.New64a()
	h.Write(b)
	return int64(h.Sum64())
}

// syncList is a list as a device keeps it: what the lists page says about
// it, and the keys in it, in order.
type syncList struct {
	ID     int64    `json:"id"`
	Name   string   `json:"name"`
	Kind   string   `json:"kind"`
	Source string   `json:"source"`
	Note   string   `json:"note,omitempty"`
	Group  string   `json:"group"`
	Smart  bool     `json:"smart,omitempty"`
	Count  int      `json:"count"`
	Keys   []string `json:"keys"`
}

func (a *app) syncListOf(u *user, l *list) (syncList, error) {
	cs, n, err := a.st.listCards(u.ID, l, playMost)
	if err != nil {
		return syncList{}, err
	}
	out := syncList{ID: l.ID, Name: l.Name, Kind: l.Kind, Source: l.Source, Note: l.Note, Group: a.listGroup(u, l), Smart: len(l.Rules) > 0, Count: n, Keys: []string{}}
	hide := a.hiderFor(u)
	for _, c := range cs {
		if hide == nil || !hide.key(c.Key) {
			out.Keys = append(out.Keys, c.Key)
		}
	}
	return out, nil
}

// syncHomeRow is one row of Home: its name and the keys in it.
type syncHomeRow struct {
	Title string   `json:"title"`
	Link  string   `json:"link,omitempty"`
	Keys  []string `json:"keys"`
	Total int      `json:"total"`
}

func (a *app) syncHomeOf(c *call) ([]syncHomeRow, error) {
	v, err := a.home(c)
	if err != nil {
		return nil, err
	}
	rows, _ := v.(map[string]any)["rows"].([]row)
	hide := a.hiderFor(c.u)
	out := []syncHomeRow{}
	for _, r := range rows {
		h := syncHomeRow{Title: r.Title, Link: r.Link, Keys: []string{}, Total: r.Total}
		for _, x := range r.Cards {
			if !x.Plain && (hide == nil || !hide.key(x.Key)) {
				h.Keys = append(h.Keys, x.Key)
			}
		}
		if len(h.Keys) > 0 {
			out = append(out, h)
		}
	}
	return out, nil
}

type syncKey struct{ kind, id string }

// syncNow is what one person sees right now, as fingerprints. Called with
// a.sync.mu held.
func (a *app) syncNow(c *call) (map[syncKey]int64, error) {
	u, now := c.u, map[syncKey]int64{}
	now[syncKey{syncLibraries, ""}] = sigOf(a.sections(u))
	hidden := a.hiddenFor(u)
	rows, err := a.st.db.Query(`SELECT `+syncTitleCols+` FROM items i JOIN state s ON s.key=i.key AND s.user_id=? WHERE i.type IN `+syncTypes, u.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var buf []byte
	for rows.Next() {
		t, err := scanSyncTitle(rows)
		if err != nil {
			return nil, err
		}
		if !hidden[t.Section] {
			now[syncKey{syncTitleKind, t.Key}], buf = t.sig(buf)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	kept, gen := a.sync.lists[u.ID], a.st.listGen()
	if kept.sigs == nil || kept.gen != gen || time.Since(kept.at) > syncListsFresh {
		ls, err := a.st.userLists(u.ID, "1")
		if err != nil {
			return nil, err
		}
		kept = syncLists{gen, time.Now(), map[syncKey]int64{}}
		for _, l := range ls {
			sl, err := a.syncListOf(u, l)
			if err != nil {
				return nil, err
			}
			kept.sigs[syncKey{syncListKind, strconv.FormatInt(l.ID, 10)}] = sigOf(sl)
		}
		if a.sync.lists == nil {
			a.sync.lists = map[int64]syncLists{}
		}
		a.sync.lists[u.ID] = kept
	}
	for k, v := range kept.sigs {
		now[k] = v
	}
	// Home asks Plex what to continue. When that can't be had, Home is left as
	// the devices have it.
	if h, err := a.syncHomeOf(c); err == nil {
		now[syncKey{syncHome, ""}] = sigOf(h)
	} else {
		now[syncKey{syncHome, ""}] = 0
	}
	return now, nil
}

func (s *store) syncSeq(userID int64) int64 {
	n, _ := strconv.ParseInt(s.kv(fmt.Sprintf("sync_seq:%d", userID)), 10, 64)
	return n
}

func (s *store) syncFloor(userID int64) int64 {
	n, _ := strconv.ParseInt(s.kv(fmt.Sprintf("sync_floor:%d", userID)), 10, 64)
	return n
}

// syncBring brings one person's journal in step with what is there now.
func (a *app) syncBring(c *call) error {
	u := c.u
	now, err := a.syncNow(c)
	if err != nil {
		return err
	}
	type had struct {
		sig  int64
		gone bool
	}
	was := map[syncKey]had{}
	rows, err := a.st.db.Query(`SELECT kind,id,sig,gone FROM sync WHERE user_id=?`, u.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k syncKey
		var h had
		if err := rows.Scan(&k.kind, &k.id, &h.sig, &h.gone); err != nil {
			return err
		}
		was[k] = h
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	var changed, gone []syncKey
	for k, sig := range now {
		h, ok := was[k]
		if k.kind == syncHome && sig == 0 { // Home couldn't be worked out
			if !ok {
				continue
			}
			sig = h.sig
		}
		if !ok || h.gone || h.sig != sig {
			now[k] = sig
			changed = append(changed, k)
		}
	}
	for k, h := range was {
		if _, ok := now[k]; !ok && !h.gone {
			gone = append(gone, k)
		}
	}
	if len(changed)+len(gone) == 0 {
		return nil
	}
	// Libraries, then titles, then what points at titles: a device that stops
	// halfway has nothing pointing at what it hasn't got.
	rank := map[string]int{syncLibraries: 0, syncTitleKind: 1, syncListKind: 2, syncHome: 3}
	order := func(ks []syncKey) {
		sort.Slice(ks, func(i, j int) bool {
			if ks[i].kind != ks[j].kind {
				return rank[ks[i].kind] < rank[ks[j].kind]
			}
			if len(ks[i].id) != len(ks[j].id) {
				return len(ks[i].id) < len(ks[j].id)
			}
			return ks[i].id < ks[j].id
		})
	}
	order(changed)
	order(gone)
	return a.st.tx(func(tx *sql.Tx) error {
		var v string
		tx.QueryRow(`SELECT v FROM kv WHERE k=?`, fmt.Sprintf("sync_seq:%d", u.ID)).Scan(&v)
		seq, _ := strconv.ParseInt(v, 10, 64)
		up, err := tx.Prepare(`INSERT INTO sync(user_id,kind,id,sig,seq,gone) VALUES(?,?,?,?,?,0) ON CONFLICT(user_id,kind,id) DO UPDATE SET sig=excluded.sig,seq=excluded.seq,gone=0`)
		if err != nil {
			return err
		}
		defer up.Close()
		for _, k := range gone {
			seq++
			if _, err := tx.Exec(`UPDATE sync SET gone=1,sig=0,seq=? WHERE user_id=? AND kind=? AND id=?`, seq, u.ID, k.kind, k.id); err != nil {
				return err
			}
		}
		for _, k := range changed {
			seq++
			if _, err := up.Exec(u.ID, k.kind, k.id, now[k], seq); err != nil {
				return err
			}
		}
		// Too many removed things remembered: they are forgotten, and a device
		// that hasn't asked since before them starts over.
		var n, last int64
		if err := tx.QueryRow(`SELECT count(*),ifnull(max(seq),0) FROM sync WHERE user_id=? AND gone=1`, u.ID).Scan(&n, &last); err != nil {
			return err
		}
		if n > int64(syncGoneMost) {
			if _, err := tx.Exec(`DELETE FROM sync WHERE user_id=? AND gone=1`, u.ID); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO kv(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, fmt.Sprintf("sync_floor:%d", u.ID), strconv.FormatInt(last, 10)); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`INSERT INTO kv(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, fmt.Sprintf("sync_seq:%d", u.ID), strconv.FormatInt(seq, 10))
		return err
	})
}

// syncEpoch names this journal. A database put back from a backup, or made
// anew, has another name or older numbers, and devices then start over.
func (a *app) syncEpoch() (string, error) {
	if e := a.st.kv("sync_epoch"); e != "" {
		return e, nil
	}
	e := randomHex(6)
	return e, a.st.setKV("sync_epoch", e)
}

// changes answers GET /api/changes?since=<marker>&limit=<n>:
//
//	marker     give this back next time
//	reset      true when the device should throw away what it has: everything follows
//	more       true when there is more: ask again at once with the new marker
//	libraries  the person's libraries, whole, when they changed
//	titles     titles that are new or changed, each with this person's progress
//	lists      lists that are new or changed, each with the keys in it
//	home       Home's rows as keys, whole, when it changed
//	gone       {"titles":[keys],"lists":[ids]} that are no longer there
func (a *app) changes(c *call) (any, error) {
	u := c.u
	a.sync.mu.Lock()
	defer a.sync.mu.Unlock()
	epoch, err := a.syncEpoch()
	if err != nil {
		return nil, err
	}
	if a.sync.done == nil {
		a.sync.done = map[int64]syncDone{}
	}
	if d, gen := a.sync.done[u.ID], a.sync.gen.Load(); d.at.IsZero() || d.gen != gen || time.Since(d.at) > syncStale {
		if err := a.syncBring(c); err != nil {
			return nil, err
		}
		a.sync.done[u.ID] = syncDone{gen, time.Now()}
	}
	cur := a.st.syncSeq(u.ID)
	from, reset := int64(0), true
	if e, n, ok := strings.Cut(c.r.FormValue("since"), "-"); ok && e == epoch {
		if v, err := strconv.ParseInt(n, 10, 64); err == nil && v >= 0 && v <= cur && v >= a.st.syncFloor(u.ID) {
			from, reset = v, false
		}
	}
	limit, _ := strconv.Atoi(c.r.FormValue("limit"))
	if limit <= 0 {
		limit = syncPage
	}
	limit = min(limit, syncPageMost)
	q := `SELECT kind,id,seq,gone FROM sync WHERE user_id=? AND seq>? AND seq<=?`
	if reset {
		q += ` AND gone=0` // the device has nothing to take away
	}
	rows, err := a.st.db.Query(q+` ORDER BY seq LIMIT ?`, u.ID, from, cur, limit+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]any{}
	var titleKeys []string
	var listIDs []string
	goneTitles, goneLists := []string{}, []string{}
	home, libraries, n, last := false, false, 0, from
	for rows.Next() {
		var kind, id string
		var seq int64
		var gone bool
		if err := rows.Scan(&kind, &id, &seq, &gone); err != nil {
			return nil, err
		}
		if n++; n > limit {
			break
		}
		last = seq
		switch {
		case kind == syncTitleKind && gone:
			goneTitles = append(goneTitles, id)
		case kind == syncTitleKind:
			titleKeys = append(titleKeys, id)
		case kind == syncListKind && gone:
			goneLists = append(goneLists, id)
		case kind == syncListKind:
			listIDs = append(listIDs, id)
		case kind == syncHome:
			home = !gone
		case kind == syncLibraries:
			libraries = !gone
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	more := n > limit
	if !more {
		last = cur
	}
	if len(titleKeys) > 0 {
		js, _ := json.Marshal(titleKeys)
		rows, err := a.st.db.Query(`SELECT `+syncTitleCols+` FROM json_each(?) j CROSS JOIN items i ON i.key=j.value CROSS JOIN state s ON s.key=i.key AND s.user_id=? ORDER BY j.key`, string(js), u.ID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		hidden, ts := a.hiddenFor(u), []syncTitle{}
		for rows.Next() {
			t, err := scanSyncTitle(rows)
			if err != nil {
				return nil, err
			}
			if !hidden[t.Section] {
				ts = append(ts, t)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		out["titles"] = ts
	}
	if len(listIDs) > 0 {
		ls := []syncList{}
		for _, id := range listIDs {
			got, err := a.st.userLists(u.ID, "id=?", id)
			if err != nil {
				return nil, err
			}
			if len(got) == 0 {
				continue // removed this moment: the next answer says so
			}
			sl, err := a.syncListOf(u, got[0])
			if err != nil {
				return nil, err
			}
			ls = append(ls, sl)
		}
		out["lists"] = ls
	}
	if home {
		if h, err := a.syncHomeOf(c); err == nil {
			out["home"] = h
		}
	}
	if libraries {
		out["libraries"] = a.sections(u)
	}
	if len(goneTitles)+len(goneLists) > 0 {
		out["gone"] = map[string]any{"titles": goneTitles, "lists": goneLists}
	}
	out["marker"] = epoch + "-" + strconv.FormatInt(last, 10)
	if reset {
		out["reset"] = true
	}
	if more {
		out["more"] = true
	}
	// Everything, for a big library, is tens of megabytes of text; packed it
	// is a fraction. Hidden libraries were left out above already.
	if strings.Contains(c.r.Header.Get("Accept-Encoding"), "gzip") {
		h := c.w.Header()
		h.Set("Content-Type", "application/json")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Encoding", "gzip")
		h.Set("Vary", "Accept-Encoding")
		c.w.WriteHeader(200)
		zw := gzip.NewWriter(c.w)
		json.NewEncoder(zw).Encode(out)
		zw.Close()
		return nil, nil
	}
	return out, nil
}
