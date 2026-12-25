package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The *arr apps. Only the owner connects and uses them. Keys stay on the
// server: pages are told that a key is saved, never what it is.

type arrApp struct {
	api    string // path before every call
	lookup string // what can be searched and added, if anything
	queue  bool
}

var arrApps = map[string]arrApp{
	"sonarr":   {"/api/v3", "series", true},
	"radarr":   {"/api/v3", "movie", true},
	"lidarr":   {"/api/v1", "artist", true},
	"readarr":  {"/api/v1", "author", true},
	"whisparr": {"/api/v3", "", true},
	"mylar":    {"/api", "", false},
	"prowlarr": {"/api/v1", "", false},
	"bazarr":   {"/api", "", false},
}

// arrOrder is how the apps are listed.
var arrOrder = []string{"sonarr", "radarr", "whisparr", "lidarr", "readarr", "mylar", "bazarr", "prowlarr"}

// An app can have more than one copy: the first is named after its kind
// ("radarr"), the others get a number ("radarr-2"), as in BackTrackarr.
func arrKind(name string) string {
	if i := strings.LastIndexByte(name, '-'); i > 0 {
		return name[:i]
	}
	return name
}

func arrKnown(name string) bool {
	k := arrKind(name)
	if _, ok := arrApps[k]; !ok {
		return false
	}
	if k == name {
		return true
	}
	n, err := strconv.Atoi(name[len(k)+1:])
	return err == nil && n >= 2 && n <= 9
}

type arrConn struct {
	URL   string `json:"url"`
	Key   string `json:"key"`
	Title string `json:"title,omitempty"` // the name BackTrackarr gives it
	Slot  string `json:"slot,omitempty"`  // where BackTrackarr keeps it
	Adult bool   `json:"adult,omitempty"`
	// Proxy: BackTrackarr keeps the key and makes the calls (arrCall goes
	// through it); no key is kept here.
	Proxy bool `json:"proxy,omitempty"`
	btk   btkConn
}

// arrLabel is what an app is called on screen.
func arrLabel(name string, c arrConn) string {
	if c.Title != "" && c.Title != name {
		return arrTitle(c.Title)
	}
	k := arrKind(name)
	if k == "mylar" {
		return "Mylar3"
	}
	if k != name {
		return arrTitle(k) + " " + name[len(k)+1:]
	}
	return arrTitle(name)
}

// ownArrs is the copy kept here: the only set until BackTrackarr is paired,
// and after that what was last read from it.
func (a *app) ownArrs() map[string]arrConn {
	out := map[string]arrConn{}
	json.Unmarshal([]byte(a.st.kv("arrs")), &out)
	b := a.btk()
	for n, c := range out {
		if !c.Proxy {
			continue
		}
		if b.URL == "" { // BackTrackarr was disconnected: its apps went with it
			delete(out, n)
			continue
		}
		c.btk = b
		out[n] = c
	}
	return out
}

var arrHTTP = &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (a *app) arr(ctx context.Context, name, method, path string, q url.Values, in, out any) error {
	c, ok := a.arrs()[name]
	if !ok {
		return httpErr{404, name + " isn't connected."}
	}
	return arrCall(ctx, name, c, method, path, q, in, out)
}

