package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFiles embed.FS

type pending struct {
	pin     *pin
	token   string
	acct    account
	choices []server
	expires time.Time
	reset   int64 // whose forgotten lock this sign-in takes off
}

type app struct {
	st        *store
	clientID  string
	images    *imageCache
	posters   *posterStore
	copier    *copier
	mu        sync.Mutex
	pins      map[string]*pending
	tried     map[int64]int64 // only used by copyOften
	hooks     hooks
	following sync.Map       // libraries being waited for
	continues sync.Map       // user id -> *plexRow
	counts    sync.Map       // question -> keptCount (keptcount.go)
	due       sync.Map       // user id -> *keptDue (upnext.go)
	saving    sync.WaitGroup // asking for and saving that row in the background; tests wait for it
	choosing  sync.Mutex
	lost      chan struct{}
	act       actLog // the Activity page's history
	live      live   // Plex's live events, and the pages listening for them
	sync      syncer // the devices' own copies: what changed since (sync.go)
	laterOnce sync.Once
	laterBusy sync.Map     // a lock for each person whose changes are being made (later.go)
	laterMux  http.Handler // changes sent later run through the same routes (later.go)
	wholes    wholeViews   // the order of lists being scrolled (whole.go)
}

func (a *app) plex(u *user) *plexClient {
	p := newPlex(a.st.kv("plex_url"), u.ServerToken, a.clientID)
	p.lost = a.plexLost
	return p
}

// ---- cards: what a poster needs ----

