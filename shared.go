package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Shared servers: other Plex servers this person may open. Plex numbers its
// items per server, so everything from shared server 2 carries the mark "s2_"
// in front of its key. The mark is added when an answer is read and removed
// when a request is sent, both inside plexClient, so the rest of the app can
// treat a marked key like any other.

var markRE = regexp.MustCompile(`^s\d{1,3}_`)

func (p *plexClient) strip(s string) string {
	if p.mark == "" {
		return s
	}
	return strings.ReplaceAll(s, p.mark, "")
}

func (p *plexClient) stripValues(q url.Values) url.Values {
	if p.mark == "" {
		return q
	}
	out := url.Values{}
	for k, vs := range q {
		for _, v := range vs {
			out.Add(k, p.strip(v))
		}
	}
	return out
}

func (p *plexClient) addMark(it *plexItem) {
	if p.mark == "" {
		return
	}
	for _, f := range []*string{&it.RatingKey, &it.ParentKey, &it.ShowKey, &it.Thumb, &it.Art, &it.ParentThumb, &it.ShowThumb} {
		if *f != "" && !strings.HasPrefix(*f, p.mark) {
			*f = p.mark + *f
		}
	}
}

// library names a library; two servers may both have "Movies".
func (p *plexClient) library(title string) string {
	if p.mark == "" {
		return title
	}
	return title + " · " + p.name
}

func (p *plexClient) streamBase() string {
	if p.mark == "" {
		return "/stream"
	}
	return "/stream/" + p.mark
}

// plexFor picks the server a key or picture belongs to. A server this person
// hasn't added is never used, whatever the key says.
func (a *app) plexFor(u *user, key string) (*plexClient, error) {
	m := markRE.FindString(key)
	if m == "" {
		return a.plex(u), nil
	}
	for _, p := range a.sharedClients(u) {
		if p.mark == m {
			return p, nil
		}
	}
	return nil, errNotFound
}

func (a *app) sharedClients(u *user) []*plexClient {
	rows, err := a.st.db.Query(`SELECT s.id,s.name,s.url,us.token FROM servers s JOIN user_servers us ON us.server_id=s.id WHERE us.user_id=? ORDER BY s.name`, u.ID)
	if err != nil {
		log.Printf("shared servers: %v", err)
		return nil
	}
	defer rows.Close()
	var out []*plexClient
	for rows.Next() {
		var id int
		var name, addr, token string
		if rows.Scan(&id, &name, &addr, &token) == nil {
			p := newPlex(addr, token, a.clientID)
			p.mark, p.name = fmt.Sprintf("s%d_", id), name
			out = append(out, p)
		}
	}
	return out
}

func (a *app) serverList(c *call) (any, error) {
	all, err := servers(c.r.Context(), a.clientID, c.u.AccountToken)
	if err != nil {
		return nil, err
	}
	type entry struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Main  bool   `json:"main"`
		Owned bool   `json:"owned"`
		Added bool   `json:"added"`
	}
	out := []entry{}
	for _, s := range all {
		var n int
		a.st.db.QueryRow(`SELECT count(*) FROM user_servers us JOIN servers s ON s.id=us.server_id WHERE us.user_id=? AND s.machine_id=?`, c.u.ID, s.MachineID).Scan(&n)
		main := s.MachineID == a.st.kv("machine_id")
		out = append(out, entry{s.MachineID, s.Name, main, s.Owned, n > 0 || main})
	}
	return out, nil
}

func (a *app) serverSet(c *call) (any, error) {
	var in struct {
		ID  string
		Add bool
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.ID == a.st.kv("machine_id") {
		return nil, bad("That's the main server.")
	}
	if !in.Add {
		// The next copy clears this person's items from it.
		_, err := a.st.db.Exec(`DELETE FROM user_servers WHERE user_id=? AND server_id=(SELECT id FROM servers WHERE machine_id=?)`, c.u.ID, in.ID)
		if err == nil {
			a.copier.start(c.u, false)
		}
		return map[string]bool{"ok": true}, err
	}
	all, err := servers(c.r.Context(), a.clientID, c.u.AccountToken)
	if err != nil {
		return nil, err
	}
	for _, s := range all {
		if s.MachineID != in.ID {
			continue
		}
		addr, ok := s.reach(c.r.Context(), a.clientID)
		if !ok {
			return nil, httpErr{502, "Frontarr couldn't reach " + s.Name + ". It may be off, or its owner hasn't turned on remote access."}
		}
		if _, err := a.st.db.Exec(`INSERT INTO servers(machine_id,name,url) VALUES(?,?,?) ON CONFLICT(machine_id) DO UPDATE SET name=excluded.name,url=excluded.url`, s.MachineID, s.Name, addr); err != nil {
			return nil, err
		}
		if _, err := a.st.db.Exec(`INSERT INTO user_servers SELECT ?,id,? FROM servers WHERE machine_id=? ON CONFLICT(user_id,server_id) DO UPDATE SET token=excluded.token`, c.u.ID, s.AccessToken, s.MachineID); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true, "copying": a.copier.start(c.u, false)}, nil
	}
	return nil, httpErr{404, "Your Plex account can't open that server."}
}

// keepOffline protects what was copied from a server that can't be read now.
func (c *copier) keepOffline(u *user, mark string, run int64) error {
	_, err := c.st.db.Exec(`UPDATE state SET run=? WHERE user_id=? AND substr(key,1,?)=?`, run, u.ID, len(mark), mark)
	return err
}

// ---- preferences: kept on the server, so every device looks the same ----

func (a *app) prefs(u *user) json.RawMessage {
	if v := a.st.kv(fmt.Sprintf("prefs:%d", u.ID)); v != "" {
		return json.RawMessage(v)
	}
	return json.RawMessage("{}")
}

