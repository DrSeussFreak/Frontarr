package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// Live: Plex says what happens as it happens, over a websocket it keeps open
// for its own apps. Frontarr listens with the owner's sign-in and turns what
// matters (something plays or stops, a title arrives or changes, a scan ends)
// into the same looks the two-minute check does, only for what changed. Then
// it tells the pages and apps that are open, over GET /api/events, to ask
// again. The two-minute check stays: when the websocket is away, nothing is
// lost, it is only later.

const liveRoute = "/:/websockets/notifications"

var (
	liveWaitMin, liveWaitMax = time.Second, 5 * time.Minute // between tries to connect
	livePing                 = 30 * time.Second             // is Plex still there
	liveBeat                 = 25 * time.Second             // a line to the pages, so proxies keep the connection
	liveSteady               = time.Minute                  // while something plays, its place is read this often
	liveSettle               = time.Second                  // Plex writes the place down a moment after it says so
	// The sign-in travels in a header, and is dropped when Plex sends us elsewhere.
	liveDial = &http.Client{CheckRedirect: plexHTTP.CheckRedirect}
)

// notice is all a page is told: what kind of thing changed and which ids.
// Never names, never anything secret; the page asks for the rest as itself.
type notice struct {
	What    string   `json:"what"` // "state": watched or progress; "title": its details; "library": new titles or a scan; "all": ask again for whatever is shown; "prefs": this person's settings changed on another device
	Keys    []string `json:"keys,omitempty"`
	Section string   `json:"section,omitempty"`
}

type listener struct {
	user   int64
	ch     chan notice
	missed atomic.Bool // it was too slow for one; it is told to ask for everything
}

type liveSession struct {
	key, state string
	at         time.Time
}

type live struct {
	mu       sync.Mutex
	subs     map[*listener]struct{}
	sessions map[string]liveSession // what plays, by Plex's session
	queue    chan string            // titles whose place is to be read
	// What the next look covers.
	secs    map[string]bool // libraries with something new or changed
	all     bool            // a scan ended and Plex didn't say where
	titles  map[string]bool // titles Plex finished working on
	scanned map[string]bool // libraries whose scan ended
	scanAt  time.Time
}

func newLive() live {
	return live{subs: map[*listener]struct{}{}, sessions: map[string]liveSession{}, queue: make(chan string, 64),
		secs: map[string]bool{}, titles: map[string]bool{}, scanned: map[string]bool{}}
}

// ---- listening to Plex ----

// plexNote is one message from Plex. Numbers come as numbers or as text.
type plexNote struct {
	C struct {
		Playing []struct {
			Session string `json:"sessionKey"`
			Key     string `json:"ratingKey"`
			State   string `json:"state"`
		} `json:"PlaySessionStateNotification"`
		Timeline []struct {
			Identifier string `json:"identifier"`
			ItemID     num    `json:"itemID"`
			SectionID  num    `json:"sectionID"`
			Type       num    `json:"type"`
			State      num    `json:"state"`
		} `json:"TimelineEntry"`
		Activity []struct {
			Event    string `json:"event"`
			Activity struct {
				Type    string `json:"type"`
				Context struct {
					SectionID num `json:"librarySectionID"`
				} `json:"Context"`
			} `json:"Activity"`
		} `json:"ActivityNotification"`
		Status []struct {
			Title string `json:"title"`
			Name  string `json:"notificationName"`
		} `json:"StatusNotification"`
	} `json:"NotificationContainer"`
}

