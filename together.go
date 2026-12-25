package main

// Watch together, remote control from another device, share links and
// Discord status.
//
// Nothing here is kept on disk except two small choices (the Discord channel
// and who turned their status on). Rooms and the list of devices live in
// memory: after a restart everybody simply joins again.
//
// A device is one sign-in: a browser, the Mac app, a phone. It is known by
// its sign-in cookie, so apps send nothing extra to be told apart.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// tgWait is how long an app's question is held open while nothing changes.
var tgWait = 25 * time.Second

const (
	tgListening = 45 * time.Second // a device or member not heard from for this long is gone
	tgRoomIdle  = 30 * time.Minute // an empty room is kept this long
)

type tgCmd struct {
	N   int64  `json:"n"`
	Do  string `json:"do"` // play, pause, stop, seek, jump, open, next
	Key string `json:"key,omitempty"`
	Pos int64  `json:"pos"` // ms: where to (seek, open) or how far (jump, may be negative)
}

type tgPlaying struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	State    string `json:"state"`
	Pos      int64  `json:"pos"`
	Duration int64  `json:"duration"`
	At       int64  `json:"at"` // server clock, ms, when Pos was true
	Live     bool   `json:"live,omitempty"`
}

type tgDevice struct {
	ID   string
	User int64
	Name string
	Seen time.Time // last time it asked for commands
	Play *tgPlaying
	Cmds []tgCmd
	Seq  int64
}

type tgMember struct {
	User   int64
	Name   string
	Device string
	Seen   time.Time
}

type tgRoom struct {
	ID       string
	Host     string
	Key      string
	Title    string
	State    string // playing or paused
	Pos, At  int64  // ms; At is the server clock when Pos was true
	By       string // device that changed it last
	ByName   string
	What     string // "paused", "played", "jumped", "chose"
	V        int64
	Members  map[string]*tgMember // by device
	Touched  time.Time
	EmptyAt  time.Time
	Duration int64
}

type tgSent struct {
	what string
	at   time.Time
}

type tgHub struct {
	mu      sync.Mutex
	wake    chan struct{}
	rooms   map[string]*tgRoom
	devices map[string]*tgDevice
	status  map[int64]tgSent
	outbox  []map[string]any // statuses on their way to BackTrackarr, in order
	sending bool
}

var tgHubs sync.Map // *app -> *tgHub

func (a *app) hub() *tgHub {
	if h, ok := tgHubs.Load(a); ok {
		return h.(*tgHub)
	}
	h, _ := tgHubs.LoadOrStore(a, &tgHub{wake: make(chan struct{}), rooms: map[string]*tgRoom{}, devices: map[string]*tgDevice{}, status: map[int64]tgSent{}})
	return h.(*tgHub)
}

// changed wakes everyone waiting. The caller holds mu.
func (h *tgHub) changed() {
	close(h.wake)
	h.wake = make(chan struct{})
}

// tgQuiet keeps a held-open question from counting as someone being here,
// so it doesn't put off the lock.
func tgQuiet(c *call) {
	if c.lock != nil {
		c.lock.seen = time.Now().Unix()
	}
}

func nowMS() int64 { return time.Now().UnixMilli() }

// deviceOf names the device a request comes from.
func (a *app) deviceOf(c *call) (id, name string) {
	ck, err := c.r.Cookie("frontarr")
	if err != nil || ck.Value == "" {
		return "", ""
	}
	name = strings.TrimSpace(c.r.URL.Query().Get("name"))
	if name == "" {
		name = strings.TrimSpace(c.r.Header.Get("X-Frontarr-Device"))
	}
	if r := []rune(name); len(r) > 40 {
		name = string(r[:40])
	}
	return hashToken("device " + ck.Value)[:12], name
}

// device finds or makes the caller's device. The caller holds mu.
func (h *tgHub) device(c *call, id, name string) *tgDevice {
	d := h.devices[id]
	if d == nil || d.User != c.u.ID {
		d = &tgDevice{ID: id, User: c.u.ID, Name: deviceName(c.r.UserAgent())}
		h.devices[id] = d
	}
	if name != "" {
		d.Name = name
	}
	return d
}

