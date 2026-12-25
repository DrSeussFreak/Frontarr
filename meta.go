package main

// Match Plex: the owner changes a title's words and pictures, or fixes a
// wrong match, the way Plex's own "Edit" and "Fix match" do.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (a *app) metaRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/meta/{key}", a.api(true, ownerOnly(a.metaInfo)))
	m.HandleFunc("POST /api/meta/{key}", a.api(true, ownerOnly(a.metaEdit)))
	m.HandleFunc("GET /api/meta/{key}/pictures", a.api(true, ownerOnly(a.metaPictures)))
	m.HandleFunc("POST /api/meta/{key}/pictures", a.api(true, ownerOnly(a.metaPick)))
	m.HandleFunc("POST /api/meta/{key}/upload", a.api(true, ownerOnly(a.metaUpload)))
	m.HandleFunc("GET /api/meta/{key}/matches", a.api(true, ownerOnly(a.metaMatches)))
	m.HandleFunc("POST /api/meta/{key}/match", a.api(true, ownerOnly(a.metaMatch)))
	m.HandleFunc("POST /api/meta/{key}/unmatch", a.api(true, ownerOnly(a.metaUnmatch)))
	m.HandleFunc("POST /api/meta/{key}/tags", a.api(true, ownerOnly(a.metaTags)))
	m.HandleFunc("POST /api/meta/{key}/link", a.api(true, ownerOnly(a.metaLink)))
	m.HandleFunc("POST /api/meta/{key}/analyze", a.api(true, ownerOnly(a.metaAnalyze)))
	m.HandleFunc("POST /api/meta/{key}/deletefile", a.api(true, ownerOnly(a.metaDeleteFile)))
	m.HandleFunc("POST /api/meta/batch", a.api(true, ownerOnly(a.metaBatch)))
}

// Plex's numbers for each kind of title, used when editing.
var metaTypes = map[string]string{"movie": "1", "show": "2", "season": "3", "episode": "4", "artist": "8", "album": "9", "track": "10"}

type metaField struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Value  string `json:"value"`
	Locked bool   `json:"locked"`
	Long   bool   `json:"long,omitempty"`
}

var metaLabels = map[string]string{"title": "Title", "titleSort": "Sort title", "originalTitle": "Original title", "summary": "Description",
	"year": "Year", "tagline": "Tagline", "contentRating": "Content rating", "studio": "Studio", "originallyAvailableAt": "Release date"}

// What can be edited for each kind. Plex works out a show's year from its
// first air date, so a show has no year to set.
var metaFieldsOf = map[string][]string{
	"movie":   {"title", "titleSort", "originalTitle", "summary", "year", "originallyAvailableAt", "tagline", "contentRating", "studio"},
	"show":    {"title", "titleSort", "originalTitle", "summary", "originallyAvailableAt", "tagline", "contentRating", "studio"},
	"season":  {"title", "summary"},
	"episode": {"title", "titleSort", "summary", "originallyAvailableAt", "contentRating"},
	"artist":  {"title", "titleSort", "summary"},
	"album":   {"title", "titleSort", "summary", "year", "originallyAvailableAt", "studio"},
	"track":   {"title", "titleSort", "originalTitle"},
}

// Titles Plex can match again with its agents.
var matchable = []string{"movie", "show", "artist", "album"}

type metaRecord struct {
	Type      string `json:"type"`
	SectionID num    `json:"librarySectionID"`
	Title     string `json:"title"`
	Year      num    `json:"year"`
	GUID      string `json:"guid"`
	Guids     []struct {
		ID string `json:"id"`
	} `json:"Guid"` // its own field, or "Guid" would be read into "guid"
	Field []struct {
		Name   string `json:"name"`
		Locked bool   `json:"locked"`
	} `json:"Field"`
	raw map[string]json.RawMessage
}

// ownTitle reads a title on the owner's own server, fresh from Plex.
func (a *app) ownTitle(c *call) (*plexClient, string, *metaRecord, error) {
	return a.ownTitleKey(c, c.r.PathValue("key"))
}