func arrCall(ctx context.Context, name string, c arrConn, method, path string, q url.Values, in, out any) error {
	title := arrLabel(name, c)
	var j []byte
	if in != nil {
		var err error
		if j, err = json.Marshal(in); err != nil {
			return err
		}
	}
	bases := []string{strings.TrimRight(c.URL, "/") + arrApps[arrKind(name)].api}
	if c.Proxy {
		bases = nil
		for _, b := range c.btk.bases() {
			bases = append(bases, b+"/api/frontarr/arr/"+url.PathEscape(c.Slot))
		}
		if len(bases) == 0 {
			return httpErr{502, title + " is kept in BackTrackarr, which isn't connected."}
		}
		if path == "" { // Mylar3: BackTrackarr redirects its address without the last slash, and redirects aren't followed
			path = "/"
		}
	} else if arrKind(name) == "mylar" { // Mylar3 takes its key in the address
		q2 := url.Values{"apikey": {c.Key}}
		for k, v := range q {
			q2[k] = v
		}
		q = q2
	}
	var resp *http.Response
	var err error
	for _, base := range bases {
		u := base + path
		if len(q) > 0 {
			u += "?" + q.Encode()
		}
		var r *http.Request
		if r, err = http.NewRequestWithContext(ctx, method, u, bytes.NewReader(j)); err != nil {
			return bad("That address isn't valid.")
		}
		if c.Proxy {
			r.Header.Set("Authorization", "Bearer "+c.btk.Key)
		} else {
			r.Header.Set("X-Api-Key", c.Key)
		}
		r.Header.Set("Accept", "application/json")
		if in != nil {
			r.Header.Set("Content-Type", "application/json")
		}
		if resp, err = arrHTTP.Do(r); err == nil {
			if c.Proxy {
				c.btk.worked(base[:len(base)-len("/api/frontarr/arr/"+url.PathEscape(c.Slot))])
			}
			break
		}
		if ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		if c.Proxy {
			return httpErr{502, "BackTrackarr isn't answering, and it keeps " + title + ". Playing still works."}
		}
		return httpErr{502, "Couldn't reach " + title + "."}
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	switch {
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		var es []struct {
			Msg  string `json:"errorMessage"`
			From string `json:"from"`
		}
		if json.Unmarshal(b, &es) == nil && len(es) > 0 && es[0].Msg != "" {
			if es[0].From == "backtrackarr" {
				return httpErr{502, es[0].Msg}
			}
			return httpErr{502, title + ": " + es[0].Msg}
		}
		var one struct {
			Msg string `json:"message"`
		}
		var words string // Bazarr says what's wrong as plain text
		switch {
		case (resp.StatusCode == 401 || resp.StatusCode == 403) && c.Proxy:
			return httpErr{502, "BackTrackarr didn't accept Frontarr's key, or is too old to share its apps this way. Update BackTrackarr, then pair again."}
		case resp.StatusCode == 401 || resp.StatusCode == 403:
			return httpErr{502, title + " refused the API key."}
		case resp.StatusCode >= 400 && json.Unmarshal(b, &words) == nil && words != "":
			return httpErr{502, title + ": " + words}
		case resp.StatusCode == 404 && c.Proxy && !bytes.HasPrefix(bytes.TrimSpace(b), []byte("{")):
			return httpErr{502, "BackTrackarr is too old to share " + title + " this way. Update BackTrackarr."}
		case json.Unmarshal(b, &one) == nil && one.Msg != "":
			return httpErr{502, title + ": " + one.Msg}
		}
		return httpErr{502, fmt.Sprintf("%s answered HTTP %d.", title, resp.StatusCode)}
	case err != nil:
		return err
	case out == nil:
		return nil
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil
	}
	if json.Unmarshal(b, out) != nil {
		return httpErr{502, "That address doesn't answer like " + title + "."}
	}
	return nil
}

func ownerOnly(fn func(*call) (any, error)) func(*call) (any, error) {
	return func(c *call) (any, error) {
		if !c.u.Owner {
			return nil, httpErr{403, "Only the owner can do that."}
		}
		return fn(c)
	}
}

func (a *app) arrRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/arr", a.api(true, ownerOnly(a.arrHome)))
	m.HandleFunc("POST /api/arr/connect", a.api(true, ownerOnly(a.arrConnect)))
	m.HandleFunc("GET /api/arr/find", a.api(true, ownerOnly(a.arrFind)))
	m.HandleFunc("POST /api/arr/add", a.api(true, ownerOnly(a.arrAdd)))
	a.arrFullRoutes(m)
}

