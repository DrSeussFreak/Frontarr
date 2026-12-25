package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// The Activity page: what the server is doing now, for the owner, and a
// short history of what Frontarr itself saw happen.

type actNote struct {
	At   int64  `json:"at"`
	Kind string `json:"kind"` // signin, error, stop, hook, copy, play
	Who  string `json:"who"`
	What string `json:"what"`
	OK   bool   `json:"ok"`
}

const actKeep = 500

type actLog struct {
	mu sync.Mutex
	l  []actNote // oldest first

	seen   map[string]nowPlaying // what was playing at the last look; nil before the first
	seenAt time.Time
}

// remember adds to the history; the oldest go once it is full.
func (a *app) remember(kind, who, what string, ok bool) {
	a.act.mu.Lock()
	defer a.act.mu.Unlock()
	a.act.l = append(a.act.l, actNote{At: time.Now().Unix(), Kind: kind, Who: who, What: what, OK: ok})
	if n := len(a.act.l); n > actKeep {
		a.act.l = slices.Clone(a.act.l[n-actKeep:])
	}
}

func (a *app) history() []actNote {
	a.act.mu.Lock()
	defer a.act.mu.Unlock()
	out := append([]actNote{}, a.act.l...)
	slices.Reverse(out)
	return out
}

// playName is how a stream reads in the history: what, on which device, how.
func (a *app) playName(s nowPlaying) string {
	name := s.Title
	if s.Show != "" {
		name = s.Show + ": " + s.Title
		if s.Type == "episode" && s.Season > 0 {
			name = fmt.Sprintf("%s S%dE%d: %s", s.Show, s.Season, s.Episode, s.Title)
		}
	}
	if s.Device != "" {
		name += " on " + s.Device
	}
	return name
}

// sawStreams compares what is playing with the last look and writes starts
// and ends into the history. Plex has no list of these to ask for, so they
// are as exact as the looks are close together: every two minutes, and every
// few seconds while the Activity page is open. A look after a long gap (or
// the first one) only notes what is playing, since nothing can be said about
// what happened in between.
func (a *app) sawStreams(ss []nowPlaying) {
	now := map[string]nowPlaying{}
	for _, s := range ss {
		id := s.ID
		if id == "" {
			id = s.Who + "|" + s.Device + "|" + s.Title
		}
		now[id] = s
	}
	a.act.mu.Lock()
	before, fresh := a.act.seen, a.act.seen != nil && time.Since(a.act.seenAt) < 10*time.Minute
	a.act.seen, a.act.seenAt = now, time.Now()
	a.act.mu.Unlock()
	if !fresh {
		return
	}
	for id, s := range now {
		if _, was := before[id]; !was {
			how := map[string]string{"direct": "played directly", "stream": "streamed as it is", "convert": "converted"}[s.Mode]
			if s.Home {
				how += ", at home"
			} else {
				how += ", away"
			}
			a.remember("play", a.shown(s.Who), "Started "+a.playName(s)+" · "+strings.TrimPrefix(how, ", "), true)
		}
	}
	for id, s := range before {
		if _, still := now[id]; !still {
			what := "Stopped " + a.playName(s)
			if s.Duration > 0 && s.Offset > 0 {
				what += fmt.Sprintf(" · at %d%%", min(100, s.Offset*100/s.Duration))
			}
			a.remember("play", a.shown(s.Who), what, true)
		}
	}
}

// watchStreams is the look made every two minutes when nobody has the page open.
func (a *app) watchStreams(ctx context.Context, owner *user) {
	a.act.mu.Lock()
	recent := time.Since(a.act.seenAt) < time.Minute
	a.act.mu.Unlock()
	if recent {
		return
	}
	if ss, err := a.sessions(ctx, owner); err == nil {
		a.sawStreams(ss)
	}
}

func (a *app) activityRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/activity", a.api(true, ownerOnly(a.activity)))
	m.HandleFunc("POST /api/activity/stop", a.api(true, ownerOnly(a.activityStop)))
}

type nowPlaying struct {
	ID       string  `json:"id"`
	Who      string  `json:"who"`
	Title    string  `json:"title"`
	Show     string  `json:"show,omitempty"`
	Season   int     `json:"season,omitempty"`
	Episode  int     `json:"episode,omitempty"`
	Type     string  `json:"type"`
	Thumb    string  `json:"thumb"`
	Device   string  `json:"device"`
	App      string  `json:"app"`
	Home     bool    `json:"home"`
	State    string  `json:"state"` // playing, paused, buffering
	Mode     string  `json:"mode"`  // direct, stream (only the wrapper changes), convert
	Why      string  `json:"why"`
	Quality  string  `json:"quality"`
	Mbps     float64 `json:"mbps"`
	Offset   int64   `json:"offset"`
	Duration int64   `json:"duration"`
}