type card struct {
	Key       string `json:"key"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Year      int    `json:"year"`
	Thumb     string `json:"thumb"`
	Show      string `json:"show,omitempty"`
	ShowKey   string `json:"showKey,omitempty"`
	ShowThumb string `json:"showThumb,omitempty"`
	Season    int    `json:"season"`
	Episode   int    `json:"episode"`
	Duration  int64  `json:"duration"`
	Offset    int64  `json:"offset"`
	Watched   bool   `json:"watched"`
	Left      int    `json:"left"`            // unwatched episodes of a show or season
	Plain     bool   `json:"plain,omitempty"` // on Plex but not in the copy yet
	Nth       int    `json:"nth,omitempty"`   // in a list holding a title more than once: which one this is
	Note      string `json:"note,omitempty"`  // a line of its own under the title, in place of the year: a show's newest episode in "New TV"
}

const cardCols = `i.key,i.type,i.title,ifnull(i.year,0),i.thumb,i.show_title,i.show_key,
 CASE i.type WHEN 'episode' THEN ifnull((SELECT thumb FROM items x WHERE x.key=i.show_key),'') WHEN 'track' THEN ifnull((SELECT thumb FROM items x WHERE x.key=i.parent_key),'') ELSE '' END,
 i.season,i.episode,i.duration,s.offset,s.views,i.leaf_count,s.viewed_leaves`

func (s *store) cards(q string, args ...any) ([]card, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []card{}
	for rows.Next() {
		var c card
		var views, leaves, seen int
		if err := rows.Scan(&c.Key, &c.Type, &c.Title, &c.Year, &c.Thumb, &c.Show, &c.ShowKey, &c.ShowThumb, &c.Season, &c.Episode, &c.Duration, &c.Offset, &views, &leaves, &seen); err != nil {
			return nil, err
		}
		c.Watched = views > 0
		if c.Type == "show" || c.Type == "season" {
			c.Left = max(leaves-seen, 0)
			c.Watched = leaves > 0 && c.Left == 0
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *store) cardsByKeys(userID int64, keys []string) ([]card, error) {
	js, _ := json.Marshal(keys)
	// CROSS JOIN keeps this order: from the few keys outward. Left to choose,
	// SQLite starts with this person's whole history.
	return s.cards(`SELECT `+cardCols+` FROM json_each(?) j CROSS JOIN items i ON i.key=j.value CROSS JOIN state s ON s.key=i.key AND s.user_id=? ORDER BY j.key`, string(js), userID)
}

// ---- plumbing ----

type httpErr struct {
	code int
	msg  string
}

func (e httpErr) Error() string { return e.msg }

func bad(msg string) error { return httpErr{400, msg} }

type call struct {
	w    http.ResponseWriter
	r    *http.Request
	u    *user
	lock *lockState // nil without a lock
}

func (c *call) body(out any) error {
	if err := json.NewDecoder(io.LimitReader(c.r.Body, 1<<20)).Decode(out); err != nil {
		return bad("that request couldn't be read")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// btkReads is all that BackTrackarr's key opens: whether this Frontarr answers
// and who owns it, what is playing, and to say that a rating changed in Plex
// (it only makes this server look; see rated.go).
var btkReads = map[string]bool{"GET /api/me": true, "GET /api/activity": true, "POST /api/changed": true}

// api answers with JSON; signedIn routes get the person in c.u.
func (a *app) api(signedIn bool, fn func(*call) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := &call{w: w, r: r}
		if u, ok := r.Context().Value(laterUserKey{}).(*user); ok {
			c.u = u // a change that waited in this server; see later.go
		} else if ck, err := r.Cookie("frontarr"); err == nil {
			c.u, err = a.st.sessionUser(ck.Value)
			if err != nil {
				c.u = nil
			}
			if c.u != nil {
				if !a.lockGate(c, ck.Value) {
					return
				}
				if c.lock != nil && !c.lock.Locked {
					defer a.st.touch(c.lock) // a long download or film
				}
			}
		}
		// BackTrackarr, once paired, reads with the key it was given: as the
		// owner, and only what it uses.
		if h := r.Header.Get("Authorization"); c.u == nil && btkReads[r.Method+" "+r.URL.Path] && strings.HasPrefix(h, "Bearer ") {
			if want := a.st.kv("backtrackarr_back"); want != "" && hashToken(strings.TrimPrefix(h, "Bearer ")) == want {
				if us, err := a.st.users(); err == nil && len(us) > 0 && us[0].Owner {
					c.u = us[0]
				}
			}
		}
		if signedIn && c.u == nil {
			writeJSON(w, 401, map[string]string{"error": "Sign in first."})
			return
		}
		// What Plex doesn't give this person, and libraries BackTrackarr hides
		// from them: refused when opened, left out of every answer (hide.go).
		var hide *hider
		if c.u != nil && !c.u.Owner {
			if hide = a.hiderFor(c.u); hide != nil && hide.refuses(r) {
				writeJSON(w, 403, map[string]string{"error": "You don't have access to that."})
				return
			}
		}
		stamp := ""
		if r.Method != "GET" {
			defer a.syncDirty() // whatever it was may show in a device's copy
			if c.u != nil {
				stamp = a.stampFor(r) // for "the newest wins" among changes sent later (later.go)
			}
		}
		v, err := fn(c)
		if err == nil && stamp != "" {
			a.stamp(r, c.u.ID, stamp)
		}
		if err != nil {
			if l, ok := w.(*laterReply); ok {
				l.err = err
			}
			var he httpErr
			code, msg := 500, "Something went wrong."
			switch {
			case errors.As(err, &he):
				code, msg = he.code, he.msg
			case errors.Is(err, sql.ErrNoRows), errors.Is(err, errNotFound):
				code, msg = 404, "That isn't in your library."
			case errors.Is(err, errUnauthorized):
				code, msg = 502, "Plex refused the request. Sign out and in again."
			default:
				if _, waits := w.(*laterReply); !waits { // later.go says it itself, once
					log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
					who := ""
					if c.u != nil {
						who = c.u.Name
					}
					a.remember("error", who, r.Method+" "+r.URL.Path+": "+err.Error(), false)
				}
				if strings.Contains(err.Error(), "Plex") {
					code, msg = 502, err.Error()
				}
			}
			// 502 to 504 mean the way to Frontarr failed: a proxy such as
			// Cloudflare puts its own page in their place, and the apps say the
			// server is gone. Here it is another app or Plex that failed.
			if code >= 502 && code <= 504 {
				code = 424
			}
			out := map[string]any{"error": msg}
			if code == 423 { // the lock asks again; see lock.go
				out["confirm"] = true
			}
			writeJSON(w, code, out)
			return
		}
		if v != nil {
			if hide != nil && !cleanOff {
				v = hide.clean(r, v)
			}
			writeJSON(w, 200, v)
		}
	}
}

func (a *app) handler() http.Handler {
	m := http.NewServeMux()
	static, _ := fs.Sub(webFiles, "web")
	files := http.FileServerFS(static)
	page := versionedIndex(static)
	m.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache") // or a proxy such as Cloudflare shows the old page after an update
		if (r.URL.Path == "/" || r.URL.Path == "/index.html") && page != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
			return
		}
		files.ServeHTTP(w, r)
	})
	m.HandleFunc("GET /api/hello", a.hello)
	a.moveRoutes(m)
	a.peopleRoutes(m)
	a.accountRoutes(m)
	a.lockRoutes(m)
	a.btkRoutes(m)
	a.exploreRoutes(m)
	a.centerRoutes(m)
	a.absRoutes(m)
	a.offlineRoutes(m)
	a.metaRoutes(m)
	a.togetherRoutes(m)
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok\n") })
	m.HandleFunc("GET /api/me", a.api(false, a.me))
	m.HandleFunc("POST /api/login/start", a.api(false, a.loginStart))
	m.HandleFunc("POST /api/login/check", a.api(false, a.loginCheck))
	m.HandleFunc("POST /api/logout", a.api(true, a.logout))
	m.HandleFunc("GET /api/home", a.api(true, a.home))
	m.HandleFunc("GET /api/home/row", a.api(true, a.homeRow))
	m.HandleFunc("POST /api/home/row", a.api(true, a.setHomeRow))
	m.HandleFunc("GET /api/home/genres", a.api(true, a.homeGenres))
	m.HandleFunc("GET /api/items", a.api(true, a.items))
	m.HandleFunc("GET /api/whole/{view}", a.api(true, a.wholePart)) // see whole.go
	m.HandleFunc("GET /api/whole/{view}/keys", a.api(true, a.wholeKeys))
	m.HandleFunc("GET /api/search", a.api(true, a.search))
	m.HandleFunc("GET /api/title/{key}", a.api(true, a.title))
	m.HandleFunc("GET /api/lists", a.api(true, a.lists))
	m.HandleFunc("GET /api/lists/play", a.api(true, a.listsPlay))
	m.HandleFunc("GET /api/list/{id}", a.api(true, a.list))
	m.HandleFunc("POST /api/lists", a.api(true, a.saveSmart))
	m.HandleFunc("POST /api/lists/new", a.api(true, a.newList))
	m.HandleFunc("POST /api/list/{id}/edit", a.api(true, a.editList))
	m.HandleFunc("POST /api/list/{id}/home", a.api(true, a.setHomeList))
	m.HandleFunc("DELETE /api/list/{id}", a.api(true, a.removeList))
	m.HandleFunc("GET /api/smart", a.api(true, a.smartMenu))
	m.HandleFunc("GET /api/smart/values", a.api(true, func(c *call) (any, error) {
		return a.st.smartValues(c.u.ID, c.r.FormValue("field"), c.r.FormValue("section"))
	}))
	m.HandleFunc("POST /api/smart/preview", a.api(true, a.smartPreview))
	m.HandleFunc("GET /api/copy", a.api(true, a.copyInfo))
	m.HandleFunc("POST /api/copy", a.api(true, a.copyStart))
	m.HandleFunc("GET /api/fresh", a.api(true, a.freshInfo)) // Refresh Frontarr: see fresh.go
	m.HandleFunc("POST /api/fresh", a.api(true, a.freshStart))
	m.HandleFunc("POST /api/play/{key}", a.api(true, a.play))
	// The same, for keeping a copy on the device to watch with no network.
	m.HandleFunc("POST /api/download/{key}", a.api(true, a.play))
	m.HandleFunc("POST /api/tracks", a.api(true, a.tracks))
	m.HandleFunc("POST /api/progress", a.api(true, a.progress))
	m.HandleFunc("POST /api/watched/{key}", a.api(true, a.watched))
	m.HandleFunc("DELETE /api/continue/{key}", a.api(true, a.dropFromContinue))
	m.HandleFunc("GET /api/upnext", a.api(true, a.upNextAPI))
	m.HandleFunc("GET /api/events", a.api(true, a.events))   // see live.go
	m.HandleFunc("GET /api/changes", a.api(true, a.changes)) // see sync.go
	m.HandleFunc("DELETE /api/upnext/{key}", a.api(true, a.notNow))
	m.HandleFunc("POST /api/listen/{key}", a.api(true, a.listen))
	m.HandleFunc("GET /api/photos", a.api(true, a.photos))
	m.HandleFunc("GET /api/folders", a.api(true, a.folders))
	m.HandleFunc("GET /api/guide", a.api(true, a.guide))
	m.HandleFunc("GET /api/recordings", a.api(true, a.recordings))
	m.HandleFunc("POST /api/tune", a.api(true, a.tuneIn))
	m.HandleFunc("POST /api/record", a.api(true, a.record)) // dvrPlex says who may
	m.HandleFunc("POST /api/unrecord", a.api(true, a.unrecord))
	a.arrRoutes(m)
	a.hookRoutes(m)
	a.dvrRoutes(m)
	a.checkupRoutes(m)
	a.backupRoutes(m)
	a.yearRoutes(m)
	a.reportRoutes(m)
	a.notifyRoutes(m)
	a.askRoutes(m)
	a.activityRoutes(m)
	a.castRoutes(m)
	a.bedtimeRoutes(m)
	a.playerRoutes(m)
	m.HandleFunc("GET /api/subtitles/{key}", a.api(true, a.findSubtitles))
	m.HandleFunc("POST /api/subtitles/{key}", a.api(true, a.getSubtitle))
	m.HandleFunc("GET /api/library/{id}", a.api(true, a.library))
	m.HandleFunc("POST /api/library/{id}", a.api(true, a.manageLibrary))
	m.HandleFunc("DELETE /api/library/{id}", a.api(true, a.deleteLibrary))
	m.HandleFunc("GET /api/libraries", a.api(true, ownerOnly(a.libraries)))
	m.HandleFunc("POST /api/libraries", a.api(true, ownerOnly(a.addLibrary)))
	m.HandleFunc("POST /api/libraries/scan", a.api(true, ownerOnly(a.scanAll)))
	m.HandleFunc("GET /api/libraries/browse", a.api(true, ownerOnly(a.browseFolders)))
	m.HandleFunc("POST /api/refresh/{key}", a.api(true, ownerOnly(a.refreshTitle)))
	m.HandleFunc("GET /api/addresses", a.api(true, a.addressInfo))
	m.HandleFunc("POST /api/addresses", a.api(true, a.saveAddresses))
	m.HandleFunc("POST /api/addresses/test", a.api(true, a.testAddresses))
	m.HandleFunc("GET /api/timezone", a.api(true, a.zoneInfo))
	m.HandleFunc("POST /api/timezone", a.api(true, a.saveZone))
	m.HandleFunc("GET /api/servers", a.api(true, a.serverList))
	m.HandleFunc("POST /api/servers", a.api(true, a.serverSet))
	m.HandleFunc("POST /api/prefs", a.api(true, a.savePrefs))
	m.HandleFunc("POST /api/pref", a.api(true, a.savePref))
	m.HandleFunc("POST /api/later", a.api(true, a.later))
	m.HandleFunc("POST /api/rate/{key}", a.api(true, a.rate))
	m.HandleFunc("POST /api/changed", a.api(true, ownerOnly(a.heardChanged)))
	m.HandleFunc("GET /api/more/{key}", a.api(true, a.more))
	m.HandleFunc("GET /img", a.api(true, a.image))
	m.HandleFunc("GET /stream/", a.api(true, a.stream))
	m.HandleFunc("HEAD /stream/", a.api(true, a.stream))
	cop := http.NewCrossOriginProtection()
	return cop.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https://plex.tv https://*.plex.tv; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		m.ServeHTTP(w, r)
	}))
}

// ---- signing in ----

func (a *app) me(c *call) (any, error) {
	if c.u == nil {
		return map[string]any{"signedIn": false, "setUp": a.st.kv("machine_id") != ""}, nil
	}
	if c.lock != nil && c.lock.Locked { // who, and nothing else; empty where apps expect something
		return map[string]any{"signedIn": true, "locked": true, "id": c.u.ID, "name": c.u.Name, "owner": false, "server": "", "sections": []any{}, "live": false, "prefs": map[string]any{}, "copiedAt": 0, "bedtime": nil, "backtrackarr": false, "names": []any{}, "dvr": false, "reports": false}, nil
	}
	return map[string]any{"signedIn": true, "id": c.u.ID, "name": c.u.Name, "owner": c.u.Owner, "server": a.st.kv("server_name"), "sections": a.sections(c.u), "live": a.st.kv(fmt.Sprintf("live:%d", c.u.ID)) == "1", "prefs": a.prefs(c.u), "copiedAt": c.u.CopiedAt, "bedtime": a.bedNow(c.u), "backtrackarr": a.btk().URL != "", "names": a.names(),
		"dvr": a.dvrMay(c.u), "reports": a.reportsMay(c.u)}, nil // which menu entries are of use to them
}

func (a *app) loginStart(c *call) (any, error) {
	// A TV has no browser to approve in, so it gets a short code to type at
	// plex.tv/link on another device.
	// Reset: the lock on the account in use was forgotten; see lockReset.
	var in struct{ Code, Reset bool }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	var reset int64
	if in.Reset {
		if c.lock == nil {
			return nil, errNoLock
		}
		reset = c.u.ID
	}
	opt := url.Values{"strong": {"true"}}
	if in.Code {
		opt = nil
	}
	var p pin
	if err := newPlex(plexTV, "", a.clientID).call(c.r.Context(), "POST", "/api/v2/pins", opt, &p); err != nil {
		return nil, err
	}
	id := randomHex(16)
	a.mu.Lock()
	for k, v := range a.pins {
		if time.Now().After(v.expires) {
			delete(a.pins, k)
		}
	}
	full := len(a.pins) >= 200
	if !full {
		a.pins[id] = &pending{pin: &p, reset: reset, expires: time.Now().Add(15 * time.Minute)}
	}
	a.mu.Unlock()
	if full {
		return nil, httpErr{429, "Too many sign-ins at once. Try again in a few minutes."}
	}
	if in.Code {
		return map[string]string{"id": id, "code": p.Code}, nil
	}
	q := url.Values{"clientID": {a.clientID}, "code": {p.Code}, "context[device][product]": {"Frontarr"}}
	return map[string]string{"id": id, "url": "https://app.plex.tv/auth#?" + q.Encode()}, nil
}

func (a *app) loginCheck(c *call) (any, error) {
	var in struct{ ID, Server string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	a.mu.Lock()
	pd := a.pins[in.ID]
	a.mu.Unlock()
	if pd == nil || time.Now().After(pd.expires) {
		return nil, bad("That sign-in ran out. Start again.")
	}
	ctx := c.r.Context()
	if pd.token == "" {
		var p pin
		if err := newPlex(plexTV, "", a.clientID).call(ctx, "GET", "/api/v2/pins/"+strconv.FormatInt(pd.pin.ID, 10), url.Values{"code": {pd.pin.Code}}, &p); err != nil {
			return nil, err
		}
		if p.Token == "" {
			return map[string]any{"waiting": true}, nil
		}
		var acct account
		if err := newPlex(plexTV, p.Token, a.clientID).call(ctx, "GET", "/api/v2/user", nil, &acct); err != nil {
			return nil, err
		}
		if acct.ID == 0 {
			return nil, errors.New("Plex didn't say who signed in")
		}
		all, err := servers(ctx, a.clientID, p.Token)
		if err != nil {
			return nil, err
		}
		a.mu.Lock()
		pd.token, pd.acct, pd.choices = p.Token, acct, all
		a.mu.Unlock()
	}
	if pd.reset != 0 {
		a.mu.Lock()
		delete(a.pins, in.ID)
		a.mu.Unlock()
		return a.lockReset(c, pd)
	}
	machine, owner := a.st.kv("machine_id"), false
	var pick *server
	if machine == "" {
		// On a home network, only this computer may do the first set-up, so
		// nobody else can claim it. A container can't tell, so it says so.
		if host, _, _ := net.SplitHostPort(c.r.RemoteAddr); os.Getenv("SETUP_FROM") != "any" && !net.ParseIP(host).IsLoopback() {
			return nil, httpErr{403, "Set Frontarr up first on the computer it runs on."}
		}
		// First sign-in: whoever sets it up must own the Plex server.
		var owned []server
		for _, s := range pd.choices {
			if s.Owned {
				owned = append(owned, s)
			}
		}
		if len(owned) == 0 {
			return nil, httpErr{403, "That Plex account doesn't own a server. The owner has to sign in first."}
		}
		if len(owned) > 1 && in.Server == "" {
			var names []map[string]string
			for _, s := range owned {
				names = append(names, map[string]string{"id": s.MachineID, "name": s.Name})
			}
			return map[string]any{"choose": names}, nil
		}
		for i := range owned {
			if len(owned) == 1 || owned[i].MachineID == in.Server {
				pick = &owned[i]
			}
		}
		if pick == nil {
			return nil, bad("Choose one of your servers.")
		}
		addr, ok := pick.reach(ctx, a.clientID)
		if !ok {
			return nil, httpErr{502, "Frontarr couldn't reach " + pick.Name + ". It has to be on and reachable from this computer."}
		}
		for k, v := range map[string]string{"plex_url": addr, "server_name": pick.Name, "machine_id": pick.MachineID} {
			if err := a.st.setKV(k, v); err != nil {
				return nil, err
			}
		}
		owner = true
	} else {
		for i := range pd.choices {
			if pd.choices[i].MachineID == machine {
				pick = &pd.choices[i]
				owner = pick.Owned
			}
		}
		if pick == nil {
			a.remember("signin", pd.acct.Name, "Turned away: that Plex account can't open this server", false)
			return nil, httpErr{403, "That Plex account can't open this server."}
		}
	}
	a.mu.Lock()
	delete(a.pins, in.ID)
	a.mu.Unlock()
	if _, err := a.st.db.Exec(`INSERT INTO users(id,name,owner,account_token,server_token) VALUES(?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET name=excluded.name,owner=excluded.owner,account_token=excluded.account_token,server_token=excluded.server_token`,
		int64(pd.acct.ID), pd.acct.Name, owner, pd.token, pick.AccessToken); err != nil {
		return nil, err
	}
	if err := a.enter(c, int64(pd.acct.ID), true); err != nil {
		return nil, err
	}
	a.remember("signin", pd.acct.Name, "Signed in", true)
	us, err := a.st.users()
	if err != nil {
		return nil, err
	}
	for _, u := range us {
		if u.ID == int64(pd.acct.ID) && u.CopiedAt == 0 {
			a.copier.start(u, false)
		}
	}
	return map[string]any{"done": true}, nil
}

func (a *app) cookie(c *call, v string, age int) {
	http.SetCookie(c.w, &http.Cookie{Name: "frontarr", Value: v, Path: "/", MaxAge: age, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: c.r.TLS != nil || c.r.Header.Get("X-Forwarded-Proto") == "https"})
}

// ---- browsing, all from the local copy ----

type row struct {
	Title string `json:"title"`
	Link  string `json:"link,omitempty"`
	Cards []card `json:"cards"`
	Total int    `json:"total"` // the whole row; the rest comes from /api/home/row as it's scrolled
}

func (a *app) home(c *call) (any, error) {
	srcs, err := a.homeSources(c)
	if err != nil {
		return nil, err
	}
	opts := a.rowOpts(c.u)
	rows := []row{}
	for i, s := range srcs {
		cs, n, err := a.rowPart(c.u, s, opts[s.title], rowFirst, 0)
		if err != nil {
			// Continue watching and Up next are the reason Home is opened;
			// a list that can't be read is left out.
			if i < 2 {
				return nil, err
			}
			continue
		}
		if len(cs) > 0 {
			rows = append(rows, row{s.title, s.link, cs, n})
		}
	}
	return map[string]any{"rows": rows}, nil
}

// homeLists are the lists this person put on Home. None are there by themselves.
func (a *app) homeLists(u *user) ([]*list, error) {
	var ids []int64
	if v := a.st.kv(fmt.Sprintf("homelists:%d", u.ID)); v == "" {
		return nil, nil
	} else if err := json.Unmarshal([]byte(v), &ids); err != nil {
		return nil, err
	}
	ls, err := a.st.userLists(u.ID, `1`)
	if err != nil {
		return nil, err
	}
	ls = slices.DeleteFunc(ls, func(l *list) bool { return !slices.Contains(ids, l.ID) })
	slices.SortFunc(ls, func(x, y *list) int { return slices.Index(ids, x.ID) - slices.Index(ids, y.ID) })
	return ls, nil
}

const homeMost = 30

func (a *app) setHomeList(c *call) (any, error) {
	var in struct{ On bool }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	l, err := a.oneList(c)
	if err != nil {
		return nil, err
	}
	now, err := a.homeLists(c.u)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for _, x := range now {
		if x.ID != l.ID {
			ids = append(ids, x.ID)
		}
	}
	if in.On {
		if len(ids) >= homeMost {
			return nil, bad(fmt.Sprintf("Home has %d lists already. Take one off first.", homeMost))
		}
		ids = append(ids, l.ID)
		// A row hidden earlier comes back when it's asked for by name.
		var p map[string]any
		if json.Unmarshal(a.prefs(c.u), &p) == nil {
			if h, ok := p["home"].(map[string]any); ok {
				if hid, ok := h["hidden"].([]any); ok && slices.Contains(hid, any(l.Name)) {
					h["hidden"] = slices.DeleteFunc(hid, func(x any) bool { return x == l.Name })
					b, _ := json.Marshal(p)
					if err := a.st.setKV(fmt.Sprintf("prefs:%d", c.u.ID), string(b)); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	b, _ := json.Marshal(ids)
	if err := a.st.setKV(fmt.Sprintf("homelists:%d", c.u.ID), string(b)); err != nil {
		return nil, err
	}
	return map[string]any{"home": in.On, "prefs": a.prefs(c.u)}, nil
}

func (a *app) items(c *call) (any, error) {
	f := c.r.URL.Query()
	typ := f.Get("type")
	if !map[string]bool{"movie": true, "show": true, "episode": true, "artist": true, "album": true, "track": true}[typ] {
		return nil, bad("That library can't be listed this way.")
	}
	sm := &smart{Type: typ, Sort: f.Get("sort"), Desc: f.Get("desc") == "1"}
	if f.Get("unwatched") == "1" {
		sm.Rules = append(sm.Rules, rule{Field: "watched", Op: "is", Value: "no"})
	}
	if g := f.Get("genre"); g != "" {
		sm.Rules = append(sm.Rules, rule{Field: "genre", Op: "is", Value: g})
	}
	sm.Then, sm.ThenDesc = f.Get("then"), f.Get("thenDesc") == "1"
	if v := f.Get("rules"); v != "" {
		var r rule
		if json.Unmarshal([]byte(v), &r) != nil {
			return nil, bad("Those filters couldn't be read.")
		}
		if len(r.Rules) > 0 {
			sm.Rules = append(sm.Rules, r)
		}
	}
	// Jump to a letter in an alphabetical list.
	if l := f.Get("letter"); l != "" {
		sm.Rules = append(sm.Rules, rule{Field: "letter", Op: "is", Value: l})
	}
	if len(sm.Rules) > 0 {
		if err := checkSmart(sm); err != nil {
			return nil, err
		}
	}
	q, args, err := sm.from(c.u.ID)
	if err != nil {
		return nil, err
	}
	if a.sectionHidden(c.u, f.Get("section")) {
		return nil, errNotFound
	}
	if wantsWhole(c.r) {
		keys, err := a.st.keys(`SELECT i.key`+q+` AND i.section=?`+sm.order(), append(args, f.Get("section"))...)
		if err != nil {
			return nil, err
		}
		out := map[string]any{}
		if f.Get("marks") == "1" {
			if out["marks"], err = a.marks(c.u.ID, sm, f.Get("section")); err != nil {
				return nil, err
			}
		}
		return out, a.whole(c.u, keys, out)
	}
	q += ` AND i.section=?`
	args = append(args, f.Get("section"))
	var total int
	if err := a.st.db.QueryRow(`SELECT count(*)`+q, args...).Scan(&total); err != nil {
		return nil, err
	}
	off, _ := strconv.Atoi(f.Get("offset"))
	cs, err := a.st.cards(`SELECT `+cardCols+q+sm.order()+` LIMIT 100 OFFSET ?`, append(args, max(off, 0))...)
	out := map[string]any{"total": total, "cards": cs}
	if err == nil && f.Get("marks") == "1" {
		out["marks"], err = a.marks(c.u.ID, sm, f.Get("section"))
	}
	if err == nil && f.Get("letters") == "1" {
		out["letters"], err = a.letterCounts(c.u.ID, sm, f.Get("section"))
	}
	return out, err
}

// letterCounts says how many titles start with each letter, for the list as
// filtered but without a letter chosen, so the strip can dim empty letters.
func (a *app) letterCounts(uid int64, sm *smart, section string) (map[string]int, error) {
	all := *sm
	all.Rules = nil
	for _, r := range sm.Rules {
		if r.Field != "letter" {
			all.Rules = append(all.Rules, r)
		}
	}
	q, args, err := all.from(uid)
	if err != nil {
		return nil, err
	}
	rows, err := a.st.db.Query(`SELECT CASE WHEN upper(substr(i.sort_title,1,1)) BETWEEN 'A' AND 'Z' THEN upper(substr(i.sort_title,1,1)) ELSE '#' END, count(*)`+q+` AND i.section=? GROUP BY 1`, append(args, section)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var l string
		var n int
		if err := rows.Scan(&l, &n); err != nil {
			return nil, err
		}
		out[l] = n
	}
	return out, rows.Err()
}

// The search goes through every title. It does so in parts side by side, each
// over an index that already has the order of the results, so that nothing is
// sorted and the parts only need putting one after another: films, shows,
// artists and albums in one, episodes and tracks (most of a library) in three,
// by the alphabet. Only the indexes are read (see quickIndexes); posters are
// read for the titles sent, not for every match.
var searchParts = func() []string {
	const may = ` CROSS JOIN state s ON s.key=i.key AND s.user_id=?1 WHERE `
	const order = ` ORDER BY i.sort_title, i.key`
	out := []string{`SELECT i.key, i.title LIKE ?3 ESCAPE '\' FROM items i INDEXED BY items_find_main` + may + `i.type IN('movie','show','artist','album') AND
 (i.title LIKE ?2 ESCAPE '\' OR (i.type IN('movie','show') AND i.key IN(SELECT t.key FROM tags t WHERE t.kind IN('actor','director') AND t.value>=?4 AND t.value<?4||char(1114111) AND t.value LIKE ?3 ESCAPE '\')))` + order}
	// Every title is in exactly one of these; one without a sort title comes first.
	for _, where := range []string{`i.sort_title IS NULL`, `i.sort_title<'h'`, `i.sort_title>='h' AND i.sort_title<'p'`, `i.sort_title>='p'`} {
		out = append(out, `SELECT i.key, i.title LIKE ?3 ESCAPE '\' FROM items i INDEXED BY items_find_parts`+may+`i.type IN('episode','track') AND `+where+` AND i.title LIKE ?2 ESCAPE '\'`+order)
	}
	return out
}()

// searchKeys gives the keys of what matches, the best first: titles that
// start with the words before those that have them further on, and in each
// films, shows, artists and albums before episodes and tracks.
func (s *store) searchKeys(userID int64, q string) ([]string, error) {
	type part struct{ starts, has []string }
	parts, errs := make([]part, len(searchParts)), make([]error, len(searchParts))
	e := likeEscape(q)
	var wg sync.WaitGroup
	for i, find := range searchParts {
		wg.Go(func() {
			args := []any{userID, "%" + e + "%", e + "%", q}
			if i > 0 {
				args = args[:3] // only the first part looks for people
			}
			rows, err := s.db.Query(find, args...)
			if err != nil {
				errs[i] = err
				return
			}
			defer rows.Close()
			for rows.Next() {
				var k string
				var starts bool
				if errs[i] = rows.Scan(&k, &starts); errs[i] != nil {
					return
				}
				if starts {
					parts[i].starts = append(parts[i].starts, k)
				} else {
					parts[i].has = append(parts[i].has, k)
				}
			}
			errs[i] = rows.Err()
		})
	}
	wg.Wait()
	out := []string{}
	for _, p := range parts {
		out = append(out, p.starts...)
	}
	for _, p := range parts {
		out = append(out, p.has...)
	}
	return out, errors.Join(errs...)
}

func (a *app) search(c *call) (any, error) {
	q := strings.TrimSpace(c.r.FormValue("q"))
	if q == "" {
		return map[string]any{"cards": []card{}}, nil
	}
	keys, err := a.st.searchKeys(c.u.ID, q)
	if err != nil {
		return nil, err
	}
	if wantsWhole(c.r) {
		out := map[string]any{}
		return out, a.whole(c.u, keys, out)
	}
	cs, err := a.st.cardsByKeys(c.u.ID, keys[:min(len(keys), 100)])
	return map[string]any{"cards": cs}, err
}

// Plex's texts about artists and albums come from a source that puts a
// backslash before signs with a meaning of their own there ("R\&B",
// "\*NSYNC"). It isn't part of the text. Other kinds of title have no such
// thing, so a backslash in those is left alone.
var bioMarks = regexp.MustCompile("\\\\([\\\\`*_{}\\[\\]()#+\\-.!&<>~|\"'$])")

func plainBio(typ, s string) string {
	if typ != "artist" && typ != "album" || !strings.Contains(s, `\`) {
		return s
	}
	return bioMarks.ReplaceAllString(s, "$1")
}

func (a *app) title(c *call) (any, error) {
	key := c.r.PathValue("key")
	cs, err := a.st.cardsByKeys(c.u.ID, []string{key})
	if err != nil {
		return nil, err
	}
	if len(cs) == 0 {
		return nil, errNotFound
	}
	out := map[string]any{"card": cs[0]}
	var myRating float64
	a.st.db.QueryRow(`SELECT rating FROM state WHERE user_id=? AND key=?`, c.u.ID, key).Scan(&myRating)
	out["myRating"] = myRating
	out["inContinue"] = a.inContinue(c.u, key, cs[0].Type)
	// Only chosen parts of the stored record go out: it also holds file paths.
	if raw, err := a.st.detail(key); err == nil {
		var it struct {
			plexItem
			Role []struct {
				Tag  string `json:"tag"`
				Role string `json:"role"`
			} `json:"Role"`
		}
		if err := json.Unmarshal(raw, &it); err != nil {
			return nil, err
		}
		if m := markRE.FindString(key); m != "" && it.Art != "" {
			it.Art = m + it.Art
		}
		names := func(ts []tag) []string {
			o := []string{}
			for _, t := range ts {
				o = append(o, t.Tag)
			}
			return o
		}
		cast := it.Role[:min(len(it.Role), 20)]
		files := []map[string]any{}
		for _, m := range it.Media {
			files = append(files, map[string]any{"resolution": m.Resolution, "video": m.VideoCodec, "audio": m.AudioCodec, "container": m.Container, "bitrate": m.Bitrate,
				"title": describe(m), "streams": streamNames(m), "size": sizeOf(m), "frameRate": m.FrameRate, "width": m.Width, "height": m.Height})
		}
		badges := []string{}
		for _, t := range append(hdrFormats(&it.plexItem), atmos(&it.plexItem)...) {
			if t.Tag == "yes" {
				t.Tag = "Dolby Atmos"
			}
			if !slices.Contains(badges, t.Tag) {
				badges = append(badges, t.Tag)
			}
		}
		links := map[string]string{}
		kind := map[string]string{"movie": "movie", "show": "tv"}[it.Type]
		for _, g := range it.Guids {
			site, id, _ := strings.Cut(g.ID, "://")
			switch {
			case site == "imdb":
				links["IMDb"] = "https://www.imdb.com/title/" + url.PathEscape(id) + "/"
			case site == "tmdb" && kind != "":
				links["TMDB"] = "https://www.themoviedb.org/" + kind + "/" + url.PathEscape(id)
			case site == "tvdb" && it.Type == "show":
				links["TVDB"] = "https://thetvdb.com/?tab=series&id=" + url.QueryEscape(id)
			}
		}
		out["badges"], out["links"], out["edition"], out["originalTitle"] = badges, links, it.Edition, it.Original
		var sc [4]float64
		a.st.db.QueryRow(`SELECT ifnull(r_imdb,0),ifnull(r_critics,0),ifnull(r_audience,0),ifnull(r_tmdb,0) FROM items WHERE key=?`, key).Scan(&sc[0], &sc[1], &sc[2], &sc[3])
		scores := []string{}
		for i, n := range []string{"IMDb", "Rotten Tomatoes", "RT audience", "TMDB"} {
			if sc[i] == 0 {
				continue
			}
			if i == 1 || i == 2 {
				scores = append(scores, fmt.Sprintf("%s %.0f%%", n, sc[i]*10))
			} else {
				scores = append(scores, fmt.Sprintf("%s %.1f", n, sc[i]))
			}
		}
		out["scores"] = scores
		for k, v := range map[string]any{"summary": plainBio(it.Type, it.Summary), "tagline": it.Tagline, "studio": it.Studio, "contentRating": it.ContentRating, "released": it.Released,
			"rating": it.Rating, "audienceRating": it.Audience, "art": it.Art, "genres": names(it.Genre), "directors": names(it.Director), "writers": names(it.Writer), "cast": cast, "files": files} {
			out[k] = v
		}
	}
	if cs[0].Type == "show" {
		if out["seasons"], err = a.st.cards(`SELECT `+cardCols+` FROM items i JOIN state s ON s.key=i.key AND s.user_id=? WHERE i.show_key=? AND i.type='season' ORDER BY i.season=0,i.season`, c.u.ID, key); err != nil {
			return nil, err
		}
		if out["episodes"], err = a.st.cards(`SELECT `+cardCols+` FROM items i JOIN state s ON s.key=i.key AND s.user_id=? WHERE i.show_key=? AND i.type='episode' ORDER BY i.season=0,i.season,i.episode`, c.u.ID, key); err != nil {
			return nil, err
		}
		// What the Play button starts: by Up next's logic.
		if eps, err := a.showEpisodes(c.u, key); err == nil {
			if n := a.startFor(c.u, eps, false); n != nil {
				out["next"] = n
			}
		}
	}
	switch cs[0].Type {
	case "artist":
		out["albums"], err = a.st.cards(`SELECT `+cardCols+` FROM items i JOIN state s ON s.key=i.key AND s.user_id=? WHERE i.parent_key=? AND i.type='album' ORDER BY i.year DESC,i.sort_title`, c.u.ID, key)
	case "album":
		out["tracks"], err = a.st.cards(`SELECT `+cardCols+` FROM items i JOIN state s ON s.key=i.key AND s.user_id=? WHERE i.parent_key=? AND i.type='track' ORDER BY i.season,i.episode,i.sort_title`, c.u.ID, key)
		// Where to carry on: the part heard last.
		var at string
		a.st.db.QueryRow(`SELECT l.key FROM listening l JOIN items i ON i.key=l.key WHERE l.user_id=? AND i.parent_key=? ORDER BY l.at DESC LIMIT 1`, c.u.ID, key).Scan(&at)
		out["resume"] = at
	}
	return out, err
}

// ---- lists ----

type list struct {
	ID     int64           `json:"id"`
	Name   string          `json:"name"`
	Kind   string          `json:"kind"`
	Source string          `json:"source"`
	Note   string          `json:"note"`
	Edited bool            `json:"edited"`
	Rules  json.RawMessage `json:"rules,omitempty"`
	Key    string          `json:"-"`
	Plex   string          `json:"plex,omitempty"` // a smart playlist's original Plex filter
}

func (s *store) userLists(userID int64, where string, args ...any) ([]*list, error) {
	rows, err := s.db.Query(`SELECT id,name,kind,source,note,edited,rules,plex,source_key FROM lists WHERE user_id=? AND hidden=0 AND `+where+` ORDER BY source<>'own',name COLLATE NOCASE`, append([]any{userID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*list{}
	for rows.Next() {
		var l list
		var rules string
		if err := rows.Scan(&l.ID, &l.Name, &l.Kind, &l.Source, &l.Note, &l.Edited, &rules, &l.Plex, &l.Key); err != nil {
			return nil, err
		}
		if rules != "" {
			l.Rules = json.RawMessage(rules)
		}
		out = append(out, &l)
	}
	return out, rows.Err()
}

func (s *store) listCards(userID int64, l *list, max int) ([]card, int, error) {
	if len(l.Rules) > 0 {
		var sm smart
		if err := json.Unmarshal(l.Rules, &sm); err != nil {
			return nil, 0, err
		}
		if s.ownWay(l, &sm) {
			v, err := s.smartView(userID, l, &sm, max)
			return v.Cards, len(v.Keys), err
		}
		n, err := s.smartCount(userID, &sm)
		if err != nil {
			return nil, 0, err
		}
		cs, err := s.smartCards(userID, &sm, max)
		return cs, n, err
	}
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM list_items WHERE list_id=?`, l.ID).Scan(&n); err != nil {
		return nil, 0, err
	}
	cs, err := s.cards(`SELECT `+cardCols+` FROM list_items li JOIN items i ON i.key=CASE WHEN li.key<>'' THEN li.key ELSE (SELECT key FROM items g WHERE g.guid=li.guid AND li.guid<>'' LIMIT 1) END
 JOIN state s ON s.key=i.key AND s.user_id=? WHERE li.list_id=? ORDER BY li.pos LIMIT ?`, userID, l.ID, max)
	return cs, n, err
}

func (a *app) lists(c *call) (any, error) {
	return a.keptListsPage(c.u, wantsFresh(c.r))
}

// listsPage works out the lists page. A list in kept that hasn't changed since
// is taken from there.
func (a *app) listsPage(u *user, kept map[int64]madeList) ([]listEntry, map[int64]madeList, error) {
	changed, err := a.st.listsChanged() // before reading them, so a change made meanwhile isn't missed
	if err != nil {
		return nil, nil, err
	}
	ls, err := a.st.userLists(u.ID, "1")
	if err != nil {
		return nil, nil, err
	}
	out, made, hides := []listEntry{}, map[int64]madeList{}, len(a.hiddenFor(u)) > 0
	for _, l := range ls {
		if m, ok := kept[l.ID]; ok && m.n == changed[l.ID] {
			var sm smart
			if len(l.Rules) == 0 || json.Unmarshal(l.Rules, &sm) == nil && !asksLists(sm.Rules) {
				l.Plex = ""
				m.list = l
				out, made[l.ID] = append(out, m.listEntry), m
				continue
			}
		}
		cs, n, err := a.st.listCards(u.ID, l, 4)
		if err != nil {
			return nil, nil, err
		}
		if hides { // the count and the pictures say nothing about hidden libraries
			if cs, n, err = a.shownPart(u, l, 4, 0); err != nil {
				return nil, nil, err
			}
		}
		e := listEntry{l, n, a.listGroup(u, l), cs}
		l.Plex = ""
		out, made[l.ID] = append(out, e), madeList{changed[l.ID], e}
	}
	slices.SortStableFunc(out, func(x, y listEntry) int {
		return slices.Index(listGroups, x.Group) - slices.Index(listGroups, y.Group)
	})
	return out, made, nil
}

// The sections lists are shown in, in this order.
var listGroups = []string{"Music", "TV", "Movies", "Audiobooks", "Photos", "Mixed", "Empty"}

// listGroup says what a list holds.
func (a *app) listGroup(u *user, l *list) string {
	of := func(typ, section string) string {
		switch typ {
		case "movie":
			return "Movies"
		case "show", "season", "episode":
			return "TV"
		case "artist", "album", "track":
			if section != "" && a.isBook(u, section) {
				return "Audiobooks"
			}
			return "Music"
		case "photo":
			return "Photos"
		}
		return "Mixed"
	}
	if len(l.Rules) > 0 {
		var sm smart
		if json.Unmarshal(l.Rules, &sm) != nil {
			return "Mixed"
		}
		section := ""
		if cs, err := a.st.smartCards(u.ID, &sm, 1); err == nil && len(cs) > 0 {
			a.st.db.QueryRow(`SELECT section FROM items WHERE key=?`, cs[0].Key).Scan(&section)
		}
		return of(sm.Type, section)
	}
	rows, err := a.st.db.Query(`SELECT DISTINCT ifnull(nullif(li.type,''),ifnull(i.type,'')),ifnull(i.section,'') FROM list_items li LEFT JOIN items i ON i.key=li.key WHERE li.list_id=?`, l.ID)
	if err != nil {
		return "Mixed"
	}
	defer rows.Close()
	out := "Empty"
	for rows.Next() {
		var typ, section string
		if rows.Scan(&typ, &section) != nil {
			continue
		}
		if g := of(typ, section); out == "Empty" {
			out = g
		} else if g != out {
			return "Mixed"
		}
	}
	return out
}

const playMost = 5000

// listsPlay gives everything in one section, list after list, to play in a row.
func (a *app) listsPlay(c *call) (any, error) {
	ls, err := a.st.userLists(c.u.ID, "kind=?", c.r.FormValue("kind"))
	if err != nil {
		return nil, err
	}
	group, seen, out := c.r.FormValue("group"), map[string]bool{}, []card{}
	for _, l := range ls {
		if a.listGroup(c.u, l) != group {
			continue
		}
		cs, _, err := a.st.listCards(c.u.ID, l, playMost)
		if err != nil {
			return nil, err
		}
		for _, x := range cs {
			if !seen[x.Key] && len(out) < playMost {
				seen[x.Key] = true
				out = append(out, x)
			}
		}
	}
	return out, nil
}

func (a *app) oneList(c *call) (*list, error) {
	ls, err := a.st.userLists(c.u.ID, "id=?", c.r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if len(ls) == 0 {
		return nil, httpErr{404, "That list doesn't exist."}
	}
	return ls[0], nil
}

func (a *app) list(c *call) (any, error) {
	l, err := a.oneList(c)
	if err != nil {
		return nil, err
	}
	if l.Plex != "" && len(l.Rules) == 0 {
		a.runLive(c, l)
	}
	var cs []card
	var n int
	part := map[string]any{} // view, total and the first cards, for an app that shows the whole list
	if wantsWhole(c.r) {
		keys, err := a.st.listKeys(c.u.ID, l)
		if err == nil {
			err = a.whole(c.u, keys, part)
		}
		if err != nil {
			return nil, err
		}
	} else if cs, n, err = a.st.listCards(c.u.ID, l, playMost); err != nil {
		return nil, err
	}
	missing := []map[string]any{}
	if len(l.Rules) == 0 {
		rows, err := a.st.db.Query(`SELECT title,year FROM list_items li WHERE list_id=? AND NOT EXISTS(SELECT 1 FROM items i WHERE i.key=li.key OR (li.key='' AND li.guid<>'' AND i.guid=li.guid)) ORDER BY pos`, l.ID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var t string
			var y int
			if err := rows.Scan(&t, &y); err != nil {
				return nil, err
			}
			missing = append(missing, map[string]any{"title": t, "year": y})
		}
	}
	on, err := a.homeLists(c.u)
	if err != nil {
		return nil, err
	}
	home := slices.ContainsFunc(on, func(x *list) bool { return x.ID == l.ID })
	out := map[string]any{"list": l, "total": n, "cards": cs, "missing": missing, "home": home}
	maps.Copy(out, part)
	if len(l.Rules) > 0 {
		if err := a.smartExtras(c.u, l, out); err != nil {
			return nil, err
		}
		if m := a.mirrorInfo(l); m != nil {
			out["mirror"] = m
		}
	}
	// What the Play button starts: the place this person is at, then Up
	// next's logic. Play all and Shuffle play the list as it is.
	if items, err := a.listSeen(c.u, l); err == nil {
		p := a.placeIn(c.u, l.ID)
		n, end := carryOn(items, p, a.filmSeries(c.u))
		if n >= 0 {
			if cs, err := a.st.cardsByKeys(c.u.ID, []string{items[n].key}); err == nil && len(cs) > 0 {
				out["next"] = cs[0]
			}
		}
		out["place"], out["end"], out["again"], out["plays"] = p.Key, end, p.Since > 0, len(items) > 0
		// It may be far down a whole list, so its name is sent along.
		if wantsWhole(c.r) && p.Key != "" && slices.ContainsFunc(items, func(x seen) bool { return x.key == p.Key }) {
			if cs, err := a.st.cardsByKeys(c.u.ID, []string{p.Key}); err == nil && len(cs) > 0 {
				out["at"] = cs[0]
			}
		}
		// Play all with whole series or seasons in it plays their episodes.
		if slices.ContainsFunc(cs, func(x card) bool { return x.Type == "show" || x.Type == "season" }) {
			var keys []string
			for _, x := range items {
				keys = append(keys, x.key)
			}
			if q, err := a.st.cardsByKeys(c.u.ID, keys); err == nil {
				out["queue"] = q
			}
		}
	}
	return out, nil
}

// runLive asks Plex to run a list's filter now and remembers the answer. If
// Plex can't answer, the last answer is shown and the note says so.
func (a *app) runLive(c *call, l *list) {
	ctx, cancel := context.WithTimeout(c.r.Context(), 10*time.Second)
	defer cancel()
	p, err := a.plexFor(c.u, l.Key)
	var items []plexItem
	if err == nil {
		items, err = plexLive(ctx, p, l.Plex)
	}
	if err == nil {
		err = a.st.tx(func(tx *sql.Tx) error {
			if _, err := tx.Exec(`DELETE FROM list_items WHERE list_id=?`, l.ID); err != nil {
				return err
			}
			for i, it := range items {
				if _, err := tx.Exec(`INSERT INTO list_items VALUES(?,?,?,?,?,?,?)`, l.ID, i, it.RatingKey, it.GUID, it.Title, int(it.Year), it.Type); err != nil {
					return err
				}
			}
			return nil
		})
	}
	if err != nil {
		log.Printf("list %s: %v", l.Name, err)
		l.Note = "Plex couldn't run this list's rules just now, so this is what they gave last time."
	}
}

func countRules(rs []rule) int {
	n := len(rs)
	for _, r := range rs {
		n += countRules(r.Rules)
	}
	return n
}

func checkSmart(sm *smart) error {
	if countRules(sm.Rules) > 200 || sm.Limit < 0 {
		return bad("That's more than a smart list can hold.")
	}
	if _, _, err := sm.from(0); err != nil {
		return bad(err.Error())
	}
	return nil
}

func (a *app) removeList(c *call) (any, error) {
	l, err := a.oneList(c)
	if err != nil {
		return nil, err
	}
	if l.Source == "own" {
		// Its copy on Plex goes too; it was only ever Frontarr's.
		if err := a.dropMirror(c.r.Context(), c.u, l.ID); err != nil {
			return nil, httpErr{502, "The copy on Plex couldn't be deleted, so nothing was deleted: " + err.Error()}
		}
		_, err = a.st.db.Exec(`DELETE FROM lists WHERE id=?`, l.ID)
	} else {
		// Hidden, not deleted, or the next copy would bring it back.
		_, err = a.st.db.Exec(`UPDATE lists SET hidden=1 WHERE id=?`, l.ID)
	}
	return map[string]bool{"ok": true}, err
}

func (a *app) smartMenu(c *call) (any, error) {
	fields := map[string]string{}
	for k, f := range smartFields {
		fields[k] = f.kind
	}
	return map[string]any{"fields": fields, "ops": smartOps, "names": smartNames, "sorts": smartSortNames, "groups": smartGroups, "starters": starters, "kinds": mixedKinds}, nil
}

func (a *app) smartPreview(c *call) (any, error) {
	var sm smart
	if err := c.body(&sm); err != nil {
		return nil, err
	}
	if err := checkSmart(&sm); err != nil {
		return nil, err
	}
	if sm.Unwatched {
		v, err := a.st.smartView(c.u.ID, nil, &sm, 24)
		return map[string]any{"total": len(v.Keys), "cards": v.Cards}, err
	}
	n, err := a.st.smartCount(c.u.ID, &sm)
	if err != nil {
		return nil, err
	}
	cs, err := a.st.smartCards(c.u.ID, &sm, 24)
	return map[string]any{"total": n, "cards": cs}, err
}

// ---- copying ----

// copyCounts are the numbers on the Plex copy page. The full records are counted
// by the titles that have one: they are hundreds of megabytes themselves, and
// going through them took a small server over a minute.
var copyCounts = map[string]string{
	"movies":      `SELECT count(*) FROM items i JOIN state s ON s.key=i.key WHERE s.user_id=? AND i.type='movie'`,
	"shows":       `SELECT count(*) FROM items i JOIN state s ON s.key=i.key WHERE s.user_id=? AND i.type='show'`,
	"episodes":    `SELECT count(*) FROM items i JOIN state s ON s.key=i.key WHERE s.user_id=? AND i.type='episode'`,
	"artists":     `SELECT count(*) FROM items i JOIN state s ON s.key=i.key WHERE s.user_id=? AND i.type='artist'`,
	"tracks":      `SELECT count(*) FROM items i JOIN state s ON s.key=i.key WHERE s.user_id=? AND i.type='track'`,
	"photos":      `SELECT count(*) FROM items i JOIN state s ON s.key=i.key WHERE s.user_id=? AND i.type='photo'`,
	"ratings":     `SELECT count(*) FROM state WHERE user_id=? AND rating>0`,
	"playlists":   `SELECT count(*) FROM lists WHERE user_id=? AND source='plex' AND hidden=0`,
	"smart":       `SELECT count(*) FROM lists WHERE user_id=? AND source IN('plex','collection') AND rules<>'' AND hidden=0`,
	"smartLive":   `SELECT count(*) FROM lists WHERE user_id=? AND source IN('plex','collection') AND rules='' AND plex<>'' AND hidden=0`,
	"collections": `SELECT count(*) FROM lists WHERE user_id=? AND kind='collection' AND hidden=0`,
	"watchlist":   `SELECT count(*) FROM list_items WHERE list_id=(SELECT id FROM lists WHERE user_id=? AND source='watchlist')`, // not BackTrackarr's
	"full":        `SELECT count(*) FROM items i INDEXED BY items_full JOIN state s ON s.key=i.key WHERE s.user_id=? AND i.detail_at>0`,
}

func (a *app) copyInfo(c *call) (any, error) {
	n := map[string]int{}
	for k, q := range copyCounts {
		var v int
		if err := a.st.db.QueryRow(q, c.u.ID).Scan(&v); err != nil {
			return nil, err
		}
		n[k] = v
	}
	if c.u.Owner {
		var v int
		a.st.db.QueryRow(`SELECT count(*) FROM plays`).Scan(&v)
		n["plays"] = v
	}
	var last struct {
		At       int64    `json:"at"`
		Problems []string `json:"problems"`
	}
	json.Unmarshal([]byte(a.st.kv(fmt.Sprintf("copy_last:%d", c.u.ID))), &last)
	return map[string]any{"status": a.copier.get(), "counts": n, "prefs": a.prefs(c.u), "copiedAt": c.u.CopiedAt, "lastCopy": last}, nil
}

func (a *app) copyStart(c *call) (any, error) {
	if !a.copier.start(c.u, c.r.FormValue("full") == "1" && c.u.Owner) {
		return nil, httpErr{409, "A copy is already running."}
	}
	return map[string]bool{"ok": true}, nil
}

// ---- playing ----

var keyRE = regexp.MustCompile(`^(s\d{1,3}_)?\d{1,12}$`)
var sessionRE = regexp.MustCompile(`^[a-f0-9-]{16,64}$`)

// describe names one version of a title, such as "4K HEVC, 24.1 Mbps, MKV".
func describe(m media) string {
	res := strings.ToUpper(m.Resolution)
	if _, err := strconv.Atoi(m.Resolution); err == nil {
		res += "p"
	}
	var out []string
	for _, s := range []string{strings.TrimSpace(res + " " + strings.ToUpper(m.VideoCodec)), strings.ToUpper(m.AudioCodec), fmt.Sprintf("%.1f Mbps", float64(m.Bitrate)/1000), strings.ToUpper(m.Container)} {
		if s != "" && s != "0.0 Mbps" {
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

func sizeOf(m media) (n int64) {
	for _, p := range m.Part {
		n += int64(p.Size)
	}
	return n
}

func streamNames(m media) []map[string]string {
	out := []map[string]string{}
	for _, p := range m.Part {
		for _, s := range p.Stream {
			t := s.Title
			if t == "" {
				t = s.Display
			}
			if kind := map[num]string{1: "Picture", 2: "Sound", 3: "Subtitles"}[s.Type]; kind != "" {
				out = append(out, map[string]string{"kind": kind, "title": t})
			}
		}
	}
	return out
}

// findSubtitles asks Plex to search online; getSubtitle has Plex add one.
func (a *app) findSubtitles(c *call) (any, error) {
	key, lang := c.r.PathValue("key"), c.r.FormValue("lang")
	if !keyRE.MatchString(key) || len(lang) != 2 {
		return nil, bad("Choose a language.")
	}
	p, err := a.plexFor(c.u, key)
	if err != nil {
		return nil, err
	}
	var r struct {
		MediaContainer struct {
			Stream []struct {
				Key      string `json:"key"`
				Title    string `json:"extendedDisplayTitle"`
				Display  string `json:"displayTitle"`
				Provider string `json:"providerTitle"`
				File     string `json:"title"`
				Score    num    `json:"score"`
			} `json:"Stream"`
		} `json:"MediaContainer"`
	}
	if err := p.call(c.r.Context(), "GET", "/library/metadata/"+key+"/subtitles", url.Values{"language": {lang}}, &r); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, s := range r.MediaContainer.Stream {
		if s.Title == "" {
			s.Title = s.Display
		}
		out = append(out, map[string]any{"key": s.Key, "title": s.Title, "file": s.File, "provider": s.Provider, "score": s.Score})
	}
	return out, nil
}

func (a *app) getSubtitle(c *call) (any, error) {
	key := c.r.PathValue("key")
	var in struct{ Key string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !keyRE.MatchString(key) || !strings.HasPrefix(in.Key, "/library/streams/") {
		return nil, bad("Choose a subtitle.")
	}
	p, err := a.plexFor(c.u, key)
	if err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, p.call(c.r.Context(), "PUT", "/library/metadata/"+key+"/subtitles", url.Values{"key": {in.Key}}, nil)
}

func (a *app) play(c *call) (any, error) {
	key := c.r.PathValue("key")
	if !keyRE.MatchString(key) {
		return nil, errNotFound
	}
	var in struct {
		Quality string // "" for original size, or 1080, 720, 480
		Offset  int    // seconds
		Version int    // which file, when there are several
		// What an app's own player opens as it is; empty for a browser.
		Containers, Video, Audio []string
		Subtitles                bool // it can show the file's own subtitles
		Text                     bool // it draws subtitles from their text (srt, vtt, ass), so they needn't be burnt in
		Session                  string
		Home                     bool  // a download over the home network, where the original is quickest
		Smaller                  bool  // a download: always a smaller copy, even when the original would do
		Remux                    bool  // a download: the app joins a stream of MP4 pieces, so a file it can't open as it is can be repackaged instead of converted
		From                     int64 // the playlist or collection it's played from, for what comes next
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !sessionRE.MatchString(in.Session) {
		return nil, bad("That player session isn't valid.")
	}
	// A download is made small enough for a phone, from the start, unless
	// the original is asked for.
	download := strings.HasPrefix(c.r.URL.Path, "/api/download/")
	if download {
		if err := a.mayDownload(c); err != nil {
			return nil, err
		}
		in.Offset = 0
		if in.Quality == "original" {
			in.Quality = ""
		} else {
			in.Quality = "phone"
		}
	}
	if err := a.awake(c.u); err != nil {
		return nil, err
	}
	p, err := a.plexFor(c.u, key)
	if err != nil {
		return nil, err
	}
	var r struct {
		MediaContainer struct {
			Metadata []struct {
				plexItem
				Marker []struct {
					Type  string `json:"type"`
					Start num    `json:"startTimeOffset"`
					End   num    `json:"endTimeOffset"`
				} `json:"Marker"`
				Chapter []struct {
					Title string `json:"tag"`
					Start num    `json:"startTimeOffset"`
				} `json:"Chapter"`
			} `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	if err := p.call(c.r.Context(), "GET", "/library/metadata/"+key, url.Values{"includeMarkers": {"1"}, "includeChapters": {"1"}}, &r); err != nil {
		return nil, err
	}
	if len(r.MediaContainer.Metadata) == 0 {
		return nil, errNotFound
	}
	it := r.MediaContainer.Metadata[0]
	p.addMark(&it.plexItem)
	if len(it.Media) == 0 || len(it.Media[0].Part) == 0 {
		return nil, bad("Plex has no file for this.")
	}
	if in.Version < 0 || in.Version >= len(it.Media) || len(it.Media[in.Version].Part) == 0 {
		return nil, bad("That version isn't there any more.")
	}
	md, pt := it.Media[in.Version], it.Media[in.Version].Part[0]
	type track struct {
		ID       int64  `json:"id"`
		Title    string `json:"title"`
		Selected bool   `json:"selected"`
	}
	audio, subs := []track{}, []track{}
	subOn, firstAudio := false, true
	var text map[string]any // the chosen subtitles, when the player draws them
	for _, s := range pt.Stream {
		t := track{int64(s.ID), s.Title, s.Selected}
		if t.Title == "" {
			t.Title = s.Display
		}
		switch s.Type {
		case 2:
			if s.Selected && len(audio) > 0 {
				firstAudio = false
			}
			audio = append(audio, t)
		case 3:
			if s.Selected && in.Text && textSub(s) && !download {
				text = map[string]any{"id": s.ID, "codec": strings.ToLower(s.Codec)}
			} else {
				subOn = subOn || s.Selected
			}
			subs = append(subs, t)
		}
	}
	// Browsers can open this kind of file as it is, with its first sound track.
	direct := (md.Container == "mp4" || pt.Container == "mp4") && md.VideoCodec == "h264" && (md.AudioCodec == "aac" || md.AudioCodec == "mp3") && firstAudio && !subOn && in.Quality == "" && len(md.Part) == 1
	if len(in.Containers) > 0 {
		kind := md.Container
		if pt.Container != "" {
			kind = pt.Container
		}
		direct = slices.Contains(in.Containers, strings.ToLower(kind)) && slices.Contains(in.Video, strings.ToLower(md.VideoCodec)) && (md.AudioCodec == "" || slices.Contains(in.Audio, strings.ToLower(md.AudioCodec))) &&
			(in.Subtitles || firstAudio && !subOn) && in.Quality == "" && len(md.Part) == 1
	}
	// A download keeps the original whenever the device plays it, unless a
	// smaller copy is asked for or the file is very big and comes from away.
	// Measured December 21: Plex converts at only 1 to 3 times the speed of
	// playing, repackages at over 100 times, and the original comes at about
	// 500 Mbit/s at home and 38 Mbit/s from away. So copying the original wins
	// up to about 12 Mbps even from away, and always at home.
	keep := false // repackaged into MP4 pieces, not converted
	worth := in.Home || md.Bitrate > 0 && md.Bitrate <= 12000 || md.Bitrate == 0 && pt.Size > 0 && pt.Size <= 4<<30
	if download && in.Quality == "phone" && len(in.Containers) > 0 && worth && !in.Smaller {
		plays := slices.Contains(in.Video, strings.ToLower(md.VideoCodec)) && (md.AudioCodec == "" || slices.Contains(in.Audio, strings.ToLower(md.AudioCodec))) && len(md.Part) == 1
		direct = plays && slices.Contains(in.Containers, strings.ToLower(cmp.Or(pt.Container, md.Container))) && (in.Subtitles || firstAudio && !subOn)
		keep = plays && !direct && in.Remux && firstAudio
		if direct || keep {
			in.Quality = ""
		}
	} else if download && in.Quality == "" && !direct && in.Remux && firstAudio && len(md.Part) == 1 {
		// The original asked for, in a kind of file the app can't open: repackaged when it plays what's inside.
		keep = slices.Contains(in.Video, strings.ToLower(md.VideoCodec)) && (md.AudioCodec == "" || slices.Contains(in.Audio, strings.ToLower(md.AudioCodec)))
	}
	versions := []map[string]any{}
	for i, m := range it.Media {
		versions = append(versions, map[string]any{"id": i, "title": describe(m)})
	}
	chapters := []map[string]any{}
	for i, ch := range it.Chapter {
		if ch.Title == "" {
			ch.Title = "Chapter " + strconv.Itoa(i+1)
		}
		chapters = append(chapters, map[string]any{"title": ch.Title, "start": ch.Start})
	}
	out := map[string]any{"versions": versions, "version": in.Version, "chapters": chapters, "title": it.Title, "show": it.ShowTitle, "season": it.Season, "episode": it.Index, "duration": it.Duration, "offset": it.ViewOffset,
		"part": pt.ID, "audio": audio, "subtitles": subs, "markers": it.Marker, "direct": direct, "type": it.Type, "thumb": it.Thumb, "size": pt.Size,
		"frameRate": md.FrameRate, "audioCodec": md.AudioCodec, "channels": md.Channels}
	if text != nil {
		out["text"] = text
	}
	// Pictures for scrubbing, when Plex has made them: one every few seconds.
	if pt.Indexes != "" {
		out["previews"] = p.streamBase() + "/library/parts/" + strconv.Itoa(int(pt.ID)) + "/indexes/sd/"
	}
	if direct {
		out["url"] = p.streamBase() + pt.Key
	} else if keep {
		// The same picture and sound in MP4 pieces, which the app joins into one file.
		u, err := startHLS(c.r.Context(), p, "/library/metadata/"+key, in.Session, "", 0, hlsFor{in.Version, slices.Contains(in.Video, "hevc"), true, false})
		if err != nil {
			return nil, err
		}
		out["url"], out["remux"] = u, true
	} else if download && !in.Remux {
		// One file, converted as fast as Plex can, not a stream to watch.
		u, size, err := startFile(c.r.Context(), p, "/library/metadata/"+key, in.Session, in.Version, slices.Contains(in.Video, "hevc"), int64(it.Duration))
		if err != nil {
			return nil, err
		}
		out["url"], out["size"], out["converted"] = u, size, true
	} else {
		u, err := startHLS(c.r.Context(), p, "/library/metadata/"+key, in.Session, in.Quality, in.Offset, hlsFor{in.Version, slices.Contains(in.Video, "hevc"), false, text != nil})
		if err != nil {
			return nil, err
		}
		out["url"] = u
		if download {
			out["converted"] = true
		}
	}
	// What plays when this ends, by Up next's logic.
	if in.From > 0 && !download {
		a.played(c.u, in.From, key)
	}
	if next, err := a.whatNext(c.u, key, it.Type, it.ShowKey, in.From); err == nil && next != nil {
		out["next"] = next
	}
	a.bedInfo(c.u, out)
	return out, nil
}

// tracks picks the sound and subtitles for a file, the way Plex's own apps do.
// Plex remembers the choice for this person.
func (a *app) tracks(c *call) (any, error) {
	var in struct {
		Key              string
		Part             int64
		Audio, Subtitles *int64
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	q := url.Values{"allParts": {"1"}}
	if in.Audio != nil {
		q.Set("audioStreamID", strconv.FormatInt(*in.Audio, 10))
	}
	if in.Subtitles != nil {
		q.Set("subtitleStreamID", strconv.FormatInt(*in.Subtitles, 10))
	}
	p, err := a.plexFor(c.u, in.Key)
	if err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, p.call(c.r.Context(), "PUT", "/library/parts/"+strconv.FormatInt(in.Part, 10), q, nil)
}

func (a *app) progress(c *call) (any, error) {
	var in struct {
		Key, Session, State, Live string
		Time, Duration            int64 // milliseconds
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if (!keyRE.MatchString(in.Key) && !liveRE.MatchString(in.Live)) || !sessionRE.MatchString(in.Session) || (in.State != "playing" && in.State != "paused" && in.State != "stopped" && in.State != "ended") {
		return nil, bad("That progress report isn't valid.")
	}
	p, err := a.plexFor(c.u, in.Key)
	if err != nil {
		return nil, err
	}
	// The browser may already be gone when the last report arrives.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.r.Context()), 20*time.Second)
	defer cancel()
	// When this moves the person's place or watched state, their other open
	// devices hear of it (live.go). Plex's own event comes after the copy here
	// is already right, so it would tell nobody.
	if in.Live == "" && in.State != "ended" {
		if was, ok := a.st.viewOf(c.u.ID, in.Key); ok {
			defer func() {
				if now, _ := a.st.viewOf(c.u.ID, in.Key); now != was {
					a.changed(c.u, in.Key)
				}
			}()
		}
	}
	// "ended": a download finished, was stopped or was left when its app
	// quit. Plex stops making that copy; nothing about watching changes.
	if in.State == "ended" {
		p.call(ctx, "GET", "/video/:/transcode/universal/stop", url.Values{"session": {in.Session}}, nil)
		return map[string]bool{"ok": true}, nil
	}
	path := "/library/metadata/" + in.Key
	if in.Live != "" {
		path = in.Live
	}
	// Name the device, so Plex (and BackTrackarr, through Plex) shows where
	// it was played: "Frontarr · Mac", "Frontarr · Android", "Frontarr · Chrome".
	pd := *p
	pd.device = deviceName(c.r.UserAgent())
	p = &pd
	err = p.call(ctx, "GET", "/:/timeline", url.Values{"ratingKey": {in.Key}, "key": {path}, "state": {in.State},
		"time": {strconv.FormatInt(max(in.Time, 0), 10)}, "duration": {strconv.FormatInt(in.Duration, 10)}, "X-Plex-Session-Identifier": {in.Session}}, nil)
	if in.State == "stopped" {
		p.call(ctx, "GET", "/video/:/transcode/universal/stop", url.Values{"session": {in.Session}}, nil)
		if in.Live == "" {
			a.refresh(ctx, c.u, in.Key)
		}
	} else if in.State == "paused" {
		p.call(ctx, "GET", "/video/:/transcode/universal/ping", url.Values{"session": {in.Session}}, nil)
	}
	if in.Live == "" && in.Time > 0 && in.State != "playing" && a.sendLater(c.u, in.Key, "progress", float64(in.Time), err) {
		if in.Duration > 0 && in.Time >= in.Duration*9/10 {
			a.markHere(c.u, in.Key, true)
			a.continueMarked(c.u, in.Key)
		} else {
			a.st.db.Exec(`UPDATE state SET offset=?,last_viewed=? WHERE user_id=? AND key=?`, in.Time, time.Now().Unix(), c.u.ID, in.Key)
		}
		err = nil
	}
	if in.Live == "" {
		a.keepPlace(c.u, in.Key, in.Time, in.Duration)
		if in.State == "playing" {
			a.playedAgain(c.u, in.Key)
		}
	}
	a.heard(c.u, in.Key, in.Session, in.State, in.Live, in.Time, in.Duration)
	if in.Live == "" {
		a.tellWatched(c.u, in.Key, in.Session, pd.device, in.Time, in.Duration)
	}
	a.nowPlaying(c, in.Key, in.State, in.Live, in.Time, in.Duration)
	return map[string]bool{"ok": true}, err
}

func (a *app) watched(c *call) (any, error) {
	key := c.r.PathValue("key")
	if !keyRE.MatchString(key) {
		return nil, errNotFound
	}
	var in struct{ Watched bool }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	act := "/:/unscrobble"
	if in.Watched {
		act = "/:/scrobble"
	}
	p, err := a.plexFor(c.u, key)
	if err != nil {
		return nil, err
	}
	err = p.call(c.r.Context(), "GET", act, url.Values{"key": {key}, "identifier": {"com.plexapp.plugins.library"}}, nil)
	if err != nil {
		v := 0.0
		if in.Watched {
			v = 1
		}
		if !a.sendLater(c.u, key, "watched", v, err) {
			return nil, err
		}
		a.st.db.Exec(`DELETE FROM outbox WHERE user_id=? AND key=? AND kind='progress'`, c.u.ID, key)
		a.markHere(c.u, key, in.Watched)
		a.continueMarked(c.u, key)
		a.changedUnder(c.u, key)
		if in.Watched {
			a.tell(event{Event: "watched"}, c.u, key)
		}
		return map[string]bool{"ok": true, "later": true}, nil
	}
	a.refresh(c.r.Context(), c.u, key)
	a.continueMarked(c.u, key)
	a.changedUnder(c.u, key) // their other open devices: see live.go
	if in.Watched {
		a.tell(event{Event: "watched"}, c.u, key)
		a.btkChanged(c.u, key, "watched")
	}
	return map[string]bool{"ok": true}, nil
}

// refresh reads one title's watched state back from Plex, with the episodes
// under it and the show above it.
func (a *app) refresh(ctx context.Context, u *user, key string) {
	p, err := a.plexFor(u, key)
	if err != nil {
		return
	}
	it, err := p.item(ctx, key)
	if err != nil {
		log.Printf("refresh %s: %v", key, err)
		return
	}
	items := []plexItem{*it}
	switch it.Type {
	case "episode":
		for _, k := range []string{it.ParentKey, it.ShowKey} {
			if up, err := p.item(ctx, k); err == nil {
				items = append(items, *up)
			}
		}
	case "show", "season":
		for _, kind := range []string{"/allLeaves", "/children"} {
			p.all(ctx, "/library/metadata/"+key+kind, nil, func(l []plexItem, _ int) (bool, error) {
				items = append(items, l...)
				return true, nil
			})
		}
		if it.Type == "season" {
			if up, err := p.item(ctx, it.ParentKey); err == nil {
				items = append(items, *up)
			}
		}
	}
	err = a.st.tx(func(tx *sql.Tx) error {
		for i := range items {
			// Only what's already in this person's copy; the run mark stays.
			if _, err := tx.Exec(`UPDATE state SET views=?,offset=?,last_viewed=?,viewed_leaves=? WHERE user_id=? AND key=?`, int(items[i].ViewCount), int64(items[i].ViewOffset),
				int64(items[i].LastViewedAt), int(items[i].ViewedLeaves), u.ID, items[i].RatingKey); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("refresh %s: %v", key, err)
	}
}

func (a *app) image(c *call) (any, error) {
	if c.r.FormValue("k") == "choice" && !c.u.Owner { // pictures to choose from, when editing
		return nil, httpErr{404, "No picture."}
	}
	if id, ok := strings.CutPrefix(c.r.FormValue("p"), "abs:"); ok { // an Audiobookshelf cover, for the apps
		return a.absCoverOf(c, id)
	}
	p, err := a.plexFor(c.u, c.r.FormValue("p"))
	if err != nil {
		return nil, err
	}
	f, err := a.images.get(c.r.Context(), p, c.r.FormValue("p"), c.r.FormValue("k"))
	if err != nil {
		return nil, httpErr{404, "No picture."}
	}
	c.w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeFile(c.w, c.r, f)
	return nil, nil
}

// stream passes video from Plex to the player, so the browser never sees the
// Plex token. Only video paths are allowed, and Plex checks the person's own
// access.
func (a *app) stream(c *call) (any, error) {
	pth := strings.TrimPrefix(c.r.URL.Path, "/stream")
	mark := markRE.FindString(strings.TrimPrefix(pth, "/"))
	if mark != "" {
		pth = strings.TrimPrefix(pth, "/"+mark)
	}
	if path.Clean(pth) != pth || !(strings.HasPrefix(pth, "/video/:/transcode/universal/") || strings.HasPrefix(pth, "/music/:/transcode/universal/") || strings.HasPrefix(pth, "/library/parts/")) {
		return nil, errNotFound
	}
	// Bedtime also stops what is already playing.
	if err := a.awake(c.u); err != nil {
		return nil, err
	}
	q := c.r.URL.Query()
	q.Del("X-Plex-Token")
	// A browser download names the file it saves.
	save := saveName(q.Get("save"))
	q.Del("save")
	p, err := a.plexFor(c.u, mark)
	if err != nil {
		return nil, err
	}
	q = p.stripValues(q)
	u := p.base + (&url.URL{Path: pth}).EscapedPath()
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(c.r.Context(), c.r.Method, u, nil)
	if err != nil {
		return nil, err
	}
	p.headers(req.Header)
	for _, h := range []string{"Range", "If-Range"} {
		if v := c.r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	resp, err := streamHTTP.Do(req)
	if err != nil {
		return nil, httpErr{502, "Couldn't reach Plex."}
	}
	defer resp.Body.Close()
	for _, h := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "Last-Modified", "Etag"} {
		if v := resp.Header.Get(h); v != "" {
			c.w.Header().Set(h, v)
		}
	}
	// A proxy such as Cloudflare keeps .mp4 and .mp3 files unless told not to,
	// and would hand them to people who aren't signed in.
	c.w.Header().Set("Cache-Control", "private, no-store")
	if save != "" && resp.StatusCode < 300 {
		c.w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(save))
	}
	c.w.WriteHeader(resp.StatusCode)
	io.Copy(c.w, resp.Body)
	return nil, nil
}

// saveName keeps a file name to letters, digits and simple marks, and no folders.
func saveName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, strings.TrimSpace(s))
	s = strings.TrimLeft(s, ".")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

var streamHTTP = &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: time.Minute, DisableCompression: true}}

// deviceName is a short name for what's playing, from its User-Agent.
func deviceName(ua string) string {
	switch l := strings.ToLower(ua); {
	case strings.Contains(l, "frontarr") && strings.Contains(l, "android"), strings.Contains(l, "okhttp"), strings.Contains(l, "dalvik"):
		return "Android"
	case strings.Contains(l, "cfnetwork"), strings.Contains(l, "frontarr") && strings.Contains(l, "mac"):
		return "Mac"
	case strings.Contains(l, "edg/"):
		return "Edge"
	case strings.Contains(l, "firefox/"):
		return "Firefox"
	case strings.Contains(l, "chrome/"):
		if strings.Contains(l, "android") {
			return "Chrome on Android"
		}
		return "Chrome"
	case strings.Contains(l, "safari/"):
		return "Safari"
	}
	return "Web"
}

// versionedIndex returns index.html with app.js and style.css named with a
// hash of their contents (app.js?v=…), so a proxy such as Cloudflare that
// caches scripts by itself fetches the new ones as soon as the server is updated.
func versionedIndex(static fs.FS) []byte {
	page, err := fs.ReadFile(static, "index.html")
	if err != nil {
		return nil
	}
	for _, name := range []string{"app.js", "dvr.js", "arr.js", "explore.js", "reports.js", "together.js", "abs.js", "i18n.js", "keys.js", "menu.js", "whole.js", "lock.js", "theme.js", "player.js", "style.css"} {
		b, err := fs.ReadFile(static, name)
		if err != nil {
			continue
		}
		sum := sha256.Sum256(b)
		v := hex.EncodeToString(sum[:])[:12]
		page = bytes.ReplaceAll(page, []byte(`"`+name+`"`), []byte(`"`+name+"?v="+v+`"`))
	}
	return page
}