func (a *app) ownTitleKey(c *call, key string) (*plexClient, string, *metaRecord, error) {
	if !ownKeyRE.MatchString(key) {
		if keyRE.MatchString(key) {
			return nil, "", nil, bad("That title is on somebody else's server, so it can't be changed here.")
		}
		return nil, "", nil, errNotFound
	}
	p := a.plex(c.u)
	var r struct {
		MediaContainer struct {
			Metadata []json.RawMessage `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	if err := p.call(c.r.Context(), "GET", "/library/metadata/"+key, nil, &r); err != nil {
		return nil, "", nil, err
	}
	if len(r.MediaContainer.Metadata) == 0 {
		return nil, "", nil, errNotFound
	}
	var rec metaRecord
	if err := json.Unmarshal(r.MediaContainer.Metadata[0], &rec); err != nil {
		return nil, "", nil, err
	}
	json.Unmarshal(r.MediaContainer.Metadata[0], &rec.raw)
	if metaTypes[rec.Type] == "" {
		return nil, "", nil, bad("This kind of title can't be changed here.")
	}
	return p, key, &rec, nil
}

func (r *metaRecord) locked(id string) bool {
	for _, f := range r.Field {
		if f.Name == id {
			return f.Locked
		}
	}
	return false
}

func (r *metaRecord) value(id string) string {
	raw, ok := r.raw[id]
	if !ok {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil && n != "0" {
		return n.String()
	}
	return ""
}

func (a *app) metaInfo(c *call) (any, error) {
	_, key, rec, err := a.ownTitle(c)
	if err != nil {
		return nil, err
	}
	fields := []metaField{}
	for _, id := range metaFieldsOf[rec.Type] {
		l := metaLabels[id]
		switch {
		case id == "studio" && rec.Type == "show":
			l = "Network"
		case id == "studio" && rec.Type == "album":
			l = "Record label"
		case id == "originallyAvailableAt" && rec.Type == "show":
			l = "First aired"
		case id == "originallyAvailableAt" && rec.Type == "episode":
			l = "Aired"
		case id == "originalTitle" && rec.Type == "track":
			l = "Track artist"
		}
		fields = append(fields, metaField{ID: id, Label: l, Value: rec.value(id), Locked: rec.locked(id), Long: id == "summary"})
	}
	return map[string]any{"key": key, "type": rec.Type, "title": rec.Title, "year": int(rec.Year), "fields": fields, "tags": rec.tagLists(),
		"canMatch": slices.Contains(matchable, rec.Type), "matched": rec.GUID != "" && !strings.HasPrefix(rec.GUID, "local://"),
		"art": rec.Type != "episode" && rec.Type != "track", "pictures": pictureKindsOf(rec.Type), "files": rec.files(), "section": int(rec.SectionID)}, nil
}

// metaEdit saves changed words, locking each so Plex keeps them, or unlocks
// one so Plex may fill it in again.
func (a *app) metaEdit(c *call) (any, error) {
	var in struct {
		Values map[string]string
		Unlock string
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	p, key, rec, err := a.ownTitle(c)
	if err != nil {
		return nil, err
	}
	allowed := metaFieldsOf[rec.Type]
	q := url.Values{"type": {metaTypes[rec.Type]}, "id": {key}}
	for id, v := range in.Values {
		if !slices.Contains(allowed, id) {
			return nil, bad("That can't be changed for this title.")
		}
		v = strings.TrimSpace(v)
		if id == "title" && v == "" {
			return nil, bad("Give it a title.")
		}
		if max := map[bool]int{true: 20000, false: 1000}[id == "summary"]; len(v) > max {
			return nil, bad(metaLabels[id] + " is too long.")
		}
		if err := checkField(id, v); err != nil {
			return nil, err
		}
		q.Set(id+".value", v)
		q.Set(id+".locked", "1")
	}
	if in.Unlock != "" {
		if !slices.Contains(allowed, in.Unlock) {
			return nil, bad("That can't be changed for this title.")
		}
		if _, set := in.Values[in.Unlock]; !set {
			q.Set(in.Unlock+".locked", "0")
		}
	}
	if len(q) == 2 {
		return nil, bad("Nothing was changed.")
	}
	if err := p.call(c.r.Context(), "PUT", "/library/sections/"+strconv.Itoa(int(rec.SectionID))+"/all", q, nil); err != nil {
		return nil, err
	}
	a.recopyNow(c.r.Context(), p, key)
	return map[string]bool{"ok": true}, nil
}

// ---- posters and backgrounds ----

// Plex's word for each kind of picture: posters, backgrounds and logos.
func pictureKind(c *call) (string, error) {
	switch k := c.r.FormValue("kind"); k {
	case "", "poster":
		return "poster", nil
	case "art":
		return "art", nil
	case "logo":
		return "clearLogo", nil
	}
	return "", bad("Choose poster, background or logo.")
}

// The pictures each kind of title has: an episode or a track has only its own picture.
func pictureKindsOf(t string) []string {
	switch t {
	case "movie", "show":
		return []string{"poster", "art", "logo"}
	case "episode", "track":
		return []string{"poster"}
	}
	return []string{"poster", "art"}
}

type picChoice struct {
	URL      string `json:"url"`
	Src      string `json:"src"`
	Selected bool   `json:"selected"`
	Provider string `json:"provider"`
}

// Pictures Plex offers come from its own disk or from these sites. Plex
// fetches and shrinks them, so the browser only talks to Frontarr.
var choiceFile = regexp.MustCompile(`^/library/metadata/\d+/file\?url=[A-Za-z0-9%._~-]+$`)
var choiceHosts = []string{"metadata-static.plex.tv", "provider-static.plex.tv", "image.tmdb.org", "artworks.thetvdb.com", "thetvdb.com", "www.thetvdb.com", "assets.fanart.tv", "m.media-amazon.com"}

func choiceImage(path string) bool {
	if choiceFile.MatchString(path) {
		return true
	}
	u, err := url.Parse(path)
	return err == nil && u.Scheme == "https" && u.User == nil && u.Port() == "" && slices.Contains(choiceHosts, u.Host) && len(path) < 1000 && !strings.ContainsAny(path, " \"'<>\\")
}

// choiceSrc is where the browser gets a picture to choose from: the first of
// these addresses Frontarr may show. Plex's small previews come through its own
// resizer, images.plex.tv, which names the real picture in its url value.
func choiceSrc(from ...string) string {
	for _, pic := range from {
		if u, err := url.Parse(pic); err == nil && u.Scheme == "https" && u.Host == "images.plex.tv" {
			pic = u.Query().Get("url")
		}
		// TMDB's originals are huge; this is only a preview.
		pic = strings.Replace(pic, "https://image.tmdb.org/t/p/original/", "https://image.tmdb.org/t/p/w342/", 1)
		if choiceImage(pic) {
			return "/img?k=choice&p=" + url.QueryEscape(pic)
		}
	}
	return ""
}

func (a *app) choices(ctx context.Context, p *plexClient, key, kind string) ([]picChoice, error) {
	var r struct {
		MediaContainer struct {
			Metadata []struct {
				Key       string `json:"key"`
				RatingKey string `json:"ratingKey"`
				Thumb     string `json:"thumb"`
				Selected  bool   `json:"selected"`
				Provider  string `json:"provider"`
			} `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", "/library/metadata/"+key+"/"+kind+"s", nil, &r); err != nil {
		return nil, err
	}
	out := []picChoice{}
	for _, x := range r.MediaContainer.Metadata {
		u := x.RatingKey
		if u == "" {
			u = x.Key
		}
		th := x.Thumb
		if th == "" {
			th = x.Key
		}
		prov := x.Provider
		switch {
		case prov == "" || prov == "local":
			prov = "Your files"
		case strings.Contains(prov, "upload") || strings.HasPrefix(u, "upload://"):
			prov = "Uploaded"
		default:
			prov = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(prov, "tv.plex.agents."), "com.plexapp.agents."), "tv.plex.")
		}
		if strings.HasPrefix(u, "upload://") {
			prov = "Uploaded"
		}
		out = append(out, picChoice{URL: u, Src: choiceSrc(th, x.Key, u), Selected: x.Selected, Provider: prov})
	}
	return out, nil
}