// titleLine is a title as people say it: "Show · S1 E2 · Episode", "Film (1999)".
func (a *app) titleLine(key string) string {
	var typ, title, show string
	var year, season, episode int
	if a.st.db.QueryRow(`SELECT type,title,ifnull(year,0),ifnull(show_title,''),ifnull(season,0),ifnull(episode,0) FROM items WHERE key=?`, key).Scan(&typ, &title, &year, &show, &season, &episode) != nil {
		return ""
	}
	switch {
	case typ == "episode" && show != "":
		return fmt.Sprintf("%s · S%d E%d · %s", show, season, episode, title)
	case typ == "track" && show != "":
		return show + " · " + title
	case year > 0:
		return fmt.Sprintf("%s (%d)", title, year)
	}
	return title
}

// ---- remote control ----

// nowPlaying notes what a device is playing, from its progress reports.
func (a *app) nowPlaying(c *call, key, state, live string, at, duration int64) {
	id, name := a.deviceOf(c)
	if id == "" {
		return
	}
	h := a.hub()
	h.mu.Lock()
	d := h.device(c, id, name)
	was := d.Play
	if state == "stopped" {
		d.Play = nil
	} else {
		p := &tgPlaying{Key: key, State: state, Pos: at, Duration: duration, At: nowMS(), Live: live != ""}
		if was != nil && was.Key == key && was.Live == p.Live {
			p.Title = was.Title
		} else if live != "" {
			p.Title = "Live TV"
		} else {
			p.Title = a.titleLine(key)
		}
		d.Play = p
	}
	if (was == nil) != (d.Play == nil) || (was != nil && d.Play != nil && (was.State != d.Play.State || was.Key != d.Play.Key)) {
		h.changed()
	}
	title := ""
	if d.Play != nil {
		title = d.Play.Title
	}
	devName := d.Name
	h.mu.Unlock()
	a.discordStatus(c.u, key, title, state, devName, live != "", at, duration)
}

type remoteDevice struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Me        bool       `json:"me"`
	Listening bool       `json:"listening"`
	Playing   *tgPlaying `json:"playing"`
}

// sweep drops what hasn't been heard from. The caller holds mu.
func (h *tgHub) sweep() {
	now := time.Now()
	for id, d := range h.devices {
		if now.Sub(d.Seen) > 10*time.Minute && (d.Play == nil || now.UnixMilli()-d.Play.At > 10*60*1000) {
			delete(h.devices, id)
			continue
		}
		// A player that went away without saying so.
		if d.Play != nil && now.UnixMilli()-d.Play.At > 90*1000 {
			d.Play = nil
		}
	}
	for id, r := range h.rooms {
		for dev, m := range r.Members {
			if now.Sub(m.Seen) > tgListening {
				delete(r.Members, dev)
				r.V++
				h.changed()
			}
		}
		if len(r.Members) == 0 {
			if r.EmptyAt.IsZero() {
				r.EmptyAt = now
			} else if now.Sub(r.EmptyAt) > tgRoomIdle {
				delete(h.rooms, id)
			}
		} else {
			r.EmptyAt = time.Time{}
		}
	}
}

// remoteList is this person's devices: what each plays and whether it can be told what to do.
func (a *app) remoteList(c *call) (any, error) {
	me, name := a.deviceOf(c)
	h := a.hub()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sweep()
	if me != "" {
		h.device(c, me, name)
	}
	out := []remoteDevice{}
	now := time.Now()
	for _, d := range h.devices {
		if d.User != c.u.ID {
			continue
		}
		on := now.Sub(d.Seen) < tgListening
		if !on && d.Play == nil && d.ID != me {
			continue
		}
		rd := remoteDevice{ID: d.ID, Name: d.Name, Me: d.ID == me, Listening: on}
		if d.Play != nil {
			p := *d.Play
			rd.Playing = &p
		}
		out = append(out, rd)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Playing != nil) != (out[j].Playing != nil) {
			return out[i].Playing != nil
		}
		return out[i].Name+out[i].ID < out[j].Name+out[j].ID
	})
	return map[string]any{"devices": out, "now": nowMS()}, nil
}

