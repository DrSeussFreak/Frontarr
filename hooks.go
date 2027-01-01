package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Webhooks. Going out: Frontarr tells other programs what happens. Coming in:
// Plex and the *arr apps say that something changed, and Frontarr looks at
// once. What a message says is never trusted; it only sets off that look.

var hookEvents = [][2]string{{"started", "Started playing"}, {"paused", "Paused"}, {"resumed", "Carried on"}, {"stopped", "Stopped"}, {"watched", "Watched"},
	{"rated", "Rated"}, {"added", "Added to the library"}, {"recorded", "Recording finished"}, {"recordfail", "Recording failed"}, {"offline", "Plex stopped answering"}, {"online", "Plex is back"}}

type hook struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Kind   string   `json:"kind"` // json, discord, ntfy or backtrackarr
	URL    string   `json:"url"`
	Secret string   `json:"secret"`
	Events []string `json:"events"`
	On     bool     `json:"on"`
	// Kind backtrackarr: BackTrackarr posts to one of its Discord channels, so
	// no address or token is kept here. Gone means BackTrackarr no longer has
	// the channel: nothing is sent until another is chosen.
	Channel     string `json:"channel,omitempty"`
	ChannelName string `json:"channel_name,omitempty"`
	Gone        bool   `json:"gone,omitempty"`
}

type hookNote struct {
	At   int64  `json:"at"`
	Name string `json:"name"`
	What string `json:"what"`
	OK   bool   `json:"ok"`
}

type hooks struct {
	mu      sync.Mutex
	save    sync.Mutex // one change to the saved hooks at a time
	track   sync.Mutex // one look at what was watched at a time
	log     []hookNote // newest first: what was sent
	came    []hookNote // newest first: what arrived
	playing map[string]string
	seen    map[string]time.Time // watched, told already
	soon    map[string]bool
	waiting int
	rec     map[string]string // recordings in progress: id -> name
	recBad  map[string]bool   // failed recordings, told already
}

type event struct {
	Event    string  `json:"event"`
	Text     string  `json:"text"`
	At       int64   `json:"at"`
	User     string  `json:"user,omitempty"`
	Item     *card   `json:"item,omitempty"`
	Position int64   `json:"position,omitempty"` // milliseconds
	Rating   float64 `json:"rating,omitempty"`
	Count    int     `json:"count,omitempty"`
	App      string  `json:"app"`

	show, movie string // what was recorded, for BackTrackarr
}

var hookHTTP = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var hookWaits = []time.Duration{0, 10 * time.Second, time.Minute, 10 * time.Minute}

// How long after a message to look: Plex needs a moment to finish, and after
// an *arr import it still has to notice the file.
// "live": Plex itself said, over its live events, that it is done (live.go).
var lookAfter = map[string][]time.Duration{"track": {3 * time.Second}, "add": {20 * time.Second}, "arr": {45 * time.Second, 4 * time.Minute}, "live": {4 * time.Second}}

func note(l *[]hookNote, n hookNote) {
	*l = append([]hookNote{n}, *l...)
	if len(*l) > 30 {
		*l = (*l)[:30]
	}
}

func (a *app) hookList() (out []hook) {
	json.Unmarshal([]byte(a.st.kv("hooks")), &out)
	return out
}

// ---- going out ----

func named1(c *card) string {
	switch {
	case c == nil:
		return "something"
	case c.Type == "episode":
		return fmt.Sprintf("%s S%02dE%02d, %s", c.Show, c.Season, c.Episode, c.Title)
	case c.Show != "":
		return c.Title + " by " + c.Show
	case c.Type == "movie" && c.Year > 0:
		return fmt.Sprintf("%s (%d)", c.Title, c.Year)
	}
	return c.Title
}

func (a *app) cardOf(u *user, key string) *card {
	if cs, err := a.st.cardsByKeys(u.ID, []string{key}); err == nil && len(cs) == 1 {
		return &cs[0]
	}
	return nil
}

