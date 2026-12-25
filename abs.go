package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Audiobookshelf's books and podcasts, beside the Plex audiobooks. Frontarr
// never talks to Audiobookshelf itself and never has its token: every call
// goes to BackTrackarr, which holds the connection. Audiobookshelf's token is
// one person's (the owner's), so the owner's place is kept in Audiobookshelf,
// both ways; anyone else's place is kept here, per person. The only thing
// written to Audiobookshelf is that listening place.

func (a *app) absRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/abs", a.api(true, a.absStatus))
	m.HandleFunc("GET /api/abs/continue", a.api(true, a.absContinue))
	m.HandleFunc("GET /api/abs/library/{id}", a.api(true, a.absLibrary))
	m.HandleFunc("GET /api/abs/library/{id}/series", a.api(true, a.absSeriesList))
	m.HandleFunc("GET /api/abs/series/{lib}/{id}", a.api(true, a.absSeries))
	m.HandleFunc("GET /api/abs/item/{id}", a.api(true, a.absItemPage))
	m.HandleFunc("GET /api/abs/cover/{id}", a.api(true, a.absCover))
	m.HandleFunc("GET /api/abs/audio/{id}/{ino}", a.api(true, a.absAudio))
	m.HandleFunc("POST /api/abs/place", a.api(true, a.absPlace))
}

var absIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func absID(v string) (string, error) {
	if !absIDRe.MatchString(v) {
		return "", httpErr{404, "That isn't in Audiobookshelf."}
	}
	return v, nil
}

const absBase = "/api/audiobookshelf"

// ---- what Audiobookshelf answers ----

type absMeta struct {
	Title         string          `json:"title"`
	Subtitle      string          `json:"subtitle"`
	AuthorName    string          `json:"authorName"`
	Author        string          `json:"author"` // podcasts
	NarratorName  string          `json:"narratorName"`
	SeriesName    string          `json:"seriesName"`
	Description   string          `json:"description"`
	PublishedYear json.RawMessage `json:"publishedYear"`
	Publisher     string          `json:"publisher"`
	Genres        []string        `json:"genres"`
	Authors       []absNamed      `json:"authors"`
	Narrators     []string        `json:"narrators"`
	Series        json.RawMessage `json:"series"` // a list, or one when listed by series
}

type absNamed struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Sequence string `json:"sequence"`
}

type absFile struct {
	Ino      string  `json:"ino"`
	Index    int     `json:"index"`
	Duration float64 `json:"duration"`
	MimeType string  `json:"mimeType"`
}

type absTrack struct {
	Index       int     `json:"index"`
	StartOffset float64 `json:"startOffset"`
	Duration    float64 `json:"duration"`
	Title       string  `json:"title"`
	ContentURL  string  `json:"contentUrl"`
	MimeType    string  `json:"mimeType"`
}

type absEpisode struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Season      string    `json:"season"`
	Episode     string    `json:"episode"`
	PublishedAt float64   `json:"publishedAt"`
	AudioFile   absFile   `json:"audioFile"`
	AudioTrack  *absTrack `json:"audioTrack"`
	Duration    float64   `json:"duration"`
}

type absItem struct {
	ID        string  `json:"id"`
	LibraryID string  `json:"libraryId"`
	MediaType string  `json:"mediaType"`
	AddedAt   float64 `json:"addedAt"`
	Media     struct {
		Metadata    absMeta      `json:"metadata"`
		Duration    float64      `json:"duration"`
		NumEpisodes int          `json:"numEpisodes"`
		Chapters    []absChapter `json:"chapters"`
		Tracks      []absTrack   `json:"tracks"`
		AudioFiles  []absFile    `json:"audioFiles"`
		Episodes    []absEpisode `json:"episodes"`
	} `json:"media"`
	RecentEpisode *absEpisode `json:"recentEpisode"`
}

type absChapter struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Title string  `json:"title"`
}