// liveOften keeps the connection to Plex, trying again with longer and longer
// waits. It says in the log when the connection comes or goes, not every try.
func (a *app) liveOften(ctx context.Context) {
	go a.liveWork(ctx)
	wait, said, before := liveWaitMin, "", false
	for ctx.Err() == nil {
		u := a.owner()
		if u == nil || u.CopiedAt == 0 || a.st.kv("plex_url") == "" {
			if !sleepCtx(ctx, min(30*time.Second, liveWaitMax)) { // nobody has signed in yet
				return
			}
			continue
		}
		connected, err := a.liveOnce(ctx, u, func() {
			log.Print("Plex's live events: listening")
			ran("live", nil)
			said = ""
			if before { // what happened meanwhile
				a.lookSoon("track")
				a.live.mu.Lock()
				a.live.all = true
				a.live.mu.Unlock()
				a.lookSoon("live")
			}
			before = true
		})
		if ctx.Err() != nil {
			return
		}
		if connected {
			wait = liveWaitMin
		}
		if err != nil && err.Error() != said {
			said = err.Error()
			log.Printf("Plex's live events: not connected (%s). The two-minute check carries on.", said)
			ran("live", errors.New(said+". The two-minute check carries on."))
		}
		if !sleepCtx(ctx, wait) {
			return
		}
		wait = min(wait*2, liveWaitMax)
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// liveOnce listens until the connection ends. The error never holds the
// sign-in: it isn't in the address, and it is taken out of the text besides.
func (a *app) liveOnce(ctx context.Context, u *user, onConnect func()) (connected bool, err error) {
	p := a.plex(u)
	clean := func(err error) error {
		s := err.Error()
		if p.token != "" {
			s = strings.ReplaceAll(s, p.token, "…")
		}
		return errors.New(s)
	}
	h := http.Header{}
	p.headers(h)
	dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	c, resp, err := websocket.Dial(dctx, p.base+liveRoute, &websocket.DialOptions{HTTPClient: liveDial, HTTPHeader: h})
	cancel()
	if err != nil {
		switch {
		case resp != nil && (resp.StatusCode == 401 || resp.StatusCode == 403):
			return false, errUnauthorized
		case resp != nil && resp.StatusCode != http.StatusSwitchingProtocols:
			return false, fmt.Errorf("Plex, or something in front of it, doesn't offer them here (HTTP %d)", resp.StatusCode)
		}
		return false, clean(err)
	}
	defer c.CloseNow()
	c.SetReadLimit(4 << 20)
	onConnect()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	why := ""   // set before stop, read after it
	go func() { // a connection can die without a word; and Plex's address can change
		for sleepCtx(ctx, livePing) {
			if strings.TrimRight(a.st.kv("plex_url"), "/") != p.base {
				why = "Plex's address changed"
				stop()
				return
			}
			pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			err := c.Ping(pctx)
			cancel()
			if err != nil {
				why = "Plex stopped answering"
				stop()
				return
			}
		}
	}()
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			if ctx.Err() != nil && why != "" {
				return true, errors.New(why)
			}
			return true, fmt.Errorf("the connection ended: %w", clean(err))
		}
		a.liveHeard(b)
	}
}

// liveHeard reads one message and plans what it calls for. It never waits.
func (a *app) liveHeard(b []byte) {
	var n plexNote
	if json.Unmarshal(b, &n) != nil {
		return
	}
	for _, s := range n.C.Playing {
		a.livePlaying(s.Session, s.Key, s.State)
	}
	l, look := &a.live, false
	l.mu.Lock()
	for _, t := range n.C.Timeline {
		// 5: Plex is done with the title. Playlists and collections come with the copy.
		if (t.Identifier != "" && t.Identifier != "com.plexapp.plugins.library") || t.State != 5 || t.ItemID <= 0 || t.SectionID <= 0 || t.Type == 15 || t.Type == 18 {
			continue
		}
		l.secs[strconv.Itoa(int(t.SectionID))] = true
		if len(l.titles) < 40 { // a big scan: the rest comes with the six-hourly copy
			l.titles[strconv.Itoa(int(t.ItemID))] = true
		}
		look = true
	}
	for _, x := range n.C.Activity {
		if x.Event != "ended" || x.Activity.Type != "library.update.section" {
			continue
		}
		if sec := int(x.Activity.Context.SectionID); sec > 0 {
			l.secs[strconv.Itoa(sec)], l.scanned[strconv.Itoa(sec)] = true, true
		} else {
			l.all = true
		}
		l.scanAt, look = time.Now(), true
	}
	for _, s := range n.C.Status {
		// Older servers only say this; newer ones said which library just before.
		if s.Name == "LIBRARY_UPDATE" && strings.Contains(strings.ToLower(s.Title), "complete") && time.Since(l.scanAt) > 30*time.Second {
			l.all, look = true, true
		}
	}
	l.mu.Unlock()
	if look {
		a.lookSoon("live")
	}
}

// livePlaying reads a title's place when it starts, pauses or stops anywhere
// on Plex, and once a minute while it plays. Plex repeats "playing" every few
// seconds; those are let go.
func (a *app) livePlaying(session, key, state string) {
	if key == "" || state == "buffering" || strings.Trim(key, "0123456789") != "" {
		return
	}
	l, now := &a.live, time.Now()
	l.mu.Lock()
	if len(l.sessions) > 200 {
		l.sessions = map[string]liveSession{}
	}
	was := l.sessions[session]
	read := was.state != state || was.key != key || now.Sub(was.at) >= liveSteady
	if state == "stopped" {
		delete(l.sessions, session)
	} else if read {
		l.sessions[session] = liveSession{key, state, now}
	}
	l.mu.Unlock()
	if !read {
		return
	}
	select {
	case l.queue <- key:
	default: // too much at once: the ordinary look takes it all
		a.lookSoon("track")
	}
	if state == "stopped" { // watched to the end, perhaps, and rated: the whole look tells the webhooks
		a.lookSoon("track")
	}
}

