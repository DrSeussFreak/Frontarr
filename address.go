package main

import (
	"context"
	"log"
	"net"
	"net/url"
	"strings"
	"time"
)

// Plex can have an address at home and one for away. Frontarr uses the first
// that answers as the right server, home first, and looks again now and then
// and whenever Plex stops answering.

const addressEvery = 20 * time.Second

func (a *app) addresses() (home []string, away string) {
	// The certified address found at sign-in is safer than a bare one, so it
	// goes first when there is one.
	for _, k := range []string{"plex_direct", "plex_home"} {
		if v := a.st.kv(k); v != "" {
			home = append(home, v)
		}
	}
	return home, a.st.kv("plex_away")
}

// isPlex says whether the right server answers there. No token is sent.
func (a *app) isPlex(ctx context.Context, addr string, wait time.Duration) (answers, right bool) {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	mc, err := newPlex(addr, "", a.clientID).get(ctx, "/identity", nil)
	return err == nil, err == nil && mc.MachineID != "" && mc.MachineID == a.st.kv("machine_id")
}

// chooseAddress switches to the address that works now.
func (a *app) chooseAddress(ctx context.Context) {
	a.choosing.Lock()
	defer a.choosing.Unlock()
	home, away := a.addresses()
	mode := a.st.kv("plex_mode")
	if a.st.kv("machine_id") == "" || away == "" && a.st.kv("plex_home") == "" {
		return // nothing to choose between
	}
	var try []string
	if mode != "away" {
		try = append(try, home...)
	}
	if mode != "home" && away != "" {
		try = append(try, away)
	}
	now := a.st.kv("plex_url")
	for _, addr := range try {
		wait := 2 * time.Second
		if addr == away {
			wait = 8 * time.Second
		}
		if _, ok := a.isPlex(ctx, addr, wait); !ok {
			continue
		}
		if addr != now {
			log.Printf("Plex: now using the %s address", map[bool]string{true: "away", false: "home"}[addr == away])
			a.st.setKV("plex_url", addr)
		}
		return
	}
}

func (a *app) watchAddress() {
	for {
		a.chooseAddress(context.Background())
		select {
		case <-time.After(addressEvery):
		case <-a.lost: // Plex didn't answer somebody; don't wait
		}
	}
}

// plexLost is called when a request got no answer.
func (a *app) plexLost() {
	select {
	case a.lost <- struct{}{}:
	default:
	}
}

func cleanAddress(s string, away bool) (string, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	if s == "" {
		return "", nil
	}
	s = strings.Join(strings.Fields(s), "")
	bare := !strings.Contains(s, "://")
	if bare {
		s = map[bool]string{true: "https://", false: "http://"}[away] + s
	}
	u, err := url.Parse(s)
	if err == nil && u.Port() == "" && u.Host != "" && (bare && !away || strings.HasSuffix(u.Hostname(), ".plex.direct")) {
		// Typed without http:// or a port: Plex's own port, as Plex uses it.
		u.Host = net.JoinHostPort(u.Hostname(), "32400")
		s = u.String()
	}
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Scheme != "http" && u.Scheme != "https" {
		return "", bad("That address isn't valid. It looks like http://192.168.1.20:32400 or https://plex.example.com.")
	}
	if u.Scheme == "http" {
		ip := net.ParseIP(u.Hostname())
		if away {
			return "", bad("The away address has to start with https, so that your sign-in stays private.")
		}
		if ip != nil && !ip.IsPrivate() && !ip.IsLoopback() {
			return "", bad("That home address is on the internet, so it has to start with https.")
		}
	}
	return s, nil
}

func (a *app) addressInfo(c *call) (any, error) {
	if !c.u.Owner {
		return nil, httpErr{403, "Only the owner of the Plex server can change its addresses."}
	}
	home, away := a.addresses()
	now, mode := a.st.kv("plex_url"), a.st.kv("plex_mode")
	if mode == "" {
		mode = "auto"
	}
	shown := a.st.kv("plex_home")
	if shown == "" && len(home) == 0 && now != away {
		shown = now
	}
	using := "home"
	if now == away {
		using = "away"
	}
	_, works := a.isPlex(c.r.Context(), now, 8*time.Second)
	out := map[string]any{"home": shown, "away": away, "mode": mode, "using": using, "works": works, "name": a.st.kv("server_name")}
	if a.st.kv("plex_prev_set") != "" {
		out["before"] = map[string]string{"home": a.st.kv("plex_prev_home"), "away": a.st.kv("plex_prev_away"), "mode": a.st.kv("plex_prev_mode")}
	}
	return out, nil
}

