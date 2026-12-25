package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

// Bedtime hours: the owner picks, for each child of the Plex Home, a window
// in which nothing plays. Frontarr refuses to start anything then, in the
// server's time zone (Customize → Time zone), and the player stops at the
// start of it.

type bedtime struct {
	From string `json:"from"` // "20:00"
	To   string `json:"to"`   // "07:00"
}

var bedClock = time.Now // tests move it

var hhmmRE = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

var errBedtime = httpErr{403, "It's past bedtime. Ask a grown-up."}

func minutesOf(s string) int {
	h, _ := strconv.Atoi(s[:2])
	m, _ := strconv.Atoi(s[3:])
	return h*60 + m
}

func (a *app) bedtimes() map[string]bedtime {
	out := map[string]bedtime{}
	json.Unmarshal([]byte(a.st.kv("bedtimes")), &out)
	return out
}

// bedtimeOf is this person's window, if they have one. The owner never has.
func (a *app) bedtimeOf(u *user) (bedtime, bool) {
	if u == nil || u.Owner {
		return bedtime{}, false
	}
	b, ok := a.bedtimes()[strconv.FormatInt(u.ID, 10)]
	if !ok || !hhmmRE.MatchString(b.From) || !hhmmRE.MatchString(b.To) || b.From == b.To {
		return bedtime{}, false
	}
	return b, true
}

// untilBed says how long until the window starts: 0 inside it. A window may
// cross midnight (20:00 to 07:00).
func untilBed(b bedtime, now time.Time) time.Duration {
	now = now.In(time.Local)
	from, to := minutesOf(b.From), minutesOf(b.To)
	day := now.Hour()*60 + now.Minute()
	inside := from < to && day >= from && day < to || from > to && (day >= from || day < to)
	if inside {
		return 0
	}
	start := time.Date(now.Year(), now.Month(), now.Day(), from/60, from%60, 0, 0, time.Local)
	if !start.After(now) {
		start = start.AddDate(0, 0, 1)
	}
	return start.Sub(now)
}

// awake refuses to start playback in this person's bedtime hours.
func (a *app) awake(u *user) error {
	if b, ok := a.bedtimeOf(u); ok && untilBed(b, bedClock()) == 0 {
		return errBedtime
	}
	return nil
}

// bedInfo goes out with what starts playback, so the player can warn and stop.
func (a *app) bedInfo(u *user, out map[string]any) {
	if b, ok := a.bedtimeOf(u); ok {
		out["bedtimeIn"] = int64(untilBed(b, bedClock()) / time.Second)
	}
}

// bedNow is this person's window for the web app, or nil.
func (a *app) bedNow(u *user) map[string]any {
	b, ok := a.bedtimeOf(u)
	if !ok {
		return nil
	}
	return map[string]any{"from": b.From, "to": b.To, "in": int64(untilBed(b, bedClock()) / time.Second)}
}

func (a *app) bedtimeInfo(c *call) (any, error) {
	if !c.u.Owner {
		return map[string]any{"mine": a.bedNow(c.u)}, nil
	}
	return map[string]any{"bedtimes": a.bedtimes(), "zone": time.Local.String()}, nil
}

func (a *app) saveBedtime(c *call) (any, error) {
	var in struct {
		ID       int64
		From, To string
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !c.u.Owner {
		return nil, httpErr{403, "Only the owner of the Plex server can set bedtimes."}
	}
	off := in.From == "" && in.To == ""
	if !off && (!hhmmRE.MatchString(in.From) || !hhmmRE.MatchString(in.To) || in.From == in.To) {
		return nil, bad("Choose a start and an end time, like 20:00 and 07:00.")
	}
	if !off {
		// Only for the children and other managed people of the Plex Home.
		var home struct{ Users []homePerson }
		err := newPlex(plexTV, c.u.AccountToken, a.clientID).call(c.r.Context(), "GET", "/api/v2/home/users", nil, &home)
		if err != nil && !errors.Is(err, errNotFound) {
			return nil, err
		}
		ok := false
		for _, p := range home.Users {
			ok = ok || int64(p.ID) == in.ID && p.Restricted && !p.Admin && !p.Guest
		}
		if !ok || in.ID == c.u.ID {
			return nil, bad("Bedtimes are only for children and other managed people of your Plex Home.")
		}
	}
	all := a.bedtimes()
	k := strconv.FormatInt(in.ID, 10)
	if off {
		delete(all, k)
	} else {
		all[k] = bedtime{in.From, in.To}
	}
	b, _ := json.Marshal(all)
	if err := a.st.setKV("bedtimes", string(b)); err != nil {
		return nil, err
	}
	return map[string]any{"bedtimes": all}, nil
}

func (a *app) bedtimeRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/bedtime", a.api(true, a.bedtimeInfo))
	m.HandleFunc("POST /api/bedtime", a.api(true, a.saveBedtime))
}