// remoteWait is a device asking what it has been told to do. It is held
// open until there is something, so a command arrives at once.
func (a *app) remoteWait(c *call) (any, error) {
	id, name := a.deviceOf(c)
	if id == "" {
		return nil, bad("This device isn't signed in with a cookie.")
	}
	q := c.r.URL.Query().Get("after")
	after, _ := strconv.ParseInt(q, 10, 64)
	defer tgQuiet(c)
	h := a.hub()
	if q == "new" {
		// Frontarr was just opened there. What was sent before that is dropped,
		// and it's answered at once, so what is sent from now on isn't.
		h.mu.Lock()
		defer h.mu.Unlock()
		d := h.device(c, id, name)
		if time.Since(d.Seen) > tgListening {
			h.changed()
		}
		d.Seen, d.Cmds = time.Now(), nil
		return map[string]any{"device": id, "cmds": []tgCmd{}, "after": d.Seq}, nil
	}
	end := time.NewTimer(tgWait)
	defer end.Stop()
	for {
		h.mu.Lock()
		d := h.device(c, id, name)
		fresh := time.Since(d.Seen) > tgListening
		d.Seen = time.Now()
		if fresh {
			h.changed()
		}
		// A server that restarted counts from 1 again: start over with it.
		if after > d.Seq {
			after = 0
		}
		keep := d.Cmds[:0]
		for _, x := range d.Cmds {
			if x.N > after {
				keep = append(keep, x)
			}
		}
		d.Cmds = keep
		out := append([]tgCmd{}, d.Cmds...)
		wake := h.wake
		h.mu.Unlock()
		if len(out) > 0 {
			return map[string]any{"device": id, "cmds": out, "after": out[len(out)-1].N}, nil
		}
		select {
		case <-wake:
		case <-end.C:
			return map[string]any{"device": id, "cmds": out, "after": after}, nil
		case <-c.r.Context().Done():
			return map[string]any{"device": id, "cmds": out, "after": after}, nil
		}
	}
}

var tgDo = map[string]bool{"play": true, "pause": true, "stop": true, "seek": true, "jump": true, "open": true, "next": true}

// remoteSend tells one of this person's other devices what to do.
func (a *app) remoteSend(c *call) (any, error) {
	var in tgCmd
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !tgDo[in.Do] || (in.Do == "open" && !keyRE.MatchString(in.Key)) {
		return nil, bad("That isn't something a device can be told to do.")
	}
	if in.Do != "open" {
		in.Key = ""
	}
	if in.Do == "open" {
		if hd := a.hiderFor(c.u); hd != nil && hd.key(in.Key) {
			return nil, httpErr{403, "You don't have access to that."}
		}
	}
	h := a.hub()
	h.mu.Lock()
	defer h.mu.Unlock()
	d := h.devices[c.r.PathValue("id")]
	if d == nil || d.User != c.u.ID {
		return nil, httpErr{404, "That device isn't one of yours."}
	}
	if time.Since(d.Seen) > tgListening {
		return nil, httpErr{409, d.Name + " isn't listening right now. Open Frontarr on it."}
	}
	d.Seq++
	in.N = d.Seq
	d.Cmds = append(d.Cmds, in)
	if len(d.Cmds) > 20 {
		d.Cmds = d.Cmds[len(d.Cmds)-20:]
	}
	h.changed()
	return map[string]bool{"ok": true}, nil
}

// ---- watch together ----

type roomMember struct {
	Name   string `json:"name"`
	Device string `json:"device"`
	Me     bool   `json:"me"`
}

