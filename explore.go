package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Explore, and where watches go. Both live in BackTrackarr: it holds the
// keys for Trakt, Simkl, AniList, MyAnimeList, TMDB, Plex's online catalogue
// and Seerr, and it is what sends plays to those services. Frontarr asks it,
// as the person who is looking, and adds only what it knows itself: whether
// a title is in a library this person can see.

func (a *app) exploreRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/explore/sources", a.api(true, a.exploreSources))
	m.HandleFunc("GET /api/explore", a.api(true, a.exploreList))
	m.HandleFunc("GET /api/explore/scores", a.api(true, a.exploreScores))
	m.HandleFunc("POST /api/explore/request", a.api(true, a.exploreRequest))
	m.HandleFunc("POST /api/explore/watchlist", a.api(true, a.exploreWatchlist))
	m.HandleFunc("GET /api/explore/img", a.api(true, a.exploreImg))
	m.HandleFunc("GET /api/watches", a.api(true, a.watchesStatus))
	m.HandleFunc("POST /api/watches", a.api(true, ownerOnly(a.watchesSave)))
	m.HandleFunc("POST /api/watches/{name}/retry", a.api(true, ownerOnly(a.watchesRetry)))
}

func (a *app) exploreSources(c *call) (any, error) {
	var out json.RawMessage
	if err := a.btkFor(c.u).call(c.r.Context(), "GET", "/api/explore/sources", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// exploreTitle is one title from a service, as BackTrackarr gives it, with
// where it is in this person's libraries.
type exploreTitle struct {
	Source      string  `json:"source"`
	Kind        string  `json:"kind"`
	Title       string  `json:"title"`
	Year        int     `json:"year,omitempty"`
	IMDB        string  `json:"imdb,omitempty"`
	TMDB        int     `json:"tmdb,omitempty"`
	TVDB        int     `json:"tvdb,omitempty"`
	Poster      string  `json:"poster,omitempty"`
	Overview    string  `json:"overview,omitempty"`
	Score       float64 `json:"score,omitempty"`
	Votes       int     `json:"votes,omitempty"`
	Note        string  `json:"note,omitempty"`
	Link        string  `json:"link,omitempty"`
	OnWatchlist bool    `json:"on_watchlist"`
	// LibKey and LibThumb are set when the title is in a library this
	// person can see. (Not "key": a title in a library hidden from someone
	// must stay in the list, only without saying it is here.)
	LibKey   string `json:"lib_key,omitempty"`
	LibThumb string `json:"lib_thumb,omitempty"`
}

func (a *app) exploreList(c *call) (any, error) {
	in := c.r.URL.Query()
	q := url.Values{}
	for _, k := range []string{"source", "list", "kind", "q", "page"} {
		if v := strings.TrimSpace(in.Get(k)); v != "" {
			q.Set(k, v)
		}
	}
	if k := q.Get("kind"); k != "movie" && k != "show" {
		return nil, bad("Films or shows?")
	}
	var got struct {
		Items []exploreTitle `json:"items"`
		More  bool           `json:"more"`
	}
	if err := a.btkFor(c.u).call(c.r.Context(), "GET", "/api/explore", q, &got); err != nil {
		return nil, err
	}
	// Only libraries this person sees count as "in your library".
	seen := map[string]bool{}
	for _, s := range a.sections(c.u) {
		seen[s["id"]] = true
	}
	for i := range got.Items {
		it := &got.Items[i]
		it.LibKey, it.LibThumb = a.inLibrary(it, seen)
		it.Poster = explorePicture(it.Poster)
	}
	if got.Items == nil {
		got.Items = []exploreTitle{}
	}
	return got, nil
}

// inLibrary finds a title in the libraries given, by its ids, else by its
// exact name and year.
func (a *app) inLibrary(it *exploreTitle, seen map[string]bool) (key, thumb string) {
	typ := map[string]string{"movie": "movie", "show": "show"}[it.Kind]
	if typ == "" {
		return "", ""
	}
	try := func(cond string, args ...any) bool {
		rows, err := a.st.db.Query(`SELECT key,COALESCE(thumb,''),COALESCE(section,'') FROM items WHERE type=? AND `+cond+` LIMIT 8`, append([]any{typ}, args...)...)
		if err != nil {
			return false
		}
		defer rows.Close()
		for rows.Next() {
			var k, t, sec string
			if rows.Scan(&k, &t, &sec) == nil && seen[sec] && markRE.FindString(k) == "" {
				key, thumb = k, t
				return true
			}
		}
		return false
	}
	switch {
	case it.TMDB != 0 && try("tmdb=?", strconv.Itoa(it.TMDB)):
	case it.IMDB != "" && try("imdb=?", it.IMDB):
	case it.TVDB != 0 && try("tvdb=?", strconv.Itoa(it.TVDB)):
	case it.TMDB == 0 && it.IMDB == "" && it.TVDB == 0 && it.Year > 0 && try("title=? COLLATE NOCASE AND year=?", it.Title, it.Year):
	}
	return key, thumb
}

// ---- pictures ----

// exploreHosts are the services' own picture servers. Nothing else is ever
// fetched, so the address in a request can't point this server anywhere.
var exploreHosts = map[string]bool{"walter.trakt.tv": true, "media.trakt.tv": true, "simkl.in": true, "image.tmdb.org": true,
	"s4.anilist.co": true, "cdn.myanimelist.net": true, "api-cdn.myanimelist.net": true, "metadata-static.plex.tv": true}

// explorePicture turns a service's poster address into one the page may
// load: through this server, which the page's own rules allow.
func explorePicture(p string) string {
	u, err := url.Parse(p)
	if err != nil || u.Scheme != "https" || !exploreHosts[u.Host] || u.User != nil {
		return ""
	}
	return "/api/explore/img?u=" + url.QueryEscape(p)
}

var exploreImgClient = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// exploreImg passes one poster on from a service's picture server.
func (a *app) exploreImg(c *call) (any, error) {
	w, r := c.w, c.r
	u, err := url.Parse(r.URL.Query().Get("u"))
	if err != nil || u.Scheme != "https" || !exploreHosts[u.Host] || u.User != nil {
		http.NotFound(w, r)
		return nil, nil
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", u.String(), nil)
	if err != nil {
		http.NotFound(w, r)
		return nil, nil
	}
	req.Header.Set("User-Agent", "Frontarr")
	resp, err := exploreImgClient.Do(req)
	if err != nil {
		http.Error(w, "that picture didn't come", http.StatusBadGateway)
		return nil, nil
	}
	defer resp.Body.Close()
	ct := resp.Header.Get("Content-Type")
	if resp.StatusCode != 200 || !strings.HasPrefix(ct, "image/") || strings.Contains(ct, "svg") {
		http.NotFound(w, r)
		return nil, nil
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=604800")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	io.Copy(w, io.LimitReader(resp.Body, 8<<20))
	return nil, nil
}

// ---- scores ----

// exploreScores gathers every score BackTrackarr knows for a title: one in
// the library (key=) or one from Explore (kind, imdb, tmdb).
func (a *app) exploreScores(c *call) (any, error) {
	in := c.r.URL.Query()
	q := url.Values{}
	if key := in.Get("key"); key != "" {
		if !keyRE.MatchString(key) {
			return nil, errNotFound
		}
		var typ, imdb, tmdb string
		a.st.db.QueryRow(`SELECT type,COALESCE(imdb,''),COALESCE(tmdb,'') FROM items WHERE key=?`, key).Scan(&typ, &imdb, &tmdb)
		if (typ != "movie" && typ != "show") || (imdb == "" && tmdb == "") {
			return map[string]any{"scores": []any{}}, nil
		}
		q.Set("kind", typ)
		q.Set("imdb", imdb)
		q.Set("tmdb", tmdb)
	} else {
		for _, k := range []string{"kind", "imdb", "tmdb"} {
			q.Set(k, in.Get(k))
		}
	}
	var out json.RawMessage
	if err := a.btkFor(c.u).call(c.r.Context(), "GET", "/api/explore/scores", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ---- asking for a title, and the watchlist ----

type exploreAsk struct {
	Op    string `json:"op,omitempty"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Year  int    `json:"year,omitempty"`
	IMDB  string `json:"imdb,omitempty"`
	TMDB  int    `json:"tmdb,omitempty"`
	TVDB  int    `json:"tvdb,omitempty"`
}

func (in *exploreAsk) check() error {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || len(in.Title) > 300 || (in.Kind != "movie" && in.Kind != "show") {
		return bad("Which title?")
	}
	return nil
}

// exploreRequest asks Seerr for a title, through BackTrackarr. Who may is
// BackTrackarr's choice ("Add to Sonarr and Radarr"); anyone else uses Ask.
func (a *app) exploreRequest(c *call) (any, error) {
	var in exploreAsk
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	in.Op = ""
	var out json.RawMessage
	if err := a.btkFor(c.u).send(c.r.Context(), "POST", "/api/explore/request", nil, in, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// exploreWatchlist puts a title on BackTrackarr's watchlist or takes it
// off, then copies the watchlist again so it shows here at once.
func (a *app) exploreWatchlist(c *call) (any, error) {
	var in exploreAsk
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	if in.Op != "add" && in.Op != "remove" {
		return nil, bad("Add or remove?")
	}
	var out json.RawMessage
	if err := a.btkFor(c.u).send(c.r.Context(), "POST", "/api/explore/watchlist", nil, in, &out); err != nil {
		return nil, err
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := a.btListsSync(ctx); err != nil {
			log.Printf("BackTrackarr lists: %v", err)
		}
	}()
	return out, nil
}

// ---- where watches go ----

// watchesDirectKV is "off" when the owner turned the direct report off.
const watchesDirectKV = "watches_direct"

func (a *app) watchesDirect() bool { return a.st.kv(watchesDirectKV) != "off" }

// watchesTally counts what was reported since this server started.
var watchesTally = struct {
	sync.Mutex
	Recorded, Known, Failed int
	LastAt                  int64
	Last, LastError         string
	told                    map[string]time.Time // session and title → when it was settled or last tried
}{told: map[string]time.Time{}}

func (a *app) watchesStatus(c *call) (any, error) {
	var st map[string]any
	if err := a.btkFor(c.u).call(c.r.Context(), "GET", "/api/sync/status", nil, &st); err != nil {
		return nil, err
	}
	st["direct"] = a.watchesDirect()
	st["owner"] = c.u.Owner
	if c.u.Owner {
		watchesTally.Lock()
		st["reported"] = map[string]any{"recorded": watchesTally.Recorded, "known": watchesTally.Known, "failed": watchesTally.Failed,
			"last_at": watchesTally.LastAt, "last": watchesTally.Last, "last_error": watchesTally.LastError}
		watchesTally.Unlock()
	}
	return st, nil
}

func (a *app) watchesSave(c *call) (any, error) {
	var in struct {
		Direct bool `json:"direct"`
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	v := "on"
	if !in.Direct {
		v = "off"
	}
	if err := a.st.setKV(watchesDirectKV, v); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true, "direct": in.Direct}, nil
}

func (a *app) watchesRetry(c *call) (any, error) {
	name := c.r.PathValue("name")
	if !serviceNameRE(name) {
		return nil, errNotFound
	}
	var out json.RawMessage
	if err := a.btkFor(c.u).send(c.r.Context(), "POST", "/api/sync/"+name+"/retry", nil, map[string]any{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func serviceNameRE(s string) bool {
	if s == "" || len(s) > 40 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r != '-' {
			return false
		}
	}
	return true
}

// btkWatched is what BackTrackarr is told about a finished play.
type btkWatched struct {
	Person       string         `json:"person"`
	At           int64          `json:"at"`
	Progress     float64        `json:"progress"`
	Player       string         `json:"player"`
	SectionID    string         `json:"section_id"`
	SectionTitle string         `json:"section_title,omitempty"`
	Kind         string         `json:"kind"`
	Title        string         `json:"title"`
	Year         int            `json:"year,omitempty"`
	ShowTitle    string         `json:"show_title,omitempty"`
	Season       int            `json:"season"`
	Episode      int            `json:"episode"`
	DurationS    int            `json:"duration_s,omitempty"`
	IDs          map[string]any `json:"ids"`
	ShowIDs      map[string]any `json:"show_ids"`
	PlexGUID     string         `json:"plex_guid,omitempty"`
	PlexKey      string         `json:"plex_key,omitempty"`
}

func idsOf(imdb, tmdb, tvdb string) map[string]any {
	m := map[string]any{}
	if strings.HasPrefix(imdb, "tt") {
		m["imdb"] = imdb
	}
	if n, _ := strconv.Atoi(tmdb); n > 0 {
		m["tmdb"] = n
	}
	if n, _ := strconv.Atoi(tvdb); n > 0 {
		m["tvdb"] = n
	}
	return m
}

// watchedFor builds the report for one title, or nil when it isn't one
// BackTrackarr could match: only films and episodes of this server's own
// libraries, with an id or Plex's own name for the title.
func (a *app) watchedFor(u *user, key string) *btkWatched {
	if !keyRE.MatchString(key) || markRE.FindString(key) != "" {
		return nil
	}
	var typ, guid, title, showKey, showTitle, sec, imdb, tmdb, tvdb string
	var year, season, episode int
	var dur int64
	err := a.st.db.QueryRow(`SELECT COALESCE(type,''),COALESCE(guid,''),COALESCE(title,''),COALESCE(year,0),COALESCE(show_key,''),COALESCE(show_title,''),
		COALESCE(season,0),COALESCE(episode,0),COALESCE(section,''),COALESCE(imdb,''),COALESCE(tmdb,''),COALESCE(tvdb,''),COALESCE(duration,0) FROM items WHERE key=?`, key).
		Scan(&typ, &guid, &title, &year, &showKey, &showTitle, &season, &episode, &sec, &imdb, &tmdb, &tvdb, &dur)
	if err != nil || title == "" || (typ != "movie" && typ != "episode") {
		return nil
	}
	w := &btkWatched{Person: u.Name, Kind: typ, Title: title, Year: year, DurationS: int(dur / 1000), IDs: idsOf(imdb, tmdb, tvdb),
		ShowIDs: map[string]any{}, PlexKey: key}
	if u.Owner {
		w.Person = "owner"
	}
	if strings.HasPrefix(guid, "plex://") {
		w.PlexGUID = guid
	}
	if typ == "episode" {
		if episode == 0 || showKey == "" {
			return nil
		}
		var simdb, stmdb, stvdb, stitle, ssec string
		a.st.db.QueryRow(`SELECT COALESCE(imdb,''),COALESCE(tmdb,''),COALESCE(tvdb,''),COALESCE(title,''),COALESCE(section,'') FROM items WHERE key=?`, showKey).
			Scan(&simdb, &stmdb, &stvdb, &stitle, &ssec)
		w.ShowIDs, w.Season, w.Episode, w.ShowTitle = idsOf(simdb, stmdb, stvdb), season, episode, showTitle
		if w.ShowTitle == "" {
			w.ShowTitle = stitle
		}
		if sec == "" {
			sec = ssec
		}
		if w.ShowTitle == "" || (len(w.ShowIDs) == 0 && w.PlexGUID == "") {
			return nil
		}
	} else if len(w.IDs) == 0 && w.PlexGUID == "" {
		return nil
	}
	// Without its library BackTrackarr couldn't tell a private one, so the
	// play is left to Plex.
	if sec == "" {
		return nil
	}
	w.SectionID = sec
	a.st.db.QueryRow(`SELECT COALESCE(title,'') FROM sections WHERE id=?`, sec).Scan(&w.SectionTitle)
	return w
}

// watchedFrom is where Plex counts a play too. Reporting at the same point
// keeps the two reports moments apart, so they count as one play.
// BackTrackarr then goes by its own "counts as watched" setting.
const watchedFrom = 90

// tellWatched reports a play that is nearly or fully finished to
// BackTrackarr, once for a session. Plex is told as always, and
// BackTrackarr hears of the play through Plex too; BackTrackarr counts the
// two as one play, so nothing is recorded or sent on twice. This report
// makes sure a play still arrives when Plex's own report doesn't (a
// download watched away from home, a webhook that never came).
func (a *app) tellWatched(u *user, key, session, device string, ms, duration int64) {
	if duration <= 0 || ms*100 < duration*watchedFrom || a.btk().URL == "" || !a.watchesDirect() {
		return
	}
	id := fmt.Sprint(u.ID, " ", session, " ", key)
	watchesTally.Lock()
	if at, ok := watchesTally.told[id]; ok && (at.IsZero() || time.Since(at) < time.Minute) {
		watchesTally.Unlock()
		return // settled, or tried a moment ago
	}
	if len(watchesTally.told) > 2000 {
		watchesTally.told = map[string]time.Time{}
	}
	watchesTally.told[id] = time.Now()
	watchesTally.Unlock()
	w := a.watchedFor(u, key)
	if w == nil {
		a.watchedSettled(id)
		return
	}
	w.At, w.Player = time.Now().Unix(), "Frontarr"
	if device != "" && device != "Frontarr" {
		w.Player += " · " + device // as Plex shows it
	}
	w.Progress = float64(ms) * 100 / float64(duration)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var out struct {
			Result string `json:"result"`
		}
		err := a.btk().send(ctx, "POST", "/api/frontarr/watched", nil, w, &out)
		name := w.Title
		if w.ShowTitle != "" {
			name = w.ShowTitle + " · " + w.Title
		}
		watchesTally.Lock()
		defer watchesTally.Unlock()
		var he httpErr
		switch {
		case err == nil && out.Result == "early":
			return // not far enough yet for BackTrackarr: asked again in a minute
		case err == nil:
			watchesTally.told[id] = time.Time{}
			if out.Result == "recorded" {
				watchesTally.Recorded++
			} else {
				watchesTally.Known++
			}
			watchesTally.Last, watchesTally.LastAt, watchesTally.LastError = name, time.Now().Unix(), ""
		case errors.As(err, &he) && (he.code == 400 || he.code == 404 || he.code == 409):
			// BackTrackarr can't take this one (no plays under this name
			// yet, an older BackTrackarr): Plex's report stands.
			watchesTally.told[id] = time.Time{}
			watchesTally.Failed++
			watchesTally.LastError = he.msg
		default:
			watchesTally.Failed++
			watchesTally.LastError = err.Error()
		}
	}()
}

func (a *app) watchedSettled(id string) {
	watchesTally.Lock()
	watchesTally.told[id] = time.Time{}
	watchesTally.Unlock()
}