type absProgress struct {
	LibraryItemID string  `json:"libraryItemId"`
	EpisodeID     string  `json:"episodeId"`
	Duration      float64 `json:"duration"`
	Progress      float64 `json:"progress"`
	CurrentTime   float64 `json:"currentTime"`
	IsFinished    bool    `json:"isFinished"`
	LastUpdate    float64 `json:"lastUpdate"`
}

type absMe struct {
	MediaProgress []absProgress `json:"mediaProgress"`
	Bookmarks     []struct {
		LibraryItemID string  `json:"libraryItemId"`
		Title         string  `json:"title"`
		Time          float64 `json:"time"`
	} `json:"bookmarks"`
}

// ---- what Frontarr answers ----

type shelfCard struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"` // book or podcast
	Title    string  `json:"title"`
	Subtitle string  `json:"subtitle,omitempty"`
	Author   string  `json:"author,omitempty"`
	Narrator string  `json:"narrator,omitempty"`
	Series   string  `json:"series,omitempty"`
	Year     string  `json:"year,omitempty"`
	Duration float64 `json:"duration,omitempty"` // seconds
	Episodes int     `json:"episodes,omitempty"`
	Episode  string  `json:"episode,omitempty"`      // Continue: the episode being heard
	EpTitle  string  `json:"episodeTitle,omitempty"` //
	At       float64 `json:"at,omitempty"`           // seconds in
	Progress float64 `json:"progress,omitempty"`     // 0 to 1
	Done     bool    `json:"done,omitempty"`
	Updated  int64   `json:"updated,omitempty"`
	Plex     string  `json:"plex,omitempty"` // the same book in Plex
}

type shelfTrack struct {
	Ino      string  `json:"ino"`
	Start    float64 `json:"start"`
	Duration float64 `json:"duration"`
}

type shelfEpisode struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description string  `json:"description,omitempty"`
	Number      string  `json:"number,omitempty"`
	Published   int64   `json:"published,omitempty"`
	Ino         string  `json:"ino"`
	Duration    float64 `json:"duration"`
	At          float64 `json:"at,omitempty"`
	Progress    float64 `json:"progress,omitempty"`
	Done        bool    `json:"done,omitempty"`
}

type shelfMark struct {
	Title string  `json:"title"`
	Time  float64 `json:"time"`
}

type shelfPage struct {
	shelfCard
	Library     string         `json:"library"`
	Description string         `json:"description,omitempty"`
	Publisher   string         `json:"publisher,omitempty"`
	Genres      []string       `json:"genres,omitempty"`
	InSeries    []absNamed     `json:"inSeries,omitempty"`
	Chapters    []absChapter   `json:"chapters,omitempty"`
	Tracks      []shelfTrack   `json:"tracks,omitempty"`
	Parts       []shelfEpisode `json:"parts,omitempty"` // a podcast's episodes, newest first
	Bookmarks   []shelfMark    `json:"bookmarks,omitempty"`
	SavesPlace  bool           `json:"savesPlace"` // true: the place is Audiobookshelf's own
	BedtimeIn   any            `json:"bedtimeIn,omitempty"`
}

var absTags = regexp.MustCompile(`<[^>]*>`)

// plain makes Audiobookshelf's descriptions (often HTML) into text.
func absPlain(s string) string {
	s = strings.NewReplacer("<br>", "\n", "<br/>", "\n", "<br />", "\n", "</p>", "\n\n", "</li>", "\n").Replace(s)
	s = absTags.ReplaceAllString(s, "")
	s = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&nbsp;", " ").Replace(s)
	return strings.TrimSpace(regexp.MustCompile(`\n{3,}`).ReplaceAllString(s, "\n\n"))
}

func (m absMeta) series() []absNamed {
	var many []absNamed
	if json.Unmarshal(m.Series, &many) == nil {
		return many
	}
	var one absNamed
	if json.Unmarshal(m.Series, &one) == nil && one.Name != "" {
		return []absNamed{one}
	}
	return nil
}