type roomView struct {
	ID       string       `json:"id"`
	Host     string       `json:"host"`
	Key      string       `json:"key"`
	Title    string       `json:"title"`
	State    string       `json:"state"`
	Pos      int64        `json:"pos"`
	At       int64        `json:"at"`
	Now      int64        `json:"now"`
	Duration int64        `json:"duration"`
	By       string       `json:"by"`
	ByMe     bool         `json:"byMe"`
	What     string       `json:"what"`
	V        int64        `json:"v"`
	Members  []roomMember `json:"members"`
	Link     string       `json:"link"`
}

func (a *app) roomView(r *tgRoom, me string) roomView {
	v := roomView{ID: r.ID, Host: r.Host, Key: r.Key, Title: r.Title, State: r.State, Pos: r.Pos, At: r.At, Now: nowMS(), Duration: r.Duration,
		By: r.ByName, ByMe: r.By == me, What: r.What, V: r.V, Members: []roomMember{}}
	for dev, m := range r.Members {
		v.Members = append(v.Members, roomMember{Name: m.Name, Device: m.Device, Me: dev == me})
	}
	sort.Slice(v.Members, func(i, j int) bool {
		return v.Members[i].Name+v.Members[i].Device < v.Members[j].Name+v.Members[j].Device
	})
	return v
}

const roomLetters = "ABCDEFGHJKMNPQRSTUVWXYZ23456789" // none that look alike

func newRoomID() string {
	b := make([]byte, 6)
	rand.Read(b)
	for i := range b {
		b[i] = roomLetters[int(b[i])%len(roomLetters)]
	}
	return string(b)
}

func cleanRoomID(s string) string {
	return strings.ToUpper(strings.TrimSpace(strings.ReplaceAll(s, " ", "")))
}

// join puts the caller in a room. The caller holds mu.
func (a *app) join(h *tgHub, r *tgRoom, c *call, id, name string) {
	d := h.device(c, id, name)
	m := r.Members[id]
	if m == nil {
		m = &tgMember{User: c.u.ID, Name: a.shown(c.u.Name), Device: d.Name}
		r.Members[id] = m
		r.V++
		h.changed()
	}
	m.Device = d.Name
	m.Seen = time.Now()
	r.EmptyAt = time.Time{}
}

type roomIn struct {
	Key      string `json:"key"`
	State    string `json:"state"`
	Pos      int64  `json:"pos"`
	Duration int64  `json:"duration"`
	What     string `json:"what"`
}

// apply sets what a room is watching and where. The caller holds mu.
func (a *app) apply(h *tgHub, r *tgRoom, c *call, id string, in roomIn) error {
	if in.Key != "" && in.Key != r.Key {
		if !keyRE.MatchString(in.Key) {
			return bad("That title can't be watched together.")
		}
		t := a.titleLine(in.Key)
		if t == "" {
			return errNotFound
		}
		r.Key, r.Title, r.Duration = in.Key, t, 0
		in.What = "chose"
	}
	if in.State == "playing" || in.State == "paused" {
		r.State = in.State
	}
	if in.Duration > 0 {
		r.Duration = in.Duration
	}
	r.Pos, r.At = max(in.Pos, 0), nowMS()
	r.By, r.ByName = id, a.shown(c.u.Name)
	switch in.What {
	case "paused", "played", "jumped", "chose":
		r.What = in.What
	default:
		r.What = ""
	}
	r.V++
	r.Touched = time.Now()
	h.changed()
	return nil
}

// roomFor finds a room the caller may be in. The caller holds mu.
func (a *app) roomFor(h *tgHub, c *call) (*tgRoom, error) {
	r := h.rooms[cleanRoomID(c.r.PathValue("id"))]
	if r == nil {
		return nil, httpErr{404, "That room isn't open any more. Ask for a new link."}
	}
	if hd := a.hiderFor(c.u); hd != nil && hd.key(r.Key) {
		return nil, httpErr{403, "That room is watching something you don't have access to."}
	}
	return r, nil
}