func (a *app) metaPictures(c *call) (any, error) {
	kind, err := pictureKind(c)
	if err != nil {
		return nil, err
	}
	p, key, _, err := a.ownTitle(c)
	if err != nil {
		return nil, err
	}
	return a.choices(c.r.Context(), p, key, kind)
}

// metaPick uses one of the pictures Plex offered.
func (a *app) metaPick(c *call) (any, error) {
	kind, err := pictureKind(c)
	if err != nil {
		return nil, err
	}
	var in struct{ URL string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	p, key, _, err := a.ownTitle(c)
	if err != nil {
		return nil, err
	}
	all, err := a.choices(c.r.Context(), p, key, kind)
	if err != nil {
		return nil, err
	}
	if in.URL == "" || !slices.ContainsFunc(all, func(x picChoice) bool { return x.URL == in.URL }) {
		return nil, bad("That picture isn't one of the choices any more.")
	}
	if err := p.call(c.r.Context(), "PUT", "/library/metadata/"+key+"/"+kind, url.Values{"url": {in.URL}}, nil); err != nil {
		return nil, err
	}
	a.recopyNow(c.r.Context(), p, key)
	return map[string]bool{"ok": true}, nil
}

const uploadLimit = 15 << 20

var uploadTypes = []string{"image/jpeg", "image/png", "image/webp", "image/gif"}

// metaUpload passes a picture from the browser on to Plex.
func (a *app) metaUpload(c *call) (any, error) {
	kind, err := pictureKind(c)
	if err != nil {
		return nil, err
	}
	if c.r.ContentLength > uploadLimit {
		return nil, httpErr{413, "That picture is too large. The limit is 15 MB."}
	}
	ct, _, _ := strings.Cut(c.r.Header.Get("Content-Type"), ";")
	if !slices.Contains(uploadTypes, strings.TrimSpace(strings.ToLower(ct))) {
		return nil, httpErr{415, "Choose a picture: JPEG, PNG, WebP or GIF."}
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.w, c.r.Body, uploadLimit))
	if err != nil {
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			return nil, httpErr{413, "That picture is too large. The limit is 15 MB."}
		}
		return nil, bad("The picture didn't arrive. Try again.")
	}
	if len(body) == 0 {
		return nil, bad("That file is empty.")
	}
	if !slices.Contains(uploadTypes, http.DetectContentType(body)) {
		return nil, httpErr{415, "That file isn't a picture Plex can use. Choose a JPEG, PNG, WebP or GIF."}
	}
	p, key, _, err := a.ownTitle(c)
	if err != nil {
		return nil, err
	}
	if err := p.send(c.r.Context(), "POST", "/library/metadata/"+key+"/"+kind+"s", body, http.DetectContentType(body)); err != nil {
		return nil, err
	}
	a.recopyNow(c.r.Context(), p, key)
	return map[string]bool{"ok": true}, nil
}