func (a *app) savePrefs(c *call) (any, error) {
	var in map[string]any
	if err := c.body(&in); err != nil {
		return nil, err
	}
	b, err := json.Marshal(in)
	if err != nil || len(b) > 256<<10 {
		return nil, bad("Those settings are too large to save.")
	}
	was := a.prefs(c.u)
	folded := a.newestShut(was, in)
	if b, err = json.Marshal(in); err != nil {
		return nil, err
	}
	if err := a.st.setKV(fmt.Sprintf("prefs:%d", c.u.ID), string(b)); err != nil {
		return nil, err
	}
	a.stampPrefs(c, was, in)
	if folded || sideChanged(was, in) {
		a.sayPrefs(c.u.ID)
	}
	return map[string]bool{"ok": true}, nil
}

// ---- the menu's folded groups ----
//
// Which groups of the menu a person folded away is one of their settings,
// "menuShut": {"at": when it was last changed, in milliseconds by the device's
// clock, "shut": the groups' ids}. It is the same in every app they use, so a
// group folded on the Mac is folded on the web and the phone too.
//
// The apps save all settings at once, and an app that has been open a while
// would put back the folds it remembers. So the newest change wins here: folds
// that are no newer than the ones kept are left out of whatever is saved. An
// app carrying up the folds it kept for itself before this existed says at: 1,
// which only counts while nothing is kept yet, so the first device to report
// wins and nobody's menu jumps afterwards.

const prefShut = "menuShut"

func shutAt(v any) int64 {
	m, _ := v.(map[string]any)
	at, _ := m["at"].(float64)
	return int64(at)
}

// newestShut leaves in the folds that are newest, the ones kept or the ones
// arriving, and says whether the arriving ones were.
func (a *app) newestShut(was json.RawMessage, in map[string]any) bool {
	var old map[string]any
	json.Unmarshal(was, &old)
	if shutAt(in[prefShut]) > shutAt(old[prefShut]) {
		return true
	}
	if v, ok := old[prefShut]; ok {
		in[prefShut] = v
	} else {
		delete(in, prefShut)
	}
	return false
}

// sideChanged says whether a save changes how the person arranged the menu
// (its order, groups, hidden entries and names): their other open apps then
// read their settings again, so the menu is the same everywhere at once.
func sideChanged(was json.RawMessage, in map[string]any) bool {
	var old map[string]any
	json.Unmarshal(was, &old)
	return asJSON(old["side"]) != asJSON(in["side"])
}

// sayPrefs tells this person's other open apps that a setting of theirs changed.
func (a *app) sayPrefs(uid int64) {
	a.say(notice{What: "prefs"}, func(id int64) bool { return id == uid })
}

// rate sets this person's own rating on Plex, 0 to 10; -1 clears it.
func (a *app) rate(c *call) (any, error) {
	key := c.r.PathValue("key")
	if !keyRE.MatchString(key) {
		return nil, errNotFound
	}
	var in struct{ Rating float64 }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.Rating != -1 && (in.Rating < 0 || in.Rating > 10) {
		return nil, bad("A rating is between 0 and 10.")
	}
	p, err := a.plexFor(c.u, key)
	if err != nil {
		return nil, err
	}
	err = p.call(c.r.Context(), "PUT", "/:/rate", url.Values{"key": {key}, "identifier": {"com.plexapp.plugins.library"}, "rating": {strconv.FormatFloat(in.Rating, 'f', -1, 64)}}, nil)
	sent := err == nil
	if err != nil && !a.sendLater(c.u, key, "rating", in.Rating, err) {
		return nil, err
	}
	_, err = a.st.db.Exec(`UPDATE state SET rating=? WHERE user_id=? AND key=?`, max(in.Rating, 0), c.u.ID, key)
	if in.Rating > 0 {
		a.tell(event{Event: "rated", Rating: in.Rating}, c.u, key)
	}
	a.changed(c.u, key) // their other open devices
	if sent {           // later: when Plex has it, see deliver
		a.btkChanged(c.u, key, "rating")
	}
	return map[string]bool{"ok": true}, err
}

// more finds trailers and other extras, and titles like this one.
func (a *app) more(c *call) (any, error) {
	key := c.r.PathValue("key")
	if !keyRE.MatchString(key) {
		return nil, errNotFound
	}
	p, err := a.plexFor(c.u, key)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"extras": []map[string]any{}, "similar": []card{}}
	if mc, err := p.get(c.r.Context(), "/library/metadata/"+key+"/extras", nil); err == nil {
		ex := []map[string]any{}
		for _, it := range mc.Metadata {
			ex = append(ex, map[string]any{"key": it.RatingKey, "title": it.Title, "thumb": it.Thumb, "duration": it.Duration})
		}
		out["extras"] = ex
	} else if errors.Is(err, context.Canceled) {
		return nil, err
	}
	// "More like this" comes from the local copy: shared genres and people.
	cs, err := a.st.cards(`SELECT `+cardCols+` FROM (SELECT t2.key k,sum(CASE t2.kind WHEN 'genre' THEN 2 WHEN 'director' THEN 5 ELSE 3 END) n FROM tags t1 JOIN tags t2 ON t2.kind=t1.kind AND t2.value=t1.value AND t2.key<>t1.key
 WHERE t1.key=?1 AND t1.kind IN('genre','director','actor') GROUP BY 1 ORDER BY n DESC LIMIT 200) m
 JOIN items i ON i.key=m.k AND i.type=(SELECT type FROM items WHERE key=?1) JOIN state s ON s.key=i.key AND s.user_id=?2 ORDER BY m.n DESC,i.audience DESC LIMIT 20`, key, c.u.ID)
	if err == nil {
		out["similar"] = cs
	}
	return out, err
}
