package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BackTrackarr, paired with an API key made in BackTrackarr (Settings → API
// keys). The key stays on this server and never goes to the apps. Playing
// never waits for it: when it is off, only its parts are missing.

type btkConn struct {
	URL  string `json:"url"` // home address
	Key  string `json:"key"`
	Away string `json:"away,omitempty"` // away (web) address, tried when home doesn't answer
	// As is the Plex person a call is for ("owner" for the owner). With it,
	// BackTrackarr answers with that person's own permissions.
	As string `json:"-"`
	// Viewer is the person looking at downloads ("owner" for the owner).
	// Unlike As, BackTrackarr answers it even for people nobody there is
	// linked to: they see their own.
	Viewer string `json:"-"`
}

// btkWhere remembers which of BackTrackarr's addresses answered last. After
// home fails and away works, away is tried first for a couple of minutes.
var btkWhere struct {
	sync.Mutex
	using     string // "home" or "away"
	awayUntil time.Time
}

// bases are the addresses to try, in order.
func (b btkConn) bases() []string {
	home, away := strings.TrimRight(b.URL, "/"), strings.TrimRight(b.Away, "/")
	if away == "" || away == home {
		return []string{home}
	}
	btkWhere.Lock()
	awayFirst := time.Now().Before(btkWhere.awayUntil)
	btkWhere.Unlock()
	if awayFirst {
		return []string{away, home}
	}
	return []string{home, away}
}

func (b btkConn) worked(base string) {
	btkWhere.Lock()
	defer btkWhere.Unlock()
	if away := strings.TrimRight(b.Away, "/"); away != "" && base == away && away != strings.TrimRight(b.URL, "/") {
		btkWhere.using, btkWhere.awayUntil = "away", time.Now().Add(2*time.Minute)
	} else {
		btkWhere.using, btkWhere.awayUntil = "home", time.Time{}
	}
}

// homeAddress says whether an address is on the home network: a private or
// local address, or a name without a dot.
func homeAddress(addr string) bool {
	u, err := url.Parse(addr)
	if err != nil {
		return false
	}
	h := u.Hostname()
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
	}
	return h == "localhost" || !strings.Contains(h, ".") || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".lan") || strings.HasSuffix(h, ".home.arpa")
}

// cleanWeb checks an address: http or https and a host. Empty stays empty.
func cleanWeb(v string) (string, error) {
	v = strings.TrimRight(strings.TrimSpace(v), "/")
	if v == "" {
		return "", nil
	}
	if !strings.Contains(v, "://") {
		v = "http://" + v
	}
	if u, err := url.Parse(v); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return "", bad(v + " isn't a valid address.")
	}
	return v, nil
}

func (a *app) btk() (b btkConn) {
	json.Unmarshal([]byte(a.st.kv("backtrackarr")), &b)
	return b
}

var btkClient = &http.Client{Timeout: 10 * time.Second}

// btkPageClient waits longer: a page such as the Calendar asks every *arr
// app the first time it's drawn.
var btkPageClient = &http.Client{Timeout: 45 * time.Second}

// btkSlowClient is for what BackTrackarr works out from its whole history: a
// month's report can take longer than btkClient waits. An address nobody is
// at is still given up on quickly, and the apps themselves wait 40 seconds.
var btkSlowClient = func() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = (&net.Dialer{Timeout: 5 * time.Second}).DialContext
	return &http.Client{Timeout: 34 * time.Second, Transport: t}
}()

func btkClientFor(path string) *http.Client {
	if path == "/api/reports" {
		return btkSlowClient
	}
	return btkClient
}

// btkCall asks BackTrackarr's app API and decodes the answer.
func (b btkConn) call(ctx context.Context, method, path string, q url.Values, out any) error {
	return b.send(ctx, method, path, q, nil, out)
}

