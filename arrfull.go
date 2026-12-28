package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Full use of the connected apps, each copy on its own: what a title is in,
// monitoring, searching, choosing a release by hand, quality, deleting, the
// calendar, what's missing, history, the queue, and Bazarr's subtitles.
// Owner only, like the rest of arr.go. Every call names the copy it is for
// ("radarr", "radarr-2").

// arrPrefs is what Frontarr itself remembers about the copies: their order
// on screen and where a new title goes.
type arrPrefs struct {
	Order []string          `json:"order"`
	Def   map[string]string `json:"def"` // kind → copy
	Lib   map[string]string `json:"lib"` // Plex library id → copy
}

func (a *app) arrPrefs() arrPrefs {
	p := arrPrefs{}
	json.Unmarshal([]byte(a.st.kv("arr_prefs")), &p)
	if p.Def == nil {
		p.Def = map[string]string{}
	}
	if p.Lib == nil {
		p.Lib = map[string]string{}
	}
	return p
}

func (a *app) arrSavePrefs(p arrPrefs) error {
	j, _ := json.Marshal(p)
	return a.st.setKV("arr_prefs", string(j))
}

// arrForgetPrefs drops a disconnected copy from the order and the defaults.
func (a *app) arrForgetPrefs(name string) {
	p := a.arrPrefs()
	p.Order = slices.DeleteFunc(p.Order, func(n string) bool { return n == name })
	for k, v := range p.Def {
		if v == name {
			delete(p.Def, k)
		}
	}
	for k, v := range p.Lib {
		if v == name {
			delete(p.Lib, k)
		}
	}
	a.arrSavePrefs(p)
}

