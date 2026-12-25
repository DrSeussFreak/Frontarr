package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Copying from Plex. It only reads from Plex: every library, every item's full
// record, watched state, ratings, collections, playlists (with the settings
// of smart ones), the watchlist and the play history.

type copyStatus struct {
	Running  bool   `json:"running"`
	Who      string `json:"who"`
	Step     string `json:"step"`
	Done     int    `json:"done"`
	Total    int    `json:"total"`
	Error    string `json:"error"`
	Finished int64  `json:"finished"`
}

type copier struct {
	st     *store
	images *imageCache
	plexOf func(*user) *plexClient
	shared func(*user) []*plexClient
	after  func(*user) // a copy finished
	ended  func(u *user, full bool, err error)
	run    sync.Mutex // one copy at a time
	mu     sync.Mutex
	status copyStatus
}

func (c *copier) set(fn func(*copyStatus)) {
	c.mu.Lock()
	fn(&c.status)
	c.mu.Unlock()
}

func (c *copier) step(name string, done, total int) {
	c.set(func(s *copyStatus) { s.Step, s.Done, s.Total = name, done, total })
}

func (c *copier) get() copyStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// start runs a copy in the background; false means one is already running.
func (c *copier) start(u *user, full bool) bool {
	if !c.run.TryLock() {
		return false
	}
	c.set(func(s *copyStatus) { *s = copyStatus{Running: true, Who: u.Name, Step: "Starting"} })
	go func() {
		defer c.run.Unlock()
		c.work(u, full)
	}()
	return true
}

// now runs a copy of what changed and waits for it. When another copy is
// running it waits its turn first.
func (c *copier) now(u *user) error {
	c.run.Lock()
	defer c.run.Unlock()
	return c.work(u, false)
}

// work is one copy, start to end, by whoever holds the turn.
func (c *copier) work(u *user, full bool) error {
	c.set(func(s *copyStatus) { *s = copyStatus{Running: true, Who: u.Name, Step: "Starting"} })
	err := c.copy(context.Background(), u, full)
	c.set(func(s *copyStatus) {
		s.Running, s.Finished = false, time.Now().Unix()
		if err != nil {
			s.Error = err.Error()
		} else {
			s.Step = "Done"
		}
	})
	if c.ended != nil {
		c.ended(u, full, err)
	}
	if err != nil {
		log.Printf("copy for %s: %v", u.Name, err)
	} else if c.after != nil {
		c.after(u)
	}
	return err
}

