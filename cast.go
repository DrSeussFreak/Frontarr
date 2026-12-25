package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Chromecast. A Chromecast fetches the video itself and can't sign in, so the
// app gets an address with a ticket in it. A ticket opens one title, for the
// person who asked, and nothing else: not the rest of the library, not Plex.
// It ends when that person signs out, when another one is made for the same
// player, or after a day. Tickets are kept in memory only.

type castTicket struct {
	login   string // the sign-in it was made with; signed out, it ends
	session string // the player's session, which names the converted stream
	file    string // the one address that may be opened, path and query
	thumb   string
	at      time.Time
}

type castTickets struct {
	mu sync.Mutex
	m  map[string]castTicket
}

const castLasts = 24 * time.Hour

var casts = castTickets{m: map[string]castTicket{}}

func (t *castTickets) add(k castTicket) string {
	b := make([]byte, 24)
	rand.Read(b)
	id := base64.RawURLEncoding.EncodeToString(b)
	t.mu.Lock()
	defer t.mu.Unlock()
	for i, o := range t.m {
		if o.login == k.login && o.session == k.session || time.Since(o.at) > castLasts {
			delete(t.m, i)
		}
	}
	k.at = time.Now()
	t.m[id] = k
	return id
}

func (t *castTickets) get(id string) (castTicket, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k, ok := t.m[id]
	return k, ok && time.Since(k.at) <= castLasts
}

func (a *app) castRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/cast/{key}", a.api(true, a.cast))
	m.HandleFunc("GET /cast/{ticket}/", a.castOpen) // HEAD too
	m.HandleFunc("OPTIONS /cast/{ticket}/", a.castOpen)
}

// cast is play for a Chromecast: what every one of them can open is sent as it
// is, the rest is converted, subtitles drawn into the picture.
func (a *app) cast(c *call) (any, error) {
	var in struct {
		Quality string `json:"quality"`
		Offset  int    `json:"offset"`
		Version int    `json:"version"`
		Session string `json:"session"`
		From    int64  `json:"from"`
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	ck, err := c.r.Cookie("frontarr")
	if err != nil {
		return nil, errUnauthorized
	}
	b, _ := json.Marshal(map[string]any{"quality": in.Quality, "offset": in.Offset, "version": in.Version, "session": in.Session, "from": in.From,
		"containers": []string{"mp4"}, "video": []string{"h264"}, "audio": []string{"aac", "mp3"}})
	r := *c.r
	r.Body = http.NoBody
	c2 := *c
	c2.r = &r
	r.Body, r.ContentLength = readCloser{bytes.NewReader(b)}, int64(len(b))
	v, err := a.play(&c2)
	if err != nil {
		return nil, err
	}
	out := v.(map[string]any)
	file, _ := out["url"].(string)
	thumb, _ := out["thumb"].(string)
	id := casts.add(castTicket{login: ck.Value, session: in.Session, file: file, thumb: thumb})
	out["url"] = "/cast/" + id + file
	if thumb != "" {
		out["picture"] = "/cast/" + id + "/img"
	}
	out["mime"] = "application/x-mpegURL"
	if d, _ := out["direct"].(bool); d {
		out["mime"] = "video/mp4"
	}
	return out, nil
}

type readCloser struct{ *bytes.Reader }

func (readCloser) Close() error { return nil }

// castOpen answers the Chromecast itself.
func (a *app) castOpen(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*") // its player is a web page of Google's
	h.Set("Access-Control-Allow-Headers", "Range, Content-Type, Accept-Encoding")
	h.Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges")
	h.Set("Cache-Control", "private, no-store")
	h.Set("Referrer-Policy", "no-referrer")
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	t, ok := casts.get(r.PathValue("ticket"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	u, err := a.st.sessionUser(t.login)
	if err != nil || u == nil {
		http.NotFound(w, r)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/cast/"+r.PathValue("ticket"))
	r2 := r.Clone(r.Context())
	c := &call{w: w, r: r2, u: u}
	if rest == "/img" && t.thumb != "" {
		r2.URL.Path, r2.URL.RawQuery = "/img", "k=poster&p="+strings.NewReplacer("%", "%25", "&", "%26", "+", "%2B", "#", "%23").Replace(t.thumb)
		r2.Form = nil
		if _, err := a.image(c); err != nil {
			http.NotFound(w, r)
		}
		return
	}
	if !t.opens(rest, r.URL.RawQuery) {
		http.NotFound(w, r)
		return
	}
	r2.URL.Path = rest
	if _, err := a.stream(c); err != nil {
		http.Error(w, err.Error(), 502)
	}
}

// opens says whether a ticket covers an address: the one it was made for, or a
// piece of the stream converted for the same player.
func (t castTicket) opens(path, query string) bool {
	file, q, _ := strings.Cut(t.file, "?")
	if path == file && query == q {
		return true
	}
	pre, ok := strings.CutSuffix(file, "/start.m3u8")
	return ok && t.session != "" && strings.HasPrefix(path, pre+"/session/"+t.session+"/")
}