// arrNames lists the copies in the order chosen, then the usual order.
// With empty, a kind nothing is connected for is listed too (to connect it).
func (a *app) arrNames(conns map[string]arrConn, empty bool) []string {
	var usual []string
	for _, k := range arrOrder {
		if _, ok := conns[k]; ok || empty {
			usual = append(usual, k)
		}
		var more []string
		for n := range conns {
			if n != k && arrKind(n) == k && arrKnown(n) {
				more = append(more, n)
			}
		}
		slices.Sort(more)
		usual = append(usual, more...)
	}
	var out []string
	for _, n := range a.arrPrefs().Order {
		if _, ok := conns[n]; ok && slices.Contains(usual, n) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	for _, n := range usual {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// arrDefault is the copy of a kind that new titles go to: the one chosen,
// else the first.
func arrDefault(conns map[string]arrConn, def map[string]string, kind string) string {
	if n := def[kind]; n != "" && arrKind(n) == kind {
		if _, ok := conns[n]; ok {
			return n
		}
	}
	if _, ok := conns[kind]; ok {
		return kind
	}
	for m := 2; m <= 9; m++ {
		if _, ok := conns[kind+"-"+strconv.Itoa(m)]; ok {
			return kind + "-" + strconv.Itoa(m)
		}
	}
	return ""
}

func (a *app) arrFullRoutes(m *http.ServeMux) {
	o := func(fn func(*call) (any, error)) http.HandlerFunc { return a.api(true, ownerOnly(fn)) }
	m.HandleFunc("GET /api/arr/apps", o(a.arrAppList))
	m.HandleFunc("POST /api/arr/prefs", o(a.arrPrefsSave))
	m.HandleFunc("GET /api/arr/title/{key}", o(a.arrTitleInfo))
	m.HandleFunc("POST /api/arr/do", o(a.arrDo))
	m.HandleFunc("GET /api/arr/releases", o(a.arrReleases))
	m.HandleFunc("POST /api/arr/grab", o(a.arrGrab))
	m.HandleFunc("GET /api/arr/list/{what}", o(a.arrList))
	m.HandleFunc("POST /api/arr/queue/remove", o(a.arrQueueRemove))
	m.HandleFunc("POST /api/arr/subs", o(a.arrSubs))
	m.HandleFunc("GET /api/arr/subs/find", o(a.arrSubsFind))
	m.HandleFunc("POST /api/arr/subs/get", o(a.arrSubsGet))
}

type arrAppRow struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	CanAdd  bool   `json:"canAdd"`
	Queue   bool   `json:"queue"`
	Default bool   `json:"default,omitempty"`
}

// arrAppList is the cheap list (no app is asked): the copies in order, the
// defaults, and the libraries a default can be set for.
func (a *app) arrAppList(c *call) (any, error) {
	conns, p := a.arrs(), a.arrPrefs()
	apps := []arrAppRow{}
	for _, n := range a.arrNames(conns, false) {
		k := arrKind(n)
		apps = append(apps, arrAppRow{n, k, arrLabel(n, conns[n]), arrApps[k].lookup != "", arrApps[k].queue && k != "whisparr" || k == "whisparr", arrDefault(conns, p.Def, k) == n})
	}
	type lib struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Kind  string `json:"kind"`
		App   string `json:"app"`
	}
	libs, books := []lib{}, map[string]bool{}
	for _, s := range a.sections(c.u) {
		books[s["id"]] = s["kind"] == "audiobook"
	}
	if r, err := a.st.db.Query(`SELECT id,title,type FROM sections ORDER BY title`); err == nil {
		defer r.Close()
		for r.Next() {
			var l lib
			var typ string
			r.Scan(&l.ID, &l.Title, &typ)
			l.Kind = map[string]string{"movie": "radarr", "show": "sonarr", "artist": "lidarr"}[typ]
			if books[l.ID] {
				l.Kind = "readarr"
			}
			if l.Kind == "" || arrDefault(conns, nil, l.Kind) == "" {
				continue
			}
			if n := p.Lib[l.ID]; n != "" && arrKind(n) == l.Kind {
				if _, ok := conns[n]; ok {
					l.App = n
				}
			}
			libs = append(libs, l)
		}
	}
	return map[string]any{"apps": apps, "libraries": libs, "shared": a.btk().URL != ""}, nil
}

func (a *app) arrPrefsSave(c *call) (any, error) {
	var in struct {
		Order []string
		Def   map[string]string
		Lib   map[string]string
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	conns, p := a.arrs(), a.arrPrefs()
	if in.Order != nil {
		p.Order = nil
		for _, n := range in.Order {
			if _, ok := conns[n]; ok && !slices.Contains(p.Order, n) {
				p.Order = append(p.Order, n)
			}
		}
	}
	for k, n := range in.Def {
		if _, ok := conns[n]; ok && arrKind(n) == k {
			p.Def[k] = n
		}
	}
	for id, n := range in.Lib {
		if _, ok := conns[n]; n == "" || !ok {
			delete(p.Lib, id)
			continue
		}
		p.Lib[id] = n
	}
	return map[string]bool{"ok": true}, a.arrSavePrefs(p)
}

// ---- one title ----

type jmap = map[string]any

// haveOf says "3 of 8 episodes", and "1 of 1 episode".
func haveOf(have, total int, one string) string {
	if total != 1 {
		one += "s"
	}
	return fmt.Sprintf("%d of %d %s", have, total, one)
}

func jnum(m jmap, k string) int {
	switch v := m[k].(type) {
	case float64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(v)
		return n
	}
	return 0
}
func jstr(m jmap, k string) string { s, _ := m[k].(string); return s }
func jbool(m jmap, k string) bool  { b, _ := m[k].(bool); return b }
func jsub(m jmap, k string) jmap   { s, _ := m[k].(map[string]any); return s }
func jlist(m jmap, k string) []jmap {
	l, _ := m[k].([]any)
	out := make([]jmap, 0, len(l))
	for _, x := range l {
		if o, ok := x.(map[string]any); ok {
			out = append(out, o)
		}
	}
	return out
}

// arrNoun is each app's own word for a title, as in its API.
var arrNoun = map[string]string{"sonarr": "series", "radarr": "movie", "lidarr": "artist", "readarr": "author", "whisparr": "movie"}

type plexRef struct {
	Typ, Title, TMDB, TVDB, IMDB, Section, Show string
	Season, Episode, Year                       int
	ShowTitle, ParentTitle                      string
}

// arrPlexRef reads what names a title outside Plex. A season or an episode
// goes by its show's ids, an album by its artist's name.
func (a *app) arrPlexRef(key string) (plexRef, error) {
	var p plexRef
	err := a.st.db.QueryRow(`SELECT type,ifnull(title,''),ifnull(tmdb,''),ifnull(tvdb,''),ifnull(imdb,''),ifnull(section,''),ifnull(show_key,''),ifnull(season,0),ifnull(episode,0),ifnull(year,0),ifnull(show_title,'') FROM items WHERE key=?`, key).
		Scan(&p.Typ, &p.Title, &p.TMDB, &p.TVDB, &p.IMDB, &p.Section, &p.Show, &p.Season, &p.Episode, &p.Year, &p.ShowTitle)
	if err != nil {
		return p, errNotFound
	}
	if p.Show != "" && p.Show != key && (p.Typ == "season" || p.Typ == "episode" || p.Typ == "album") {
		var sec string
		p.ParentTitle = p.Title
		a.st.db.QueryRow(`SELECT ifnull(title,''),ifnull(tmdb,''),ifnull(tvdb,''),ifnull(imdb,''),ifnull(section,''),ifnull(year,0) FROM items WHERE key=?`, p.Show).
			Scan(&p.ShowTitle, &p.TMDB, &p.TVDB, &p.IMDB, &sec, &p.Year)
		if sec != "" {
			p.Section = sec
		}
	}
	return p, nil
}

type arrSeason struct {
	Season    int  `json:"season"`
	Monitored bool `json:"monitored"`
	Have      int  `json:"have"`
	Total     int  `json:"total"`
}

type arrIn struct {
	Name      string      `json:"name"`
	Kind      string      `json:"kind"`
	Title     string      `json:"title"`
	Default   bool        `json:"default,omitempty"`
	Have      bool        `json:"have"`
	ID        int         `json:"id,omitempty"`
	Monitored bool        `json:"monitored"`
	Profile   int         `json:"profile,omitempty"`
	Profiles  []jmap      `json:"profiles"`
	Folders   []jmap      `json:"folders,omitempty"`
	Facts     []string    `json:"facts"`
	Seasons   []arrSeason `json:"seasons,omitempty"`
	// Part: the season, episode or album this page is about, in that app.
	Part  *arrPart `json:"part,omitempty"`
	Link  string   `json:"link,omitempty"`
	Error string   `json:"error,omitempty"`
}

type arrPart struct {
	What      string `json:"what"` // season, episode, album
	ID        int    `json:"id,omitempty"`
	Season    int    `json:"season"`
	Monitored bool   `json:"monitored"`
	Have      bool   `json:"have"`
	Note      string `json:"note,omitempty"`
}

type arrSubInfo struct {
	App     string   `json:"app"`
	Title   string   `json:"title"`
	Kind    string   `json:"kind"` // movie, episode, series
	ID      int      `json:"id"`
	Series  int      `json:"series,omitempty"`
	Missing []jmap   `json:"missing"`
	Count   int      `json:"count"` // for a series: episodes missing subtitles
	Have    []string `json:"have,omitempty"`
}

func gb(n float64) string {
	if n <= 0 {
		return ""
	}
	if n < 1<<30 {
		return fmt.Sprintf("%.0f MB", n/(1<<20))
	}
	return fmt.Sprintf("%.1f GB", n/(1<<30))
}

func sameName(a, b string) bool {
	f := func(s string) string {
		return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127) }), " ")
	}
	return f(a) != "" && f(a) == f(b)
}