// liveWork reads the places livePlaying asked for, one at a time.
func (a *app) liveWork(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case key := <-a.live.queue:
			if !sleepCtx(ctx, liveSettle) {
				return
			}
			us, err := a.st.users()
			if err != nil {
				continue
			}
			for _, u := range us {
				if u.CopiedAt != 0 {
					a.liveRead(ctx, u, key)
				}
			}
		}
	}
}

type viewState struct {
	views        int
	offset, last int64
}

func (s *store) viewOf(userID int64, key string) (v viewState, ok bool) {
	return v, s.db.QueryRow(`SELECT views,offset,ifnull(last_viewed,0) FROM state WHERE user_id=? AND key=?`, userID, key).Scan(&v.views, &v.offset, &v.last) == nil
}

// liveRead brings one person's copy of one title in step with Plex, and tells
// their pages if it moved. Someone else watching changes nothing for them, so
// they hear nothing.
func (a *app) liveRead(ctx context.Context, u *user, key string) {
	if _, ok := a.st.viewOf(u.ID, key); !ok {
		return // not in this person's copy
	}
	var waiting int
	a.st.db.QueryRow(`SELECT count(*) FROM outbox WHERE user_id=?`, u.ID).Scan(&waiting)
	if waiting > 0 { // what's kept for Plex goes first, or Plex's answer would be the older one
		a.lookSoon("track")
		return
	}
	a.hooks.track.Lock()
	defer a.hooks.track.Unlock()
	before, _ := a.st.viewOf(u.ID, key)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	a.refresh(ctx, u, key)
	after, _ := a.st.viewOf(u.ID, key)
	if after == before {
		return
	}
	if after.views > before.views && time.Since(time.Unix(after.last, 0)) < 24*time.Hour {
		a.tell(event{Event: "watched"}, u, key) // as the two-minute check would have
	}
	a.changed(u, key)
}

// changed tells one person's pages that their watched state or place moved.
// The season and show above go along, for pages that show those.
func (a *app) changed(u *user, keys ...string) {
	a.syncDirty()
	if len(keys) == 0 || !a.live.listening(u.ID) {
		return
	}
	n := notice{What: "state"}
	if len(keys) <= 20 {
		seen := map[string]bool{}
		for _, k := range keys {
			var parent, show sql.NullString
			a.st.db.QueryRow(`SELECT parent_key,show_key FROM items WHERE key=?`, k).Scan(&parent, &show)
			for _, x := range []string{k, parent.String, show.String} {
				if x != "" && !seen[x] {
					seen[x] = true
					n.Keys = append(n.Keys, x)
				}
			}
		}
	}
	a.say(n, func(id int64) bool { return id == u.ID })
}

// changedUnder is for a mark made here in Frontarr, which Plex's events
// wouldn't bring to the person's other devices: the copy here is right before
// Plex speaks. A whole series, season, artist or album moves everything under
// it, so no ids are named and the pages ask again for what they show.
func (a *app) changedUnder(u *user, key string) {
	var kind string
	a.st.db.QueryRow(`SELECT type FROM items WHERE key=?`, key).Scan(&kind)
	switch kind {
	case "show", "season", "artist", "album":
		a.say(notice{What: "state"}, func(id int64) bool { return id == u.ID })
	default:
		a.changed(u, key)
	}
}

// liveTitles copies again the titles Plex finished working on that are
// already here: a new poster, a fixed match, a changed name. New ones come
// with the look that follows.
func (a *app) liveTitles(ctx context.Context, keys []string) {
	owner := a.owner()
	if owner == nil || len(keys) == 0 {
		return
	}
	p, saved := a.plex(owner), false
	for _, key := range keys {
		var sec string
		var was int64
		if a.st.db.QueryRow(`SELECT section,updated_at FROM items WHERE key=?`, key).Scan(&sec, &was) != nil {
			continue
		}
		it, err := p.item(ctx, key)
		if err != nil || int64(it.UpdatedAt) == was {
			continue
		}
		if err := a.st.tx(func(tx *sql.Tx) error { return saveItem(tx, it, sec) }); err != nil {
			log.Printf("copy of %s after Plex changed it: %v", key, err)
			continue
		}
		saved = true
		a.say(notice{What: "title", Keys: []string{key}}, func(id int64) bool {
			_, ok := a.st.viewOf(id, key)
			return ok
		})
	}
	if saved {
		if err := a.copier.details(ctx, p); err != nil {
			log.Printf("details after Plex changed titles: %v", err)
		}
	}
}

