package main

import (
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

// The lists page asks a few things about every list, and with hundreds of
// collections that takes seconds on a small server. So its answer is kept
// ready. A change to any list or what's in one is counted by these triggers,
// and the page is worked out again at once; for anything else (something
// watched, a new episode) the kept answer is shown and refreshed quietly.
const listGenTable = `
CREATE TABLE IF NOT EXISTS list_gen(n INT);
INSERT INTO list_gen SELECT 0 WHERE NOT EXISTS(SELECT 1 FROM list_gen);
CREATE TRIGGER IF NOT EXISTS lists_gen_i AFTER INSERT ON lists BEGIN UPDATE list_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS lists_gen_u AFTER UPDATE ON lists BEGIN UPDATE list_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS lists_gen_d AFTER DELETE ON lists BEGIN UPDATE list_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS list_items_gen_i AFTER INSERT ON list_items BEGIN UPDATE list_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS list_items_gen_u AFTER UPDATE ON list_items BEGIN UPDATE list_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS list_items_gen_d AFTER DELETE ON list_items BEGIN UPDATE list_gen SET n=n+1; END;`

// listsFresh is how old a kept answer may be before it's refreshed behind the
// scenes (it's still shown meanwhile).
const listsFresh = 30 * time.Second

// wantsFresh: the person pulled the page down, or pressed Refresh. The apps
// say so with this header, and whatever is kept ready to answer quickly (the
// lists page here, Plex's last Continue watching in continue.go) is set aside
// for that one answer.
func wantsFresh(r *http.Request) bool { return r.Header.Get("X-Frontarr-Fresh") != "" }

type keptLists struct {
	mu   sync.Mutex
	gen  int64
	at   time.Time
	val  any
	busy bool
}

var listsKept sync.Map // "app|user" -> *keptLists

func (s *store) listGen() int64 {
	var n int64
	s.db.QueryRow(`SELECT n FROM list_gen`).Scan(&n)
	return n
}

// keptListsPage gives the lists page for u, worked out by build when needed.
// fresh: somebody asked to refresh (see wantsFresh), so the kept answer won't
// do: it is worked out now, and kept for the next one.
func (a *app) keptListsPage(u *user, fresh bool, build func() (any, error)) (any, error) {
	v, _ := listsKept.LoadOrStore(fmt.Sprintf("%p|%d", a, u.ID), &keptLists{})
	k := v.(*keptLists)
	gen := a.st.listGen()
	k.mu.Lock()
	if k.val != nil && k.gen == gen && !fresh {
		val := k.val
		if time.Since(k.at) > listsFresh && !k.busy {
			k.busy = true
			go func() {
				out, err := build()
				k.mu.Lock()
				defer k.mu.Unlock()
				k.busy = false
				if err != nil {
					log.Printf("lists page: %v", err)
					return
				}
				if k.gen == gen { // not overtaken by a change made meanwhile
					k.val, k.at = out, time.Now()
				}
			}()
		}
		k.mu.Unlock()
		return val, nil
	}
	k.mu.Unlock()
	out, err := build()
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	k.val, k.gen, k.at = out, gen, time.Now()
	k.mu.Unlock()
	return out, nil
}

// warmLists works out everyone's lists page soon after the server starts,
// so the first look after a restart doesn't wait for it.
func (a *app) warmLists() {
	time.Sleep(20 * time.Second)
	us, err := a.st.users()
	if err != nil {
		return
	}
	for _, u := range us {
		a.keptListsPage(u, false, func() (any, error) { return a.listsPage(u) })
	}
}