// arrFindIn looks one title up in one copy: its record there, or nil.
func (a *app) arrFindIn(ctx context.Context, n string, p plexRef) (jmap, error) {
	var l []jmap
	switch arrKind(n) {
	case "radarr":
		if p.TMDB != "" {
			err := a.arr(ctx, n, "GET", "/movie", url.Values{"tmdbId": {p.TMDB}}, nil, &l)
			if err != nil || len(l) > 0 {
				return first(l), err
			}
			return nil, nil
		}
		if p.IMDB == "" {
			return nil, nil
		}
		if err := a.arr(ctx, n, "GET", "/movie", nil, nil, &l); err != nil {
			return nil, err
		}
		for _, m := range l {
			if jstr(m, "imdbId") == p.IMDB {
				return m, nil
			}
		}
	case "sonarr":
		if p.TVDB != "" {
			err := a.arr(ctx, n, "GET", "/series", url.Values{"tvdbId": {p.TVDB}}, nil, &l)
			if err != nil || len(l) > 0 {
				return first(l), err
			}
			return nil, nil
		}
		if p.IMDB == "" && p.TMDB == "" {
			return nil, nil
		}
		if err := a.arr(ctx, n, "GET", "/series", nil, nil, &l); err != nil {
			return nil, err
		}
		for _, m := range l {
			if p.IMDB != "" && jstr(m, "imdbId") == p.IMDB || p.TMDB != "" && strconv.Itoa(jnum(m, "tmdbId")) == p.TMDB {
				return m, nil
			}
		}
	case "lidarr", "readarr":
		name, field := p.Title, "artistName"
		if p.Typ == "album" {
			name = p.ShowTitle
		}
		if arrKind(n) == "readarr" {
			field = "authorName"
		}
		if err := a.arr(ctx, n, "GET", "/"+arrNoun[arrKind(n)], nil, nil, &l); err != nil {
			return nil, err
		}
		for _, m := range l {
			if sameName(jstr(m, field), name) {
				return m, nil
			}
		}
	}
	return nil, nil
}

func first(l []jmap) jmap {
	if len(l) == 0 {
		return nil
	}
	return l[0]
}

// arrTerm is what to search an app's catalog for to find exactly this title.
func arrTerm(kind string, p plexRef) (term, ref string) {
	switch kind {
	case "radarr":
		if p.TMDB != "" {
			return "tmdb:" + p.TMDB, "tmdbId:" + p.TMDB
		}
		if p.IMDB != "" {
			return "imdb:" + p.IMDB, ""
		}
		return p.Title, ""
	case "sonarr":
		if p.TVDB != "" {
			return "tvdb:" + p.TVDB, "tvdbId:" + p.TVDB
		}
		return p.ShowOr(), ""
	}
	return p.ShowOr(), ""
}

// ShowOr is the show's or artist's name for a part, else the title's own.
func (p plexRef) ShowOr() string {
	if (p.Typ == "season" || p.Typ == "episode" || p.Typ == "album") && p.ShowTitle != "" {
		return p.ShowTitle
	}
	return p.Title
}

func (a *app) arrTitleInfo(c *call) (any, error) {
	key, ctx := c.r.PathValue("key"), c.r.Context()
	p, err := a.arrPlexRef(key)
	if err != nil {
		return nil, err
	}
	book := a.isBook(c.u, p.Section)
	kinds := arrKindsFor(p.Typ, book)
	out := jmap{"type": p.Typ, "title": p.Title, "apps": []arrIn{}, "subs": []arrSubInfo{}}
	if p.ShowOr() != p.Title {
		out["show"] = p.ShowOr()
	}
	if len(kinds) == 0 {
		return out, nil
	}
	conns, prefs := a.arrs(), a.arrPrefs()
	var names []string
	for _, n := range a.arrNames(conns, false) {
		if slices.Contains(kinds, arrKind(n)) {
			names = append(names, n)
		}
	}
	term, ref := arrTerm(kinds[0], p)
	out["kind"], out["term"], out["ref"] = kinds[0], term, ref
	apps := make([]arrIn, len(names))
	var wg sync.WaitGroup
	for i, n := range names {
		k := arrKind(n)
		def := arrDefault(conns, prefs.Def, k)
		if l := prefs.Lib[p.Section]; l != "" && arrKind(l) == k {
			if _, ok := conns[l]; ok {
				def = l
			}
		}
		apps[i] = arrIn{Name: n, Kind: k, Title: arrLabel(n, conns[n]), Default: def == n, Profiles: []jmap{}, Facts: []string{}}
		wg.Go(func() {
			if err := a.arrFillTitle(ctx, n, p, &apps[i]); err != nil {
				apps[i].Error = err.Error()
			}
		})
	}
	wg.Wait()
	// In a music library Readarr only shows where it has the author.
	apps = slices.DeleteFunc(apps, func(x arrIn) bool { return x.Kind == "readarr" && !x.Have && !book })
	out["apps"] = apps
	// Subtitles: Bazarr goes by Sonarr's and Radarr's own numbers, so each
	// Bazarr is asked about each copy that has the title, and the one whose
	// record carries the same outside id is the right pair.
	subs := []arrSubInfo{}
	var mu sync.Mutex
	for n := range conns {
		if arrKind(n) != "bazarr" {
			continue
		}
		for _, x := range apps {
			if !x.Have || (x.Kind != "radarr" && x.Kind != "sonarr") {
				continue
			}
			wg.Go(func() {
				if s := a.bazarrFor(ctx, n, conns[n], x, p); s != nil {
					mu.Lock()
					subs = append(subs, *s)
					mu.Unlock()
				}
			})
		}
	}
	wg.Wait()
	slices.SortFunc(subs, func(x, y arrSubInfo) int { return strings.Compare(x.App, y.App) })
	out["subs"] = subs
	return out, nil
}