// send is call with a body, for uploads.
func (p *plexClient) send(ctx context.Context, method, path string, body []byte, ctype string) error {
	req, err := http.NewRequestWithContext(ctx, method, p.base+p.strip(path), bytes.NewReader(body))
	if err != nil {
		return err
	}
	p.headers(req.Header)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", ctype)
	resp, err := p.http.Do(req)
	if err != nil {
		return errors.New("couldn't reach Plex")
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == 401 || resp.StatusCode == 403:
		return errUnauthorized
	case resp.StatusCode == 404:
		return errNotFound
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return fmt.Errorf("Plex answered HTTP %d", resp.StatusCode)
	}
	return nil
}

// ---- fixing a match ----

type matchResult struct {
	GUID  string `json:"guid"`
	Name  string `json:"name"`
	Year  int    `json:"year"`
	Score int    `json:"score"`
	Src   string `json:"src"`
	Sum   string `json:"summary"`
}

func (a *app) metaMatches(c *call) (any, error) {
	p, key, rec, err := a.ownTitle(c)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(matchable, rec.Type) {
		return nil, bad("Plex can't match this kind of title.")
	}
	ctx := c.r.Context()
	// The library's agent and language, as Plex's own "Fix match" sends them.
	var secs struct {
		MediaContainer struct {
			Directory []struct{ Key, Agent, Language string } `json:"Directory"`
		} `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", "/library/sections", nil, &secs); err != nil {
		return nil, err
	}
	q := url.Values{"manual": {"1"}}
	for _, d := range secs.MediaContainer.Directory {
		if d.Key == strconv.Itoa(int(rec.SectionID)) {
			q.Set("agent", d.Agent)
			q.Set("language", d.Language)
		}
	}
	title := strings.TrimSpace(c.r.FormValue("title"))
	if title == "" {
		title = rec.Title
	}
	if len(title) > 300 {
		return nil, bad("That name is too long.")
	}
	q.Set("title", title)
	year := strings.TrimSpace(c.r.FormValue("year"))
	if year != "" {
		if n, err := strconv.Atoi(year); err != nil || n < 1800 || n > 2200 {
			return nil, bad("A year is four digits, like 1994.")
		}
	}
	q.Set("year", year)
	var r struct {
		MediaContainer struct {
			SearchResult []struct {
				GUID    string `json:"guid"`
				Name    string `json:"name"`
				Year    num    `json:"year"`
				Score   num    `json:"score"`
				Thumb   string `json:"thumb"`
				Summary string `json:"summary"`
			} `json:"SearchResult"`
		} `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", "/library/metadata/"+key+"/matches", q, &r); err != nil {
		return nil, err
	}
	out := []matchResult{}
	for _, x := range r.MediaContainer.SearchResult {
		if x.GUID == "" {
			continue
		}
		out = append(out, matchResult{GUID: x.GUID, Name: x.Name, Year: int(x.Year), Score: int(x.Score), Src: choiceSrc(x.Thumb), Sum: x.Summary})
	}
	return out, nil
}

