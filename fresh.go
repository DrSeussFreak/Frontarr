package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Refresh Frontarr.
//
// "Refresh libraries" asks Plex to look through its folders. This is the other
// one: it asks Plex to scan nothing and changes nothing there. It brings
// Frontarr up to date with what Plex already has, so the screens show how
// things are now:
//
//   - this person's copy is read from Plex again, now (the same reading that
//     otherwise runs every six hours and on Plex's live events);
//   - the answers the server keeps for a while are dropped (Continue watching,
//     the lists page, hidden libraries, the connected apps);
//   - every open app of this person is told to ask again for what it shows;
//   - for the owner, BackTrackarr is asked to bring its own copy up to date,
//     over the pairing. An older BackTrackarr that doesn't know how, or none at
//     all, doesn't make this fail: the answer says so in a line.
//
// One runs at a time for a person; a second ask while it runs gets the first's
// progress. Anyone signed in may refresh their own copy.

type freshJob struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
	At      int64  `json:"at,omitempty"`
}

// freshBT is BackTrackarr's part. State: "running", "done", "old" (it doesn't
// know how: update it) or "failed".
type freshBT struct {
	State    string     `json:"state"`
	Message  string     `json:"message,omitempty"`
	Already  bool       `json:"already,omitempty"` // it was refreshing by itself already
	Jobs     []freshJob `json:"jobs,omitempty"`
	Finished int64      `json:"finished,omitempty"`
}

type freshState struct {
	Running  bool     `json:"running"`
	Started  int64    `json:"started"`
	Finished int64    `json:"finished"`
	Step     string   `json:"step,omitempty"`
	Done     int      `json:"done,omitempty"`
	Total    int      `json:"total,omitempty"`
	Titles   int      `json:"titles"`  // in this person's copy afterwards
	Added    int      `json:"added"`   // that weren't there before
	Removed  int      `json:"removed"` // that are gone
	Error    string   `json:"error,omitempty"`
	BT       *freshBT `json:"backtrackarr,omitempty"`
}

type freshRun struct {
	state   freshState
	btAsked time.Time
}

var freshRuns = struct {
	sync.Mutex
	by map[string]*freshRun
}{by: map[string]*freshRun{}}

func (a *app) freshKey(u *user) string { return fmt.Sprintf("%p|%d", a, u.ID) }

// freshOf gives this person's refresh, as it runs or as it last ended.
func (a *app) freshOf(u *user) *freshRun {
	k := a.freshKey(u)
	r := freshRuns.by[k]
	if r == nil {
		r = &freshRun{}
		json.Unmarshal([]byte(a.st.kv(fmt.Sprintf("fresh_last:%d", u.ID))), &r.state)
		r.state.Running = false
		freshRuns.by[k] = r
	}
	return r
}

func (a *app) freshSet(u *user, fn func(*freshState)) {
	freshRuns.Lock()
	r := a.freshOf(u)
	fn(&r.state)
	done := !r.state.Running
	s := r.state
	freshRuns.Unlock()
	if done {
		a.st.setKV(fmt.Sprintf("fresh_last:%d", u.ID), asJSON(s))
	}
}

func (a *app) freshStart(c *call) (any, error) {
	freshRuns.Lock()
	r := a.freshOf(c.u)
	if r.state.Running {
		s := r.state
		freshRuns.Unlock()
		return map[string]any{"already": true, "state": s}, nil
	}
	r.state = freshState{Running: true, Started: time.Now().Unix(), Step: "Starting"}
	s := r.state
	freshRuns.Unlock()
	u := *c.u
	go a.freshen(&u)
	return map[string]any{"state": s}, nil
}