// send is call with a JSON body.
func (b btkConn) send(ctx context.Context, method, path string, q url.Values, in, out any) error {
	if b.URL == "" {
		return httpErr{409, "BackTrackarr isn't connected. The owner can connect it under Connections."}
	}
	var j []byte
	if in != nil {
		j, _ = json.Marshal(in)
	}
	var resp *http.Response
	var err error
	for _, base := range b.bases() {
		u := base + path
		if len(q) > 0 {
			u += "?" + q.Encode()
		}
		var req *http.Request
		req, err = http.NewRequestWithContext(ctx, method, u, bytes.NewReader(j))
		if err != nil {
			return err
		}
		if in != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Authorization", "Bearer "+b.Key)
		req.Header.Set("Accept", "application/json")
		if b.As != "" {
			req.Header.Set("X-Frontarr-Person", b.As)
		}
		if b.Viewer != "" {
			req.Header.Set("X-Frontarr-Viewer", b.Viewer)
		}
		if resp, err = btkClientFor(path).Do(req); err == nil {
			b.worked(base)
			break
		}
		if ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		return httpErr{502, "BackTrackarr isn't answering. Playing still works; this part is missing for now."}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	switch {
	case (resp.StatusCode == 403 || resp.StatusCode == 404) && b.Viewer != "":
		var e struct{ Error string }
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return httpErr{resp.StatusCode, e.Error}
		}
		if resp.StatusCode == 404 {
			return httpErr{404, "BackTrackarr doesn't keep track of downloads yet. Update BackTrackarr."}
		}
		return httpErr{403, "BackTrackarr doesn't let you do that. Ask the owner."}
	case resp.StatusCode == 403 && b.As != "":
		return httpErr{403, "BackTrackarr doesn't let you do that. Ask the owner."}
	case (resp.StatusCode == 409 || resp.StatusCode == 429) && b.As != "":
		var e struct{ Error string }
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return httpErr{resp.StatusCode, e.Error}
		}
		return httpErr{resp.StatusCode, "Someone changed that already."}
	case resp.StatusCode == 401 || resp.StatusCode == 403:
		return httpErr{502, "BackTrackarr didn't accept the key. Make a new one in BackTrackarr and connect again."}
	case resp.StatusCode == 400:
		var e struct{ Error string }
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return httpErr{400, e.Error}
		}
		return httpErr{400, "BackTrackarr didn't take that."}
	case resp.StatusCode == 404:
		return httpErr{404, "BackTrackarr doesn't have that. If BackTrackarr is old, update it."}
	case resp.StatusCode != 200 && resp.StatusCode != 202: // 202: taken, and being done in the background
		return httpErr{502, fmt.Sprintf("BackTrackarr answered HTTP %d.", resp.StatusCode)}
	}
	if json.Unmarshal(body, out) != nil {
		return httpErr{502, "That address answered, but it isn't BackTrackarr."}
	}
	return nil
}

func (a *app) btkStatus(c *call) (any, error) {
	b := a.btk()
	out := map[string]any{"connected": b.URL != ""}
	if b.URL == "" {
		return out, nil
	}
	if c.u.Owner {
		out["url"], out["away"] = b.URL, b.Away
		out["selfHome"], out["selfAway"] = a.st.kv("self_home"), a.st.kv("self_away")
		out["moved"] = a.st.kv("backtrackarr_moved")
		if since, _ := strconv.ParseInt(a.st.kv("backtrackarr_gone"), 10, 64); since > 0 {
			out["goneSince"] = since
		}
	}
	var me struct {
		Version string `json:"version"`
	}
	if err := b.call(c.r.Context(), "GET", "/api/me", nil, &me); err != nil {
		out["problem"] = err.Error()
	} else {
		out["version"] = me.Version
		btkWhere.Lock()
		out["using"] = btkWhere.using
		btkWhere.Unlock()
		if c.u.Owner {
			if bk := b.backups(c.r.Context(), time.Now()); bk != nil {
				out["backup"] = bk
			}
			if text, warn := b.backNow(c.r.Context()).line(); text != "" {
				out["back"] = map[string]any{"line": text, "warn": warn}
			}
		}
	}
	return out, nil
}