// roomNew opens a room and puts the caller in it.
func (a *app) roomNew(c *call) (any, error) {
	var in roomIn
	if err := c.body(&in); err != nil {
		return nil, err
	}
	id, name := a.deviceOf(c)
	if id == "" {
		return nil, bad("This device isn't signed in with a cookie.")
	}
	if !keyRE.MatchString(in.Key) {
		return nil, bad("Choose something to watch first.")
	}
	if hd := a.hiderFor(c.u); hd != nil && hd.key(in.Key) {
		return nil, httpErr{403, "You don't have access to that."}
	}
	h := a.hub()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sweep()
	if len(h.rooms) > 200 {
		return nil, httpErr{409, "Too many rooms are open. Close one first."}
	}
	r := &tgRoom{ID: newRoomID(), Host: a.shown(c.u.Name), State: "paused", Members: map[string]*tgMember{}, Touched: time.Now()}
	for h.rooms[r.ID] != nil {
		r.ID = newRoomID()
	}
	if in.State == "" {
		in.State = "paused"
	}
	if err := a.apply(h, r, c, id, in); err != nil {
		return nil, err
	}
	h.rooms[r.ID] = r
	a.join(h, r, c, id, name)
	v := a.roomView(r, id)
	v.Link = a.linkTo(c, "together/"+r.ID)
	return v, nil
}

// roomGet answers with the room as soon as it differs from what the caller
// has (v), and keeps the caller in it.
func (a *app) roomGet(c *call) (any, error) {
	id, name := a.deviceOf(c)
	if id == "" {
		return nil, bad("This device isn't signed in with a cookie.")
	}
	have, err := strconv.ParseInt(c.r.URL.Query().Get("v"), 10, 64)
	if err != nil {
		have = -1
	}
	defer tgQuiet(c)
	h := a.hub()
	end := time.NewTimer(tgWait)
	defer end.Stop()
	for in := false; ; in = true {
		h.mu.Lock()
		h.sweep()
		r, err := a.roomFor(h, c)
		if err == nil && in && r.Members[id] == nil {
			// They left while this was waiting: it mustn't bring them back.
			err = httpErr{409, "You left the room."}
		}
		if err != nil {
			h.mu.Unlock()
			return nil, err
		}
		a.join(h, r, c, id, name)
		v := a.roomView(r, id)
		wake := h.wake
		h.mu.Unlock()
		if v.V != have {
			v.Link = a.linkTo(c, "together/"+r.ID)
			return v, nil
		}
		select {
		case <-wake:
		case <-end.C:
			return v, nil
		case <-c.r.Context().Done():
			return v, nil
		}
	}
}

// roomSet is someone in the room pausing, playing, jumping or choosing.
func (a *app) roomSet(c *call) (any, error) {
	var in roomIn
	if err := c.body(&in); err != nil {
		return nil, err
	}
	id, name := a.deviceOf(c)
	if id == "" {
		return nil, bad("This device isn't signed in with a cookie.")
	}
	if in.Key != "" {
		if hd := a.hiderFor(c.u); hd != nil && hd.key(in.Key) {
			return nil, httpErr{403, "You don't have access to that."}
		}
	}
	h := a.hub()
	h.mu.Lock()
	defer h.mu.Unlock()
	r, err := a.roomFor(h, c)
	if err != nil {
		return nil, err
	}
	a.join(h, r, c, id, name)
	if err := a.apply(h, r, c, id, in); err != nil {
		return nil, err
	}
	return a.roomView(r, id), nil
}

func (a *app) roomLeave(c *call) (any, error) {
	id, _ := a.deviceOf(c)
	h := a.hub()
	h.mu.Lock()
	defer h.mu.Unlock()
	if r := h.rooms[cleanRoomID(c.r.PathValue("id"))]; r != nil && r.Members[id] != nil {
		delete(r.Members, id)
		r.V++
		h.changed()
		h.sweep()
	}
	return map[string]bool{"ok": true}, nil
}

// ---- share links ----