func (a *app) arrConnect(c *call) (any, error) {
	var in struct {
		Name, URL, Key string
		Title          *string // the name on screen; nil leaves it
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !arrKnown(in.Name) {
		return nil, bad("Frontarr doesn't know that app.")
	}
	all := a.arrs()
	was, had := all[in.Name]
	b := a.btk()
	shared, ctx := b.URL != "", c.r.Context()
	slot := was.Slot
	if slot == "" { // where BackTrackarr keeps this copy: RADARR, RADARR_2
		slot = strings.ToUpper(arrKind(in.Name))
		if k := arrKind(in.Name); k != in.Name {
			slot += "_" + in.Name[len(k)+1:]
		}
	}
	title := was.Title
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
		if len(title) > 40 {
			return nil, bad("Use a shorter name.")
		}
	}
	if strings.TrimSpace(in.URL) == "" {
		if !had {
			return map[string]bool{"ok": true}, nil
		}
		if shared {
			if err := b.send(ctx, "POST", "/api/arr/shared", nil, map[string]any{"kind": arrKind(in.Name), "slot": slot, "remove": true}, &map[string]any{}); err != nil {
				return nil, err
			}
			arrShare.forget()
		}
		delete(all, in.Name)
		a.arrForgetPrefs(in.Name)
	} else {
		u, err := url.Parse(strings.TrimSpace(in.URL))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, bad("Use an address like http://192.168.1.20:8989.")
		}
		conn := arrConn{URL: strings.TrimRight(u.String(), "/"), Key: strings.TrimSpace(in.Key), Title: title, Slot: was.Slot, Adult: was.Adult}
		// A saved key is only reused for the address it was saved for.
		if conn.Key == "" && was.URL == conn.URL {
			conn.Key = was.Key
		}
		// BackTrackarr has the key, and it stays with its address: only the name changes.
		keptThere := conn.Key == "" && shared && was.Proxy && was.URL == conn.URL
		if conn.Key == "" && !keptThere {
			return nil, bad("Enter the API key too. It's in the app under Settings, General.")
		}
		if !keptThere {
			if err := arrPing(ctx, in.Name, conn); err != nil {
				return nil, err
			}
		}
		all[in.Name] = conn
		if shared {
			send := map[string]any{"kind": arrKind(in.Name), "slot": slot, "url": conn.URL, "key": conn.Key, "replace": true}
			if in.Title != nil && title != "" {
				send["name"] = title
			}
			if err := b.send(ctx, "POST", "/api/arr/shared", nil, send, &map[string]any{}); err != nil {
				return nil, err
			}
			arrShare.forget()
			return map[string]bool{"ok": true}, nil // the next read brings it back, without its key
		}
	}
	j, _ := json.Marshal(all)
	return map[string]bool{"ok": true}, a.st.setKV("arrs", string(j))
}

// arrPing checks an address and key answer like that app.
func arrPing(ctx context.Context, name string, c arrConn) error {
	var st map[string]any
	if arrKind(name) == "mylar" {
		if err := arrCall(ctx, name, c, "GET", "", url.Values{"cmd": {"getVersion"}}, nil, &st); err != nil {
			return err
		}
		if ok, _ := st["success"].(bool); !ok {
			return httpErr{502, "Mylar3 refused the API key."}
		}
		return nil
	}
	return arrCall(ctx, name, c, "GET", "/system/status", nil, nil, &st)
}

