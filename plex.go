package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const version = "0.1.0"

var (
	errUnauthorized = errors.New("Plex refused the sign-in")
	errNotFound     = errors.New("not found on Plex")
)

// num reads numbers that Plex sends as a number, text or true/false.
type num float64

func (n *num) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	switch s {
	case "", "null", "false":
		*n = 0
		return nil
	case "true":
		*n = 1
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		f = 0
	}
	*n = num(f)
	return nil
}

type tag struct {
	ID  num    `json:"id"`
	Tag string `json:"tag"`
}

type stream struct {
	ID       num    `json:"id"`
	Type     num    `json:"streamType"` // 1 video, 2 audio, 3 subtitles
	Codec    string `json:"codec"`
	Title    string `json:"extendedDisplayTitle"`
	Display  string `json:"displayTitle"`
	Selected bool   `json:"selected"`
	Language string `json:"language"`
	ColorTrc string `json:"colorTrc"`
	Layout   string `json:"audioChannelLayout"`
	Profile  string `json:"profile"`
	HDR10P   bool   `json:"HDR10PlusPresent"`
	Forced   bool   `json:"forced"`
	DOVI     bool   `json:"DOVIPresent"`
	Key      string `json:"key"` // a file Plex hands over as it is: subtitles next to the film, lyrics
	// Loudness, when Plex has analysed the music.
	Gain      num `json:"gain"`
	AlbumGain num `json:"albumGain"`
	Peak      num `json:"peak"`
	Loudness  num `json:"loudness"`
}

type part struct {
	ID        num      `json:"id"`
	Key       string   `json:"key"`
	Size      num      `json:"size"`
	Container string   `json:"container"`
	File      string   `json:"file"`
	Indexes   string   `json:"indexes"` // "sd" when Plex has pictures for scrubbing
	Stream    []stream `json:"Stream"`
}

type media struct {
	Resolution string `json:"videoResolution"`
	VideoCodec string `json:"videoCodec"`
	AudioCodec string `json:"audioCodec"`
	Container  string `json:"container"`
	Bitrate    num    `json:"bitrate"`
	ID         num    `json:"id"`
	Channels   num    `json:"audioChannels"`
	Height     num    `json:"height"`
	Width      num    `json:"width"`
	FrameRate  string `json:"videoFrameRate"`
	Part       []part `json:"Part"`
}

// plexItem is one movie, show, season, episode, playlist or collection.
// encoding/json ignores case, so "Rating" (a list) needs its own field or it
// would be read into "rating" (a number).
type plexItem struct {
	Key           string          `json:"key"`
	ParentTitle   string          `json:"parentTitle"`
	ParentThumb   string          `json:"parentThumb"`
	RatingKey     string          `json:"ratingKey"`
	GUID          string          `json:"guid"`
	Type          string          `json:"type"`
	Title         string          `json:"title"`
	TitleSort     string          `json:"titleSort"`
	Summary       string          `json:"summary"`
	Tagline       string          `json:"tagline"`
	Studio        string          `json:"studio"`
	ContentRating string          `json:"contentRating"`
	Released      string          `json:"originallyAvailableAt"`
	Thumb         string          `json:"thumb"`
	Art           string          `json:"art"`
	Year          num             `json:"year"`
	Rating        num             `json:"rating"`
	Ratings       json.RawMessage `json:"Rating"`
	Audience      num             `json:"audienceRating"`
	UserRating    num             `json:"userRating"`
	Duration      num             `json:"duration"`
	AddedAt       num             `json:"addedAt"`
	UpdatedAt     num             `json:"updatedAt"`
	LastViewedAt  num             `json:"lastViewedAt"`
	ViewCount     num             `json:"viewCount"`
	ViewOffset    num             `json:"viewOffset"`
	LeafCount     num             `json:"leafCount"`
	ViewedLeaves  num             `json:"viewedLeafCount"`
	ParentKey     string          `json:"parentRatingKey"`
	ShowKey       string          `json:"grandparentRatingKey"`
	ShowTitle     string          `json:"grandparentTitle"`
	ShowThumb     string          `json:"grandparentThumb"`
	Season        num             `json:"parentIndex"`
	Index         num             `json:"index"`
	SectionID     num             `json:"librarySectionID"`
	Smart         num             `json:"smart"`
	Content       string          `json:"content"`
	PlaylistType  string          `json:"playlistType"`
	HistoryKey    string          `json:"historyKey"`
	ViewedAt      num             `json:"viewedAt"`
	AccountID     num             `json:"accountID"`
	Genre         []tag           `json:"Genre"`
	Role          []tag           `json:"Role"`
	Director      []tag           `json:"Director"`
	Writer        []tag           `json:"Writer"`
	Producer      []tag           `json:"Producer"`
	Country       []tag           `json:"Country"`
	Label         []tag           `json:"Label"`
	Media         []media         `json:"Media"`
	Original      string          `json:"originalTitle"`
	Edition       string          `json:"editionTitle"`
	Age           num             `json:"contentRatingAge"`
	Skips         num             `json:"skipCount"`
	LastRatedAt   num             `json:"lastRatedAt"`
	Popularity    num             `json:"ratingCount"`
	DeletedAt     num             `json:"deletedAt"`
	RowID         num             `json:"playlistItemID"`
	Mood          []tag           `json:"Mood"`
	Style         []tag           `json:"Style"`
	Format        []tag           `json:"Format"`
	Subformat     []tag           `json:"Subformat"`
	Guids         []struct {
		ID string `json:"id"`
	} `json:"Guid"`
}