// tell sends an event to every hook that asked for it. It never waits.
func (a *app) tell(e event, u *user, key string) {
	var to []hook
	for _, h := range a.hookList() {
		if h.On && !h.Gone && slices.Contains(h.Events, e.Event) {
			to = append(to, h)
		}
	}
	if e.Event == "watched" { // Plex repeats what was already told from here
		id := fmt.Sprint(u.ID, " ", key)
		a.hooks.mu.Lock()
		for k, t := range a.hooks.seen {
			if time.Since(t) > 10*time.Minute {
				delete(a.hooks.seen, k)
			}
		}
		_, again := a.hooks.seen[id]
		a.hooks.seen[id] = time.Now()
		a.hooks.mu.Unlock()
		if again {
			return
		}
	}
	a.feedAdd(e, key) // the apps' notifications
	if len(to) == 0 {
		return
	}
	e.At, e.App = time.Now().Unix(), "Frontarr"
	if u != nil {
		e.User = u.Name
		if key != "" {
			e.Item = a.cardOf(u, key)
		}
	}
	if e.Text == "" {
		what := map[string]string{"started": "started", "paused": "paused", "resumed": "carried on with", "stopped": "stopped", "watched": "watched", "rated": "rated"}[e.Event]
		e.Text = a.shown(e.User) + " " + what + " " + named1(e.Item)
		if e.Event == "rated" {
			e.Text += fmt.Sprintf(": %g out of 10", e.Rating)
		}
	}
	for _, h := range to {
		a.hooks.mu.Lock()
		full := a.hooks.waiting >= 200
		if !full {
			a.hooks.waiting++
		}
		a.hooks.mu.Unlock()
		if full {
			log.Printf("webhook %s: too many are waiting, one was dropped", h.Name)
			continue
		}
		go func() {
			defer func() { a.hooks.mu.Lock(); a.hooks.waiting--; a.hooks.mu.Unlock() }()
			a.sendHook(h, e, hookWaits)
		}()
	}
}

// sendHook tries until it's delivered or the tries run out.
func (a *app) sendHook(h hook, e event, waits []time.Duration) (err error) {
	for _, w := range waits {
		time.Sleep(w)
		var retry bool
		if retry, err = a.postHook(h, e); err == nil || !retry {
			break
		}
	}
	n := hookNote{At: time.Now().Unix(), Name: h.Name, What: e.Text, OK: err == nil}
	if err != nil {
		n.What += " · " + err.Error()
	}
	a.hooks.mu.Lock()
	note(&a.hooks.log, n)
	a.hooks.mu.Unlock()
	a.remember("hook", h.Name, n.What, n.OK)
	return err
}

// postChannel hands the message to BackTrackarr, which posts it to Discord.
// When BackTrackarr says the channel is gone, the hook is marked and stays
// quiet until another channel is chosen.
func (a *app) postChannel(h hook, e event) (retry bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err = a.btk().send(ctx, "POST", "/api/frontarr/notify", nil, map[string]any{"channel": h.Channel, "title": e.Text}, &map[string]any{})
	var he httpErr
	if err == nil || !errors.As(err, &he) {
		return err != nil, err
	}
	if he.code == 404 {
		a.hooks.save.Lock()
		all := a.hookList()
		// Only if it still points at that channel: another may have been chosen meanwhile.
		if i := slices.IndexFunc(all, func(x hook) bool { return x.ID == h.ID && x.Channel == h.Channel }); i >= 0 && !all[i].Gone {
			all[i].Gone = true
			a.keepHooks(all)
		}
		a.hooks.save.Unlock()
		return false, errors.New("BackTrackarr no longer has that Discord channel. Choose a new one")
	}
	return he.code == 502, errors.New(strings.TrimSuffix(he.msg, "."))
}

