package main

import (
	"encoding/json"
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
CREATE TABLE IF NOT EXISTS lists_page(user_id INTEGER PRIMARY KEY, hid TEXT, made TEXT);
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

	work  sync.Mutex // held by the one working it out while others wait
	save  sync.Mutex
	saved string // what the database has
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
	v, _ := listsKept.LoadOrStore(a.listsKey(u), &keptLists{})
	k := v.(*keptLists)
	if fresh {
		gen, hid := a.st.listGen(), hiddenMark(a.hiddenFor(u))
		out, made, err := a.listsPage(u, nil)
		if err != nil {
			return nil, err
		}
		k.set(out, made, gen, hid, time.Now())
		a.saving.Add(1)
		go func() {
			defer a.saving.Done()
			a.saveLists(u, k)
		}()
		return out, nil
	}
	if val := a.readyLists(u, k); val != nil {
		return val, nil
	}
	// One at a time: whoever comes meanwhile waits for this one's answer
	// instead of working out the same.
	k.work.Lock()
	defer k.work.Unlock()
	if val := a.readyLists(u, k); val != nil {
		return val, nil
	}
	gen, hid := a.st.listGen(), hiddenMark(a.hiddenFor(u))
	// Something about the lists changed: only those are asked about again. The
	// rest keeps its age, so it is still refreshed quietly when it's old. After
	// a restart it comes from the database, and counts as old.
	k.mu.Lock()
	at, made, had := k.at, k.made, k.hid
	k.mu.Unlock()
	if made == nil {
		made, had = a.savedLists(u)
	}
	if made == nil || had != hid {
		at, made = time.Now(), nil
	}
	all := made == nil
	out, made, err := a.listsPage(u, made)
	if err != nil {
		return nil, err
	}
	k.set(out, made, gen, hid, at)
	if all {
		a.saving.Add(1)
		go func() {
			defer a.saving.Done()
			a.saveLists(u, k)
		}()
	}
	return out, nil
}

// readyLists is the kept page if it still holds, refreshed quietly when it's
// old, or nil.
func (a *app) readyLists(u *user, k *keptLists) []listEntry {
	gen, hid := a.st.listGen(), hiddenMark(a.hiddenFor(u))
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.val == nil || k.gen != gen || k.hid != hid {
		return nil
	}
	if time.Since(k.at) > listsFresh && !k.busy {
		k.busy = true
		a.saving.Add(1)
		go func() {
			defer a.saving.Done()
			out, made, err := a.listsPage(u, nil)
			k.mu.Lock()
			k.busy = false
			ok := err == nil && k.gen == gen && k.hid == hid // not overtaken by a change made meanwhile
			if ok {
				k.val, k.made, k.at = out, made, time.Now()
			}
			k.mu.Unlock()
			if err != nil {
				log.Printf("lists page: %v", err)
			} else if ok {
				a.saveLists(u, k)
			}
		}()
	}
	return k.val
}

func (k *keptLists) set(val []listEntry, made map[int64]madeList, gen int64, hid string, at time.Time) {
	k.mu.Lock()
	k.val, k.made, k.gen, k.hid, k.at = val, made, gen, hid, at
	k.mu.Unlock()
}

func (a *app) listsKey(u *user) string { return fmt.Sprintf("%p|%d", a, u.ID) }

// savedList is what the database keeps of one list on the page, so that a
// restart doesn't mean working out every list again.
type savedList struct {
	N     int64  `json:"n"`
	Count int    `json:"count"`
	Group string `json:"group"`
	Cards []card `json:"cards"`
}

func (a *app) saveLists(u *user, k *keptLists) {
	k.save.Lock()
	defer k.save.Unlock()
	k.mu.Lock()
	hid, out := k.hid, make(map[int64]savedList, len(k.made))
	for id, m := range k.made {
		out[id] = savedList{m.n, m.Count, m.Group, m.Cards}
	}
	k.mu.Unlock()
	js := asJSON(out)
	if v, _ := listsKept.Load(a.listsKey(u)); v != k || js == k.saved { // forgotten meanwhile, or nothing new
		return
	}
	if _, err := a.st.db.Exec(`INSERT INTO lists_page VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET hid=excluded.hid,made=excluded.made`, u.ID, hid, js); err != nil {
		log.Printf("keeping the lists page: %v", err)
		return
	}
	k.saved = js
}

func (a *app) savedLists(u *user) (map[int64]madeList, string) {
	var hid, js string
	if a.st.db.QueryRow(`SELECT hid,made FROM lists_page WHERE user_id=?`, u.ID).Scan(&hid, &js) != nil {
		return nil, ""
	}
	var in map[int64]savedList
	if json.Unmarshal([]byte(js), &in) != nil || in == nil {
		return nil, ""
	}
	out := make(map[int64]madeList, len(in))
	for id, l := range in {
		out[id] = madeList{l.N, listEntry{Count: l.Count, Group: l.Group, Cards: l.Cards}}
	}
	return out, hid
}

// forgetLists drops what is kept of someone's lists page, here and on disk.
func (a *app) forgetLists(u *user) {
	if v, ok := listsKept.LoadAndDelete(a.listsKey(u)); ok {
		k := v.(*keptLists)
		k.save.Lock() // or a save under way would bring it back
		defer k.save.Unlock()
	}
	a.st.db.Exec(`DELETE FROM lists_page WHERE user_id=?`, u.ID)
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