// linkBase is this server's address as other people reach it: the away
// address when one is set, else the home one, else the one this request used.
func (a *app) linkBase(c *call) (base string, local bool) {
	for _, k := range []string{"self_away", "self_home"} {
		if v := strings.TrimRight(a.st.kv(k), "/"); v != "" {
			return v, false
		}
	}
	host := c.r.Host
	scheme := "http"
	if c.r.TLS != nil || strings.EqualFold(c.r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	name := host
	if i := strings.LastIndex(name, ":"); i > 0 && !strings.HasSuffix(name, "]") {
		name = name[:i]
	}
	return scheme + "://" + host, name == "127.0.0.1" || name == "localhost" || name == "[::1]"
}

func (a *app) linkTo(c *call, page string) string {
	base, _ := a.linkBase(c)
	return base + "/#/" + page
}

// share gives a link to a title, with a moment in it when asked.
func (a *app) share(c *call) (any, error) {
	key := c.r.PathValue("key")
	if !keyRE.MatchString(key) {
		return nil, errNotFound
	}
	if hd := a.hiderFor(c.u); hd != nil && hd.key(key) {
		return nil, httpErr{403, "You don't have access to that."}
	}
	title := a.titleLine(key)
	if title == "" {
		return nil, errNotFound
	}
	page := "title/" + key
	if t, _ := strconv.Atoi(c.r.URL.Query().Get("t")); t > 0 {
		page += "/at/" + strconv.Itoa(t)
	}
	_, local := a.linkBase(c)
	out := map[string]any{"url": a.linkTo(c, page), "title": title}
	if local {
		out["note"] = "This link only opens on this computer. The owner can set Frontarr's own address under Connections, and links will use it."
	}
	return out, nil
}

// ---- Discord status, through BackTrackarr ----

type statusChannel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (a *app) statusChannel() (ch statusChannel) {
	json.Unmarshal([]byte(a.st.kv("status_channel")), &ch)
	return ch
}

func (a *app) statusOn(u *user) bool { return a.st.kv(fmt.Sprintf("status_on:%d", u.ID)) == "1" }

// statusInfo says how Discord status is set for the caller.
func (a *app) statusInfo(c *call) (any, error) {
	ch := a.statusChannel()
	return map[string]any{"paired": a.btk().URL != "", "channel": ch.ID, "channelName": ch.Name, "on": a.statusOn(c.u), "owner": c.u.Owner, "problem": a.st.kv("status_problem")}, nil
}

// statusSave turns the caller's status on or off; the owner also chooses the channel.
func (a *app) statusSave(c *call) (any, error) {
	var in struct {
		On          *bool   `json:"on"`
		Channel     *string `json:"channel"`
		ChannelName string  `json:"channelName"`
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.Channel != nil {
		if !c.u.Owner {
			return nil, httpErr{403, "Only the owner can choose the Discord channel."}
		}
		old := a.statusChannel()
		if *in.Channel == "" {
			a.st.setKV("status_channel", "")
		} else {
			if a.btk().URL == "" {
				return nil, httpErr{409, "BackTrackarr isn't connected. Connect it under Connections first."}
			}
			b, _ := json.Marshal(statusChannel{ID: *in.Channel, Name: in.ChannelName})
			a.st.setKV("status_channel", string(b))
		}
		if old.ID != "" && old.ID != *in.Channel {
			a.clearStatuses(old.ID)
		}
	}
	if in.On != nil {
		v := ""
		if *in.On {
			v = "1"
		}
		a.st.setKV(fmt.Sprintf("status_on:%d", c.u.ID), v)
		if !*in.On {
			a.dropStatus(c.u)
		}
	}
	return a.statusInfo(c)
}

// dropStatus takes a person's status down, if one is up.
func (a *app) dropStatus(u *user) {
	h := a.hub()
	h.mu.Lock()
	_, up := h.status[u.ID]
	delete(h.status, u.ID)
	h.mu.Unlock()
	if ch := a.statusChannel(); up && ch.ID != "" {
		a.queueStatus(map[string]any{"channel": ch.ID, "who": strconv.FormatInt(u.ID, 10), "state": "stopped"})
	}
}

// clearStatuses takes every status down from a channel that is no longer used.
func (a *app) clearStatuses(channel string) {
	h := a.hub()
	h.mu.Lock()
	var who []int64
	for id := range h.status {
		who = append(who, id)
	}
	h.status = map[int64]tgSent{}
	h.mu.Unlock()
	for _, id := range who {
		a.queueStatus(map[string]any{"channel": channel, "who": strconv.FormatInt(id, 10), "state": "stopped"})
	}
}

// statusSender is swapped in tests.
var statusSender = func(a *app, body map[string]any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return a.btk().send(ctx, "POST", "/api/frontarr/watching", nil, body, nil)
}

// queueStatus sends one after the other: "stopped" must not overtake "playing".
func (a *app) queueStatus(body map[string]any) {
	h := a.hub()
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.outbox) > 100 {
		h.outbox = h.outbox[50:]
	}
	h.outbox = append(h.outbox, body)
	if h.sending {
		return
	}
	h.sending = true
	go func() {
		for {
			h.mu.Lock()
			if len(h.outbox) == 0 {
				h.sending = false
				h.mu.Unlock()
				return
			}
			b := h.outbox[0]
			h.outbox = h.outbox[1:]
			h.mu.Unlock()
			a.sendStatus(b)
		}
	}()
}

func (a *app) sendStatus(body map[string]any) {
	err := statusSender(a, body)
	var he httpErr
	if errors.As(err, &he) && he.code == 404 {
		// BackTrackarr no longer has the channel, or is too old to keep a status.
		a.st.setKV("status_problem", "BackTrackarr didn't take the status. Update BackTrackarr, or choose the channel again.")
	} else if err == nil {
		a.st.setKV("status_problem", "")
	}
}

// discordStatus keeps "watching …" in Discord for people who turned it on.
// It is sent when what they do changes, and every few minutes while they
// play, so BackTrackarr can take down one that stopped being renewed.
func (a *app) discordStatus(u *user, key, title, state, device string, live bool, at, duration int64) {
	ch := a.statusChannel()
	if ch.ID == "" || !a.statusOn(u) || a.btk().URL == "" {
		return
	}
	what := state + " " + key
	if live {
		what = state + " live"
	}
	h := a.hub()
	h.mu.Lock()
	was, up := h.status[u.ID]
	if state == "stopped" {
		if !up {
			h.mu.Unlock()
			return
		}
		delete(h.status, u.ID)
	} else {
		if up && was.what == what && time.Since(was.at) < 4*time.Minute {
			h.mu.Unlock()
			return
		}
		h.status[u.ID] = tgSent{what, time.Now()}
	}
	h.mu.Unlock()
	body := map[string]any{"channel": ch.ID, "who": strconv.FormatInt(u.ID, 10), "person": a.shown(u.Name), "state": state,
		"title": title, "device": device, "position": at, "duration": duration}
	if state != "stopped" && !live {
		var typ string
		a.st.db.QueryRow(`SELECT type FROM items WHERE key=?`, key).Scan(&typ)
		body["kind"] = typ
	}
	a.queueStatus(body)
}

func (a *app) togetherRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/remote", a.api(true, a.remoteList))
	m.HandleFunc("GET /api/remote/wait", a.api(true, a.remoteWait))
	m.HandleFunc("POST /api/remote/{id}", a.api(true, a.remoteSend))
	m.HandleFunc("POST /api/together", a.api(true, a.roomNew))
	m.HandleFunc("GET /api/together/{id}", a.api(true, a.roomGet))
	m.HandleFunc("POST /api/together/{id}", a.api(true, a.roomSet))
	m.HandleFunc("DELETE /api/together/{id}", a.api(true, a.roomLeave))
	m.HandleFunc("GET /api/share/{key}", a.api(true, a.share))
	m.HandleFunc("GET /api/status", a.api(true, a.statusInfo))
	m.HandleFunc("POST /api/status", a.api(true, a.statusSave))
}
