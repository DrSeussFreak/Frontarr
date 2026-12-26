package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BackTrackarr's notification center and requests, here. Nothing is kept or
// decided in Frontarr: each call goes to BackTrackarr for the signed-in
// person, and BackTrackarr's permissions for that person decide what they
// see and may do. Auto-approve rules and Discord notices stay there.

func (a *app) centerRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/center", a.api(true, a.centerMe))
	m.HandleFunc("GET /api/notices", a.api(true, a.noticesList))
	m.HandleFunc("GET /api/notices/{id}", a.api(true, a.noticeOne))
	m.HandleFunc("POST /api/notices/{id}", a.api(true, a.noticeDo))
	m.HandleFunc("GET /api/requests", a.api(true, a.requestsList))
	m.HandleFunc("POST /api/requests", a.api(true, a.requestAsk))
	m.HandleFunc("POST /api/requests/{id}/{do}", a.api(true, a.requestDo))
}

// btkFor is the connection to BackTrackarr for one person: the owner is
// BackTrackarr's owner; anyone else is the BackTrackarr person whose Plex
// name is theirs.
func (a *app) btkFor(u *user) btkConn {
	b := a.btk()
	b.As = "owner"
	if !u.Owner {
		b.As = u.Name
	}
	return b
}

// btkMe is what BackTrackarr says one person may do.
type btkMe struct {
	User            string   `json:"user"`
	Admin           bool     `json:"admin"`
	Can             []string `json:"can"`
	Shown           string   `json:"shown"`
	HiddenLibraries []string `json:"hidden_libraries"`
	UnreadNotices   int      `json:"unread_notices"`
}

func (m btkMe) can(perm string) bool {
	if m.Admin {
		return true
	}
	for _, p := range m.Can {
		if p == perm {
			return true
		}
	}
	return false
}

// centerMe says whether Notices and Requests show for this person, and how
// many notices are new.
func (a *app) centerMe(c *call) (any, error) {
	b := a.btkFor(c.u)
	if b.URL == "" {
		return map[string]any{"connected": false}, nil
	}
	var me btkMe
	err := b.call(c.r.Context(), "GET", "/api/me", nil, &me)
	if he, ok := err.(httpErr); ok && he.code == 403 {
		// Not linked to anyone in BackTrackarr: nothing to show.
		a.keepReports(c.u, false)
		return map[string]any{"connected": true, "linked": false}, nil
	}
	if err != nil {
		return nil, err
	}
	a.keepHidden(c.u, me.HiddenLibraries)
	a.keepReports(c.u, me.can("history"))
	return map[string]any{"connected": true, "linked": true, "notices": me.can("notifications"), "requests": me.can("requests"),
		"manage": me.can("requests.manage"), "unread": me.UnreadNotices}, nil
}

// ---- notices ----

func centerID(c *call) (string, error) {
	id := c.r.PathValue("id")
	if n, err := strconv.ParseInt(id, 10, 64); err != nil || n <= 0 {
		return "", bad("Which one?")
	}
	return id, nil
}