func (a *app) postHook(h hook, e event) (retry bool, err error) {
	if h.Kind == "backtrackarr" {
		return a.postChannel(h, e)
	}
	var body []byte
	typ := "application/json"
	switch h.Kind {
	case "discord":
		body, _ = json.Marshal(map[string]any{"content": e.Text, "allowed_mentions": map[string]any{"parse": []string{}}})
	case "ntfy":
		body, typ = []byte(e.Text), "text/plain; charset=utf-8"
	default:
		body, _ = json.Marshal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, "POST", h.URL, bytes.NewReader(body))
	if err != nil {
		return false, errors.New("that address can't be used")
	}
	r.Header.Set("Content-Type", typ)
	r.Header.Set("User-Agent", "Frontarr/"+version)
	if h.Kind == "ntfy" {
		r.Header.Set("Title", "Frontarr")
	}
	if h.Secret != "" {
		m := hmac.New(sha256.New, []byte(h.Secret))
		m.Write(body)
		r.Header.Set("X-Frontarr-Signature", "sha256="+hex.EncodeToString(m.Sum(nil)))
	}
	res, err := hookHTTP.Do(r)
	if err != nil {
		return true, errors.New("no answer") // the error itself names the address, which can hold a key
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	if res.StatusCode/100 != 2 {
		return res.StatusCode >= 500 || res.StatusCode == 429, fmt.Errorf("refused (%d)", res.StatusCode)
	}
	return false, nil
}

// heard turns progress reports, which repeat, into single events.
func (a *app) heard(u *user, key, session, state, live string, at, duration int64) {
	id := fmt.Sprint(u.ID, " ", session, " ", key)
	a.hooks.mu.Lock()
	was := a.hooks.playing[id]
	if len(a.hooks.playing) > 500 {
		a.hooks.playing = map[string]string{}
	}
	if state == "stopped" {
		delete(a.hooks.playing, id)
	} else {
		a.hooks.playing[id] = state
	}
	a.hooks.mu.Unlock()
	if was == state || (was == "" && state != "playing") {
		return
	}
	e := event{Event: map[string]string{"playing": "started", "paused": "paused", "stopped": "stopped"}[state], Position: at}
	if was == "paused" && state == "playing" {
		e.Event = "resumed"
	}
	if live != "" {
		e.Text = a.shown(u.Name) + " " + map[string]string{"started": "started", "paused": "paused", "resumed": "carried on with", "stopped": "stopped"}[e.Event] + " Live TV"
	}
	a.tell(e, u, key)
	if state == "stopped" && live == "" && duration > 0 && at >= duration*9/10 {
		a.tell(event{Event: "watched"}, u, key)
	}
}

// tellAdded tells what came into the owner's own library since last time.
func (a *app) tellAdded(u *user) {
	if !u.Owner {
		return
	}
	var newest int64
	a.st.db.QueryRow(`SELECT ifnull(max(added_at),0) FROM items WHERE key GLOB '[0-9]*' AND added_at<=?`, time.Now().Add(time.Hour).Unix()).Scan(&newest)
	var since int64
	fmt.Sscan(a.st.kv("hooks_added"), &since)
	if newest == since || newest == 0 {
		return
	}
	if err := a.st.setKV("hooks_added", fmt.Sprint(newest)); err != nil || since == 0 {
		return // the first time, everything would be new
	}
	rows, err := a.st.db.Query(`SELECT max(key),count(*),max(show_title),type FROM items WHERE type IN('movie','episode','album') AND key GLOB '[0-9]*' AND added_at>? AND added_at<=?
 GROUP BY CASE type WHEN 'episode' THEN 'e'||show_key ELSE key END ORDER BY max(added_at) DESC`, since, newest)
	if err != nil {
		log.Printf("what's new: %v", err)
		return
	}
	type fresh struct {
		key, show, typ string
		n              int
	}
	var all []fresh
	for rows.Next() {
		var f fresh
		if rows.Scan(&f.key, &f.n, &f.show, &f.typ) == nil {
			all = append(all, f)
		}
	}
	rows.Close()
	for i, f := range all {
		if i == 10 {
			more := event{Event: "added", Count: len(all) - 10, Text: "Added 1 more title"}
			if more.Count > 1 {
				more.Text = fmt.Sprintf("Added %d more titles", more.Count)
			}
			a.tell(more, nil, "")
			break
		}
		e := event{Event: "added", Count: f.n, Text: "Added " + named1(a.cardOf(u, f.key))}
		if f.n > 1 {
			e.Text = fmt.Sprintf("Added %d episodes of %s", f.n, f.show)
		}
		a.tell(e, u, f.key)
	}
}

// ---- coming in ----

func (a *app) hookIn(w http.ResponseWriter, r *http.Request) {
	want := a.st.kv("hook_in")
	if want == "" || subtle.ConstantTimeCompare([]byte(hashToken(want)), []byte(hashToken(r.PathValue("token")))) != 1 {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20) // Plex adds a picture
	var in struct {
		Event     string `json:"event"`     // Plex
		EventType string `json:"eventType"` // the *arr apps
		App       string `json:"instanceName"`
		URL       string `json:"applicationUrl"`
	}
	var err error
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		if err = r.ParseMultipartForm(1 << 20); err == nil {
			err = json.Unmarshal([]byte(r.FormValue("payload")), &in)
			r.MultipartForm.RemoveAll()
		}
	} else {
		err = json.NewDecoder(r.Body).Decode(&in)
	}
	if err != nil || in.Event+in.EventType == "" {
		http.Error(w, "Frontarr couldn't read that.", 400)
		return
	}
	from, what := "Plex", in.Event
	if in.EventType != "" {
		from, what = a.hookFrom(in.App, in.URL), in.EventType
		if from == "" {
			from = "Another app"
		}
	}
	a.hooks.mu.Lock()
	note(&a.hooks.came, hookNote{At: time.Now().Unix(), Name: short(from), What: short(what), OK: true})
	a.hooks.mu.Unlock()
	switch {
	case strings.HasPrefix(in.Event, "library."):
		a.lookSoon("add")
	case strings.HasPrefix(in.Event, "media."):
		a.lookSoon("track")
	case in.EventType != "" && !strings.EqualFold(in.EventType, "test") && !strings.EqualFold(in.EventType, "grab") && !strings.HasPrefix(strings.ToLower(in.EventType), "health"):
		a.lookSoon("arr")
	}
	w.WriteHeader(204)
}