// take hands over what the next look should cover, and starts a new list.
// only is nil when every library is to be looked at.
func (l *live) take() (only map[string]bool, titles, scanned []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.all {
		only = l.secs
	}
	for k := range l.titles {
		titles = append(titles, k)
	}
	for k := range l.scanned {
		scanned = append(scanned, k)
	}
	l.secs, l.titles, l.scanned, l.all = map[string]bool{}, map[string]bool{}, map[string]bool{}, false
	return only, titles, scanned
}

// libraryNews tells one person's pages which libraries have something new, or
// were scanned. Only libraries that person sees.
func (a *app) libraryNews(u *user, secs []string) {
	a.syncDirty()
	if len(secs) == 0 || !a.live.listening(u.ID) {
		return
	}
	sees := map[string]bool{}
	for _, s := range a.sections(u) {
		sees[s["id"]] = true
	}
	told := map[string]bool{}
	for _, s := range secs {
		if sees[s] && !told[s] {
			told[s] = true
			a.say(notice{What: "library", Section: s}, func(id int64) bool { return id == u.ID })
		}
	}
}

// ---- telling the pages ----

const liveMostEach, liveMost = 12, 300 // open connections: one person's, everybody's

func (l *live) listening(userID int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for s := range l.subs {
		if s.user == userID {
			return true
		}
	}
	return false
}

// say hands a notice to every open page of the people it is for.
func (a *app) say(n notice, to func(userID int64) bool) {
	a.syncDirty()
	l := &a.live
	l.mu.Lock()
	var subs []*listener
	for s := range l.subs {
		subs = append(subs, s)
	}
	l.mu.Unlock()
	is := map[int64]bool{}
	for _, s := range subs {
		ok, asked := is[s.user]
		if !asked {
			ok = to == nil || to(s.user)
			is[s.user] = ok
		}
		if !ok {
			continue
		}
		select {
		case s.ch <- n:
		default:
			s.missed.Store(true)
		}
	}
}

// events is the pages' and apps' line to the server: server-sent events, one
// small JSON object each. Signed-in people only, and each hears only about
// their own watching and the libraries they see.
func (a *app) events(c *call) (any, error) {
	s := &listener{user: c.u.ID, ch: make(chan notice, 32)}
	l := &a.live
	l.mu.Lock()
	mine := 0
	for x := range l.subs {
		if x.user == s.user {
			mine++
		}
	}
	full := mine >= liveMostEach || len(l.subs) >= liveMost
	if !full {
		l.subs[s] = struct{}{}
	}
	l.mu.Unlock()
	if full {
		return nil, httpErr{429, "Too many pages are listening at once. Close one and try again."}
	}
	defer func() {
		l.mu.Lock()
		delete(l.subs, s)
		l.mu.Unlock()
		if c.lock != nil {
			c.lock.seen = time.Now().Unix() // listening isn't being here: the lock's clock is left alone
		}
	}()
	ticket := ""
	if ck, err := c.r.Cookie("frontarr"); err == nil {
		ticket = ck.Value
	}
	h := c.w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx would hold the lines back
	c.w.WriteHeader(200)
	rc := http.NewResponseController(c.w)
	send := func(line string) bool {
		rc.SetWriteDeadline(time.Now().Add(20 * time.Second)) // a page that stopped reading doesn't hold this up
		if _, err := io.WriteString(c.w, line); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	data := func(n notice) bool {
		b, _ := json.Marshal(n)
		return send("data: " + string(b) + "\n\n")
	}
	if !send("retry: 5000\n") || !data(notice{What: "hello"}) {
		return nil, nil
	}
	beat := time.NewTicker(liveBeat)
	defer beat.Stop()
	for {
		select {
		case <-c.r.Context().Done():
			return nil, nil
		case n := <-s.ch:
			if !data(n) {
				return nil, nil
			}
		case <-beat.C:
			if ticket != "" { // signed out, switched to someone else, or locked since: the line ends
				if u, err := a.st.sessionUser(ticket); err != nil || u == nil || u.ID != s.user {
					return nil, nil
				}
				if lk, err := a.st.lockOf(ticket); err == nil && lk != nil && lk.Locked {
					return nil, nil
				}
			}
			if s.missed.Swap(false) && !data(notice{What: "all"}) || !send(": still here\n\n") {
				return nil, nil
			}
		}
	}
}