func (c *copier) copy(ctx context.Context, u *user, full bool) error {
	p := c.plexOf(u)
	run := time.Now().UnixNano()
	var old []map[string]string // what the sidebar had, for servers that are off
	json.Unmarshal([]byte(c.st.kv(fmt.Sprintf("sections:%d", u.ID))), &old)
	if full {
		if _, err := c.st.db.Exec(`UPDATE items SET detail_at=0`); err != nil {
			return err
		}
	}
	secs, err := c.libraries(ctx, p, u, run)
	if errors.Is(err, errUnauthorized) && !u.Owner {
		// Plex no longer accepts this person (taken out of the Home, say):
		// what it once gave them isn't theirs to see. Signing in again
		// brings a new copy.
		if err := c.forget(u); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	if err := c.st.setKV(fmt.Sprintf("sections:%d", u.ID), asJSON(named(p, secs))); err != nil {
		return err
	}
	live := ""
	if d, err := dvrs(ctx, p); err == nil && len(d) > 0 {
		live = "1"
	}
	if err := c.st.setKV(fmt.Sprintf("live:%d", u.ID), live); err != nil {
		return err
	}
	if err := c.items(ctx, p, u, secs, run); err != nil {
		return err
	}
	// Shared servers come and go. One that can't be read keeps what it had.
	var problems []string
	note := func(what string, err error) {
		if err != nil {
			problems = append(problems, what+": "+err.Error())
		}
	}
	all, read := named(p, secs), map[*plexClient][]section{p: secs}
	order := []*plexClient{p}
	for _, sp := range c.shared(u) {
		ss, err := c.libraries(ctx, sp, u, run)
		if err == nil {
			err = c.items(ctx, sp, u, ss, run)
		}
		if err != nil {
			note(sp.name, err)
			if err := c.keepOffline(u, sp.mark, run); err != nil {
				return err
			}
			for _, o := range old {
				if strings.HasPrefix(o["id"], sp.mark) {
					all = append(all, o)
				}
			}
			continue
		}
		all = append(all, named(sp, ss)...)
		read[sp] = ss
		order = append(order, sp)
	}
	if err := c.st.setKV(fmt.Sprintf("sections:%d", u.ID), asJSON(all)); err != nil {
		return err
	}
	// Every library was read completely, so what this person can no longer see
	// is really gone. (An error above returns before anything is removed.)
	err = c.st.tx(func(tx *sql.Tx) error {
		for _, q := range []string{
			`DELETE FROM state WHERE user_id=? AND run<>?`,
			`DELETE FROM items WHERE ?=? AND NOT EXISTS(SELECT 1 FROM state s WHERE s.key=items.key)`,
			`DELETE FROM tags WHERE ?=? AND key NOT IN (SELECT key FROM items)`,
			`DELETE FROM details WHERE ?=? AND key NOT IN (SELECT key FROM items)`,
			`DELETE FROM sections WHERE ?=? AND id NOT IN (SELECT DISTINCT section FROM items)`,
		} {
			a, b := any(u.ID), any(run)
			if !strings.Contains(q, "user_id") {
				a, b = 1, 1
			}
			if _, err := tx.Exec(q, a, b); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	// From here the copy counts: the two-minute check and Plex's live events
	// can start. The rest can take hours the first time, one part of it may
	// fail every time, and a restart may cut it short (see copyDue).
	if err := c.st.setKV(copyOpen(u.ID), "1"); err != nil {
		return err
	}
	in, err := c.counts(u)
	if err != nil {
		return err
	}
	for _, sp := range order {
		if err := c.details(ctx, sp); err != nil {
			if sp == p {
				note("full records", err)
				c.last(u, max(time.Now().Unix(), in+1), problems)
				return fmt.Errorf("full records: %w", err)
			}
			note(sp.name, err)
			continue
		}
		note(sp.library("collections"), c.collections(ctx, sp, u, read[sp]))
		note(sp.library("playlists"), c.playlists(ctx, sp, u))
	}
	note("watchlist", c.watchlist(ctx, u, p.clientID))
	if u.Owner {
		note("history", c.history(ctx, p))
	}
	for _, sp := range order {
		c.posters(ctx, sp)
	}
	// Kept on disk, so the finish time survives a restart and shows even when
	// something besides the libraries couldn't be read.
	if err := c.st.setKV(copyOpen(u.ID), ""); err != nil {
		return err
	}
	if len(problems) > 0 {
		c.last(u, max(time.Now().Unix(), in+1), problems) // later than the libraries, so the page shows the problems
		return fmt.Errorf("the libraries were copied, but not everything else: %s", strings.Join(problems, "; "))
	}
	at, err := c.counts(u)
	c.last(u, at, nil)
	return err
}

// forget empties one person's copy: every title Plex gave them, and their
// libraries. The titles stay for whoever else has them.
func (c *copier) forget(u *user) error {
	if err := c.st.setKV(fmt.Sprintf("sections:%d", u.ID), "[]"); err != nil {
		return err
	}
	return c.st.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM state WHERE user_id=?`, u.ID); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE users SET copied_at=0 WHERE id=?`, u.ID)
		return err
	})
}

// counts notes that this person's libraries are in, as of now.
func (c *copier) counts(u *user) (int64, error) {
	at := time.Now().Unix()
	_, err := c.st.db.Exec(`UPDATE users SET copied_at=? WHERE id=?`, at, u.ID)
	return at, err
}

// last keeps when the last copy ended and what couldn't be read.
func (c *copier) last(u *user, at int64, problems []string) {
	c.st.setKV(fmt.Sprintf("copy_last:%d", u.ID), asJSON(map[string]any{"at": at, "problems": problems}))
}

// copyOpen is set while the libraries are in but the rest isn't yet.
func copyOpen(userID int64) string { return fmt.Sprintf("copy_open:%d", userID) }

func asJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func named(p *plexClient, secs []section) []map[string]string {
	out := []map[string]string{}
	for _, s := range secs {
		out = append(out, map[string]string{"id": p.mark + s.Key, "title": p.library(s.Title), "type": s.Type, "kind": sectionKind(s)})
	}
	return out
}

func (c *copier) libraries(ctx context.Context, p *plexClient, u *user, run int64) ([]section, error) {
	mc, err := p.get(ctx, "/library/sections", nil)
	if err != nil {
		return nil, err
	}
	// For the owner an empty list is a fault at Plex, and nothing is changed.
	// For anyone else it is an answer: nothing is shared with them any more,
	// and their copy empties.
	if len(mc.Directory) == 0 && u.Owner {
		return nil, fmt.Errorf("Plex listed no libraries, so nothing was changed")
	}
	return mc.Directory, nil
}

func (c *copier) items(ctx context.Context, p *plexClient, u *user, secs []section, run int64) error {
	for _, sec := range secs {
		types := map[string][]int{"movie": {1}, "show": {2, 3, 4}, "artist": {8, 9, 10}, "photo": {13}}[sec.Type]
		if types == nil {
			continue
		}
		if _, err := c.st.db.Exec(`INSERT INTO sections VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET title=excluded.title,type=excluded.type`, p.mark+sec.Key, p.library(sec.Title), sec.Type); err != nil {
			return err
		}
		for _, t := range types {
			if err := c.section(ctx, p, u, sec, t, run); err != nil {
				return fmt.Errorf("%s: %w", sec.Title, err)
			}
		}
	}
	return nil
}

var typeWords = map[int]string{1: "movies", 2: "shows", 3: "seasons", 4: "episodes", 8: "artists", 9: "albums", 10: "tracks", 13: "photos"}

func (c *copier) section(ctx context.Context, p *plexClient, u *user, sec section, typ int, run int64) error {
	label := sec.Title + ": " + typeWords[typ]
	c.step(label, 0, 0)
	done := 0
	q := url.Values{"type": {strconv.Itoa(typ)}, "includeGuids": {"1"}, "sort": {"addedAt:asc"}}
	return p.all(ctx, "/library/sections/"+url.PathEscape(sec.Key)+"/all", q, func(items []plexItem, total int) (bool, error) {
		err := c.st.tx(func(tx *sql.Tx) error {
			for i := range items {
				if err := saveItem(tx, &items[i], p.mark+sec.Key); err != nil {
					return err
				}
				if err := saveState(tx, u.ID, &items[i], run); err != nil {
					return err
				}
			}
			return nil
		})
		done += len(items)
		c.step(label, done, total)
		return true, err
	})
}

func saveItem(tx *sql.Tx, it *plexItem, section string) error {
	var res, vc string
	var size int64
	for i, m := range it.Media {
		if i == 0 {
			res, vc = strings.ToLower(m.Resolution), strings.ToLower(m.VideoCodec)
		}
		for _, pt := range m.Part {
			size += int64(pt.Size)
		}
	}
	var imdb, tmdb, tvdb string
	for _, g := range it.Guids {
		k, v, _ := strings.Cut(g.ID, "://")
		switch k {
		case "imdb":
			imdb = v
		case "tmdb":
			tmdb = v
		case "tvdb":
			tvdb = v
		}
	}
	showKey, showTitle, season, episode := it.ShowKey, it.ShowTitle, int(it.Season), int(it.Index)
	if it.Type == "album" {
		showKey, showTitle = it.ParentKey, it.ParentTitle
	}
	if it.Type == "season" {
		showKey, season, episode = it.ParentKey, int(it.Index), 0
	}
	sortTitle := it.TitleSort
	if sortTitle == "" {
		sortTitle = it.Title
	}
	_, err := tx.Exec(`INSERT INTO items(key,section,type,guid,title,sort_title,year,summary,studio,content_rating,rating,audience,duration,
 added_at,updated_at,released,thumb,art,show_key,show_title,season,episode,leaf_count,resolution,vcodec,size,imdb,tmdb,tvdb,parent_key)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
 ON CONFLICT(key) DO UPDATE SET section=excluded.section,type=excluded.type,guid=excluded.guid,title=excluded.title,sort_title=excluded.sort_title,
 year=excluded.year,summary=excluded.summary,studio=excluded.studio,content_rating=excluded.content_rating,rating=excluded.rating,
 audience=excluded.audience,duration=excluded.duration,added_at=excluded.added_at,updated_at=excluded.updated_at,released=excluded.released,
 thumb=excluded.thumb,art=excluded.art,show_key=excluded.show_key,show_title=excluded.show_title,season=excluded.season,episode=excluded.episode,
 leaf_count=excluded.leaf_count,resolution=excluded.resolution,vcodec=excluded.vcodec,size=excluded.size,
 parent_key=excluded.parent_key,imdb=excluded.imdb,tmdb=excluded.tmdb,tvdb=excluded.tvdb`,
		it.RatingKey, section, it.Type, it.GUID, it.Title, sortTitle, int(it.Year), it.Summary, it.Studio, it.ContentRating,
		float64(it.Rating), float64(it.Audience), int64(it.Duration), int64(it.AddedAt), int64(it.UpdatedAt), it.Released, it.Thumb, it.Art,
		showKey, showTitle, season, episode, int(it.LeafCount), res, vc, size, imdb, tmdb, tvdb, it.ParentKey)
	return err
}

func saveState(tx *sql.Tx, userID int64, it *plexItem, run int64) error {
	_, err := tx.Exec(`INSERT INTO state(user_id,key,views,offset,last_viewed,rating,viewed_leaves,run,skips,last_rated) VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(user_id,key) DO UPDATE SET
 views=excluded.views,offset=excluded.offset,last_viewed=excluded.last_viewed,rating=excluded.rating,viewed_leaves=excluded.viewed_leaves,run=excluded.run,skips=excluded.skips,last_rated=excluded.last_rated`,
		userID, it.RatingKey, int(it.ViewCount), int64(it.ViewOffset), int64(it.LastViewedAt), float64(it.UserRating), int(it.ViewedLeaves), run, int(it.Skips), int64(it.LastRatedAt))
	return err
}

// details keeps the full Plex record of everything new or changed. Plex's
// library lists shorten genres and cast, so the tags come from here.
func (c *copier) details(ctx context.Context, p *plexClient) error {
	rows, err := c.st.db.Query(`SELECT key FROM items WHERE detail_at<>max(updated_at,1) AND (CASE WHEN ?1='' THEN key GLOB '[0-9]*' ELSE substr(key,1,length(?1))=?1 END) ORDER BY type IN('episode','track','photo'),added_at DESC`, p.mark)
	if err != nil {
		return err
	}
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	const size = 40
	for start := 0; start < len(keys); start += size {
		c.step("Full records", start, len(keys))
		batch := keys[start:min(start+size, len(keys))]
		var r struct {
			MediaContainer struct {
				Metadata []json.RawMessage `json:"Metadata"`
			} `json:"MediaContainer"`
		}
		err := p.call(ctx, "GET", "/library/metadata/"+strings.Join(batch, ","),
			url.Values{"includeGuids": {"1"}, "includeMarkers": {"1"}, "includeChapters": {"1"}, "includeExtras": {"0"}}, &r)
		if err == errNotFound {
			continue // removed while copying
		}
		if err != nil {
			return err
		}
		err = c.st.tx(func(tx *sql.Tx) error {
			for _, raw := range r.MediaContainer.Metadata {
				if err := saveDetail(tx, p, raw); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func saveDetail(tx *sql.Tx, p *plexClient, raw json.RawMessage) error {
	var it plexItem
	if err := json.Unmarshal(raw, &it); err != nil {
		return err
	}
	p.addMark(&it)
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write(raw)
	zw.Close()
	if _, err := tx.Exec(`INSERT INTO details VALUES(?,?) ON CONFLICT(key) DO UPDATE SET json=excluded.json`, it.RatingKey, buf.Bytes()); err != nil {
		return err
	}
	if err := saveFacts(tx, &it); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE items SET detail_at=max(updated_at,1) WHERE key=?`, it.RatingKey)
	return err
}

// saveFacts keeps what rules and sorting need from a full record.
func saveFacts(tx *sql.Tx, it *plexItem) error {
	if _, err := tx.Exec(`DELETE FROM tags WHERE key=?`, it.RatingKey); err != nil {
		return err
	}
	for kind, tags := range map[string][]tag{"genre": it.Genre, "actor": it.Role, "director": it.Director, "writer": it.Writer, "country": it.Country, "label": it.Label, "producer": it.Producer, "audioLanguage": languages(it, 2), "subtitleLanguage": languages(it, 3), "hdr": hdr(it),
		"mood": it.Mood, "style": it.Style, "format": it.Format, "albumType": it.Subformat, "hdrFormat": hdrFormats(it), "audioLayout": layouts(it), "subtitleFormat": subtitleFormats(it), "atmos": atmos(it)} {
		for _, t := range tags {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO tags VALUES(?,?,?)`, it.RatingKey, kind, t.Tag); err != nil {
				return err
			}
		}
	}
	var m media
	if len(it.Media) > 0 {
		m = it.Media[0]
	}
	file := ""
	if len(m.Part) > 0 {
		file = m.Part[0].File
	}
	var rs []struct {
		Image string
		Value num
	}
	json.Unmarshal(it.Ratings, &rs)
	score := map[string]float64{}
	for _, r := range rs {
		score[strings.Split(strings.Replace(r.Image, "://image.rating", ":", 1), ".")[0]] = float64(r.Value)
		if strings.HasPrefix(r.Image, "rottentomatoes://image.rating.") {
			k := "critics"
			if strings.HasSuffix(r.Image, "upright") || strings.HasSuffix(r.Image, "spilled") {
				k = "audience"
			}
			score[k] = float64(r.Value)
		}
	}
	_, err := tx.Exec(`UPDATE items SET acodec=?,container=?,channels=?,bitrate=?,height=?,original=?,edition=?,versions=?,age=?,popularity=?,trashed=?,file=?,r_imdb=?,r_tmdb=?,r_critics=?,r_audience=? WHERE key=?`,
		strings.ToLower(m.AudioCodec), strings.ToLower(m.Container), int(m.Channels), int(m.Bitrate), int(m.Height), it.Original, it.Edition, len(it.Media), int(it.Age), int64(it.Popularity), it.DeletedAt > 0, file,
		score["imdb:"], score["themoviedb:"], score["critics"], score["audience"], it.RatingKey)
	return err
}

// refreshFacts works facts out again from the records already here, after an
// update that keeps more of them. Plex isn't asked.
func (s *store) refreshFacts() error {
	const version = "2"
	if s.kv("facts") == version {
		return nil
	}
	rows, err := s.db.Query(`SELECT key FROM details`)
	if err != nil {
		return err
	}
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, k)
	}
	rows.Close()
	for batch := range slices.Chunk(keys, 300) {
		var its []*plexItem
		for _, k := range batch {
			raw, err := s.detail(k)
			it := &plexItem{}
			if err != nil || json.Unmarshal(raw, it) != nil {
				continue
			}
			it.RatingKey = k
			its = append(its, it)
		}
		if err := s.tx(func(tx *sql.Tx) error {
			for _, it := range its {
				if err := saveFacts(tx, it); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return s.setKV("facts", version)
}

func eachStream(it *plexItem, fn func(stream) string) (out []tag) {
	for _, m := range it.Media {
		for _, p := range m.Part {
			for _, s := range p.Stream {
				if v := fn(s); v != "" {
					out = append(out, tag{Tag: v})
				}
			}
		}
	}
	return out
}

func hdrFormats(it *plexItem) []tag {
	return append(eachStream(it, func(s stream) string {
		switch {
		case s.Type != 1:
			return ""
		case s.DOVI:
			return "Dolby Vision"
		case s.HDR10P:
			return "HDR10+"
		case s.ColorTrc == "smpte2084":
			return "HDR10"
		case s.ColorTrc == "arib-std-b67":
			return "HLG"
		}
		return ""
	}), eachStream(it, func(s stream) string {
		// Dolby Vision files may carry HDR10+ as well.
		if s.Type == 1 && s.DOVI && s.HDR10P {
			return "HDR10+"
		}
		return ""
	})...)
}

func layouts(it *plexItem) []tag {
	return eachStream(it, func(s stream) string {
		if s.Type == 2 {
			return s.Layout
		}
		return ""
	})
}

func subtitleFormats(it *plexItem) []tag {
	return eachStream(it, func(s stream) string {
		if s.Type == 3 {
			return s.Codec
		}
		return ""
	})
}

func atmos(it *plexItem) []tag {
	return eachStream(it, func(s stream) string {
		if s.Type == 2 && strings.Contains(strings.ToLower(s.Profile+s.Title+s.Display), "atmos") {
			return "yes"
		}
		return ""
	})
}

func languages(it *plexItem, streamType num) (out []tag) {
	for _, m := range it.Media {
		for _, p := range m.Part {
			for _, s := range p.Stream {
				if s.Type == streamType && s.Language != "" {
					out = append(out, tag{Tag: s.Language})
				}
			}
		}
	}
	return out
}

func hdr(it *plexItem) []tag {
	for _, m := range it.Media {
		for _, p := range m.Part {
			for _, s := range p.Stream {
				if s.Type == 1 && (s.DOVI || s.ColorTrc == "smpte2084" || s.ColorTrc == "arib-std-b67") {
					return []tag{{Tag: "yes"}}
				}
			}
		}
	}
	return nil
}

// detail reads a full record from the local copy.
func (s *store) detail(key string) (json.RawMessage, error) {
	var b []byte
	if err := s.db.QueryRow(`SELECT json FROM details WHERE key=?`, key).Scan(&b); err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}

// saveList stores a list copied from Plex. A list edited or removed in
// Frontarr is left alone.
func (c *copier) saveList(u *user, kind, key, name, plexSettings, rules, note string, items []plexItem) error {
	return c.st.tx(func(tx *sql.Tx) error {
		source := "plex"
		if kind == "collection" || kind == "watchlist" {
			source = kind
		}
		var id int64
		var edited, hidden bool
		err := tx.QueryRow(`SELECT id,edited,hidden FROM lists WHERE user_id=? AND source=? AND source_key=?`, u.ID, source, key).Scan(&id, &edited, &hidden)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if edited || hidden {
			_, err := tx.Exec(`UPDATE lists SET plex=? WHERE id=? AND plex<>?`, plexSettings, id, plexSettings)
			return err
		}
		// Nothing new from Plex: leave it, so the lists page kept ready stays
		// ready and nothing is written for nothing.
		if id != 0 && copiedSame(tx, id, kind, name, rules, plexSettings, note, items) {
			return nil
		}
		if id == 0 {
			r, err := tx.Exec(`INSERT INTO lists(user_id,source,source_key) VALUES(?,?,?)`, u.ID, source, key)
			if err != nil {
				return err
			}
			id, _ = r.LastInsertId()
		}
		if _, err := tx.Exec(`UPDATE lists SET name=?,kind=?,rules=?,plex=?,note=?,updated_at=? WHERE id=?`, name, kind, rules, plexSettings, note, time.Now().Unix(), id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM list_items WHERE list_id=?`, id); err != nil {
			return err
		}
		for i, it := range items {
			if _, err := tx.Exec(`INSERT INTO list_items VALUES(?,?,?,?,?,?,?)`, id, i, it.RatingKey, it.GUID, it.Title, int(it.Year), it.Type); err != nil {
				return err
			}
		}
		return nil
	})
}

// copiedSame: the stored list is already what Plex gave.
func copiedSame(tx *sql.Tx, id int64, kind, name, rules, plexSettings, note string, items []plexItem) bool {
	var n int
	if tx.QueryRow(`SELECT count(*) FROM lists WHERE id=? AND name IS ? AND kind IS ? AND rules IS ? AND plex IS ? AND note IS ?`, id, name, kind, rules, plexSettings, note).Scan(&n) != nil || n == 0 {
		return false
	}
	rows, err := tx.Query(`SELECT ifnull(key,''),ifnull(guid,''),ifnull(title,''),ifnull(year,0),ifnull(type,'') FROM list_items WHERE list_id=? ORDER BY pos`, id)
	if err != nil {
		return false
	}
	defer rows.Close()
	i := 0
	for rows.Next() {
		var k, g, t, typ string
		var y int
		if rows.Scan(&k, &g, &t, &y, &typ) != nil || i >= len(items) {
			return false
		}
		it := items[i]
		if k != it.RatingKey || g != it.GUID || t != it.Title || y != int(it.Year) || typ != it.Type {
			return false
		}
		i++
	}
	return rows.Err() == nil && i == len(items)
}

// dropLists removes copied lists that no longer exist on Plex, except ones
// edited here.
func (c *copier) dropLists(u *user, source, mark string, seen []string) error {
	js, _ := json.Marshal(append([]string{""}, seen...))
	return c.st.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM lists WHERE user_id=? AND source=? AND edited=0 AND (CASE WHEN ?='' THEN source_key GLOB '[0-9]*' ELSE substr(source_key,1,?)=? END) AND source_key NOT IN (SELECT value FROM json_each(?))`, u.ID, source, mark, len(mark), mark, string(js)); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM list_items WHERE list_id NOT IN (SELECT id FROM lists)`)
		return err
	})
}

func (c *copier) listItems(ctx context.Context, p *plexClient, path string) ([]plexItem, error) {
	var out []plexItem
	err := p.all(ctx, path, nil, func(items []plexItem, _ int) (bool, error) {
		out = append(out, items...)
		return true, nil
	})
	return out, err
}

func (c *copier) collections(ctx context.Context, p *plexClient, u *user, secs []section) error {
	var seen []string
	for _, sec := range secs {
		if sec.Type == "photo" {
			continue
		}
		cols, err := c.listItems(ctx, p, "/library/sections/"+url.PathEscape(sec.Key)+"/collections")
		if err != nil {
			return err
		}
		for i, col := range cols {
			c.step("Collections: "+sec.Title, i, len(cols))
			items, err := c.listItems(ctx, p, "/library/collections/"+url.PathEscape(col.RatingKey)+"/children")
			if err != nil && err != errNotFound {
				return fmt.Errorf("%s: %w", col.Title, err)
			}
			filter, rules, note := "", "", ""
			if col.Smart != 0 {
				filter, rules, note = c.logic(ctx, p, u, "/library/collections/"+url.PathEscape(col.RatingKey), col, items)
			}
			if err := c.saveList(u, "collection", col.RatingKey, col.Title, filter, rules, note, items); err != nil {
				return err
			}
			seen = append(seen, col.RatingKey)
		}
	}
	return c.dropLists(u, "collection", p.mark, seen)
}

func (c *copier) playlists(ctx context.Context, p *plexClient, u *user) error {
	lists, err := c.listItems(ctx, p, "/playlists")
	if err != nil {
		return err
	}
	var seen []string
	for i, l := range lists {
		if l.PlaylistType == "photo" || c.st.isMirror(p.mark+l.RatingKey) {
			continue // Frontarr's own copies of its playlists stay out
		}
		c.step("Playlists", i, len(lists))
		key := url.PathEscape(l.RatingKey)
		items, err := c.listItems(ctx, p, "/playlists/"+key+"/items")
		if err != nil && err != errNotFound {
			return fmt.Errorf("%s: %w", l.Title, err)
		}
		kind, filter, rules, note := "fixed", "", "", ""
		if l.Smart != 0 {
			kind = "smart"
			filter, rules, note = c.logic(ctx, p, u, "/playlists/"+key, l, items)
		}
		if err := c.saveList(u, kind, l.RatingKey, l.Title, filter, rules, note, items); err != nil {
			return err
		}
		seen = append(seen, l.RatingKey)
	}
	return c.dropLists(u, "plex", p.mark, seen)
}

// logic copies what makes a smart list smart: always Plex's own filter, and
// editable rules when they can be proven to mean the same thing. A list with
// a filter but no rules is answered by running the filter on Plex.
func (c *copier) logic(ctx context.Context, p *plexClient, u *user, path string, l plexItem, items []plexItem) (filter, rules, note string) {
	filter = l.Content
	// The filter may only be in the list's own record.
	if mc, err := p.get(ctx, path, nil); err == nil && len(mc.Metadata) > 0 && mc.Metadata[0].Content != "" {
		filter = mc.Metadata[0].Content
	}
	// Plex doesn't list what's in a smart collection, so its filter is asked.
	if len(items) == 0 {
		if l, err := plexLive(ctx, p, filter); err == nil {
			items = l
		}
	}
	sm, err := fromPlexFilter(ctx, p, filter)
	if err == nil {
		err = c.sameAs(u, sm, items)
	}
	if err != nil {
		return filter, "", "This list runs Plex's own rules, live, each time you open it. They can't be edited here yet: " + err.Error() + "."
	}
	b, _ := json.Marshal(sm)
	return filter, string(b), ""
}

// sameAs checks translated rules against what Plex itself says is in the
// playlist, so a wrong translation is never shown as the real thing.
func (c *copier) sameAs(u *user, sm *smart, items []plexItem) error {
	got, err := c.st.smartKeys(u.ID, sm)
	if err != nil {
		return err
	}
	if len(got) != len(items) {
		return fmt.Errorf("the translated rules found %d titles and Plex has %d", len(got), len(items))
	}
	if sm.Sort == "random" && sm.Limit > 0 {
		return nil
	}
	for _, it := range items {
		if !got[it.RatingKey] {
			return fmt.Errorf("the translated rules found different titles than Plex")
		}
	}
	return nil
}

// watchlistItems reads the whole watchlist from Plex's online service. That
// refuses (400) to give many titles at once, and how many is not written
// anywhere, so a refusal is asked again for fewer.
func watchlistItems(ctx context.Context, p *plexClient) ([]plexItem, error) {
	out, sizes := []plexItem{}, []int{50, 20, 10}
	for {
		mc, err := p.get(ctx, "/library/sections/watchlist/all", url.Values{"X-Plex-Container-Start": {strconv.Itoa(len(out))}, "X-Plex-Container-Size": {strconv.Itoa(sizes[0])}})
		var no plexNo
		if errors.As(err, &no) && no.code == 400 && len(sizes) > 1 {
			sizes = sizes[1:]
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, mc.Metadata...)
		// A page may be shorter than asked for, so Plex's own total decides.
		if len(mc.Metadata) == 0 || len(out) >= int(mc.TotalSize) && (mc.TotalSize > 0 || len(mc.Metadata) < sizes[0]) {
			return out, nil
		}
	}
}

func (c *copier) watchlist(ctx context.Context, u *user, clientID string) error {
	c.step("Watchlist", 0, 0)
	items, err := watchlistItems(ctx, newPlex(plexDiscover, u.AccountToken, clientID))
	if err != nil {
		return err
	}
	for i := range items {
		items[i].RatingKey = "" // an online id, not one from this server; matched by guid
	}
	return c.saveList(u, "watchlist", "watchlist", "Watchlist", "", "", "", items)
}

func (c *copier) history(ctx context.Context, p *plexClient) error {
	done := 0
	complete := c.st.kv("history_complete") != ""
	err := p.all(ctx, "/status/sessions/history/all", url.Values{"sort": {"viewedAt:desc"}}, func(items []plexItem, total int) (bool, error) {
		added := int64(0)
		err := c.st.tx(func(tx *sql.Tx) error {
			for _, it := range items {
				if it.HistoryKey == "" {
					continue
				}
				r, err := tx.Exec(`INSERT OR IGNORE INTO plays VALUES(?,?,?,?,?,?,?,?,?)`, it.HistoryKey, int64(it.AccountID), it.RatingKey, it.Type, it.Title,
					it.ShowTitle, int(it.Season), int(it.Index), int64(it.ViewedAt))
				if err != nil {
					return err
				}
				n, _ := r.RowsAffected()
				added += n
			}
			return nil
		})
		done += len(items)
		c.step("Play history", done, total)
		// Newest first: after one complete copy, a page with nothing new is the end.
		return added > 0 || !complete, err
	})
	if err != nil {
		return err
	}
	return c.st.setKV("history_complete", "1")
}

// posters keeps the poster of every movie, show and season on disk.
func (c *copier) posters(ctx context.Context, p *plexClient) {
	if c.images == nil {
		return
	}
	rows, err := c.st.db.Query(`SELECT thumb FROM items WHERE thumb<>'' AND type NOT IN('episode','track','photo') AND (CASE WHEN ?1='' THEN key GLOB '[0-9]*' ELSE substr(key,1,length(?1))=?1 END) ORDER BY added_at DESC`, p.mark)
	if err != nil {
		return
	}
	var ts []string
	for rows.Next() {
		var t string
		rows.Scan(&t)
		ts = append(ts, t)
	}
	rows.Close()
	failed := 0
	for i, t := range ts {
		if i%20 == 0 {
			c.step("Posters", i, len(ts))
		}
		if _, err := c.images.get(ctx, p, t, "poster"); err != nil {
			if failed++; failed > 50 {
				log.Printf("posters: stopped after 50 failures: %v", err)
				return
			}
		}
	}
}