// arrFillTitle fills in what one copy knows about the title.
func (a *app) arrFillTitle(ctx context.Context, n string, p plexRef, x *arrIn) error {
	k := arrKind(n)
	var profs []jmap
	if err := a.arr(ctx, n, "GET", "/qualityprofile", nil, nil, &profs); err != nil {
		return err
	}
	for _, q := range profs {
		x.Profiles = append(x.Profiles, jmap{"id": jnum(q, "id"), "name": jstr(q, "name")})
	}
	m, err := a.arrFindIn(ctx, n, p)
	if err != nil {
		return err
	}
	if m == nil {
		var folders []jmap
		if err := a.arr(ctx, n, "GET", "/rootfolder", nil, nil, &folders); err != nil {
			return err
		}
		for _, f := range folders {
			x.Folders = append(x.Folders, jmap{"id": jnum(f, "id"), "name": jstr(f, "path")})
		}
		return nil
	}
	x.Have, x.ID, x.Monitored, x.Profile = true, jnum(m, "id"), jbool(m, "monitored"), jnum(m, "qualityProfileId")
	fact := func(s string) {
		if s != "" {
			x.Facts = append(x.Facts, s)
		}
	}
	stats := jsub(m, "statistics")
	switch k {
	case "radarr":
		if jbool(m, "hasFile") {
			f := jsub(m, "movieFile")
			fact(jstr(jsub(jsub(f, "quality"), "quality"), "name"))
			fact(gb(asFloat(f["size"])))
		} else {
			fact("No file yet")
			fact(map[string]string{"announced": "Announced", "inCinemas": "In cinemas", "released": "Released"}[jstr(m, "status")])
		}
	case "sonarr":
		fact(haveOf(jnum(stats, "episodeFileCount"), jnum(stats, "episodeCount"), "episode"))
		fact(gb(asFloat(stats["sizeOnDisk"])))
		fact(map[string]string{"continuing": "Still running", "ended": "Ended", "upcoming": "Not started yet"}[jstr(m, "status")])
		for _, s := range jlist(m, "seasons") {
			st := jsub(s, "statistics")
			x.Seasons = append(x.Seasons, arrSeason{jnum(s, "seasonNumber"), jbool(s, "monitored"), jnum(st, "episodeFileCount"), jnum(st, "totalEpisodeCount")})
		}
		slices.SortFunc(x.Seasons, func(a, b arrSeason) int { return a.Season - b.Season })
		switch p.Typ {
		case "season":
			for _, s := range x.Seasons {
				if s.Season == p.Season {
					x.Part = &arrPart{What: "season", Season: s.Season, Monitored: s.Monitored, Have: s.Total > 0 && s.Have >= s.Total, Note: haveOf(s.Have, s.Total, "episode")}
				}
			}
		case "episode":
			var eps []jmap
			if err := a.arr(ctx, n, "GET", "/episode", url.Values{"seriesId": {strconv.Itoa(x.ID)}, "seasonNumber": {strconv.Itoa(p.Season)}}, nil, &eps); err != nil {
				return err
			}
			for _, e := range eps {
				if jnum(e, "episodeNumber") == p.Episode {
					x.Part = &arrPart{What: "episode", ID: jnum(e, "id"), Season: p.Season, Monitored: jbool(e, "monitored"), Have: jbool(e, "hasFile")}
					if !x.Part.Have {
						x.Part.Note = "No file yet"
					}
				}
			}
		}
	case "lidarr":
		fact(haveOf(jnum(stats, "trackFileCount"), jnum(stats, "trackCount"), "track"))
		fact(gb(asFloat(stats["sizeOnDisk"])))
		if p.Typ == "album" {
			var albums []jmap
			if err := a.arr(ctx, n, "GET", "/album", url.Values{"artistId": {strconv.Itoa(x.ID)}}, nil, &albums); err != nil {
				return err
			}
			for _, al := range albums {
				if sameName(jstr(al, "title"), p.Title) {
					st := jsub(al, "statistics")
					x.Part = &arrPart{What: "album", ID: jnum(al, "id"), Monitored: jbool(al, "monitored"), Have: jnum(st, "trackFileCount") > 0 && jnum(st, "trackFileCount") >= jnum(st, "trackCount"),
						Note: haveOf(jnum(st, "trackFileCount"), jnum(st, "trackCount"), "track")}
				}
			}
		}
	case "readarr":
		fact(haveOf(jnum(stats, "bookFileCount"), jnum(stats, "bookCount"), "book"))
	}
	return nil
}

func asFloat(v any) float64 { f, _ := v.(float64); return f }

// bazarrFilm says whether Bazarr's film is this one. Bazarr's list has the
// IMDb number but not TMDB's, so the best number both have decides.
func bazarrFilm(m jmap, p plexRef) bool {
	if n := jnum(m, "tmdbId"); n > 0 && p.TMDB != "" {
		return strconv.Itoa(n) == p.TMDB
	}
	if i := jstr(m, "imdbId"); i != "" && p.IMDB != "" {
		return i == p.IMDB
	}
	return sameName(jstr(m, "title"), p.Title)
}

// arrKindsFor is which kinds of app can have a title. Plex calls authors
// and their books artists and albums; those belong to Readarr.
func arrKindsFor(typ string, book bool) []string {
	switch typ {
	case "movie":
		return []string{"radarr"}
	case "show", "season", "episode":
		return []string{"sonarr"}
	case "artist", "album":
		if book {
			return []string{"readarr"}
		}
		if typ == "artist" {
			return []string{"lidarr", "readarr"}
		}
		return []string{"lidarr"}
	}
	return nil
}

// bazarrFor asks one Bazarr about a title one Sonarr or Radarr has.
func (a *app) bazarrFor(ctx context.Context, n string, conn arrConn, x arrIn, p plexRef) *arrSubInfo {
	var r struct{ Data []jmap }
	id := strconv.Itoa(x.ID)
	s := &arrSubInfo{App: n, Title: arrLabel(n, conn), Missing: []jmap{}}
	langs := func(m jmap, k string) (out []jmap) {
		for _, l := range jlist(m, k) {
			out = append(out, jmap{"name": jstr(l, "name"), "code": jstr(l, "code2"), "hi": jbool(l, "hi"), "forced": jbool(l, "forced")})
		}
		return
	}
	have := func(m jmap) {
		for _, l := range jlist(m, "subtitles") {
			if nm := jstr(l, "name"); nm != "" && !slices.Contains(s.Have, nm) {
				s.Have = append(s.Have, nm)
			}
		}
	}
	if x.Kind == "radarr" {
		if arrCall(ctx, n, conn, "GET", "/movies", url.Values{"radarrid[]": {id}}, nil, &r) != nil || len(r.Data) == 0 {
			return nil
		}
		m := r.Data[0]
		if !bazarrFilm(m, p) {
			return nil
		}
		s.Kind, s.ID = "movie", x.ID
		s.Missing = append(s.Missing, langs(m, "missing_subtitles")...)
		have(m)
		return s
	}
	if arrCall(ctx, n, conn, "GET", "/series", url.Values{"seriesid[]": {id}}, nil, &r) != nil || len(r.Data) == 0 {
		return nil
	}
	m := r.Data[0]
	if p.TVDB != "" && fmt.Sprint(jnum(m, "tvdbId")) != p.TVDB || p.TVDB == "" && !sameName(jstr(m, "title"), p.ShowOr()) {
		return nil
	}
	s.Kind, s.ID, s.Series, s.Count = "series", x.ID, x.ID, jnum(m, "episodeMissingCount")
	if p.Typ == "episode" && x.Part != nil && x.Part.ID > 0 {
		var e struct{ Data []jmap }
		if arrCall(ctx, n, conn, "GET", "/episodes", url.Values{"episodeid[]": {strconv.Itoa(x.Part.ID)}}, nil, &e) != nil || len(e.Data) == 0 {
			return nil
		}
		s.Kind, s.ID, s.Count = "episode", x.Part.ID, 0
		s.Missing = append(s.Missing, langs(e.Data[0], "missing_subtitles")...)
		have(e.Data[0])
	}
	return s
}