func (a *app) btkSave(c *call) (any, error) {
	var in btkConn
	if err := c.body(&in); err != nil {
		return nil, err
	}
	in.URL, in.Key = strings.TrimRight(strings.TrimSpace(in.URL), "/"), strings.TrimSpace(in.Key)
	var err error
	if in.Away, err = cleanWeb(in.Away); err != nil {
		return nil, err
	}
	if in.URL == "" {
		a.st.setKV("backtrackarr_back", "")
		return map[string]bool{"ok": true}, a.st.setKV("backtrackarr", "")
	}
	if !strings.Contains(in.URL, "://") {
		in.URL = "http://" + in.URL
	}
	if u, err := url.Parse(in.URL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, bad("That address isn't valid.")
	}
	if in.Key == "" {
		in.Key = a.btk().Key // changing only the address
	}
	if in.Key == "" {
		return nil, bad("Paste an API key from BackTrackarr (Settings → API keys).")
	}
	var me struct {
		Version string `json:"version"`
	}
	if err := in.call(c.r.Context(), "GET", "/api/me", nil, &me); err != nil {
		return nil, err
	}
	b, _ := json.Marshal(in)
	if err := a.st.setKV("backtrackarr", string(b)); err != nil {
		return nil, err
	}
	a.arrHandOver()
	return map[string]any{"ok": true, "version": me.Version}, nil
}