type plexSession struct {
	Type, Title, GrandparentTitle, Thumb, ParentThumb, GrandparentThumb string
	Index, ParentIndex                                                  num
	ViewOffset, Duration                                                num
	User                                                                struct{ Title string }
	Player                                                              struct {
		Title, Product, Platform, Device, State string
		Local                                   bool
	}
	Session struct {
		ID        string `json:"id"`
		Bandwidth num    `json:"bandwidth"`
		Location  string `json:"location"`
	}
	Media []struct {
		VideoResolution, VideoCodec, AudioCodec, Container string
		Bitrate                                            num
		Selected                                           bool
	}
	TranscodeSession *struct {
		VideoDecision, AudioDecision, SubtitleDecision string
		SourceVideoCodec, SourceAudioCodec             string
		VideoCodec, AudioCodec, Container              string
		TranscodeHwRequested, TranscodeHwFullPipeline  bool
		TranscodeHwEncoding, TranscodeHwDecoding       string
		Throttled                                      bool
		Height                                         num
	}
}

func (a *app) sessions(ctx context.Context, u *user) ([]nowPlaying, error) {
	var r struct {
		MediaContainer struct{ Metadata []plexSession }
	}
	if err := a.plex(u).call(ctx, "GET", "/status/sessions", nil, &r); err != nil {
		return nil, err
	}
	out := []nowPlaying{}
	for _, s := range r.MediaContainer.Metadata {
		x := nowPlaying{ID: s.Session.ID, Who: s.User.Title, Title: s.Title, Type: s.Type, Thumb: s.Thumb, State: s.Player.State,
			Device: s.Player.Title, App: s.Player.Product, Home: s.Player.Local || s.Session.Location == "lan",
			Mbps: float64(s.Session.Bandwidth) / 1000, Offset: int64(s.ViewOffset), Duration: int64(s.Duration), Mode: "direct"}
		if x.Device == "" {
			x.Device = strings.TrimSpace(s.Player.Device + " " + s.Player.Platform)
		}
		switch s.Type {
		case "episode":
			x.Show, x.Season, x.Episode = s.GrandparentTitle, int(s.ParentIndex), int(s.Index)
			if s.GrandparentThumb != "" {
				x.Thumb = s.GrandparentThumb
			}
		case "track":
			x.Show = s.GrandparentTitle
			if s.ParentThumb != "" {
				x.Thumb = s.ParentThumb
			}
		}
		if len(s.Media) > 0 {
			md := s.Media[0]
			for _, m := range s.Media {
				if m.Selected {
					md = m
				}
			}
			x.Quality = resolution(md.VideoResolution)
			if x.Quality == "" && md.AudioCodec != "" {
				x.Quality = strings.ToUpper(md.AudioCodec)
			}
			if md.Bitrate > 0 && x.Mbps == 0 {
				x.Mbps = float64(md.Bitrate) / 1000
			}
		}
		if t := s.TranscodeSession; t != nil {
			var why []string
			conv := func(what, from, to string) string {
				if from != "" && to != "" && !strings.EqualFold(from, to) {
					return fmt.Sprintf("%s converted (%s to %s)", what, strings.ToUpper(from), strings.ToUpper(to))
				}
				return what + " converted"
			}
			if t.VideoDecision == "transcode" {
				why = append(why, conv("Picture", t.SourceVideoCodec, t.VideoCodec))
				if t.Height > 0 {
					x.Quality += fmt.Sprintf(" to %dp", int(t.Height))
				}
			}
			if t.AudioDecision == "transcode" {
				why = append(why, conv("Sound", t.SourceAudioCodec, t.AudioCodec))
			}
			if t.SubtitleDecision == "burn" {
				why = append(why, "subtitles drawn into the picture")
			}
			switch {
			case len(why) > 0:
				x.Mode = "convert"
				if t.TranscodeHwRequested && (t.TranscodeHwFullPipeline || t.TranscodeHwEncoding != "" || t.TranscodeHwDecoding != "") {
					why = append(why, "using the graphics chip")
				}
			case t.VideoDecision == "copy" || t.AudioDecision == "copy":
				x.Mode = "stream"
				why = append(why, "only the file’s wrapper changes")
			}
			if t.Throttled {
				why = append(why, "far enough ahead, so resting")
			}
			x.Why = strings.Join(why, ", ")
		}
		out = append(out, x)
	}
	return out, nil
}