// ---- actions ----

func (a *app) arrDo(c *call) (any, error) {
	var in struct {
		App, Do  string
		ID       int
		Season   *int
		Episodes []int
		Album    int
		On       bool
		Profile  int
		Files    bool
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	k, ctx := arrKind(in.App), c.r.Context()
	noun := arrNoun[k]
	if noun == "" || in.ID <= 0 {
		return nil, bad("Choose a title first.")
	}
	one := "/" + noun + "/" + strconv.Itoa(in.ID)
	edit := func(change func(m jmap)) error {
		var m jmap
		if err := a.arr(ctx, in.App, "GET", one, nil, nil, &m); err != nil {
			return err
		}
		change(m)
		return a.arr(ctx, in.App, "PUT", one, nil, m, nil)
	}
	cmd := func(body jmap) error { return a.arr(ctx, in.App, "POST", "/command", nil, body, nil) }
	ok := map[string]bool{"ok": true}
	switch in.Do {
	case "monitor":
		switch {
		case k == "sonarr" && len(in.Episodes) > 0:
			return ok, a.arr(ctx, in.App, "PUT", "/episode/monitor", nil, jmap{"episodeIds": in.Episodes, "monitored": in.On}, nil)
		case k == "sonarr" && in.Season != nil:
			return ok, edit(func(m jmap) {
				for _, s := range jlist(m, "seasons") {
					if jnum(s, "seasonNumber") == *in.Season {
						s["monitored"] = in.On
					}
				}
			})
		case k == "lidarr" && in.Album > 0:
			return ok, a.arr(ctx, in.App, "PUT", "/album/monitor", nil, jmap{"albumIds": []int{in.Album}, "monitored": in.On}, nil)
		}
		return ok, edit(func(m jmap) { m["monitored"] = in.On })
	case "profile":
		if in.Profile <= 0 {
			return nil, bad("Choose a quality.")
		}
		return ok, edit(func(m jmap) { m["qualityProfileId"] = in.Profile })
	case "search":
		switch {
		case k == "sonarr" && len(in.Episodes) > 0:
			return ok, cmd(jmap{"name": "EpisodeSearch", "episodeIds": in.Episodes})
		case k == "sonarr" && in.Season != nil:
			return ok, cmd(jmap{"name": "SeasonSearch", "seriesId": in.ID, "seasonNumber": *in.Season})
		case k == "sonarr":
			return ok, cmd(jmap{"name": "SeriesSearch", "seriesId": in.ID})
		case k == "radarr" || k == "whisparr":
			return ok, cmd(jmap{"name": "MoviesSearch", "movieIds": []int{in.ID}})
		case k == "lidarr" && in.Album > 0:
			return ok, cmd(jmap{"name": "AlbumSearch", "albumIds": []int{in.Album}})
		case k == "lidarr":
			return ok, cmd(jmap{"name": "ArtistSearch", "artistId": in.ID})
		}
		return ok, cmd(jmap{"name": "AuthorSearch", "authorId": in.ID})
	case "refresh":
		switch k {
		case "sonarr":
			return ok, cmd(jmap{"name": "RefreshSeries", "seriesId": in.ID})
		case "radarr", "whisparr":
			return ok, cmd(jmap{"name": "RefreshMovie", "movieIds": []int{in.ID}})
		case "lidarr":
			return ok, cmd(jmap{"name": "RefreshArtist", "artistId": in.ID})
		}
		return ok, cmd(jmap{"name": "RefreshAuthor", "authorId": in.ID})
	case "delete":
		return ok, a.arr(ctx, in.App, "DELETE", one, url.Values{"deleteFiles": {strconv.FormatBool(in.Files)}}, nil, nil)
	}
	return nil, bad("Frontarr doesn't know that action.")
}

// timeLeft is how long a download still needs, for "… left" in the queue. An
// app gives zeros (or nothing) when the download is done, and also while it is
// stalled, waiting or has no estimate yet: those are all "", so no queue ever
// says "00:00:00 left"; the status beside it says which it is. Past a day an
// app writes "1.02:03:04", shown as "1d 02:03:04".
func timeLeft(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "."); i > strings.LastIndex(s, ":") {
		s = s[:i] // parts of a second
	}
	if strings.HasPrefix(s, "-") || strings.Trim(s, "0:.") == "" {
		return ""
	}
	if d, rest, ok := strings.Cut(s, "."); ok {
		if d = strings.TrimLeft(d, "0"); d == "" {
			return rest
		}
		return d + "d " + rest
	}
	return s
}