type arrStatus struct {
	Name      string     `json:"name"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Adult     bool       `json:"adult,omitempty"`
	Connected bool       `json:"connected"`
	Default   bool       `json:"default,omitempty"` // where a new title goes, among copies of its kind
	Copy      bool       `json:"copy,omitempty"`    // not the first of its kind
	Next      string     `json:"next,omitempty"`    // the name another copy would get
	URL       string     `json:"url"`
	CanAdd    bool       `json:"canAdd"`
	Error     string     `json:"error,omitempty"`
	Health    []string   `json:"health"`
	Queue     []arrQueue `json:"queue"`
	Missing   int        `json:"missing"`
	Facts     []string   `json:"facts"`
}

type arrQueue struct {
	ID     int     `json:"id,omitempty"`
	Title  string  `json:"title"`
	Status string  `json:"status"`
	Done   float64 `json:"done"`
	Left   string  `json:"left"`
}

func (a *app) arrHome(c *call) (any, error) {
	conns := a.arrs()
	names := a.arrNames(conns, true)
	def := a.arrPrefs().Def
	out := make([]arrStatus, len(names))
	var wg sync.WaitGroup
	for i, n := range names {
		conn, ok := conns[n]
		out[i] = arrStatus{Name: n, Kind: arrKind(n), Title: arrLabel(n, conn), Adult: conn.Adult, CanAdd: arrApps[arrKind(n)].lookup != "", Health: []string{}, Queue: []arrQueue{}, Facts: []string{}}
		k := arrKind(n)
		out[i].Copy = k != n
		for m := 2; m <= 9 && !out[i].Copy; m++ {
			if _, taken := conns[k+"-"+strconv.Itoa(m)]; !taken {
				out[i].Next = k + "-" + strconv.Itoa(m)
				break
			}
		}
		out[i].Default = ok && arrDefault(conns, def, k) == n
		if ok {
			out[i].Connected, out[i].URL = true, conn.URL
			if arrsShared() {
				out[i].Facts = append(out[i].Facts, "Kept in BackTrackarr")
			}
			if conn.Adult {
				out[i].Facts = append(out[i].Facts, "Adult")
			}
			wg.Go(func() {
				if err := a.arrFill(c.r.Context(), n, &out[i]); err != nil {
					out[i].Error = err.Error()
				}
			})
		}
	}
	wg.Wait()
	return out, nil
}

func (a *app) arrFill(ctx context.Context, n string, s *arrStatus) error {
	if arrKind(n) == "mylar" {
		var idx struct {
			Success *bool `json:"success"`
			Data    []struct {
				Status string `json:"Status"`
			} `json:"data"`
		}
		if err := a.arr(ctx, n, "GET", "", url.Values{"cmd": {"getIndex"}}, nil, &idx); err != nil {
			return err
		}
		if idx.Success != nil && !*idx.Success { // Mylar3 answers a wrong key with 200
			if a.arrs()[n].Proxy {
				return httpErr{502, "Mylar3 refused the API key saved in BackTrackarr."}
			}
			return httpErr{502, "Mylar3 refused the API key."}
		}
		s.Facts = append(s.Facts, fmt.Sprintf("%d comic series", len(idx.Data)))
		var w struct { // Mylar3 lists what it wants under "issues" (and "annuals")
			Issues  []any `json:"issues"`
			Annuals []any `json:"annuals"`
		}
		err := a.arr(ctx, n, "GET", "", url.Values{"cmd": {"getWanted"}}, nil, &w)
		s.Missing = len(w.Issues) + len(w.Annuals)
		return err
	}
	if n == "bazarr" {
		var b struct {
			Episodes  int `json:"episodes"`
			Movies    int `json:"movies"`
			Providers int `json:"providers"`
		}
		err := a.arr(ctx, n, "GET", "/badges", nil, nil, &b)
		s.Missing = b.Episodes + b.Movies
		if b.Providers > 0 {
			s.Health = append(s.Health, fmt.Sprintf("%d subtitle providers have problems", b.Providers))
		}
		return err
	}
	var health []struct {
		Message string `json:"message"`
	}
	if err := a.arr(ctx, n, "GET", "/health", nil, nil, &health); err != nil {
		return err
	}
	for _, h := range health {
		s.Health = append(s.Health, h.Message)
	}
	if n == "prowlarr" {
		var ix []struct {
			Enable bool `json:"enable"`
		}
		err := a.arr(ctx, n, "GET", "/indexer", nil, nil, &ix)
		on := 0
		for _, x := range ix {
			if x.Enable {
				on++
			}
		}
		s.Facts = append(s.Facts, fmt.Sprintf("%d of %d indexers on", on, len(ix)))
		return err
	}
	q, err := arrQueueOf(ctx, n, a.arrs()[n])
	if err != nil {
		return err
	}
	s.Queue = append(s.Queue, q...)
	var w struct {
		Total int `json:"totalRecords"`
	}
	err = a.arr(ctx, n, "GET", "/wanted/missing", url.Values{"page": {"1"}, "pageSize": {"1"}, "monitored": {"true"}}, nil, &w)
	s.Missing = w.Total
	return err
}

// arrQueueOf lists what one app is downloading.
func arrQueueOf(ctx context.Context, n string, c arrConn) ([]arrQueue, error) {
	var q struct {
		Records []struct {
			ID     int     `json:"id"`
			Title  string  `json:"title"`
			Status string  `json:"status"`
			State  string  `json:"trackedDownloadState"`
			Size   float64 `json:"size"`
			Left   float64 `json:"sizeleft"`
			Time   string  `json:"timeleft"`
		} `json:"records"`
	}
	if err := arrCall(ctx, n, c, "GET", "/queue", url.Values{"page": {"1"}, "pageSize": {"50"}}, nil, &q); err != nil {
		return nil, err
	}
	out := []arrQueue{}
	for _, r := range q.Records {
		x := arrQueue{ID: r.ID, Title: r.Title, Status: r.Status, Left: timeLeft(r.Time)}
		if r.State == "importBlocked" || r.State == "importPending" {
			x.Status = "waiting to import"
		}
		if r.Size > 0 {
			x.Done = 1 - r.Left/r.Size
		}
		out = append(out, x)
	}
	return out, nil
}

// arrFind searches one app's own catalog, and lists its choices for adding.
func (a *app) arrFind(c *call) (any, error) {
	n, term := c.r.FormValue("app"), strings.TrimSpace(c.r.FormValue("q"))
	kind := arrApps[arrKind(n)].lookup
	if kind == "" || term == "" {
		return nil, bad("Choose an app and type a title.")
	}
	var found []map[string]any
	if err := a.arr(c.r.Context(), n, "GET", "/"+kind+"/lookup", url.Values{"term": {term}}, nil, &found); err != nil {
		return nil, err
	}
	res := []map[string]any{}
	for _, f := range found[:min(len(found), 20)] {
		name, _ := f["title"].(string)
		if name == "" {
			name, _ = f["artistName"].(string)
		}
		if name == "" {
			name, _ = f["authorName"].(string)
		}
		id, _ := f["id"].(float64)
		res = append(res, map[string]any{"ref": arrRef(f), "title": name, "year": f["year"], "overview": f["overview"], "have": id > 0})
	}
	opts := map[string]any{"results": res}
	for key, path := range map[string]string{"profiles": "/qualityprofile", "folders": "/rootfolder"} {
		var l []map[string]any
		if err := a.arr(c.r.Context(), n, "GET", path, nil, nil, &l); err != nil {
			return nil, err
		}
		o := []map[string]any{}
		for _, x := range l {
			label := x["name"]
			if key == "folders" {
				label = x["path"]
			}
			o = append(o, map[string]any{"id": x["id"], "name": label})
		}
		opts[key] = o
	}
	return opts, nil
}

// arrRef is the outside id that names a result in that app's catalog.
func arrRef(f map[string]any) string {
	for _, k := range []string{"tvdbId", "tmdbId", "foreignArtistId", "foreignAuthorId"} {
		switch v := f[k].(type) {
		case float64:
			if v > 0 {
				return k + ":" + strconv.Itoa(int(v))
			}
		case string:
			if v != "" {
				return k + ":" + v
			}
		}
	}
	return ""
}

func (a *app) arrAdd(c *call) (any, error) {
	var in struct {
		App, Q, Ref     string
		Profile, Folder int
		Search          bool
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	kind, ctx := arrApps[arrKind(in.App)].lookup, c.r.Context()
	if kind == "" || in.Ref == "" {
		return nil, bad("Choose what to add.")
	}
	// Look it up again, so what is added is exactly what the app knows.
	var found []map[string]any
	if err := a.arr(ctx, in.App, "GET", "/"+kind+"/lookup", url.Values{"term": {in.Q}}, nil, &found); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(found, func(f map[string]any) bool { return arrRef(f) == in.Ref })
	if i < 0 {
		return nil, httpErr{404, "That title is no longer in the results. Search again."}
	}
	item := found[i]
	var folders []struct {
		ID   int    `json:"id"`
		Path string `json:"path"`
	}
	if err := a.arr(ctx, in.App, "GET", "/rootfolder", nil, nil, &folders); err != nil {
		return nil, err
	}
	for _, f := range folders {
		if f.ID == in.Folder {
			item["rootFolderPath"] = f.Path
		}
	}
	if item["rootFolderPath"] == nil || in.Profile == 0 {
		return nil, bad("Choose a quality and a folder.")
	}
	item["qualityProfileId"], item["monitored"] = in.Profile, true
	switch arrKind(in.App) {
	case "sonarr":
		item["seasonFolder"] = true
		item["addOptions"] = map[string]any{"monitor": "all", "searchForMissingEpisodes": in.Search}
	case "radarr":
		item["minimumAvailability"] = "released"
		item["addOptions"] = map[string]any{"searchForMovie": in.Search}
	default:
		var mp []struct {
			ID int `json:"id"`
		}
		if err := a.arr(ctx, in.App, "GET", "/metadataprofile", nil, nil, &mp); err != nil {
			return nil, err
		}
		if len(mp) > 0 {
			item["metadataProfileId"] = mp[0].ID
		}
		item["addOptions"] = map[string]any{"monitor": "all", "searchForMissing" + map[string]string{"lidarr": "Albums", "readarr": "Books"}[arrKind(in.App)]: in.Search}
	}
	return map[string]bool{"ok": true}, a.arr(ctx, in.App, "POST", "/"+kind, nil, item, nil)
}