func (it absItem) card() shelfCard {
	m := it.Media.Metadata
	c := shelfCard{ID: it.ID, Kind: "book", Title: m.Title, Subtitle: m.Subtitle, Author: m.AuthorName, Narrator: m.NarratorName, Series: m.SeriesName,
		Year: strings.Trim(string(m.PublishedYear), `"`), Duration: it.Media.Duration}
	if c.Year == "null" {
		c.Year = ""
	}
	if it.MediaType == "podcast" {
		c.Kind, c.Author, c.Episodes = "podcast", m.Author, max(it.Media.NumEpisodes, len(it.Media.Episodes))
	}
	if c.Author == "" && len(m.Authors) > 0 {
		var n []string
		for _, x := range m.Authors {
			n = append(n, x.Name)
		}
		c.Author = strings.Join(n, ", ")
	}
	if c.Narrator == "" {
		c.Narrator = strings.Join(m.Narrators, ", ")
	}
	if c.Series == "" {
		var n []string
		for _, s := range m.series() {
			if s.Sequence != "" {
				n = append(n, s.Name+" #"+s.Sequence)
			} else {
				n = append(n, s.Name)
			}
		}
		c.Series = strings.Join(n, ", ")
	}
	return c
}

// ---- asking BackTrackarr ----

func (a *app) absGet(c *call, path string, q url.Values, out any) error {
	err := a.btkFor(c.u).call(c.r.Context(), "GET", absBase+path, q, out)
	var he httpErr
	if errors.As(err, &he) && he.code == 404 {
		return httpErr{404, "That isn't in Audiobookshelf, or Audiobookshelf isn't connected in BackTrackarr."}
	}
	return err
}

type absState struct {
	Connected  bool `json:"connected"`
	SavesPlace bool `json:"saves_place"`
	at         time.Time
}

var absStates = struct {
	sync.Mutex
	m map[int64]absState
}{m: map[int64]absState{}}

// absStateFor says whether Audiobookshelf is there for this person, and
// whether their place is Audiobookshelf's own. Remembered for a few minutes.
func (a *app) absStateFor(c *call) absState {
	if a.btk().URL == "" {
		return absState{}
	}
	absStates.Lock()
	s, ok := absStates.m[c.u.ID]
	absStates.Unlock()
	if ok && time.Since(s.at) < 3*time.Minute {
		return s
	}
	s = absState{}
	if err := a.btkFor(c.u).call(c.r.Context(), "GET", absBase, nil, &s); err != nil {
		s = absState{}
	}
	s.at = time.Now()
	absStates.Lock()
	absStates.m[c.u.ID] = s
	absStates.Unlock()
	return s
}

// ---- the place in each book ----

type absSpot struct {
	At      float64 `json:"at"`
	Dur     float64 `json:"dur"`
	Done    bool    `json:"done,omitempty"`
	Updated int64   `json:"updated"`
}

func (s absSpot) progress() float64 {
	if s.Done {
		return 1
	}
	if s.Dur <= 0 {
		return 0
	}
	return min(1, s.At/s.Dur)
}

func absKey(item, episode string) string {
	if episode == "" {
		return item
	}
	return item + "/" + episode
}

var absMine = struct {
	sync.Mutex
	at  time.Time
	who int64
	m   map[string]absSpot
	bm  map[string][]shelfMark
}{}

var absLocal sync.Mutex

func absLocalKey(id int64) string { return "abs_place:" + strconv.FormatInt(id, 10) }