// freshInfo is how the refresh stands. While BackTrackarr is still reading, it
// is asked how far it is, no more often than every four seconds.
func (a *app) freshInfo(c *call) (any, error) {
	freshRuns.Lock()
	r := a.freshOf(c.u)
	ask := !r.state.Running && r.state.BT != nil && r.state.BT.State == "running" && time.Since(r.btAsked) >= 4*time.Second
	if ask {
		r.btAsked = time.Now()
	}
	s := r.state
	freshRuns.Unlock()
	if ask {
		var out btkFresh
		ctx, cancel := context.WithTimeout(c.r.Context(), 8*time.Second)
		err := a.btkFor(c.u).call(ctx, "GET", "/api/frontarr/refresh", nil, &out)
		cancel()
		if err == nil {
			a.freshSet(c.u, func(s *freshState) {
				if s.BT == nil {
					return
				}
				s.BT.Jobs = out.Jobs
				if !out.Running {
					s.BT.State, s.BT.Finished = "done", max(out.FinishedAt, time.Now().Unix())
				}
			})
			freshRuns.Lock()
			s = a.freshOf(c.u).state
			freshRuns.Unlock()
		}
	}
	return map[string]any{"state": s}, nil
}

// btkFresh is BackTrackarr's answer about its own refresh.
type btkFresh struct {
	Started    *bool      `json:"started"`
	Running    bool       `json:"running"`
	FinishedAt int64      `json:"finished_at"`
	Jobs       []freshJob `json:"jobs"`
}

func (a *app) copyKeys(u *user) (map[string]bool, error) {
	rows, err := a.st.db.Query(`SELECT key FROM state WHERE user_id=?`, u.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out[k] = true
	}
	return out, rows.Err()
}

func (a *app) freshen(u *user) {
	before, _ := a.copyKeys(u)
	// The copy's own progress, shown as this refresh's.
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(300 * time.Millisecond):
				if st := a.copier.get(); st.Running && st.Who == u.Name {
					a.freshSet(u, func(s *freshState) { s.Step, s.Done, s.Total = st.Step, st.Done, st.Total })
				} else if st.Running {
					a.freshSet(u, func(s *freshState) { s.Step, s.Done, s.Total = "Waiting for another copy to finish", 0, 0 })
				}
			}
		}
	}()
	err := a.copier.now(u)
	close(stop)
	after, _ := a.copyKeys(u)
	added, removed := 0, 0
	for k := range after {
		if !before[k] {
			added++
		}
	}
	for k := range before {
		if !after[k] {
			removed++
		}
	}
	// What the server kept for a while is asked for anew.
	a.continues.Delete(u.ID)
	listsKept.Delete(fmt.Sprintf("%p|%d", a, u.ID))
	hiddenLibs.Lock()
	delete(hiddenLibs.by, a.hiddenKey(u))
	hiddenLibs.Unlock()
	if u.Owner {
		arrShare.forget()
	}
	var bt *freshBT
	if u.Owner && a.btk().URL != "" {
		bt = a.freshBackTrackarr(u)
	}
	freshRuns.Lock()
	a.freshOf(u).btAsked = time.Now() // it has only just been asked: how far it is can wait a few seconds
	freshRuns.Unlock()
	a.freshSet(u, func(s *freshState) {
		s.Running, s.Finished, s.Step, s.Done, s.Total = false, time.Now().Unix(), "", 0, 0
		s.Titles, s.Added, s.Removed, s.BT = len(after), added, removed, bt
		if err != nil {
			s.Error = err.Error()
		}
	})
	// Every open app of this person asks again for what it shows.
	a.say(notice{What: "all"}, func(id int64) bool { return id == u.ID })
}

// freshBackTrackarr asks BackTrackarr to bring its own copy up to date. It
// answers at once and reads in the background.
func (a *app) freshBackTrackarr(u *user) *freshBT {
	var out btkFresh
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err := a.btkFor(u).send(ctx, "POST", "/api/frontarr/refresh", nil, map[string]any{}, &out)
	var he httpErr
	switch {
	case err == nil:
		bt := &freshBT{State: "running", Jobs: out.Jobs, Already: out.Started != nil && !*out.Started}
		if !out.Running {
			bt.State, bt.Finished = "done", max(out.FinishedAt, time.Now().Unix())
		}
		return bt
	case errors.As(err, &he) && he.code == 404:
		return &freshBT{State: "old", Message: "BackTrackarr couldn’t be refreshed: update it."}
	default:
		return &freshBT{State: "failed", Message: "BackTrackarr couldn’t be refreshed: " + err.Error()}
	}
}