// hookFrom names the app a message came from. Every copy of Radarr calls
// itself "Radarr" until told otherwise, so its own address, when it sends one,
// says which copy it is.
func (a *app) hookFrom(name, address string) string {
	host := func(s string) string {
		u, err := url.Parse(strings.TrimSpace(s))
		if err != nil || u.Host == "" {
			return ""
		}
		return strings.ToLower(u.Host + strings.TrimRight(u.Path, "/"))
	}
	at := host(address)
	if at == "" {
		return name
	}
	for n, c := range a.ownArrs() {
		if host(c.URL) == at {
			return arrLabel(n, c)
		}
	}
	return name
}

func short(s string) string {
	if r := []rune(s); len(r) > 40 {
		return string(r[:40])
	}
	return s
}

// lookSoon plans a look. However many messages come, one look is planned.
func (a *app) lookSoon(kind string) {
	for i, d := range lookAfter[kind] {
		id := fmt.Sprint(kind, i)
		a.hooks.mu.Lock()
		planned := a.hooks.soon[id]
		a.hooks.soon[id] = true
		a.hooks.mu.Unlock()
		if planned {
			continue
		}
		time.AfterFunc(d, func() {
			a.hooks.mu.Lock()
			delete(a.hooks.soon, id)
			a.hooks.mu.Unlock()
			us, err := a.st.users()
			if err != nil {
				return
			}
			// Live events say which libraries and titles; the others look at all.
			var only map[string]bool
			var scanned []string
			if kind == "live" {
				var titles []string
				only, titles, scanned = a.live.take()
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				a.liveTitles(ctx, titles)
				cancel()
				if only != nil && len(only) == 0 {
					return
				}
			}
			for _, u := range us {
				if u.CopiedAt == 0 {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				if kind == "track" {
					a.trackOnce(ctx, u)
				} else if found, err := a.copier.newestIn(ctx, a.plex(u), u, only); err != nil {
					log.Printf("new titles for %s: %v", u.Name, err)
				} else {
					a.tellAdded(u)
					a.libraryNews(u, append(found, scanned...))
				}
				cancel()
			}
		})
	}
}

// newest copies only what was added lately, between the full copies.
func (c *copier) newest(ctx context.Context, p *plexClient, u *user) error {
	_, err := c.newestIn(ctx, p, u, nil)
	return err
}

// newestIn looks only in the libraries named, or in all of them with nil, and
// says in which ones it found something.
func (c *copier) newestIn(ctx context.Context, p *plexClient, u *user, only map[string]bool) (in []string, err error) {
	if !c.run.TryLock() {
		return nil, nil // a full copy is running and brings it
	}
	defer c.run.Unlock()
	secs, err := c.libraries(ctx, p, u, 0)
	if err != nil {
		return nil, err
	}
	have := func(k string) bool {
		var n int
		c.st.db.QueryRow(`SELECT count(*) FROM state WHERE user_id=? AND key=?`, u.ID, k).Scan(&n)
		return n > 0
	}
	for _, sec := range secs {
		if only != nil && !only[sec.Key] {
			continue
		}
		var found []plexItem
		above := map[string]bool{}
		for _, t := range map[string][]string{"movie": {"1"}, "show": {"2", "3", "4"}, "artist": {"8", "9", "10"}, "photo": {"13"}}[sec.Type] {
			mc, err := p.get(ctx, "/library/sections/"+url.PathEscape(sec.Key)+"/all", url.Values{"type": {t}, "includeGuids": {"1"}, "sort": {"addedAt:desc"},
				"X-Plex-Container-Start": {"0"}, "X-Plex-Container-Size": {"100"}})
			if err != nil {
				return in, err
			}
			for _, it := range mc.Metadata {
				if have(it.RatingKey) {
					continue
				}
				found = append(found, it)
				for _, k := range []string{it.ParentKey, it.ShowKey} {
					if k != "" {
						above[k] = true // its episode count changed
					}
				}
			}
		}
		if len(found) == 0 {
			continue
		}
		for _, it := range found {
			delete(above, it.RatingKey)
		}
		for k := range above {
			if it, err := p.item(ctx, k); err == nil {
				found = append(found, *it)
			}
		}
		if err := c.st.tx(func(tx *sql.Tx) error {
			if _, err := tx.Exec(`INSERT INTO sections VALUES(?,?,?) ON CONFLICT(id) DO NOTHING`, p.mark+sec.Key, p.library(sec.Title), sec.Type); err != nil {
				return err
			}
			for i := range found {
				if err := saveItem(tx, &found[i], p.mark+sec.Key); err != nil {
					return err
				}
				if err := saveState(tx, u.ID, &found[i], 0); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return in, err
		}
		in = append(in, p.mark+sec.Key)
	}
	return in, c.details(ctx, p)
}

// watchServer tells when the main server goes away or comes back. One missed
// answer isn't enough.
func (a *app) watchServer(ctx context.Context, owner *user, missed *int) {
	if err := a.plex(owner).call(ctx, "GET", "/identity", nil, nil); err != nil {
		if *missed++; *missed == 2 {
			a.tell(event{Event: "offline", Text: "Plex isn't answering"}, nil, "")
		}
		return
	}
	if *missed >= 2 {
		a.tell(event{Event: "online", Text: "Plex is back"}, nil, "")
	}
	*missed = 0
	a.watchStreams(ctx, owner)
	if a.st.kv(fmt.Sprintf("live:%d", owner.ID)) == "1" {
		a.watchRecordings(ctx, owner)
	}
}

// watchRecordings tells when a recording finishes or fails. Plex sends no
// webhook for these, so Frontarr looks at the DVR's list each time it looks
// at Plex: one that was recording and is gone (or done) has finished.
func (a *app) watchRecordings(ctx context.Context, owner *user) {
	var s struct {
		MediaContainer struct {
			Ops []struct {
				Status   string  `json:"status"`
				Metadata epgItem `json:"Metadata"`
			} `json:"MediaGrabOperation"`
		} `json:"MediaContainer"`
	}
	if err := a.plex(owner).call(ctx, "GET", "/media/subscriptions/scheduled", nil, &s); err != nil {
		return
	}
	now, bad := map[string]string{}, map[string]string{}
	for _, op := range s.MediaContainer.Ops {
		as, _ := op.Metadata.airings()
		if len(as) == 0 {
			continue
		}
		x := as[0]
		id, name := fmt.Sprint(x.Show, "|", x.Title, "|", x.Begins), x.Title
		if x.Show != "" {
			name = x.Show + ": " + x.Title
			if x.Season > 0 {
				name = fmt.Sprintf("%s S%dE%d: %s", x.Show, x.Season, x.Episode, x.Title)
			}
		}
		st := strings.ToLower(op.Status)
		switch {
		case st == "inprogress" || st == "recording":
			now[id] = name
		case strings.Contains(st, "error") || strings.Contains(st, "fail"):
			bad[id] = name
		}
	}
	a.hooks.mu.Lock()
	before, first := a.hooks.rec, a.hooks.rec == nil
	a.hooks.rec = now
	if a.hooks.recBad == nil {
		a.hooks.recBad = map[string]bool{}
	}
	var tell []event
	for id, name := range bad {
		if !a.hooks.recBad[id] {
			a.hooks.recBad[id] = true
			if !first || before[id] != "" {
				tell = append(tell, recording("recordfail", id, "Recording failed: "+name))
			}
		}
	}
	for id, name := range before {
		if _, still := now[id]; !still && bad[id] == "" {
			tell = append(tell, recording("recorded", id, "Recorded "+name))
		}
	}
	a.hooks.mu.Unlock()
	for _, e := range tell {
		a.tell(e, nil, "")
	}
}

// recording is the news about one; its id starts with the show, then the title.
func recording(what, id, text string) event {
	e := event{Event: what, Text: text}
	show, rest, _ := strings.Cut(id, "|")
	if e.show = show; show == "" {
		e.movie, _, _ = strings.Cut(rest, "|")
	}
	return e
}

// ---- the page ----

func (a *app) hookRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /hook/{token}", a.hookIn)
	m.HandleFunc("GET /api/hooks", a.api(true, ownerOnly(a.hookPage)))
	m.HandleFunc("POST /api/hooks", a.api(true, ownerOnly(a.hookSave)))
	m.HandleFunc("POST /api/hooks/address", a.api(true, ownerOnly(a.hookAddress)))
	m.HandleFunc("GET /api/hooks/channels", a.api(true, ownerOnly(a.hookChannels)))
	m.HandleFunc("POST /api/hooks/channels", a.api(true, ownerOnly(a.hookChannelAdd)))
	m.HandleFunc("POST /api/hooks/{id}/test", a.api(true, ownerOnly(a.hookTest)))
	m.HandleFunc("DELETE /api/hooks/{id}", a.api(true, ownerOnly(a.hookRemove)))
}

// hookPage never sends an address or a secret back: both can hold keys.
func (a *app) hookPage(c *call) (any, error) {
	out := []map[string]any{}
	for _, h := range a.hookList() {
		host := ""
		if u, err := url.Parse(h.URL); err == nil {
			host = u.Host
		}
		if h.Kind == "backtrackarr" {
			host = h.ChannelName
		}
		out = append(out, map[string]any{"id": h.ID, "name": h.Name, "kind": h.Kind, "host": host, "events": h.Events, "on": h.On, "signed": h.Secret != "", "channel": h.Channel, "gone": h.Gone})
	}
	in := a.st.kv("hook_in")
	if in != "" {
		in = "/hook/" + in
	}
	a.hooks.mu.Lock()
	defer a.hooks.mu.Unlock()
	return map[string]any{"hooks": out, "events": hookEvents, "address": in, "sent": slices.Clone(a.hooks.log), "came": slices.Clone(a.hooks.came)}, nil
}

func (a *app) keepHooks(l []hook) error {
	b, _ := json.Marshal(l)
	return a.st.setKV("hooks", string(b))
}

func (a *app) hookSave(c *call) (any, error) {
	var in hook
	if err := c.body(&in); err != nil {
		return nil, err
	}
	in.Name, in.URL = strings.TrimSpace(in.Name), strings.TrimSpace(in.URL)
	if in.Name == "" || len(in.Name) > 60 {
		return nil, bad("Give it a name of up to 60 letters.")
	}
	viaBT := in.Kind == "backtrackarr"
	if in.Kind != "json" && in.Kind != "discord" && in.Kind != "ntfy" && !viaBT {
		return nil, bad("Choose what kind of address it is.")
	}
	if len(in.Events) == 0 {
		return nil, bad("Choose at least one event.")
	}
	for _, e := range in.Events {
		if !slices.ContainsFunc(hookEvents, func(k [2]string) bool { return k[0] == e }) {
			return nil, bad("Frontarr doesn't know that event.")
		}
	}
	a.hooks.save.Lock()
	defer a.hooks.save.Unlock()
	all := a.hookList()
	i := slices.IndexFunc(all, func(h hook) bool { return h.ID == in.ID })
	if in.ID != "" && i < 0 {
		return nil, httpErr{404, "That webhook is gone."}
	}
	if viaBT {
		// No address or secret is kept. The channel's name comes from
		// BackTrackarr, which is only asked when the channel changes.
		in.URL, in.Secret, in.ChannelName, in.Gone = "", "", "", false
		if i >= 0 && all[i].Kind == "backtrackarr" && (in.Channel == "" || in.Channel == all[i].Channel) {
			in.Channel, in.ChannelName, in.Gone = all[i].Channel, all[i].ChannelName, all[i].Gone
		} else {
			if in.Channel == "" {
				return nil, bad("Choose a Discord channel.")
			}
			var l btkChannels
			if err := a.btk().call(c.r.Context(), "GET", "/api/frontarr/notify/channels", nil, &l); err != nil {
				return nil, err
			}
			k := slices.IndexFunc(l.Channels, func(x btkChannel) bool { return x.ID == in.Channel })
			if k < 0 {
				return nil, bad("BackTrackarr doesn't have that channel. Choose another.")
			}
			in.ChannelName = l.Channels[k].Name
		}
	} else {
		in.Channel, in.ChannelName, in.Gone = "", "", false
		if i >= 0 && in.URL == "" {
			in.URL = all[i].URL
		}
		if i >= 0 && in.Secret == "" {
			in.Secret = all[i].Secret
		}
		u, err := url.Parse(in.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, bad("Enter a full address that starts with http:// or https://.")
		}
	}
	if i >= 0 {
		all[i] = in
	} else {
		if len(all) >= 20 {
			return nil, bad("20 webhooks is the most.")
		}
		in.ID = randomHex(6)
		all = append(all, in)
	}
	return map[string]string{"id": in.ID}, a.keepHooks(all)
}

func (a *app) hookTest(c *call) (any, error) {
	for _, h := range a.hookList() {
		if h.ID == c.r.PathValue("id") {
			if h.Gone {
				return nil, httpErr{409, h.Name + ": BackTrackarr no longer has that Discord channel. Choose a new one and save."}
			}
			if err := a.sendHook(h, event{Event: "test", Text: "Frontarr can reach this address", At: time.Now().Unix(), User: c.u.Name, App: "Frontarr"}, hookWaits[:1]); err != nil {
				return nil, httpErr{502, h.Name + ": " + err.Error() + "."}
			}
			return map[string]bool{"ok": true}, nil
		}
	}
	return nil, httpErr{404, "That webhook is gone."}
}

func (a *app) hookRemove(c *call) (any, error) {
	a.hooks.save.Lock()
	defer a.hooks.save.Unlock()
	return map[string]bool{"ok": true}, a.keepHooks(slices.DeleteFunc(a.hookList(), func(h hook) bool { return h.ID == c.r.PathValue("id") }))
}

// ---- Discord channels, kept by BackTrackarr ----

type btkChannel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// btkChannels is BackTrackarr's answer: the channels it can post to now, and
// every text channel its Discord bot can see, by server.
type btkChannels struct {
	Channels []btkChannel `json:"channels"`
	Bot      bool         `json:"bot"`
	Discord  []struct {
		Name     string `json:"name"`
		Channels []struct {
			DiscordID string `json:"discord_id"`
			Name      string `json:"name"`
			Category  string `json:"category,omitempty"`
			Channel   string `json:"channel,omitempty"`
		} `json:"channels"`
	} `json:"discord"`
	Problem string `json:"problem,omitempty"`
}

// hookChannels is the list the channel picker is drawn from. Not being
// connected, or BackTrackarr not answering, is said in the answer rather than
// as an error, so the page can say what to do.
func (a *app) hookChannels(c *call) (any, error) {
	b := a.btk()
	if b.URL == "" {
		return map[string]any{"paired": false}, nil
	}
	l := btkChannels{}
	if err := b.call(c.r.Context(), "GET", "/api/frontarr/notify/channels", nil, &l); err != nil {
		var he httpErr
		if errors.As(err, &he) && he.code == 404 {
			return map[string]any{"paired": true, "problem": "This BackTrackarr is too old to send to Discord for Frontarr. Update BackTrackarr."}, nil
		}
		return map[string]any{"paired": true, "problem": err.Error()}, nil
	}
	if l.Channels == nil {
		l.Channels = []btkChannel{}
	}
	return struct {
		Paired bool `json:"paired"`
		btkChannels
	}{true, l}, nil
}

// hookChannelAdd has BackTrackarr make a Discord channel ready to post to.
func (a *app) hookChannelAdd(c *call) (any, error) {
	var in struct {
		DiscordID string `json:"discord_id"`
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.DiscordID == "" {
		return nil, bad("Choose a Discord channel.")
	}
	var out btkChannel
	if err := a.btk().send(c.r.Context(), "POST", "/api/frontarr/notify/channels", nil, in, &out); err != nil {
		return nil, err
	}
	if out.ID == "" {
		return nil, httpErr{502, "BackTrackarr couldn't add that channel."}
	}
	return out, nil
}

// hookAddress makes the address for messages coming in, or turns it off.
func (a *app) hookAddress(c *call) (any, error) {
	var in struct{ On bool }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	t := ""
	if in.On {
		t = randomHex(24)
	}
	return map[string]bool{"ok": true}, a.st.setKV("hook_in", t)
}