func resolution(r string) string {
	switch strings.ToLower(r) {
	case "":
		return ""
	case "4k":
		return "4K"
	case "sd":
		return "SD"
	}
	return r + "p"
}

type task struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Progress int    `json:"progress"`
}

func (a *app) activity(c *call) (any, error) {
	ctx, cancel := context.WithTimeout(c.r.Context(), 8*time.Second)
	defer cancel()
	var (
		wg          sync.WaitGroup
		streams     []nowPlaying
		sErr        error
		tasks       = []task{}
		downloads   = []map[string]any{}
		mu          sync.Mutex
		plexProblem string
	)
	wg.Go(func() { streams, sErr = a.sessions(ctx, c.u) })
	wg.Go(func() {
		var r struct {
			MediaContainer struct {
				Activity []struct {
					Title, Subtitle string
					Progress        num
				}
			}
		}
		if err := a.plex(c.u).call(ctx, "GET", "/activities", nil, &r); err == nil {
			for _, x := range r.MediaContainer.Activity {
				tasks = append(tasks, task{x.Title, x.Subtitle, int(x.Progress)})
			}
		}
	})
	for n, conn := range a.arrs() {
		if !arrApps[arrKind(n)].queue {
			continue
		}
		wg.Go(func() {
			q, err := arrQueueOf(ctx, n, conn)
			if err != nil {
				return
			}
			mu.Lock()
			for _, x := range q {
				downloads = append(downloads, map[string]any{"app": n, "title": x.Title, "status": x.Status, "done": x.Done, "left": x.Left})
			}
			mu.Unlock()
		})
	}
	wg.Wait()
	if sErr == nil {
		a.sawStreams(streams)
	}
	if sErr != nil {
		streams, plexProblem = []nowPlaying{}, "Plex didn't say what's playing: "+sErr.Error()
	}
	slices.SortFunc(downloads, func(x, y map[string]any) int { return strings.Compare(fmt.Sprint(x["title"]), fmt.Sprint(y["title"])) })
	a.hooks.mu.Lock()
	rec := []string{}
	for _, n := range a.hooks.rec {
		rec = append(rec, n)
	}
	sent := append([]hookNote{}, a.hooks.log...)
	a.hooks.mu.Unlock()
	slices.Sort(rec)
	return map[string]any{"streams": streams, "problem": plexProblem, "tasks": tasks, "recording": rec, "downloads": downloads,
		"copy": a.copier.get(), "sent": sent, "history": a.history(), "now": time.Now().Unix()}, nil
}

func (a *app) activityStop(c *call) (any, error) {
	var in struct{ Session, Reason string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Session == "" {
		return nil, bad("Which stream?")
	}
	if len(in.Reason) > 500 {
		return nil, bad("Keep the message under 500 letters.")
	}
	ss, err := a.sessions(c.r.Context(), c.u)
	if err != nil {
		return nil, err
	}
	var s *nowPlaying
	for i := range ss {
		if ss[i].ID == in.Session {
			s = &ss[i]
		}
	}
	if s == nil {
		return nil, httpErr{404, "That stream has already ended."}
	}
	if in.Reason == "" {
		in.Reason = "The server owner stopped this."
	}
	name := s.Title
	if s.Show != "" {
		name = s.Show + ": " + s.Title
	}
	err = a.plex(c.u).call(c.r.Context(), "GET", "/status/sessions/terminate", url.Values{"sessionId": {in.Session}, "reason": {in.Reason}}, nil)
	if errors.Is(err, errUnauthorized) {
		err = httpErr{502, "Plex wouldn't stop it. Stopping streams needs Plex Pass."}
	}
	what := "Stopped " + a.shown(s.Who) + " playing " + name + " on " + s.Device
	if err != nil {
		a.remember("stop", c.u.Name, what+" · didn't work: "+err.Error(), false)
		return nil, err
	}
	a.act.mu.Lock()
	delete(a.act.seen, in.Session) // said once, as stopped by the owner
	a.act.mu.Unlock()
	a.remember("stop", c.u.Name, what+" · “"+in.Reason+"”", true)
	return map[string]bool{"ok": true}, nil
}
