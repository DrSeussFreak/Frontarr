package main

import (
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// The fuller player: subtitles and lyrics as text, so an app can style and
// shift them; Instant Mix; and how loud a song is, from Plex's own analysis.
// Everything here only reads from Plex.

func (a *app) playerRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/text/{key}/{id}", a.api(true, a.streamText))
	m.HandleFunc("GET /api/mix/{key}", a.api(true, a.instantMix))
}

// textCodecs are the subtitle kinds an app can draw itself.
var textCodecs = []string{"srt", "subrip", "vtt", "webvtt", "ass", "ssa"}

// textSub is a subtitle Plex can hand over as a file: one that came as its
// own file next to the film, in a kind that is only words.
func textSub(s stream) bool {
	return s.Type == 3 && s.Key != "" && slices.Contains(textCodecs, strings.ToLower(s.Codec))
}

// soundInfo is how loud a song is, as Plex measured it (when loudness
// analysis is on): the change in dB that brings it to an even level.
func soundInfo(pt part) map[string]any {
	for _, s := range pt.Stream {
		if s.Type == 2 && (s.Gain != 0 || s.Loudness != 0) {
			return map[string]any{"gain": s.Gain, "albumGain": s.AlbumGain, "peak": s.Peak, "loudness": s.Loudness}
		}
	}
	return nil
}

// lyricsOf is the song's lyrics stream, if Plex has one.
func lyricsOf(pt part) map[string]any {
	for _, s := range pt.Stream {
		if s.Type == 4 && s.Key != "" {
			return map[string]any{"id": s.ID, "codec": strings.ToLower(s.Codec), "synced": strings.ToLower(s.Codec) == "lrc"}
		}
	}
	return nil
}

// streamText hands over a subtitle or lyrics file of a title as text. Only a
// stream of that title is given out.
func (a *app) streamText(c *call) (any, error) {
	key, id := c.r.PathValue("key"), c.r.PathValue("id")
	if !keyRE.MatchString(key) || !regexpDigits(id) {
		return nil, errNotFound
	}
	p, err := a.plexFor(c.u, key)
	if err != nil {
		return nil, err
	}
	it, err := p.item(c.r.Context(), key)
	if err != nil {
		return nil, err
	}
	var found *stream
	for _, md := range it.Media {
		for _, pt := range md.Part {
			for i, s := range pt.Stream {
				if strconv.FormatInt(int64(s.ID), 10) == id && s.Key != "" && (s.Type == 3 || s.Type == 4) {
					found = &pt.Stream[i]
				}
			}
		}
	}
	if found == nil {
		return nil, errNotFound
	}
	text, err := p.text(c.r.Context(), found.Key)
	if err != nil {
		return nil, err
	}
	return map[string]any{"codec": strings.ToLower(found.Codec), "text": text}, nil
}

func regexpDigits(s string) bool {
	if s == "" || len(s) > 12 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// text reads a small file from Plex as it is (subtitles, lyrics).
func (p *plexClient) text(ctx context.Context, path string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", p.base+p.strip(path), nil)
	if err != nil {
		return "", err
	}
	p.headers(req.Header)
	resp, err := p.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("couldn't reach Plex: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return "", errNotFound
	}
	if resp.StatusCode >= 300 {
		return "", httpErr{502, "Plex couldn't hand over that file."}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return strings.ToValidUTF8(string(b), "\uFFFD"), err
}

// instantMix is a run of songs like this one (a song, album or artist).
// Plex's sonic analysis picks songs that sound alike; without it, the mix is
// this artist's songs mixed with others from the same library, at random.
func (a *app) instantMix(c *call) (any, error) {
	key := c.r.PathValue("key")
	if !keyRE.MatchString(key) {
		return nil, errNotFound
	}
	p, err := a.plexFor(c.u, key)
	if err != nil {
		return nil, err
	}
	ctx := c.r.Context()
	it, err := p.item(ctx, key)
	if err != nil {
		return nil, err
	}
	if a.sectionHidden(c.u, p.mark+strconv.Itoa(int(it.SectionID))) {
		return nil, errNotFound
	}
	if a.isBook(c.u, p.mark+strconv.Itoa(int(it.SectionID))) {
		return nil, bad("Instant Mix is for music, not audiobooks.")
	}
	seed := it
	switch it.Type {
	case "artist", "album":
		mc, err := p.get(ctx, "/library/metadata/"+url.PathEscape(key)+"/allLeaves", nil)
		if err != nil {
			return nil, err
		}
		if len(mc.Metadata) == 0 {
			return nil, bad("There are no songs here.")
		}
		seed = &mc.Metadata[rand.IntN(len(mc.Metadata))]
	case "track":
	default:
		return nil, bad("Instant Mix works from a song, album or artist.")
	}
	toCard := func(t plexItem) card {
		return card{Key: p.mark + t.RatingKey, Type: "track", Title: t.Title, Thumb: cmpOr(t.ParentThumb, t.ShowThumb), Show: t.ShowTitle, ShowKey: p.mark + t.ShowKey, Duration: int64(t.Duration)}
	}
	out, seen := []card{toCard(*seed)}, map[string]bool{seed.RatingKey: true}
	add := func(l []plexItem) {
		for _, t := range l {
			if t.Type == "track" && !seen[t.RatingKey] && len(out) < 60 {
				seen[t.RatingKey] = true
				out = append(out, toCard(t))
			}
		}
	}
	sonic := false
	if mc, err := p.get(ctx, "/library/metadata/"+url.PathEscape(seed.RatingKey)+"/nearest", url.Values{"limit": {"50"}, "maxDistance": {"0.3"}}); err == nil && len(mc.Metadata) > 0 {
		add(mc.Metadata)
		sonic = true
	}
	if !sonic {
		sec := strconv.Itoa(int(seed.SectionID))
		page := url.Values{"type": {"10"}, "sort": {"random"}, "X-Plex-Container-Start": {"0"}, "X-Plex-Container-Size": {"15"}}
		if seed.ShowKey != "" {
			if mc, err := p.get(ctx, "/library/metadata/"+url.PathEscape(seed.ShowKey)+"/allLeaves", nil); err == nil {
				l := mc.Metadata
				rand.Shuffle(len(l), func(i, j int) { l[i], l[j] = l[j], l[i] })
				add(l[:min(len(l), 12)])
			}
		}
		page.Set("X-Plex-Container-Size", "50")
		if mc, err := p.get(ctx, "/library/sections/"+sec+"/all", page); err == nil {
			add(mc.Metadata)
		}
		rest := out[1:]
		rand.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
	}
	return map[string]any{"title": "Instant Mix from " + it.Title, "sonic": sonic, "tracks": out}, nil
}

func cmpOr(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

// musicQuality turns a choice into a top bitrate in kbps; 0 keeps the original.
func musicQuality(q string) int {
	switch q {
	case "320", "256", "192", "128", "96":
		n, _ := strconv.Atoi(q)
		return n
	}
	return 0
}