// arrReleases is the search by hand: what the indexers have right now.
func (a *app) arrReleases(c *call) (any, error) {
	q := c.r.URL.Query()
	n, k := q.Get("app"), arrKind(q.Get("app"))
	ask := url.Values{}
	switch {
	case k == "sonarr" && q.Get("episode") != "":
		ask.Set("episodeId", q.Get("episode"))
	case k == "sonarr" && q.Get("season") != "":
		ask.Set("seriesId", q.Get("id"))
		ask.Set("seasonNumber", q.Get("season"))
	case k == "radarr" || k == "whisparr":
		ask.Set("movieId", q.Get("id"))
	case k == "lidarr" && q.Get("album") != "":
		ask.Set("albumId", q.Get("album"))
	case k == "lidarr":
		ask.Set("artistId", q.Get("id"))
	default:
		return nil, bad("Choose a season, an episode, a film or an album to search for.")
	}
	ctx, cancel := context.WithTimeout(c.r.Context(), 85*time.Second)
	defer cancel()
	var l []jmap
	if err := a.arr(ctx, n, "GET", "/release", ask, nil, &l); err != nil {
		return nil, err
	}
	out := []jmap{}
	for _, r := range l {
		rej := []string{}
		rl, _ := r["rejections"].([]any)
		for _, x := range rl {
			if s, ok := x.(string); ok {
				rej = append(rej, s)
			} else if m, ok := x.(map[string]any); ok {
				rej = append(rej, jstr(m, "reason"))
			}
		}
		out = append(out, jmap{"guid": jstr(r, "guid"), "indexerId": jnum(r, "indexerId"), "title": jstr(r, "title"), "indexer": jstr(r, "indexer"),
			"size": gb(asFloat(r["size"])), "bytes": asFloat(r["size"]), "age": jnum(r, "age"), "quality": jstr(jsub(jsub(r, "quality"), "quality"), "name"),
			"seeders": r["seeders"], "protocol": jstr(r, "protocol"), "rejected": jbool(r, "rejected"), "why": rej, "score": jnum(r, "customFormatScore"), "fullSeason": jbool(r, "fullSeason")})
	}
	// Ones the app would take first, then by its own order (best first).
	slices.SortStableFunc(out, func(x, y jmap) int {
		if jbool(x, "rejected") != jbool(y, "rejected") {
			if jbool(x, "rejected") {
				return 1
			}
			return -1
		}
		return 0
	})
	return jmap{"releases": out[:min(len(out), 150)], "total": len(out)}, nil
}

func (a *app) arrGrab(c *call) (any, error) {
	var in struct {
		App, GUID string
		IndexerID int `json:"indexerId"`
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.GUID == "" || arrNoun[arrKind(in.App)] == "" {
		return nil, bad("Choose a release.")
	}
	return map[string]bool{"ok": true}, a.arr(c.r.Context(), in.App, "POST", "/release", nil, jmap{"guid": in.GUID, "indexerId": in.IndexerID}, nil)
}

// ---- lists across copies: queue, calendar, missing, history ----

// plexKeyFor finds the title in Plex, to link a row to its page (and so a
// library hidden from someone drops the row).
func (a *app) plexKeyFor(kind string, m jmap) string {
	var key string
	switch kind {
	case "sonarr":
		if id := jnum(m, "tvdbId"); id > 0 {
			a.st.db.QueryRow(`SELECT key FROM items WHERE type='show' AND tvdb=? LIMIT 1`, strconv.Itoa(id)).Scan(&key)
		}
	case "radarr":
		if id := jnum(m, "tmdbId"); id > 0 {
			a.st.db.QueryRow(`SELECT key FROM items WHERE type='movie' AND tmdb=? LIMIT 1`, strconv.Itoa(id)).Scan(&key)
		}
	}
	return key
}

func epLabel(e jmap) string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("S%02dE%02d %s", jnum(e, "seasonNumber"), jnum(e, "episodeNumber"), jstr(e, "title"))
}

func (a *app) arrList(c *call) (any, error) {
	what, q := c.r.PathValue("what"), c.r.URL.Query()
	if !slices.Contains([]string{"queue", "calendar", "missing", "history"}, what) {
		return nil, errNotFound
	}
	conns := a.arrs()
	var names []string
	for _, n := range a.arrNames(conns, false) {
		k := arrKind(n)
		if arrNoun[k] == "" || k == "whisparr" && what != "queue" {
			continue
		}
		if only := q.Get("app"); only == "" || only == n {
			names = append(names, n)
		}
	}
	type row = jmap
	parts, errs := make([][]row, len(names)), make([]string, len(names))
	totals := make([]int, len(names))
	page := max(1, func() int { n, _ := strconv.Atoi(q.Get("page")); return n }())
	ctx := c.r.Context()
	var wg sync.WaitGroup
	for i, n := range names {
		wg.Go(func() {
			l, total, err := a.arrListOne(ctx, n, conns[n], what, page, q.Get("id"))
			if err != nil {
				errs[i] = arrLabel(n, conns[n]) + ": " + strings.TrimPrefix(err.Error(), arrLabel(n, conns[n])+": ")
				return
			}
			for _, r := range l {
				r["app"], r["appTitle"] = n, arrLabel(n, conns[n])
			}
			parts[i], totals[i] = l, total
		})
	}
	wg.Wait()
	items, problems, total := []row{}, []string{}, 0
	for i := range names {
		items = append(items, parts[i]...)
		total += totals[i]
		if errs[i] != "" {
			problems = append(problems, errs[i])
		}
	}
	switch what {
	case "calendar":
		slices.SortStableFunc(items, func(x, y row) int { return strings.Compare(jstr(x, "when"), jstr(y, "when")) })
	case "history", "missing":
		slices.SortStableFunc(items, func(x, y row) int { return strings.Compare(jstr(y, "when"), jstr(x, "when")) })
	}
	apps := []jmap{}
	for _, n := range a.arrNames(conns, false) {
		if k := arrKind(n); arrNoun[k] != "" && (k != "whisparr" || what == "queue") {
			apps = append(apps, jmap{"name": n, "title": arrLabel(n, conns[n]), "kind": k})
		}
	}
	return jmap{"items": items, "problems": problems, "apps": apps, "total": total, "page": page}, nil
}