type btkRec struct {
	ID         int64    `json:"id"`
	Kind       string   `json:"kind"`
	Title      string   `json:"title"`
	Year       int      `json:"year,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	IMDB       string   `json:"imdb,omitempty"`
	TMDB       int      `json:"tmdb,omitempty"`
	TVDB       int      `json:"tvdb,omitempty"`
	InPlex     bool     `json:"in_plex"`
	AddedTo    string   `json:"added_to,omitempty"`
	Providers  []string `json:"providers,omitempty"`
	Overview   string   `json:"overview,omitempty"`
	TMDBRating float64  `json:"tmdb_rating,omitempty"`
	RT         string   `json:"rt,omitempty"`
	Watchlist  bool     `json:"on_watchlist"`
	Key        string   `json:"key,omitempty"` // this title in Frontarr, to play
	Thumb      string   `json:"thumb,omitempty"`
}

// btkRecs is BackTrackarr's "For you" for the person signed in here, with
// a Play button for whatever is already in Plex.
func (a *app) btkRecs(c *call) (any, error) {
	q := url.Values{}
	// BackTrackarr may know the person by their Plex user name rather than
	// the name shown in Plex: match loosely, else its default person.
	var who struct {
		People []struct {
			Name string `json:"name"`
		} `json:"people"`
	}
	b := a.btk()
	if b.call(c.r.Context(), "GET", "/api/me", nil, &who) == nil {
		flat := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }
		for _, p := range who.People {
			if flat(p.Name) == flat(c.u.Name) {
				q.Set("user", p.Name)
			}
		}
	}
	if k := c.r.URL.Query().Get("kind"); k == "movie" || k == "show" {
		q.Set("kind", k)
	}
	var in struct {
		User  string         `json:"user"`
		Items []btkRec       `json:"items"`
		AddTo map[string]any `json:"add_to"`
	}
	if err := b.call(c.r.Context(), "GET", "/api/recs", q, &in); err != nil {
		return nil, err
	}
	for i := range in.Items {
		r := &in.Items[i]
		typ := map[string]string{"movie": "movie", "show": "show"}[r.Kind]
		var cond string
		var arg any
		switch {
		case r.TMDB != 0:
			cond, arg = "tmdb=?", strconv.Itoa(r.TMDB)
		case r.IMDB != "":
			cond, arg = "imdb=?", r.IMDB
		case r.TVDB != 0:
			cond, arg = "tvdb=?", strconv.Itoa(r.TVDB)
		default:
			continue
		}
		a.st.db.QueryRow(`SELECT key,thumb FROM items WHERE `+theirs("items.key")+` AND type=? AND `+cond+` LIMIT 1`, c.u.ID, typ, arg).Scan(&r.Key, &r.Thumb)
	}
	return map[string]any{"user": in.User, "items": in.Items, "add_to": in.AddTo, "can_add": c.u.Owner}, nil
}

func (a *app) btkAdd(c *call) (any, error) {
	id, err := strconv.ParseInt(c.r.PathValue("id"), 10, 64)
	if err != nil {
		return nil, bad("Which title?")
	}
	var out struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	if err := a.btk().call(c.r.Context(), "POST", fmt.Sprintf("/api/recs/%d/arr", id), nil, &out); err != nil {
		return nil, err
	}
	if strings.HasPrefix(out.Message, "Could not") {
		return nil, errors.New(out.Message)
	}
	return out, nil
}

func (a *app) btkRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/backtrackarr", a.api(true, a.btkStatus))
	m.HandleFunc("POST /api/backtrackarr", a.api(true, ownerOnly(a.btkSave)))
	m.HandleFunc("GET /api/backtrackarr/recs", a.api(true, a.btkRecs))
	m.HandleFunc("POST /api/backtrackarr/recs/{id}/add", a.api(true, ownerOnly(a.btkAdd)))
	m.HandleFunc("GET /api/backtrackarr/page", a.api(true, ownerOnly(a.btkPage)))
	m.HandleFunc("GET /api/backtrackarr/autodelete", a.api(true, ownerOnly(a.btkAutoDelete)))
	m.HandleFunc("POST /api/backtrackarr/autodelete", a.api(true, ownerOnly(a.btkAutoDeleteSave)))
	m.HandleFunc("GET /api/backtrackarr/autodelete/waiting", a.api(true, ownerOnly(a.btkWaiting)))
	m.HandleFunc("POST /api/backtrackarr/autodelete/keep", a.api(true, ownerOnly(a.btkKeep)))
	m.HandleFunc("GET /api/backtrackarr/find", a.api(true, ownerOnly(a.btkFind)))
	m.HandleFunc("POST /api/backtrackarr/pair", a.api(true, ownerOnly(a.btkPairStart)))
	m.HandleFunc("GET /api/backtrackarr/pair", a.api(true, ownerOnly(a.btkPairCheck)))
	m.HandleFunc("POST /api/backtrackarr/self", a.api(true, ownerOnly(a.btkSelfSave)))
	m.HandleFunc("POST /api/backtrackarr/refind", a.api(true, ownerOnly(a.btkRefindNow)))
	m.HandleFunc("GET /api/work", a.api(true, ownerOnly(a.workReport)))
}

// ---- finding BackTrackarr and pairing without copying keys ----

// btkLooks says whether an address is a BackTrackarr: its health check
// carries its own header.
func btkLooks(ctx context.Context, base string, wait time.Duration) bool {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", base+"/healthz", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200 && resp.Header.Get("X-Backtrackarr-Boot") != ""
}

// gateways are the addresses of the machines this one sends its traffic
// through: in Docker, that is the computer running it.
func gateways() (out []string) {
	b, _ := os.ReadFile("/proc/net/route")
	for _, l := range strings.Split(string(b), "\n")[1:] {
		f := strings.Fields(l)
		if len(f) > 2 && f[1] == "00000000" {
			if v, err := strconv.ParseUint(f[2], 16, 32); err == nil {
				out = append(out, net.IPv4(byte(v), byte(v>>8), byte(v>>16), byte(v>>24)).String())
			}
		}
	}
	return out
}

func (a *app) btkFind(c *call) (any, error) {
	hosts := []string{}
	hint := c.r.URL.Query().Get("hint")
	if hint != "" && !strings.ContainsAny(hint, "/@?#") {
		hosts = append(hosts, hint)
	}
	if host, _, err := net.SplitHostPort(c.r.Host); err == nil {
		hosts = append(hosts, host)
	} else {
		hosts = append(hosts, c.r.Host)
	}
	out := btkSearch(c.r.Context(), hosts, []string{"8787"}, func(ctx context.Context, u string) bool {
		return btkLooks(ctx, u, 800*time.Millisecond)
	})
	return map[string]any{"found": out}, nil
}

// btkScanLAN: tests turn off looking through whole networks.
var btkScanLAN = true

// btkSearch tries the given hosts, the likely places and every address on the
// small private networks in sight (a private hint's network too: from inside
// Docker this machine only sees its own little network, while the address the
// person opened Frontarr at is on the home network).
func btkSearch(ctx context.Context, hosts, ports []string, looks func(context.Context, string) bool) []string {
	seen, try := map[string]bool{}, []string{}
	add := func(host string) {
		if host == "" {
			return
		}
		for _, p := range ports {
			u := "http://" + net.JoinHostPort(host, p)
			if !seen[u] {
				seen[u] = true
				try = append(try, u)
			}
		}
	}
	var nets []*net.IPNet
	for _, h := range hosts {
		add(h)
		if ip := net.ParseIP(h).To4(); ip != nil && ip.IsPrivate() {
			nets = append(nets, &net.IPNet{IP: ip.Mask(net.CIDRMask(24, 32)), Mask: net.CIDRMask(24, 32)})
		}
	}
	for _, g := range gateways() {
		add(g)
	}
	add("host.docker.internal")
	add("backtrackarr")
	add("127.0.0.1")
	// Every address on this machine's own networks (small ones only).
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, ad := range addrs {
			n, ok := ad.(*net.IPNet)
			if !ok || n.IP.To4() == nil || n.IP.IsLoopback() {
				continue
			}
			if ones, _ := n.Mask.Size(); ones < 24 {
				n = &net.IPNet{IP: n.IP.Mask(net.CIDRMask(24, 32)), Mask: net.CIDRMask(24, 32)}
			}
			nets = append(nets, n)
		}
	}
	if !btkScanLAN {
		nets = nil
	}
	for _, n := range nets {
		base := n.IP.Mask(n.Mask).To4()
		for i := 1; i < 255; i++ {
			add(net.IPv4(base[0], base[1], base[2], byte(i)).String())
		}
	}
	found := make([]bool, len(try))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 128)
	for i, u := range try {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			found[i] = looks(ctx, u)
		}()
	}
	wg.Wait()
	var out []string
	for i, u := range try {
		if found[i] {
			out = append(out, u)
		}
	}
	return out
}

type btkPairing struct {
	URL, ID, Secret, Code, Back string
	At                          time.Time
}

var btkPend struct {
	sync.Mutex
	p *btkPairing
}

func (a *app) btkPairStart(c *call) (any, error) {
	var in struct{ URL, Self, Invite string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	in.URL = strings.TrimRight(strings.TrimSpace(in.URL), "/")
	if !strings.Contains(in.URL, "://") {
		in.URL = "http://" + in.URL
	}
	if u, err := url.Parse(in.URL); err != nil || u.Host == "" {
		return nil, bad("That address isn't valid.")
	}
	if u, err := url.Parse(in.Self); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, bad("Frontarr's own address isn't known.")
	}
	if !btkLooks(c.r.Context(), in.URL, 5*time.Second) {
		return nil, httpErr{502, "No BackTrackarr answers at " + in.URL + "."}
	}
	self := strings.TrimRight(in.Self, "/")
	if homeAddress(self) {
		a.st.setKV("self_home", self)
	} else if a.st.kv("self_away") == "" {
		a.st.setKV("self_away", self)
	}
	// BackTrackarr reaches this server at its home address when there is one.
	if h := a.st.kv("self_home"); h != "" {
		self = h
	}
	p := &btkPairing{URL: in.URL, Secret: randomHex(24), Code: btkCode(), Back: "fr_" + randomHex(32), At: time.Now()}
	body, _ := json.Marshal(map[string]string{"name": "Frontarr (" + a.st.kv("server_name") + ")", "url": self, "away": a.st.kv("self_away"), "code": p.Code, "secret": p.Secret, "key": p.Back, "invite": in.Invite})
	req, _ := http.NewRequestWithContext(c.r.Context(), "POST", in.URL+"/pair/frontarr", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := btkClient.Do(req)
	if err != nil {
		return nil, httpErr{502, "BackTrackarr isn't answering."}
	}
	defer resp.Body.Close()
	var ans struct {
		ID    string `json:"id"`
		Error string `json:"error"`
	}
	json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&ans)
	if resp.StatusCode == 404 || resp.StatusCode == 405 {
		return nil, httpErr{502, "That BackTrackarr is too old to pair. Update it, or paste an API key instead."}
	}
	if resp.StatusCode != 200 || ans.ID == "" {
		return nil, httpErr{502, "BackTrackarr refused: " + ans.Error}
	}
	p.ID = ans.ID
	btkPend.Lock()
	btkPend.p = p
	btkPend.Unlock()
	return map[string]any{"code": p.Code, "allow": in.URL + "/frontarr/pair"}, nil
}

// btkPairCheck asks BackTrackarr whether the pairing was allowed, and keeps
// the key it hands over.
func (a *app) btkPairCheck(c *call) (any, error) {
	btkPend.Lock()
	p := btkPend.p
	btkPend.Unlock()
	if p == nil || time.Since(p.At) > 10*time.Minute {
		return map[string]any{"state": "none"}, nil
	}
	req, _ := http.NewRequestWithContext(c.r.Context(), "GET", p.URL+"/pair/frontarr/"+url.PathEscape(p.ID), nil)
	req.Header.Set("X-Pair-Secret", p.Secret)
	resp, err := btkClient.Do(req)
	if err != nil {
		return map[string]any{"state": "waiting"}, nil
	}
	defer resp.Body.Close()
	var ans struct{ State, Token, Away string }
	json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&ans)
	if resp.StatusCode == 404 {
		ans.State = "none"
	}
	if ans.State == "allowed" && ans.Token != "" {
		away, _ := cleanWeb(ans.Away)
		b, _ := json.Marshal(btkConn{URL: p.URL, Key: ans.Token, Away: away})
		if err := a.st.setKV("backtrackarr", string(b)); err != nil {
			return nil, err
		}
		a.st.setKV("backtrackarr_back", hashToken(p.Back))
		a.arrHandOver()
		ans.State = "paired"
	}
	if ans.State != "waiting" {
		btkPend.Lock()
		btkPend.p = nil
		btkPend.Unlock()
	}
	return map[string]any{"state": ans.State}, nil
}

// btkCode is the six-digit code both apps show, so the right Frontarr is allowed.
func btkCode() string {
	n, _ := strconv.ParseUint(randomHex(4), 16, 32)
	return fmt.Sprintf("%06d", n%1000000)
}

// btkChanged tells a paired BackTrackarr that something was just changed in
// Plex from here, so it reads it now instead of minutes or a day later. It
// reads Plex itself, so a lost message only means waiting for its next turn.
func (a *app) btkChanged(u *user, key, what string) {
	b := a.btk()
	if b.URL == "" {
		return
	}
	name := u.Name
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := b.send(ctx, "POST", "/api/frontarr/changed", nil, map[string]string{"user": name, "key": key, "what": what}, &map[string]any{}); err != nil {
			log.Printf("telling BackTrackarr: %v", err)
		}
	}()
}

// btkPage shows one of BackTrackarr's own pages here, as BackTrackarr's apps
// get it: an outline of blocks the page draws itself. Only the owner, only
// reading, and only the pages about watching: what's played, coming up and
// each year.
func btkPageAllowed(p string) bool {
	switch {
	case p == "/", p == "/history", p == "/calendar", p == "/year", p == "/show":
		return true
	case strings.HasPrefix(p, "/year/"), strings.HasPrefix(p, "/title/"):
		return !strings.Contains(p[1:], "//") && !strings.Contains(p, "..")
	}
	return false
}

func (a *app) btkPage(c *call) (any, error) {
	b := a.btk()
	if b.URL == "" {
		return nil, httpErr{409, "BackTrackarr isn't connected. The owner can connect it under Connections."}
	}
	u, err := url.Parse(c.r.URL.Query().Get("path"))
	if err != nil || u.Scheme != "" || u.Host != "" || !btkPageAllowed(u.Path) {
		return nil, errNotFound
	}
	req, err := http.NewRequestWithContext(c.r.Context(), "GET", strings.TrimRight(b.URL, "/")+u.RequestURI(), nil)
	if err != nil {
		return nil, errNotFound
	}
	req.Header.Set("Authorization", "Bearer "+b.Key)
	req.Header.Set("Accept", "application/json")
	if base := b.bases()[0]; base != strings.TrimRight(b.URL, "/") {
		req.URL, _ = url.Parse(base + u.RequestURI())
	}
	// The Calendar comes as its own data (days and what's on each), drawn
	// here as a grid; other pages come as an outline of blocks.
	if c.r.URL.Query().Get("data") != "1" || u.Path != "/calendar" {
		req.Header.Set("X-View", "blocks")
	}
	resp, err := btkPageClient.Do(req)
	if err != nil {
		return nil, httpErr{502, "BackTrackarr isn't answering."}
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, httpErr{502, fmt.Sprintf("BackTrackarr answered HTTP %d.", resp.StatusCode)}
	}
	var out json.RawMessage
	if json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out) != nil {
		return nil, httpErr{502, "BackTrackarr's answer couldn't be read."}
	}
	return out, nil
}

// ---- auto-delete, set here, carried out by BackTrackarr ----

// btkAutoDelete is BackTrackarr's auto-delete rule for one movie or show, found
// by the outside ids Plex has for it. Each Sonarr or Radarr copy has its own.
func (a *app) btkAutoDelete(c *call) (any, error) {
	b := a.btk()
	if b.URL == "" {
		return nil, httpErr{409, "BackTrackarr isn't connected. The owner can connect it under Connections."}
	}
	key := c.r.URL.Query().Get("key")
	if !keyRE.MatchString(key) {
		return nil, bad("Which title?")
	}
	it, err := a.plex(c.u).item(c.r.Context(), key)
	if err != nil {
		return nil, err
	}
	if it.Type != "movie" && it.Type != "show" {
		return map[string]any{"rules": []any{}}, nil
	}
	q := url.Values{"kind": {it.Type}}
	for _, g := range it.Guids {
		site, id, _ := strings.Cut(g.ID, "://")
		if site == "tmdb" || site == "tvdb" || site == "imdb" {
			q.Set(site, id)
		}
	}
	var out json.RawMessage
	if err := b.call(c.r.Context(), "GET", "/api/frontarr/autodelete", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *app) btkAutoDeleteSave(c *call) (any, error) {
	var in struct {
		Instance    string   `json:"instance"`
		ArrID       int64    `json:"arr_id"`
		Enabled     bool     `json:"enabled"`
		Users       []string `json:"users"`
		WaitMinutes int      `json:"wait_minutes"`
		// Left out, BackTrackarr keeps what it has: an older app doesn't know it.
		WholeSeries *bool `json:"whole_series,omitempty"`
		KeepLast    *int  `json:"keep_last,omitempty"`
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.Instance == "" || in.ArrID <= 0 || in.WaitMinutes < 0 || in.KeepLast != nil && *in.KeepLast < 0 {
		return nil, bad("That setting isn't valid.")
	}
	var out json.RawMessage
	if err := a.btk().send(c.r.Context(), "POST", "/api/frontarr/autodelete", nil, in, &out); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

// btkWaiting is one title's files that will be deleted, and those kept.
func (a *app) btkWaiting(c *call) (any, error) {
	q := c.r.URL.Query()
	id, _ := strconv.ParseInt(q.Get("arr_id"), 10, 64)
	if q.Get("instance") == "" || id <= 0 {
		return nil, bad("Which title?")
	}
	var out json.RawMessage
	err := a.btk().call(c.r.Context(), "GET", "/api/frontarr/autodelete/waiting", url.Values{"instance": {q.Get("instance")}, "arr_id": {strconv.FormatInt(id, 10)}}, &out)
	return out, err
}

// btkKeep keeps one of those files, or lets it go after all.
func (a *app) btkKeep(c *call) (any, error) {
	var in struct {
		Instance string `json:"instance"`
		ArrID    int64  `json:"arr_id"`
		Key      string `json:"key"`
		Keep     bool   `json:"keep"`
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.Instance == "" || in.ArrID <= 0 || in.Key == "" {
		return nil, bad("Which file?")
	}
	var out json.RawMessage
	if err := a.btk().send(c.r.Context(), "POST", "/api/frontarr/autodelete/keep", nil, in, &out); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

// ---- the names people go by ----

// btkName is one person's "Name to show", set in BackTrackarr.
type btkName struct {
	Name    string `json:"name"`
	Display string `json:"display"`
}

var btkNames struct {
	sync.Mutex
	url     string
	list    []btkName
	at      time.Time
	asked   bool
	working bool
}

// names is what BackTrackarr calls each person, kept for a couple of minutes.
// Only the very first ask waits, and only briefly; after that an old answer is
// given while a new one is fetched behind it. Without BackTrackarr there are
// none, and everyone goes by their real name.
func (a *app) names() []btkName {
	b := a.btk()
	n := &btkNames
	n.Lock()
	if n.url != b.URL {
		n.url, n.list, n.asked, n.at = b.URL, nil, false, time.Time{}
	}
	if b.URL == "" {
		n.Unlock()
		return nil
	}
	fetch := func(wait time.Duration) {
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		var me struct {
			Names []btkName `json:"names"`
		}
		err := b.call(ctx, "GET", "/api/me", nil, &me)
		if err == nil { // for after a restart, so nobody waits for them then
			if j, _ := json.Marshal(me.Names); a.st.kv("backtrackarr_names") != string(j) {
				a.st.setKV("backtrackarr_names", string(j))
			}
		}
		n.Lock()
		defer n.Unlock()
		n.working = false
		if n.url != b.URL {
			return
		}
		n.asked, n.at = true, time.Now()
		if err == nil {
			n.list = me.Names
		}
	}
	if !n.asked && json.Unmarshal([]byte(a.st.kv("backtrackarr_names")), &n.list) == nil {
		n.asked = true // what it said last holds; asked again below
	}
	if !n.asked && !n.working {
		n.working = true
		n.Unlock()
		fetch(2 * time.Second)
		n.Lock()
	} else if !n.working && time.Since(n.at) > 2*time.Minute {
		n.working = true
		a.saving.Add(1)
		go func() {
			defer a.saving.Done()
			fetch(10 * time.Second)
		}()
	}
	out := n.list
	n.Unlock()
	return out
}

// shown is the name a person goes by: their "Name to show" from BackTrackarr
// when there is one, else their own name. Only for words people read; what is
// sent to Plex or BackTrackarr stays the real name.
func (a *app) shown(name string) string {
	for _, x := range a.names() {
		if x.Display != "" && strings.EqualFold(x.Name, name) {
			return x.Display
		}
	}
	return name
}

// btkSelfSave keeps this server's own home and away addresses and tells a
// paired BackTrackarr, which checks a new home address before using it.
func (a *app) btkSelfSave(c *call) (any, error) {
	var in struct{ Home, Away string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	home, err := cleanWeb(in.Home)
	if err != nil {
		return nil, err
	}
	away, err := cleanWeb(in.Away)
	if err != nil {
		return nil, err
	}
	a.st.setKV("self_home", home)
	a.st.setKV("self_away", away)
	out := map[string]any{"ok": true}
	if a.btk().URL != "" {
		if err := a.btkTellSelf(c.r.Context()); err != nil {
			out["problem"] = "Saved here, but BackTrackarr wasn't told: " + err.Error()
		}
	}
	return out, nil
}

// btkTellSelf gives BackTrackarr this server's own addresses.
func (a *app) btkTellSelf(ctx context.Context) error {
	home, away := a.st.kv("self_home"), a.st.kv("self_away")
	if home == "" && away == "" {
		return nil
	}
	return a.btk().send(ctx, "POST", "/api/frontarr/addresses", nil, map[string]string{"home": home, "away": away}, &map[string]any{})
}