type section struct {
	Agent string `json:"agent"`
	Key   string `json:"key"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

type container struct {
	MachineID string     `json:"machineIdentifier"`
	TotalSize num        `json:"totalSize"`
	Size      num        `json:"size"`
	Metadata  []plexItem `json:"Metadata"`
	Directory []section  `json:"Directory"`
}

// plexClient talks to one Plex address with one person's token. The token only
// ever travels in a header, so it can't end up in a logged address.
type plexClient struct {
	base, token, clientID string
	device                string // which app or browser is playing, for Plex's player name
	http                  *http.Client
	mark, name            string // set for a shared server
	lost                  func() // told when there is no answer
}

var plexHTTP = &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("too many redirects")
	}
	if r.URL.Host != via[0].URL.Host || r.URL.Scheme != via[0].URL.Scheme {
		r.Header.Del("X-Plex-Token") // it's for that server only
	}
	return nil
}}

func newPlex(base, token, clientID string) *plexClient {
	return &plexClient{base: strings.TrimRight(base, "/"), token: token, clientID: clientID, http: plexHTTP}
}

func (p *plexClient) headers(h http.Header) {
	h.Set("X-Plex-Client-Identifier", p.clientID)
	h.Set("X-Plex-Product", "Frontarr")
	h.Set("X-Plex-Version", version)
	name := "Frontarr"
	if p.device != "" {
		name += " · " + p.device
	}
	h.Set("X-Plex-Device-Name", name)
	if p.token != "" {
		h.Set("X-Plex-Token", p.token)
	}
}

// plexAway is an error of a Plex that is off, busy or out of reach, not a no:
// the same request may work later.
type plexAway struct{ error }

func (e plexAway) Unwrap() error { return e.error }

// plexNo is Plex saying no to a request, with its own reason if it gave one.
type plexNo struct {
	code int
	why  string
}

func (e plexNo) Error() string {
	if e.why == "" {
		return fmt.Sprintf("Plex answered HTTP %d", e.code)
	}
	return fmt.Sprintf("Plex answered HTTP %d: %s", e.code, e.why)
}

func refusal(resp *http.Response) error {
	var b struct {
		Error struct {
			Message string `json:"message"`
		} `json:"Error"`
	}
	json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&b) // Plex's online services say why; a server mostly doesn't
	why := []rune(strings.Join(strings.Fields(b.Error.Message), " "))
	return plexNo{resp.StatusCode, string(why[:min(len(why), 200)])}
}

func (p *plexClient) call(ctx context.Context, method, path string, q url.Values, out any) error {
	path, q = p.strip(path), p.stripValues(q)
	u := p.base + path
	if len(q) > 0 {
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		u += sep + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return err
	}
	p.headers(req.Header)
	req.Header.Set("Accept", "application/json")
	resp, err := p.http.Do(req)
	if p.lost != nil && (err != nil && !errors.Is(err, context.Canceled) || err == nil && resp.StatusCode >= 502) {
		p.lost()
	}
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return plexAway{fmt.Errorf("couldn't reach Plex: %w", err)}
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 401 || resp.StatusCode == 403:
		return errUnauthorized
	case resp.StatusCode == 404:
		return errNotFound
	case resp.StatusCode >= 500 || resp.StatusCode == 408 || resp.StatusCode == 429:
		return plexAway{fmt.Errorf("Plex answered HTTP %d", resp.StatusCode)}
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return refusal(resp)
	}
	if out == nil {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(out); err != nil {
		return plexAway{fmt.Errorf("couldn't read Plex's answer: %w", err)}
	}
	return nil
}

func (p *plexClient) get(ctx context.Context, path string, q url.Values) (*container, error) {
	var r struct {
		MediaContainer container `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", path, q, &r); err != nil {
		return nil, err
	}
	for i := range r.MediaContainer.Metadata {
		p.addMark(&r.MediaContainer.Metadata[i])
	}
	return &r.MediaContainer, nil
}