func (a *app) arrListOne(ctx context.Context, n string, conn arrConn, what string, page int, id string) ([]jmap, int, error) {
	k := arrKind(n)
	inc := map[string]string{"sonarr": "Series", "radarr": "Movie", "lidarr": "Artist", "readarr": "Author", "whisparr": "Movie"}[k]
	name := func(r jmap) (title, sub string, parent jmap) {
		switch k {
		case "sonarr":
			parent = jsub(r, "series")
			e := jsub(r, "episode")
			if e == nil && r["episodeNumber"] != nil {
				e = r
			}
			return jstr(parent, "title"), epLabel(e), parent
		case "radarr", "whisparr":
			parent = jsub(r, "movie")
			if parent == nil {
				parent = r
			}
			y := ""
			if n := jnum(parent, "year"); n > 0 {
				y = strconv.Itoa(n)
			}
			return jstr(parent, "title"), y, parent
		case "lidarr":
			parent = jsub(r, "artist")
			al := jsub(r, "album")
			if al == nil {
				al = r
			}
			return jstr(parent, "artistName"), jstr(al, "title"), parent
		}
		parent = jsub(r, "author")
		b := jsub(r, "book")
		if b == nil {
			b = r
		}
		return jstr(parent, "authorName"), jstr(b, "title"), parent
	}
	paged := func(path string, q url.Values) ([]jmap, int, error) {
		var r struct {
			Total   int    `json:"totalRecords"`
			Records []jmap `json:"records"`
		}
		q.Set("page", strconv.Itoa(page))
		if q.Get("pageSize") == "" {
			q.Set("pageSize", "50")
		}
		err := arrCall(ctx, n, conn, "GET", path, q, nil, &r)
		return r.Records, r.Total, err
	}
	out := []jmap{}
	switch what {
	case "queue":
		recs, total, err := paged("/queue", url.Values{"pageSize": {"100"}, "include" + inc: {"true"}, "includeEpisode": {"true"}, "includeAlbum": {"true"}, "includeBook": {"true"}})
		if err != nil {
			return nil, 0, err
		}
		for _, r := range recs {
			title, sub, parent := name(r)
			if title == "" {
				title, sub = jstr(r, "title"), ""
			} else {
				sub = strings.TrimSpace(sub + " · " + jstr(r, "title"))
			}
			st := jstr(r, "status")
			if s := jstr(r, "trackedDownloadState"); s == "importBlocked" || s == "importPending" {
				st = "waiting to import"
			}
			var why []string
			for _, m := range jlist(r, "statusMessages") {
				ml, _ := m["messages"].([]any)
				for _, x := range ml {
					if s, ok := x.(string); ok {
						why = append(why, s)
					}
				}
			}
			done := 0.0
			if sz := asFloat(r["size"]); sz > 0 {
				done = 1 - asFloat(r["sizeleft"])/sz
			}
			row := jmap{"id": jnum(r, "id"), "title": title, "sub": sub, "status": st, "done": done, "left": timeLeft(jstr(r, "timeleft")), "size": gb(asFloat(r["size"])),
				"client": jstr(r, "downloadClient"), "why": why, "problem": jstr(r, "trackedDownloadStatus") == "warning" || jstr(r, "trackedDownloadStatus") == "error"}
			if key := a.plexKeyFor(k, parent); key != "" {
				row["key"] = key
			}
			out = append(out, row)
		}
		return out, total, nil
	case "calendar":
		now := time.Now()
		var l []jmap
		q := url.Values{"start": {now.AddDate(0, 0, -1).Format("2006-01-02")}, "end": {now.AddDate(0, 0, 30).Format("2006-01-02")}, "include" + inc: {"true"}, "unmonitored": {"false"}}
		if err := arrCall(ctx, n, conn, "GET", "/calendar", q, nil, &l); err != nil {
			return nil, 0, err
		}
		for _, r := range l {
			title, sub, parent := name(r)
			when := jstr(r, "airDateUtc")
			if k == "radarr" {
				for _, f := range []string{"digitalRelease", "physicalRelease", "inCinemas"} {
					if when = jstr(r, f); when != "" {
						sub = strings.TrimSpace(sub + " · " + map[string]string{"digitalRelease": "digital release", "physicalRelease": "disc release", "inCinemas": "in cinemas"}[f])
						break
					}
				}
			}
			if when == "" {
				when = jstr(r, "releaseDate")
			}
			row := jmap{"id": jnum(r, "id"), "title": title, "sub": sub, "when": when, "have": jbool(r, "hasFile"), "monitored": jbool(r, "monitored")}
			if k == "sonarr" {
				row["series"] = jnum(r, "seriesId")
			}
			if key := a.plexKeyFor(k, parent); key != "" {
				row["key"] = key
			}
			out = append(out, row)
		}
		return out, len(out), nil
	case "missing":
		ask := url.Values{"monitored": {"true"}, "include" + inc: {"true"}}
		if by := map[string]string{"sonarr": "episodes.airDateUtc", "radarr": "movieMetadata.sortTitle", "whisparr": "movieMetadata.sortTitle"}[k]; by != "" {
			ask.Set("sortKey", by)
			ask.Set("sortDirection", "descending")
		}
		recs, total, err := paged("/wanted/missing", ask)
		if err != nil {
			return nil, 0, err
		}
		for _, r := range recs {
			title, sub, parent := name(r)
			when := jstr(r, "airDateUtc")
			if when == "" {
				when = jstr(r, "releaseDate")
			}
			row := jmap{"id": jnum(r, "id"), "title": title, "sub": sub, "when": when}
			switch k {
			case "sonarr":
				row["series"], row["episode"] = jnum(r, "seriesId"), jnum(r, "id")
			case "lidarr":
				row["series"], row["album"] = jnum(r, "artistId"), jnum(r, "id")
			case "readarr":
				row["series"] = jnum(r, "authorId")
			default:
				row["series"] = jnum(r, "id")
			}
			if key := a.plexKeyFor(k, parent); key != "" {
				row["key"] = key
			}
			out = append(out, row)
		}
		return out, total, nil
	}
	// history
	var recs []jmap
	total := 0
	if id != "" {
		path, field := "/history/"+arrNoun[k], arrNoun[k]+"Id"
		if err := arrCall(ctx, n, conn, "GET", path, url.Values{field: {id}, "include" + inc: {"true"}, "includeEpisode": {"true"}, "includeAlbum": {"true"}}, nil, &recs); err != nil {
			return nil, 0, err
		}
		total = len(recs)
		recs = recs[:min(len(recs), 100)]
	} else {
		var err error
		recs, total, err = paged("/history", url.Values{"sortKey": {"date"}, "sortDirection": {"descending"}, "include" + inc: {"true"}, "includeEpisode": {"true"}, "includeAlbum": {"true"}, "includeBook": {"true"}})
		if err != nil {
			return nil, 0, err
		}
	}
	said := map[string]string{"grabbed": "Sent to the download client", "downloadFolderImported": "Imported", "downloadFailed": "Download failed", "episodeFileDeleted": "File deleted", "movieFileDeleted": "File deleted",
		"episodeFileRenamed": "File renamed", "movieFileRenamed": "File renamed", "downloadIgnored": "Download ignored", "seriesFolderImported": "Imported from the folder", "movieFolderImported": "Imported from the folder",
		"trackFileImported": "Imported", "trackFileRetagged": "Tags rewritten", "trackFileRenamed": "File renamed", "bookFileRetagged": "Tags rewritten", "bookFileRenamed": "File renamed", "artistFolderImported": "Imported from the folder", "authorFolderImported": "Imported from the folder", "trackFileDeleted": "File deleted", "albumImportIncomplete": "Import not complete", "downloadImported": "Imported", "bookFileImported": "Imported", "bookFileDeleted": "File deleted"}
	for _, r := range recs {
		title, sub, parent := name(r)
		ev := jstr(r, "eventType")
		row := jmap{"id": jnum(r, "id"), "title": title, "sub": sub, "when": jstr(r, "date"), "event": ev, "said": said[ev], "release": jstr(r, "sourceTitle"),
			"quality": jstr(jsub(jsub(r, "quality"), "quality"), "name"), "failed": ev == "downloadFailed", "canFail": ev == "grabbed"}
		if row["said"] == "" {
			row["said"] = ev
		}
		if key := a.plexKeyFor(k, parent); key != "" {
			row["key"] = key
		}
		out = append(out, row)
	}
	return out, total, nil
}