// absSpots is the place in everything this person has started, and their
// bookmarks: from Audiobookshelf when their place is kept there, otherwise
// from Frontarr's own note of it.
func (a *app) absSpots(c *call, fresh bool) (map[string]absSpot, map[string][]shelfMark) {
	if !a.absStateFor(c).SavesPlace {
		absLocal.Lock()
		defer absLocal.Unlock()
		out := map[string]absSpot{}
		json.Unmarshal([]byte(a.st.kv(absLocalKey(c.u.ID))), &out)
		return out, nil
	}
	absMine.Lock()
	if !fresh && absMine.who == c.u.ID && absMine.m != nil && time.Since(absMine.at) < 20*time.Second {
		defer absMine.Unlock()
		return absMine.m, absMine.bm
	}
	absMine.Unlock()
	var me absMe
	out, marks := map[string]absSpot{}, map[string][]shelfMark{}
	if err := a.absGet(c, "/me", nil, &me); err != nil {
		return out, marks
	}
	for _, p := range me.MediaProgress {
		out[absKey(p.LibraryItemID, p.EpisodeID)] = absSpot{At: p.CurrentTime, Dur: p.Duration, Done: p.IsFinished, Updated: int64(p.LastUpdate / 1000)}
	}
	for _, b := range me.Bookmarks {
		marks[b.LibraryItemID] = append(marks[b.LibraryItemID], shelfMark{Title: b.Title, Time: b.Time})
	}
	for _, l := range marks {
		sort.Slice(l, func(i, j int) bool { return l[i].Time < l[j].Time })
	}
	absMine.Lock()
	absMine.at, absMine.who, absMine.m, absMine.bm = time.Now(), c.u.ID, out, marks
	absMine.Unlock()
	return out, marks
}

func (c *shelfCard) place(s absSpot, ok bool) {
	if !ok {
		return
	}
	c.At, c.Progress, c.Done, c.Updated = s.At, s.progress(), s.Done, s.Updated
	if s.Done {
		c.At = 0
	}
}

func (a *app) absCards(c *call, items []absItem) []shelfCard {
	spots, _ := a.absSpots(c, false)
	_, twins := a.absPlexBooks(c.u)
	out := make([]shelfCard, 0, len(items))
	for _, it := range items {
		k := it.card()
		s, ok := spots[it.ID]
		k.place(s, ok)
		k.Plex = absTwin(twins, k)
		out = append(out, k)
	}
	return out
}

// ---- pages ----

func (a *app) absStatus(c *call) (any, error) {
	st := a.absStateFor(c)
	out := map[string]any{"connected": st.Connected, "savesPlace": st.SavesPlace, "libraries": []any{}}
	if !st.Connected {
		return out, nil
	}
	var l struct {
		Libraries []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			MediaType string `json:"mediaType"`
		} `json:"libraries"`
	}
	if err := a.absGet(c, "/libraries", nil, &l); err != nil {
		out["problem"] = err.Error()
		return out, nil
	}
	libs := []map[string]string{}
	for _, x := range l.Libraries {
		libs = append(libs, map[string]string{"id": x.ID, "name": x.Name, "kind": x.MediaType})
	}
	out["libraries"] = libs
	return out, nil
}

var absSorts = map[string][2]string{
	"title":  {"media.metadata.title", "0"},
	"author": {"media.metadata.authorNameLF", "0"},
	"added":  {"addedAt", "1"},
	"year":   {"media.metadata.publishedYear", "1"},
	"length": {"media.duration", "1"},
}

const absPageSize = 60