// all reads every page of a list. fn returns false to stop early.
func (p *plexClient) all(ctx context.Context, path string, q url.Values, fn func([]plexItem, int) (bool, error)) error {
	const size = 200
	for start := 0; ; start += size {
		pq := url.Values{}
		for k, v := range q {
			pq[k] = v
		}
		pq.Set("X-Plex-Container-Start", strconv.Itoa(start))
		pq.Set("X-Plex-Container-Size", strconv.Itoa(size))
		mc, err := p.get(ctx, path, pq)
		if err != nil {
			return err
		}
		more, err := fn(mc.Metadata, int(mc.TotalSize))
		if err != nil {
			return err
		}
		if !more || len(mc.Metadata) < size || (mc.TotalSize > 0 && start+len(mc.Metadata) >= int(mc.TotalSize)) {
			return nil
		}
	}
}

func (p *plexClient) item(ctx context.Context, key string) (*plexItem, error) {
	mc, err := p.get(ctx, "/library/metadata/"+url.PathEscape(key), url.Values{"includeGuids": {"1"}})
	if err != nil {
		return nil, err
	}
	if len(mc.Metadata) == 0 {
		return nil, errNotFound
	}
	return &mc.Metadata[0], nil
}

// ---- plex.tv: signing in and finding the server ----

var (
	plexTV       = "https://plex.tv"
	plexDiscover = "https://discover.provider.plex.tv"
)

type pin struct {
	ID    int64  `json:"id"`
	Code  string `json:"code"`
	Token string `json:"authToken"`
}

type account struct {
	ID    num    `json:"id"`
	Name  string `json:"title"`
	Thumb string `json:"thumb"`
}

type server struct {
	Name        string `json:"name"`
	MachineID   string `json:"clientIdentifier"`
	Provides    string `json:"provides"`
	Owned       bool   `json:"owned"`
	AccessToken string `json:"accessToken"`
	Connections []struct {
		Address string `json:"address"`
		Port    int    `json:"port"`
		URI     string `json:"uri"`
		Local   bool   `json:"local"`
		Relay   bool   `json:"relay"`
	} `json:"connections"`
}

func servers(ctx context.Context, clientID, token string) ([]server, error) {
	var all, out []server
	err := newPlex(plexTV, token, clientID).call(ctx, "GET", "/api/v2/resources", url.Values{"includeHttps": {"1"}}, &all)
	for _, s := range all {
		if strings.Contains(s.Provides, "server") {
			if s.AccessToken == "" {
				s.AccessToken = token
			}
			out = append(out, s)
		}
	}
	return out, err
}

// reach finds an address that works, local ones first, never Plex's relay.
// The server must answer with the right machine id before it is trusted.
func (s server) reach(ctx context.Context, clientID string) (string, bool) {
	var local, remote []string
	for _, c := range s.Connections {
		switch {
		case c.Relay:
		case c.Local:
			local = append(local, c.URI)
			if c.Address != "" && c.Port > 0 {
				local = append(local, fmt.Sprintf("http://%s:%d", c.Address, c.Port))
			}
		default:
			remote = append(remote, c.URI)
		}
	}
	for _, u := range append(local, remote...) {
		if u == "" {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		// No token yet: /identity answers without one.
		mc, err := newPlex(u, "", clientID).get(cctx, "/identity", nil)
		cancel()
		if err == nil && mc.MachineID == s.MachineID {
			return strings.TrimRight(u, "/"), true
		}
	}
	return "", false
}