func (a *app) saveAddresses(c *call) (any, error) {
	var in struct{ Home, Away, Mode string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !c.u.Owner {
		return nil, httpErr{403, "Only the owner of the Plex server can change its addresses."}
	}
	home, err := cleanAddress(in.Home, false)
	if err != nil {
		return nil, err
	}
	away, err := cleanAddress(in.Away, true)
	if err != nil {
		return nil, err
	}
	if home == "" && away == "" {
		return nil, bad("Give at least one address.")
	}
	if in.Mode != "home" && in.Mode != "away" {
		in.Mode = "auto"
	}
	if in.Mode == "home" && home == "" || in.Mode == "away" && away == "" {
		return nil, bad("Fill in that address first, or choose Automatic.")
	}
	for _, x := range []string{home, away} {
		if x == "" {
			continue
		}
		// One that doesn't answer may just be out of reach from here.
		if answers, right := a.isPlex(c.r.Context(), x, 8*time.Second); answers && !right {
			return nil, bad(x + " is a different server, not " + a.st.kv("server_name") + ".")
		}
	}
	if now := a.st.kv("plex_url"); strings.Contains(now, ".plex.direct") && a.st.kv("plex_direct") == "" && a.st.kv("plex_away") == "" {
		a.st.setKV("plex_direct", now)
	}
	// Keep what was there, so it can be put back with one click.
	if prevHome, prevAway, prevMode := a.st.kv("plex_home"), a.st.kv("plex_away"), a.st.kv("plex_mode"); prevHome != home || prevAway != away || prevMode != in.Mode {
		for k, v := range map[string]string{"plex_prev_home": prevHome, "plex_prev_away": prevAway, "plex_prev_mode": prevMode, "plex_prev_set": "1"} {
			if err := a.st.setKV(k, v); err != nil {
				return nil, err
			}
		}
	}
	for k, v := range map[string]string{"plex_home": home, "plex_away": away, "plex_mode": in.Mode} {
		if err := a.st.setKV(k, v); err != nil {
			return nil, err
		}
	}
	a.chooseAddress(c.r.Context())
	return a.addressInfo(c)
}

// tryAddress says in plain words whether this server answers at addr.
func (a *app) tryAddress(ctx context.Context, addr string) (ok bool, why string) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	mc, err := newPlex(addr, "", a.clientID).get(ctx, "/identity", nil)
	switch {
	case err != nil && strings.HasPrefix(err.Error(), "couldn't reach"):
		return false, "No answer from there."
	case err != nil || mc.MachineID == "":
		return false, "Something answers there, but it isn't Plex."
	case mc.MachineID != a.st.kv("machine_id"):
		return false, "That's another Plex server, not " + a.st.kv("server_name") + "."
	}
	return true, "Works"
}

// testAddresses checks the addresses before they are saved, so the page can
// say next to each one whether it works.
func (a *app) testAddresses(c *call) (any, error) {
	var in struct{ Home, Away string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !c.u.Owner {
		return nil, httpErr{403, "Only the owner of the Plex server can change its addresses."}
	}
	out := map[string]any{}
	for k, x := range map[string]struct {
		raw  string
		away bool
	}{"home": {in.Home, false}, "away": {in.Away, true}} {
		addr, err := cleanAddress(x.raw, x.away)
		r := map[string]any{"address": addr}
		switch {
		case err != nil:
			r["ok"], r["why"] = false, err.Error()
		case addr == "":
			r["ok"], r["why"] = true, ""
		default:
			r["ok"], r["why"] = a.tryAddress(c.r.Context(), addr)
		}
		out[k] = r
	}
	return out, nil
}