func (a *app) absLibrary(c *call) (any, error) {
	id, err := absID(c.r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	in := c.r.URL.Query()
	if q := strings.TrimSpace(in.Get("q")); q != "" {
		var res struct {
			Book    []struct{ LibraryItem absItem } `json:"book"`
			Podcast []struct{ LibraryItem absItem } `json:"podcast"`
			Series  []struct {
				Series absNamed  `json:"series"`
				Books  []absItem `json:"books"`
			} `json:"series"`
		}
		if err := a.absGet(c, "/libraries/"+id+"/search", url.Values{"q": {q}, "limit": {"40"}}, &res); err != nil {
			return nil, err
		}
		var items []absItem
		for _, b := range res.Book {
			items = append(items, b.LibraryItem)
		}
		for _, b := range res.Podcast {
			items = append(items, b.LibraryItem)
		}
		series := []map[string]any{}
		for _, s := range res.Series {
			first := ""
			if len(s.Books) > 0 {
				first = s.Books[0].ID
			}
			series = append(series, map[string]any{"id": s.Series.ID, "name": s.Series.Name, "count": len(s.Books), "cover": first})
		}
		return map[string]any{"items": a.absCards(c, items), "series": series, "total": len(items), "page": 0, "pages": 1}, nil
	}
	sortBy, ok := absSorts[in.Get("sort")]
	if !ok {
		sortBy = absSorts["title"]
	}
	page, _ := strconv.Atoi(in.Get("page"))
	page = max(page, 0)
	q := url.Values{"limit": {strconv.Itoa(absPageSize)}, "page": {strconv.Itoa(page)}, "sort": {sortBy[0]}, "desc": {sortBy[1]}, "minified": {"1"}}
	switch in.Get("show") {
	case "started":
		q.Set("filter", "progress."+absB64("in-progress"))
	case "finished":
		q.Set("filter", "progress."+absB64("finished"))
	case "new":
		q.Set("filter", "progress."+absB64("not-started"))
	}
	var res struct {
		Results []absItem `json:"results"`
		Total   int       `json:"total"`
	}
	if err := a.absGet(c, "/libraries/"+id+"/items", q, &res); err != nil {
		return nil, err
	}
	pages := (res.Total + absPageSize - 1) / absPageSize
	out := map[string]any{"items": a.absCards(c, res.Results), "total": res.Total, "page": page, "pages": pages}
	if in.Get("show") == "" && page >= pages-1 && (len(res.Results) == 0 || res.Results[0].MediaType != "podcast") && in.Get("plex") == "1" {
		out["plexOnly"] = a.absPlexOnly(c, id)
	}
	return out, nil
}

func absB64(v string) string { return base64.StdEncoding.EncodeToString([]byte(v)) }

func (a *app) absSeriesList(c *call) (any, error) {
	id, err := absID(c.r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	page, _ := strconv.Atoi(c.r.URL.Query().Get("page"))
	page = max(page, 0)
	var res struct {
		Results []struct {
			ID    string    `json:"id"`
			Name  string    `json:"name"`
			Books []absItem `json:"books"`
		} `json:"results"`
		Total int `json:"total"`
	}
	q := url.Values{"limit": {strconv.Itoa(absPageSize)}, "page": {strconv.Itoa(page)}, "sort": {"name"}, "minified": {"1"}}
	if err := a.absGet(c, "/libraries/"+id+"/series", q, &res); err != nil {
		return nil, err
	}
	series := []map[string]any{}
	for _, s := range res.Results {
		first := ""
		if len(s.Books) > 0 {
			first = s.Books[0].ID
		}
		series = append(series, map[string]any{"id": s.ID, "name": s.Name, "count": len(s.Books), "cover": first})
	}
	return map[string]any{"series": series, "total": res.Total, "page": page, "pages": (res.Total + absPageSize - 1) / absPageSize}, nil
}

func (a *app) absSeries(c *call) (any, error) {
	lib, err := absID(c.r.PathValue("lib"))
	if err != nil {
		return nil, err
	}
	id, err := absID(c.r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	var res struct {
		Results []absItem `json:"results"`
	}
	q := url.Values{"limit": {"200"}, "filter": {"series." + absB64(id)}, "sort": {"sequence"}, "minified": {"1"}}
	if err := a.absGet(c, "/libraries/"+lib+"/items", q, &res); err != nil {
		return nil, err
	}
	name := ""
	var s absNamed
	if a.absGet(c, "/series/"+id, nil, &s) == nil {
		name = s.Name
	}
	cards := a.absCards(c, res.Results)
	for i, it := range res.Results {
		if one := it.Media.Metadata.series(); len(one) == 1 && one[0].Sequence != "" {
			cards[i].Series = "Book " + one[0].Sequence
		}
	}
	return map[string]any{"name": name, "library": lib, "items": cards}, nil
}

// absContinue is what this person is part-way through, newest first.
func (a *app) absContinue(c *call) (any, error) {
	if !a.absStateFor(c).Connected {
		return map[string]any{"items": []shelfCard{}}, nil
	}
	spots, _ := a.absSpots(c, false)
	type one struct {
		key string
		s   absSpot
	}
	var going []one
	for k, s := range spots {
		if !s.Done && s.At > 30 {
			going = append(going, one{k, s})
		}
	}
	sort.Slice(going, func(i, j int) bool { return going[i].s.Updated > going[j].s.Updated })
	if len(going) > 12 {
		going = going[:12]
	}
	out := make([]shelfCard, len(going))
	var wg sync.WaitGroup
	for i, g := range going {
		wg.Add(1)
		go func() {
			defer wg.Done()
			item, ep, _ := strings.Cut(g.key, "/")
			if absIDRe.MatchString(item) {
				var it absItem
				if a.absGet(c, "/items/"+item, url.Values{"expanded": {"1"}}, &it) == nil && it.ID != "" {
					k := it.card()
					k.place(g.s, true)
					if ep != "" {
						k.Episode = ep
						for _, e := range it.Media.Episodes {
							if e.ID == ep {
								k.EpTitle = e.Title
							}
						}
					}
					out[i] = k
				}
			}
		}()
	}
	wg.Wait()
	items := []shelfCard{}
	for _, k := range out {
		if k.ID != "" {
			items = append(items, k)
		}
	}
	return map[string]any{"items": items}, nil
}

var absInoRe = regexp.MustCompile(`/file/([A-Za-z0-9_-]{1,64})$`)

func (a *app) absItemPage(c *call) (any, error) {
	id, err := absID(c.r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	var it absItem
	if err := a.absGet(c, "/items/"+id, url.Values{"expanded": {"1"}}, &it); err != nil {
		return nil, err
	}
	spots, marks := a.absSpots(c, true)
	p := shelfPage{shelfCard: it.card(), Library: it.LibraryID, Description: absPlain(it.Media.Metadata.Description), Publisher: it.Media.Metadata.Publisher,
		Genres: it.Media.Metadata.Genres, InSeries: it.Media.Metadata.series(), Chapters: it.Media.Chapters, Bookmarks: marks[id], SavesPlace: a.absStateFor(c).SavesPlace}
	bed := map[string]any{}
	a.bedInfo(c.u, bed)
	p.BedtimeIn = bed["bedtimeIn"]
	s, ok := spots[id]
	p.place(s, ok)
	_, twins := a.absPlexBooks(c.u)
	p.Plex = absTwin(twins, p.shelfCard)
	byIndex := map[int]string{}
	for _, f := range it.Media.AudioFiles {
		byIndex[f.Index] = f.Ino
	}
	for _, t := range it.Media.Tracks {
		ino := byIndex[t.Index]
		if m := absInoRe.FindStringSubmatch(t.ContentURL); m != nil {
			ino = m[1]
		}
		if ino != "" {
			p.Tracks = append(p.Tracks, shelfTrack{Ino: ino, Start: t.StartOffset, Duration: t.Duration})
		}
	}
	for _, e := range it.Media.Episodes {
		ep := shelfEpisode{ID: e.ID, Title: e.Title, Description: absPlain(e.Description), Published: int64(e.PublishedAt / 1000), Ino: e.AudioFile.Ino, Duration: max(e.Duration, e.AudioFile.Duration)}
		if e.AudioTrack != nil {
			ep.Duration = max(ep.Duration, e.AudioTrack.Duration)
			if m := absInoRe.FindStringSubmatch(e.AudioTrack.ContentURL); m != nil {
				ep.Ino = m[1]
			}
		}
		switch {
		case e.Season != "" && e.Episode != "":
			ep.Number = "S" + e.Season + " E" + e.Episode
		case e.Episode != "":
			ep.Number = "Episode " + e.Episode
		}
		if s, ok := spots[absKey(id, e.ID)]; ok {
			ep.At, ep.Progress, ep.Done = s.At, s.progress(), s.Done
			if s.Done {
				ep.At = 0
			}
		}
		if ep.Ino != "" {
			p.Parts = append(p.Parts, ep)
		}
	}
	sort.SliceStable(p.Parts, func(i, j int) bool { return p.Parts[i].Published > p.Parts[j].Published })
	return p, nil
}

// ---- covers and sound, passed straight through ----

var absStream = &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 30 * time.Second, MaxIdleConnsPerHost: 4, IdleConnTimeout: time.Minute}}

func (a *app) absPipe(c *call, path string, q url.Values, cache string) (any, error) {
	b := a.btkFor(c.u)
	if b.URL == "" {
		return nil, httpErr{409, "BackTrackarr isn't connected."}
	}
	var resp *http.Response
	var err error
	for _, base := range b.bases() {
		u := base + absBase + path
		if len(q) > 0 {
			u += "?" + q.Encode()
		}
		var req *http.Request
		if req, err = http.NewRequestWithContext(c.r.Context(), "GET", u, nil); err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+b.Key)
		req.Header.Set("X-Frontarr-Person", b.As)
		for _, h := range []string{"Range", "If-Range", "If-None-Match", "If-Modified-Since"} {
			if v := c.r.Header.Get(h); v != "" {
				req.Header.Set(h, v)
			}
		}
		if resp, err = absStream.Do(req); err == nil {
			b.worked(base)
			break
		}
		if c.r.Context().Err() != nil {
			return nil, nil
		}
	}
	if err != nil {
		return nil, httpErr{502, "BackTrackarr isn't answering."}
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		code := 502
		if resp.StatusCode == 403 || resp.StatusCode == 404 || resp.StatusCode == 416 {
			code = resp.StatusCode
		}
		return nil, httpErr{code, "Audiobookshelf didn't give that."}
	}
	w := c.w.Header()
	for _, h := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
		if v := resp.Header.Get(h); v != "" {
			w.Set(h, v)
		}
	}
	if strings.Contains(resp.Header.Get("Content-Type"), "html") { // never a page from another app as ours
		w.Set("Content-Type", "application/octet-stream")
	}
	w.Set("X-Content-Type-Options", "nosniff")
	w.Set("Cache-Control", cache)
	c.w.WriteHeader(resp.StatusCode)
	io.Copy(c.w, resp.Body)
	return nil, nil
}