func (a *app) metaMatch(c *call) (any, error) {
	var in struct {
		GUID, Name string
		Year       int
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.GUID == "" || len(in.GUID) > 500 || len(in.Name) > 500 {
		return nil, bad("Choose one of the results.")
	}
	p, key, rec, err := a.ownTitle(c)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(matchable, rec.Type) {
		return nil, bad("Plex can't match this kind of title.")
	}
	q := url.Values{"guid": {in.GUID}, "name": {in.Name}}
	if in.Year > 0 {
		q.Set("year", strconv.Itoa(in.Year))
	}
	if err := p.call(c.r.Context(), "PUT", "/library/metadata/"+key+"/match", q, nil); err != nil {
		return nil, err
	}
	a.recopyNow(c.r.Context(), p, key)
	go a.recopyLater(c.u, key)
	return map[string]bool{"ok": true}, nil
}

func (a *app) metaUnmatch(c *call) (any, error) {
	p, key, rec, err := a.ownTitle(c)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(matchable, rec.Type) {
		return nil, bad("Plex can't match this kind of title.")
	}
	if err := p.call(c.r.Context(), "PUT", "/library/metadata/"+key+"/unmatch", nil, nil); err != nil {
		return nil, err
	}
	a.recopyNow(c.r.Context(), p, key)
	go a.recopyLater(c.u, key)
	return map[string]bool{"ok": true}, nil
}

// ---- the local copy ----

// recopyNow reads one title from Plex again into the local copy, so the title
// page shows a change at once.
func (a *app) recopyNow(ctx context.Context, p *plexClient, key string) {
	var r struct {
		MediaContainer struct {
			Metadata []json.RawMessage `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	err := p.call(ctx, "GET", "/library/metadata/"+key, url.Values{"includeGuids": {"1"}, "includeMarkers": {"1"}, "includeChapters": {"1"}, "includeExtras": {"0"}}, &r)
	if err == nil && len(r.MediaContainer.Metadata) == 0 {
		err = errNotFound
	}
	if err == nil {
		raw := r.MediaContainer.Metadata[0]
		var it plexItem
		if err = json.Unmarshal(raw, &it); err == nil {
			p.addMark(&it)
			err = a.st.tx(func(tx *sql.Tx) error {
				var section string
				// Keep the section as the copy named it.
				if tx.QueryRow(`SELECT section FROM items WHERE key=?`, it.RatingKey).Scan(&section) != nil {
					section = p.mark + strconv.Itoa(int(it.SectionID))
				}
				if err := saveItem(tx, &it, section); err != nil {
					return err
				}
				if err := saveDetail(tx, p, raw); err != nil {
					return err
				}
				if it.Type == "show" || it.Type == "artist" {
					_, err := tx.Exec(`UPDATE items SET show_title=? WHERE show_key=? AND key<>?`, it.Title, it.RatingKey, it.RatingKey)
					return err
				}
				return nil
			})
		}
	}
	if err != nil {
		log.Printf("recopy %s: %v", key, err)
	}
}

// After a new match Plex downloads the new details for a while.
var recopyAfter = []time.Duration{4 * time.Second, 15 * time.Second, 45 * time.Second}

func (a *app) recopyLater(u *user, key string) {
	for _, d := range recopyAfter {
		time.Sleep(d)
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		a.recopyNow(ctx, a.plex(u), key)
		cancel()
	}
}