func (a *app) noticesList(c *call) (any, error) {
	q := url.Values{}
	switch s := c.r.URL.Query().Get("show"); s {
	case "", "dismissed", "all":
		if s != "" {
			q.Set("show", s)
		}
	default:
		return nil, bad("Show what?")
	}
	if c.r.URL.Query().Get("seen") == "1" {
		q.Set("seen", "1")
	}
	var out json.RawMessage
	if err := a.btkFor(c.u).call(c.r.Context(), "GET", "/api/notices/center", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *app) noticeOne(c *call) (any, error) {
	id, err := centerID(c)
	if err != nil {
		return nil, err
	}
	var out json.RawMessage
	if err := a.btkFor(c.u).call(c.r.Context(), "GET", "/api/notices/"+id, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// noticeDoes is what the buttons on a notice may ask for.
func noticeDoes(do string) bool {
	switch do {
	case "dismiss", "undo", "on", "silent", "mute", "pause:1h", "pause:8h", "pause:1d", "pause:1w", "pause:forever":
		return true
	}
	return false
}

func (a *app) noticeDo(c *call) (any, error) {
	id, err := centerID(c)
	if err != nil {
		return nil, err
	}
	var in struct {
		Do string `json:"do"`
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !noticeDoes(in.Do) {
		return nil, bad("That isn't something a notice can do.")
	}
	var out json.RawMessage
	if err := a.btkFor(c.u).send(c.r.Context(), "POST", "/api/notices/"+id, nil, in, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ---- requests ----

func (a *app) requestsList(c *call) (any, error) {
	q := url.Values{}
	if c.r.URL.Query().Get("all") == "1" {
		q.Set("all", "1")
	}
	var out json.RawMessage
	if err := a.btkFor(c.u).call(c.r.Context(), "GET", "/api/requests", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *app) requestAsk(c *call) (any, error) {
	var in struct {
		Kind   string `json:"kind"`
		Title  string `json:"title"`
		Detail string `json:"detail,omitempty"`
		Perm   string `json:"perm,omitempty"`
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	switch in.Kind {
	case "title", "download", "access", "other":
	default:
		return nil, bad("Ask for what?")
	}
	in.Title, in.Detail = strings.TrimSpace(in.Title), strings.TrimSpace(in.Detail)
	if in.Title == "" && in.Perm == "" {
		return nil, bad("Say what you'd like.")
	}
	var out json.RawMessage
	if err := a.btkFor(c.u).send(c.r.Context(), "POST", "/api/requests", nil, in, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *app) requestDo(c *call) (any, error) {
	id, err := centerID(c)
	if err != nil {
		return nil, err
	}
	do := c.r.PathValue("do")
	if do != "approve" && do != "deny" && do != "cancel" {
		return nil, errNotFound
	}
	var in struct {
		Answer string `json:"answer,omitempty"`
	}
	if c.r.ContentLength != 0 {
		if err := c.body(&in); err != nil {
			return nil, err
		}
	}
	var out json.RawMessage
	if err := a.btkFor(c.u).send(c.r.Context(), "POST", "/api/requests/"+id+"/"+do, nil, in, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ---- Plex libraries hidden in BackTrackarr ----

// hiddenLibs is, for each person, the Plex libraries BackTrackarr hides from
// them, asked again every few minutes. The owner never has any. The last
// answer is written down too: after a restart it holds at once, whether
// BackTrackarr answers or not.
var hiddenLibs = struct {
	sync.Mutex
	by map[string]*hiddenEntry
}{by: map[string]*hiddenEntry{}}

type hiddenEntry struct {
	ids   map[string]bool
	known bool          // BackTrackarr has answered, now or before a restart
	at    time.Time     // of the latest try
	busy  chan struct{} // closed when the answer being fetched is in
}

const (
	hiddenFresh = 3 * time.Minute  // how old an answer may be before it's asked again
	hiddenRetry = 20 * time.Second // the same while there's no answer at all yet
	hiddenFirst = 2 * time.Second  // how long the very first ask is waited for
)

func (a *app) keepHidden(u *user, ids []string) {
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = true
	}
	e := a.hiddenEntry(u)
	hiddenLibs.Lock()
	e.ids, e.known, e.at = m, true, time.Now()
	hiddenLibs.Unlock()
	if ids == nil {
		ids = []string{}
	}
	b, _ := json.Marshal(ids)
	if k := fmt.Sprintf("hidden:%d", u.ID); a.st.kv(k) != string(b) {
		a.st.setKV(k, string(b))
	}
}

// hiddenKey is whose answer it is, from which BackTrackarr.
func (a *app) hiddenKey(u *user) string { return a.btk().URL + "|" + u.Name }

func (a *app) hiddenEntry(u *user) *hiddenEntry {
	who := a.hiddenKey(u)
	hiddenLibs.Lock()
	e := hiddenLibs.by[who]
	hiddenLibs.Unlock()
	if e != nil {
		return e
	}
	e = &hiddenEntry{}
	var ids []string
	if json.Unmarshal([]byte(a.st.kv(fmt.Sprintf("hidden:%d", u.ID))), &ids) == nil {
		e.known, e.ids = true, map[string]bool{}
		for _, id := range ids {
			e.ids[id] = true
		}
	}
	hiddenLibs.Lock()
	defer hiddenLibs.Unlock()
	if was := hiddenLibs.by[who]; was != nil {
		return was
	}
	hiddenLibs.by[who] = e
	return e
}

// hiddenFor is the libraries of this server hidden from a person. Only until
// BackTrackarr has answered once does anyone wait, briefly; after that the
// last answer is used while a new one is fetched. Without BackTrackarr
// nothing is hidden.
func (a *app) hiddenFor(u *user) map[string]bool {
	if u == nil || u.Owner || a.btk().URL == "" {
		return nil
	}
	e := a.hiddenEntry(u)
	hiddenLibs.Lock()
	defer hiddenLibs.Unlock()
	again, first := hiddenFresh, e.at.IsZero()
	if !e.known {
		again = hiddenRetry
	}
	if e.busy == nil && time.Since(e.at) > again {
		done := make(chan struct{})
		e.busy = done
		a.saving.Add(1)
		go func() {
			defer a.saving.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			var me btkMe
			err := a.btkFor(u).call(ctx, "GET", "/api/me", nil, &me)
			if err == nil {
				a.keepHidden(u, me.HiddenLibraries)
				a.keepReports(u, me.can("history"))
			} else if he, ok := err.(httpErr); ok && he.code == 403 { // not linked to anyone there
				a.keepReports(u, false)
			}
			hiddenLibs.Lock()
			e.at, e.busy = time.Now(), nil
			hiddenLibs.Unlock()
			close(done)
		}()
	}
	if !e.known && first && e.busy != nil {
		busy := e.busy
		hiddenLibs.Unlock()
		t := time.NewTimer(hiddenFirst)
		select {
		case <-busy:
		case <-t.C:
		}
		t.Stop()
		hiddenLibs.Lock()
	}
	return e.ids
}

// keepReports writes down whether BackTrackarr lets a person see reports.
func (a *app) keepReports(u *user, may bool) {
	v := "0"
	if may {
		v = "1"
	}
	if k := fmt.Sprintf("reports:%d", u.ID); a.st.kv(k) != v {
		a.st.setKV(k, v)
	}
}

// reportsMay is whether Reports belongs in a person's menu, by BackTrackarr's
// latest answer. It only tidies the menu, BackTrackarr decides each time, so
// Reports shows until it has said no.
func (a *app) reportsMay(u *user) bool {
	if u == nil || a.btk().URL == "" {
		return false
	}
	if u.Owner {
		return true
	}
	a.hiddenFor(u) // asks again when the answer is old
	return a.st.kv(fmt.Sprintf("reports:%d", u.ID)) != "0"
}