func (a *app) absCover(c *call) (any, error) { return a.absCoverOf(c, c.r.PathValue("id")) }

func (a *app) absCoverOf(c *call, id string) (any, error) {
	id, err := absID(id)
	if err != nil {
		return nil, err
	}
	w := c.r.URL.Query().Get("w")
	if n, _ := strconv.Atoi(w); n < 40 || n > 1200 {
		w = "400"
	}
	return a.absPipe(c, "/items/"+id+"/cover", url.Values{"width": {w}, "format": {"webp"}}, "private, max-age=86400")
}

func (a *app) absAudio(c *call) (any, error) {
	id, err := absID(c.r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	ino, err := absID(c.r.PathValue("ino"))
	if err != nil {
		return nil, err
	}
	if err := a.awake(c.u); err != nil { // bedtime stops this too
		return nil, err
	}
	return a.absPipe(c, "/items/"+id+"/file/"+ino, nil, "private, max-age=3600")
}

// ---- keeping the place ----

type absPlaceIn struct {
	Item     string  `json:"item"`
	Episode  string  `json:"episode"`
	Session  string  `json:"session"`  // Audiobookshelf's listening session, once one is open
	State    string  `json:"state"`    // playing, paused, stopped, finished or unfinished
	Time     float64 `json:"time"`     // seconds in
	Duration float64 `json:"duration"` // seconds
	Listened float64 `json:"listened"` // seconds heard since the last report
	Device   string  `json:"device"`
}

func (a *app) absPlace(c *call) (any, error) {
	var in absPlaceIn
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if _, err := absID(in.Item); err != nil {
		return nil, err
	}
	if in.Episode != "" {
		if _, err := absID(in.Episode); err != nil {
			return nil, err
		}
	}
	if in.Session != "" && !absIDRe.MatchString(in.Session) {
		in.Session = ""
	}
	if in.Time < 0 || in.Duration < 0 || in.Time != in.Time || in.Duration != in.Duration {
		return nil, bad("That isn't a place in the book.")
	}
	in.Listened = min(max(in.Listened, 0), 120)
	done := in.State == "finished" || (in.Duration > 0 && in.Time >= in.Duration-5 && in.State != "unfinished")
	if !a.absStateFor(c).SavesPlace {
		return a.absPlaceLocal(c.u.ID, in, done)
	}
	ctx, b := c.r.Context(), a.btkFor(c.u)
	defer func() { absMine.Lock(); absMine.m = nil; absMine.Unlock() }()
	path := "/" + in.Item
	if in.Episode != "" {
		path += "/" + in.Episode
	}
	var ignore json.RawMessage
	if in.State == "finished" || in.State == "unfinished" {
		set := map[string]any{"isFinished": in.State == "finished"}
		if in.State == "unfinished" {
			set["currentTime"], set["progress"] = 0, 0
		}
		return map[string]any{"session": ""}, b.send(ctx, "PATCH", absBase+"/me/progress"+path, nil, set, &ignore)
	}
	if in.Session == "" && in.State == "playing" {
		var s struct {
			ID string `json:"id"`
		}
		open := map[string]any{"deviceInfo": map[string]string{"clientName": "Frontarr", "deviceId": "frontarr-" + strconv.FormatInt(c.u.ID, 10), "deviceName": absDevice(in.Device)},
			"forceDirectPlay": true, "mediaPlayer": "frontarr", "supportedMimeTypes": []string{"audio/mpeg", "audio/mp4", "audio/aac", "audio/flac", "audio/ogg", "audio/webm"}}
		if b.send(ctx, "POST", absBase+"/items"+path+"/play", nil, open, &s) == nil && absIDRe.MatchString(s.ID) {
			in.Session = s.ID
		}
	}
	sync := map[string]any{"currentTime": in.Time, "timeListened": in.Listened, "duration": in.Duration}
	if in.Session != "" {
		do := "/sync"
		if in.State == "stopped" {
			do = "/close"
		}
		if err := b.send(ctx, "POST", absBase+"/session/"+in.Session+do, nil, sync, &ignore); err == nil {
			if in.State == "stopped" {
				in.Session = ""
			}
			return map[string]any{"session": in.Session}, nil
		}
		in.Session = "" // the session is gone: write the place itself, and open a new one next time
	}
	set := map[string]any{"currentTime": in.Time, "isFinished": done}
	if in.Duration > 0 {
		set["duration"], set["progress"] = in.Duration, min(1, in.Time/in.Duration)
	}
	if err := b.send(ctx, "PATCH", absBase+"/me/progress"+path, nil, set, &ignore); err != nil {
		return nil, err
	}
	return map[string]any{"session": ""}, nil
}

func absDevice(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 40 {
		return "Frontarr"
	}
	return "Frontarr · " + v
}

// absPlaceLocal keeps a place in Frontarr, for people whose place isn't
// Audiobookshelf's own.
func (a *app) absPlaceLocal(who int64, in absPlaceIn, done bool) (any, error) {
	absLocal.Lock()
	defer absLocal.Unlock()
	all := map[string]absSpot{}
	json.Unmarshal([]byte(a.st.kv(absLocalKey(who))), &all)
	k := absKey(in.Item, in.Episode)
	if in.State == "unfinished" {
		delete(all, k)
	} else {
		all[k] = absSpot{At: in.Time, Dur: in.Duration, Done: done, Updated: time.Now().Unix()}
	}
	j, _ := json.Marshal(all)
	return map[string]any{"session": ""}, a.st.setKV(absLocalKey(who), string(j))
}