func (a *app) arrQueueRemove(c *call) (any, error) {
	var in struct {
		App       string
		ID        int
		Blocklist bool
		Keep      bool // leave it in the download client
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.ID <= 0 || !arrApps[arrKind(in.App)].queue {
		return nil, bad("Choose a download.")
	}
	return map[string]bool{"ok": true}, a.arr(c.r.Context(), in.App, "DELETE", "/queue/"+strconv.Itoa(in.ID),
		url.Values{"removeFromClient": {strconv.FormatBool(!in.Keep)}, "blocklist": {strconv.FormatBool(in.Blocklist)}}, nil, nil)
}

// ---- Bazarr ----

type subAsk struct {
	App, Kind, Lang string // Kind: movie, episode, series
	ID, Series      int
	HI, Forced      bool
	// to take one found by hand:
	Provider, Subtitle, Format string
}

func (s subAsk) ok() bool {
	return arrKind(s.App) == "bazarr" && s.ID > 0 && slices.Contains([]string{"movie", "episode", "series"}, s.Kind)
}

// arrSubs searches for a missing subtitle and downloads the best one. For a
// whole series it starts Bazarr's search for everything missing in it.
func (a *app) arrSubs(c *call) (any, error) {
	var in subAsk
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !in.ok() || in.Kind != "series" && in.Lang == "" {
		return nil, bad("Choose a title and a language.")
	}
	ctx, cancel := context.WithTimeout(c.r.Context(), 85*time.Second)
	defer cancel()
	id, flags := strconv.Itoa(in.ID), url.Values{"language": {in.Lang}, "hi": {strconv.FormatBool(in.HI)}, "forced": {strconv.FormatBool(in.Forced)}}
	switch in.Kind {
	case "series":
		return map[string]bool{"ok": true}, a.arr(ctx, in.App, "PATCH", "/series", url.Values{"seriesid": {id}, "action": {"search-missing"}}, nil, nil)
	case "movie":
		flags.Set("radarrid", id)
		return map[string]bool{"ok": true}, a.arr(ctx, in.App, "PATCH", "/movies/subtitles", flags, nil, nil)
	}
	flags.Set("seriesid", strconv.Itoa(in.Series))
	flags.Set("episodeid", id)
	return map[string]bool{"ok": true}, a.arr(ctx, in.App, "PATCH", "/episodes/subtitles", flags, nil, nil)
}

// arrSubsFind lists what the subtitle providers have, to choose by hand.
func (a *app) arrSubsFind(c *call) (any, error) {
	q := c.r.URL.Query()
	id, _ := strconv.Atoi(q.Get("id"))
	in := subAsk{App: q.Get("app"), Kind: q.Get("kind"), ID: id}
	if !in.ok() || in.Kind == "series" {
		return nil, bad("Choose a film or an episode.")
	}
	ctx, cancel := context.WithTimeout(c.r.Context(), 85*time.Second)
	defer cancel()
	path, ask := "/providers/movies", url.Values{"radarrid": {q.Get("id")}}
	if in.Kind == "episode" {
		path, ask = "/providers/episodes", url.Values{"episodeid": {q.Get("id")}}
	}
	var r struct{ Data []jmap }
	if err := a.arr(ctx, in.App, "GET", path, ask, nil, &r); err != nil {
		return nil, err
	}
	out := []jmap{}
	for _, s := range r.Data[:min(len(r.Data), 100)] {
		rel := ""
		if l, ok := s["release_info"].([]any); ok && len(l) > 0 {
			rel, _ = l[0].(string)
		}
		out = append(out, jmap{"provider": jstr(s, "provider"), "subtitle": jstr(s, "subtitle"), "lang": jstr(s, "language"), "hi": fmt.Sprint(s["hearing_impaired"]) == "True" || s["hearing_impaired"] == true,
			"forced": fmt.Sprint(s["forced"]) == "True" || s["forced"] == true, "score": s["score"], "release": rel, "format": fmt.Sprint(s["original_format"]), "uploader": jstr(s, "uploader")})
	}
	return jmap{"found": out}, nil
}

func (a *app) arrSubsGet(c *call) (any, error) {
	var in subAsk
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !in.ok() || in.Kind == "series" || in.Provider == "" || in.Subtitle == "" {
		return nil, bad("Choose a subtitle.")
	}
	ask := url.Values{"hi": {strconv.FormatBool(in.HI)}, "forced": {strconv.FormatBool(in.Forced)}, "original_format": {in.Format}, "provider": {in.Provider}, "subtitle": {in.Subtitle}}
	path := "/providers/movies"
	if in.Kind == "movie" {
		ask.Set("radarrid", strconv.Itoa(in.ID))
	} else {
		path = "/providers/episodes"
		ask.Set("seriesid", strconv.Itoa(in.Series))
		ask.Set("episodeid", strconv.Itoa(in.ID))
	}
	ctx, cancel := context.WithTimeout(c.r.Context(), 85*time.Second)
	defer cancel()
	return map[string]bool{"ok": true}, a.arr(ctx, in.App, "POST", path, ask, nil, nil)
}
