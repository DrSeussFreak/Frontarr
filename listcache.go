package main

import (
	"fmt"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"
)

// The lists page asks a few things about every list, and with hundreds of
// collections that takes seconds on a small server. So its answer is kept
// ready. A change to any list or what's in one is counted by these triggers,
// for all lists together and for that list, and only the lists that changed
// are worked out again at once; for anything else (something watched, a new
// episode) the kept answer is shown and refreshed quietly.
const listGenTable = `
CREATE TABLE IF NOT EXISTS list_gen(n INT);
INSERT INTO list_gen SELECT 0 WHERE NOT EXISTS(SELECT 1 FROM list_gen);
CREATE TRIGGER IF NOT EXISTS lists_gen_i AFTER INSERT ON lists BEGIN UPDATE list_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS lists_gen_u AFTER UPDATE ON lists BEGIN UPDATE list_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS lists_gen_d AFTER DELETE ON lists BEGIN UPDATE list_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS list_items_gen_i AFTER INSERT ON list_items BEGIN UPDATE list_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS list_items_gen_u AFTER UPDATE ON list_items BEGIN UPDATE list_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS list_items_gen_d AFTER DELETE ON list_items BEGIN UPDATE list_gen SET n=n+1; END;
CREATE TABLE IF NOT EXISTS list_changed(list_id INTEGER PRIMARY KEY, n INT);
CREATE TRIGGER IF NOT EXISTS lists_changed_i AFTER INSERT ON lists BEGIN INSERT INTO list_changed VALUES(NEW.id,1) ON CONFLICT(list_id) DO UPDATE SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS lists_changed_u AFTER UPDATE ON lists BEGIN INSERT INTO list_changed VALUES(NEW.id,1) ON CONFLICT(list_id) DO UPDATE SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS list_items_changed_i AFTER INSERT ON list_items BEGIN INSERT INTO list_changed VALUES(NEW.list_id,1) ON CONFLICT(list_id) DO UPDATE SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS list_items_changed_u AFTER UPDATE ON list_items BEGIN INSERT INTO list_changed VALUES(NEW.list_id,1) ON CONFLICT(list_id) DO UPDATE SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS list_items_changed_d AFTER DELETE ON list_items BEGIN INSERT INTO list_changed VALUES(OLD.list_id,1) ON CONFLICT(list_id) DO UPDATE SET n=n+1; END;`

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
	hid  string // the hidden libraries it was made for
	at   time.Time
	val  []listEntry
	made map[int64]madeList
	busy bool
}

type listEntry struct {
	*list
	Count int    `json:"count"`
	Group string `json:"group"`
	Cards []card `json:"cards"`
}

// madeList is one list as the kept page has it.
type madeList struct {
	n int64 // list_changed then
	listEntry
}

var listsKept sync.Map // "app|user" -> *keptLists

func (s *store) listGen() int64 {
	var n int64
	s.db.QueryRow(`SELECT n FROM list_gen`).Scan(&n)
	return n
}

// listsChanged counts the changes to each list so far.
func (s *store) listsChanged() (map[int64]int64, error) {
	rows, err := s.db.Query(`SELECT list_id,n FROM list_changed`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var id, n int64
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// asksLists: this smart list's rules look inside other lists, so it changes
// with them.
func asksLists(rs []rule) bool {
	return slices.ContainsFunc(rs, func(r rule) bool {
		return r.Field == "watchlist" || r.Field == "collection" || asksLists(r.Rules)
	})
}

// keptListsPage gives the lists page for u. fresh: somebody asked to refresh
// (see wantsFresh), so the kept answer won't do: all of it is worked out now,
// and kept for the next one.
func (a *app) keptListsPage(u *user, fresh bool) ([]listEntry, error) {
	v, _ := listsKept.LoadOrStore(fmt.Sprintf("%p|%d", a, u.ID), &keptLists{})
	k := v.(*keptLists)
	gen, hid := a.st.listGen(), hiddenMark(a.hiddenFor(u))
	k.mu.Lock()
	if k.val != nil && k.gen == gen && k.hid == hid && !fresh {
		val := k.val
		if time.Since(k.at) > listsFresh && !k.busy {
			k.busy = true
			go func() {
				out, made, err := a.listsPage(u, nil)
				k.mu.Lock()
				defer k.mu.Unlock()
				k.busy = false
				if err != nil {
					log.Printf("lists page: %v", err)
					return
				}
				if k.gen == gen && k.hid == hid { // not overtaken by a change made meanwhile
					k.val, k.made, k.at = out, made, time.Now()
				}
			}()
		}
		k.mu.Unlock()
		return val, nil
	}
	// Something about the lists changed: only those are asked about again. The
	// rest keeps its age, so it is still refreshed quietly when it's old.
	at, made := time.Now(), map[int64]madeList(nil)
	if k.val != nil && k.hid == hid && !fresh {
		at, made = k.at, k.made
	}
	k.mu.Unlock()
	out, made, err := a.listsPage(u, made)
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	k.val, k.made, k.gen, k.hid, k.at = out, made, gen, hid, at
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
		a.keptListsPage(u, false)
	}
}
