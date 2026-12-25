package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"
)

// check proves that Plex really delivers: it starts a converted film, a
// track and a live channel, reads a little of each, and stops them.
//
//	frontarr check
func check(a *app) {
	us, err := a.st.users()
	if err != nil || len(us) == 0 {
		fmt.Println("nobody has signed in yet")
		return
	}
	u := us[0]
	tok, err := a.st.newSession(u.ID)
	if err != nil {
		fmt.Println(err)
		return
	}
	a.st.unlockSession(hashToken(tok))
	defer a.st.db.Exec(`DELETE FROM sessions WHERE hash=?`, hashToken(tok))
	srv := httptest.NewServer(a.handler()) // on this computer only
	defer srv.Close()
	get := func(addr string, limit int64) (int, string, error) {
		r, _ := http.NewRequest("GET", addr, nil)
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		resp, err := (&http.Client{Timeout: 45 * time.Second}).Do(r)
		if err != nil {
			return 0, "", err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, string(b), nil
	}
	// hls follows a playlist down to its first piece of video.
	hls := func(addr string) string {
		for range 3 {
			code, b, err := get(srv.URL+addr, 1<<20)
			if err != nil || code != 200 {
				return fmt.Sprintf("FAILED: HTTP %d %v", code, err)
			}
			if !strings.HasPrefix(b, "#EXTM3U") {
				return fmt.Sprintf("ok, %d KB of video", len(b)/1024)
			}
			next := ""
			for _, l := range strings.Split(b, "\n") {
				if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
					next = l
					break
				}
			}
			at, _ := url.Parse(addr)
			to, err := at.Parse(next)
			if next == "" || err != nil {
				return "FAILED: an empty playlist"
			}
			addr = to.String()
		}
		return "FAILED: no video in the playlist"
	}
	ctx := context.Background()
	p := a.plex(u)
	stop := func(session, key string) {
		p.call(ctx, "GET", "/video/:/transcode/universal/stop", url.Values{"session": {session}}, nil)
		if key != "" {
			p.call(ctx, "GET", "/:/timeline", url.Values{"key": {key}, "ratingKey": {""}, "state": {"stopped"}, "time": {"0"}, "duration": {"0"}, "X-Plex-Session-Identifier": {session}}, nil)
		}
	}
	var key string
	a.st.db.QueryRow(`SELECT key FROM items WHERE type='movie' AND key GLOB '[0-9]*' ORDER BY added_at DESC LIMIT 1`).Scan(&key)
	s := randomHex(16)
	if addr, err := startHLS(ctx, p, "/library/metadata/"+key, s, "720", 0); err != nil {
		fmt.Println("film: FAILED:", err)
	} else {
		fmt.Println("film:", hls(addr))
	}
	stop(s, "")
	a.st.db.QueryRow(`SELECT key FROM items WHERE type='track' AND key GLOB '[0-9]*' ORDER BY added_at DESC LIMIT 1`).Scan(&key)
	if it, err := p.item(ctx, key); err == nil && len(it.Media) > 0 && len(it.Media[0].Part) > 0 {
		code, b, err := get(srv.URL+"/stream"+it.Media[0].Part[0].Key, 200<<10)
		fmt.Printf("track: HTTP %d, %d KB of %s %v\n", code, len(b)/1024, it.Media[0].AudioCodec, err)
	}
	ds, err := dvrs(ctx, p)
	if err != nil || len(ds) == 0 {
		fmt.Println("live: no tuner", err)
		return
	}
	var ch struct {
		MediaContainer struct {
			Channel []struct {
				ID  string `json:"id"`
				VCN string `json:"vcn"`
			} `json:"Channel"`
		} `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", "/"+ds[0].EPG+"/lineups/dvr/channels", nil, &ch); err != nil || len(ch.MediaContainer.Channel) == 0 {
		fmt.Println("live: no channels", err)
		return
	}
	s = randomHex(16)
	live, err := tune(ctx, p, ds[0].Key, ch.MediaContainer.Channel[0].ID, s)
	if err != nil {
		fmt.Println("live: FAILED:", err)
		return
	}
	if addr, err := startHLS(ctx, p, live, s, "720", 0); err != nil {
		fmt.Println("live: FAILED:", err)
	} else {
		fmt.Println("live, channel", ch.MediaContainer.Channel[0].VCN+":", hls(addr))
	}
	stop(s, live)
}
