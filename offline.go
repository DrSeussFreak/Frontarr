package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Who has downloaded what. Each app tells the server what it has downloaded
// (on opening, now and then, and whenever a download starts, ends or goes),
// and is told what to delete. Nothing is kept here: it all goes to
// BackTrackarr, the hub, which keeps the list, decides who sees what ("See
// everyone's downloads" there, admins only to start with) and who may
// download at all ("Download to watch offline").

func (a *app) offlineRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/offline/sync", a.api(true, a.offlineSync))
	m.HandleFunc("GET /api/offline", a.api(true, a.offlineList))
	m.HandleFunc("POST /api/offline/{do}", a.api(true, a.offlineDo))
}

// offlineItem is one download as an app reports it.
type offlineItem struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	Section   string `json:"section,omitempty"`
	Size      int64  `json:"size"`
	Converted bool   `json:"converted"`
	Status    string `json:"status"`
	Started   int64  `json:"started"`
}

type offlineDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	App  string `json:"app"`
}

// offlineSync is an app saying what it has. It always answers, so an app
// never fails over this: with BackTrackarr away nothing is removed.
func (a *app) offlineSync(c *call) (any, error) {
	var in struct {
		Device offlineDevice `json:"device"`
		Full   bool          `json:"full"`
		Items  []offlineItem `json:"items"`
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	in.Device.ID = strings.TrimSpace(in.Device.ID)
	if in.Device.ID == "" || len(in.Device.ID) > 100 || len(in.Items) > 5000 {
		return nil, bad("Which device is this?")
	}
	for i, it := range in.Items {
		if !keyRE.MatchString(it.Key) {
			return nil, bad("A download in the list isn't valid.")
		}
		in.Items[i].Section = a.sectionOf(it.Key)
	}
	if in.Items == nil {
		in.Items = []offlineItem{}
	}
	out := map[string]any{"remove": []string{}, "allowed": true, "tracked": false}
	b := a.btk()
	if b.URL == "" {
		return out, nil
	}
	var got struct {
		Remove  []string `json:"remove"`
		Allowed bool     `json:"allowed"`
		Message string   `json:"message"`
	}
	err := b.send(c.r.Context(), "POST", "/api/offline/sync", nil, map[string]any{"person": c.u.Name, "owner": c.u.Owner,
		"device": in.Device, "full": in.Full, "items": in.Items}, &got)
	if err != nil {
		return out, nil
	}
	if got.Remove == nil {
		got.Remove = []string{}
	}
	allowedMemo.put(c.u.Name, got.Allowed)
	return map[string]any{"remove": got.Remove, "allowed": got.Allowed, "message": got.Message, "tracked": true}, nil
}

// sectionOf is the Plex library a title is in; an episode's is its show's.
func (a *app) sectionOf(key string) string {
	var sec, show string
	a.st.db.QueryRow(`SELECT COALESCE(section,''), COALESCE(show_key,'') FROM items WHERE key=?`, key).Scan(&sec, &show)
	if sec == "" && show != "" && show != key {
		a.st.db.QueryRow(`SELECT COALESCE(section,'') FROM items WHERE key=?`, show).Scan(&sec)
	}
	return sec
}

// btkViewer is BackTrackarr, asked about downloads on behalf of one person.
func (a *app) btkViewer(u *user) btkConn {
	b := a.btk()
	b.Viewer = "owner"
	if !u.Owner {
		b.Viewer = u.Name
	}
	return b
}

// offlineList is who has downloaded what: everyone's for those who may see
// it, otherwise the person's own. Hidden libraries are left out there, and
// again by the filter every answer here passes through.
func (a *app) offlineList(c *call) (any, error) {
	q := url.Values{}
	for _, k := range []string{"person", "device", "status", "q", "removed"} {
		if v := strings.TrimSpace(c.r.URL.Query().Get(k)); v != "" {
			q.Set(k, v)
		}
	}
	b := a.btkViewer(c.u)
	if b.URL == "" {
		return map[string]any{"connected": false}, nil
	}
	var out map[string]any
	if err := b.call(c.r.Context(), "GET", "/api/offline", q, &out); err != nil {
		return nil, err
	}
	out["connected"] = true
	return out, nil
}

// offlineDo removes downloads (one, a person's, a device's or all), keeps
// them after all, or stops someone downloading.
func (a *app) offlineDo(c *call) (any, error) {
	do := c.r.PathValue("do")
	if do != "remove" && do != "keep" && do != "stop" {
		return nil, bad("That isn't something downloads can do.")
	}
	var in map[string]any
	if err := c.body(&in); err != nil {
		return nil, err
	}
	var out json.RawMessage
	if err := a.btkViewer(c.u).send(c.r.Context(), "POST", "/api/offline/"+do, nil, in, &out); err != nil {
		return nil, err
	}
	if do == "stop" {
		allowedMemo.forget()
	}
	return out, nil
}

// allowedMemo remembers for a minute whether someone may download.
var allowedMemo = &memoAllowed{m: map[string]memoAllowedAt{}}

type memoAllowed struct {
	sync.Mutex
	m map[string]memoAllowedAt
}

type memoAllowedAt struct {
	ok bool
	at time.Time
}

func (m *memoAllowed) put(who string, ok bool) {
	m.Lock()
	m.m[strings.ToLower(who)] = memoAllowedAt{ok, time.Now()}
	m.Unlock()
}

func (m *memoAllowed) get(who string) (bool, bool) {
	m.Lock()
	defer m.Unlock()
	v, found := m.m[strings.ToLower(who)]
	if !found || time.Since(v.at) > time.Minute {
		return false, false
	}
	return v.ok, true
}

func (m *memoAllowed) forget() {
	m.Lock()
	m.m = map[string]memoAllowedAt{}
	m.Unlock()
}

// mayDownload refuses a download to someone BackTrackarr has stopped. The
// owner always may; with BackTrackarr away, downloads carry on.
func (a *app) mayDownload(c *call) error {
	if c.u.Owner {
		return nil
	}
	ok, known := allowedMemo.get(c.u.Name)
	if !known {
		b := a.btk()
		if b.URL == "" {
			return nil
		}
		var got struct {
			Allowed bool `json:"allowed"`
		}
		ctx, cancel := context.WithTimeout(c.r.Context(), 5*time.Second)
		defer cancel()
		if err := b.call(ctx, "GET", "/api/offline/allowed", url.Values{"person": {c.u.Name}}, &got); err != nil {
			return nil
		}
		ok = got.Allowed
		allowedMemo.put(c.u.Name, ok)
	}
	if !ok {
		return httpErr{403, "Downloads are turned off for you. Ask the owner to turn them back on."}
	}
	return nil
}
