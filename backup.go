package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"time"
)

// Back up and restore Frontarr's own settings and lists: each person's
// settings and Home rows, bedtimes, the time zone, and the lists people made
// here. Never a token, an address or a connection's key: those stay in the
// server. Restoring shows what would change first, keeps what was there before,
// and can be undone.

const backupVersion = 1

type backupFile struct {
	Frontarr int                `json:"frontarr_backup"`
	Made     int64              `json:"made"`
	Server   string             `json:"server,omitempty"`
	People   []backupPerson     `json:"people"`
	Bedtimes map[string]bedtime `json:"bedtimes"`
	TimeZone string             `json:"time_zone"`
	Lists    []backupList       `json:"lists"`
}

type backupPerson struct {
	ID    int64           `json:"id"`
	Name  string          `json:"name"`
	Prefs json.RawMessage `json:"prefs,omitempty"`
	Home  json.RawMessage `json:"home,omitempty"`
}

type backupList struct {
	User   int64        `json:"user"`
	Name   string       `json:"name"`
	Kind   string       `json:"kind"`
	Rules  string       `json:"rules,omitempty"`
	Plex   string       `json:"plex,omitempty"`
	Note   string       `json:"note,omitempty"`
	Hidden bool         `json:"hidden,omitempty"`
	Items  []backupItem `json:"items"`
	Own    *backupOwn   `json:"own,omitempty"` // for a list that fills itself; not in files from before December 2026
}

// backupOwn is what someone did by hand to a list that fills itself.
type backupOwn struct {
	Order   []string `json:"order,omitempty"`
	Out     []string `json:"out,omitempty"` // left out
	OffPlex bool     `json:"off_plex,omitempty"`
}

type backupItem struct {
	Key   string `json:"key"`
	GUID  string `json:"guid,omitempty"`
	Title string `json:"title"`
	Year  int    `json:"year,omitempty"`
	Type  string `json:"type"`
}

// backupUndo is what a restore replaced, kept until the next restore.
type backupUndo struct {
	At    int64      `json:"at"`
	Was   backupFile `json:"was"`
	Added []int64    `json:"added"` // lists the restore made, removed again by undo
}

func (a *app) backupRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/backup", a.api(true, ownerOnly(a.backupGet)))
	m.HandleFunc("POST /api/backup/check", a.api(true, ownerOnly(a.backupCheck)))
	m.HandleFunc("POST /api/backup/restore", a.api(true, ownerOnly(a.backupRestore)))
	m.HandleFunc("GET /api/backup/undo", a.api(true, ownerOnly(a.backupUndoInfo)))
	m.HandleFunc("POST /api/backup/undo", a.api(true, ownerOnly(a.backupUndo)))
}

func (a *app) makeBackup() (backupFile, error) {
	b := backupFile{Frontarr: backupVersion, Made: time.Now().Unix(), Server: a.st.kv("server_name"), Bedtimes: a.bedtimes(), TimeZone: a.st.kv("time_zone"), People: []backupPerson{}, Lists: []backupList{}}
	us, err := a.st.users()
	if err != nil {
		return b, err
	}
	for _, u := range us {
		p := backupPerson{ID: u.ID, Name: u.Name}
		if v := a.st.kv(fmt.Sprintf("prefs:%d", u.ID)); v != "" {
			p.Prefs = json.RawMessage(v)
		}
		if v := a.st.kv(fmt.Sprintf("homelists:%d", u.ID)); v != "" {
			p.Home = json.RawMessage(v)
		}
		b.People = append(b.People, p)
	}
	rows, err := a.st.db.Query(`SELECT id,user_id,name,kind,ifnull(rules,''),ifnull(plex,''),ifnull(note,''),hidden FROM lists WHERE source='own' ORDER BY user_id,id`)
	if err != nil {
		return b, err
	}
	var ids []int64
	for rows.Next() {
		var l backupList
		var id int64
		var hidden int
		if err := rows.Scan(&id, &l.User, &l.Name, &l.Kind, &l.Rules, &l.Plex, &l.Note, &hidden); err != nil {
			rows.Close()
			return b, err
		}
		l.Hidden, l.Items = hidden != 0, []backupItem{}
		ids = append(ids, id)
		b.Lists = append(b.Lists, l)
	}
	rows.Close()
	for i, id := range ids {
		r, err := a.st.db.Query(`SELECT ifnull(key,''),ifnull(guid,''),ifnull(title,''),ifnull(year,0),ifnull(type,'') FROM list_items WHERE list_id=? ORDER BY pos`, id)
		if err != nil {
			return b, err
		}
		for r.Next() {
			var it backupItem
			if err := r.Scan(&it.Key, &it.GUID, &it.Title, &it.Year, &it.Type); err != nil {
				r.Close()
				return b, err
			}
			b.Lists[i].Items = append(b.Lists[i].Items, it)
		}
		r.Close()
		if b.Lists[i].Rules == "" {
			continue
		}
		own := &backupOwn{OffPlex: a.st.mirrorOf(id).Off}
		for q, to := range map[string]*[]string{`SELECT key FROM list_order WHERE list_id=? ORDER BY pos`: &own.Order, `SELECT key FROM list_out WHERE list_id=? ORDER BY key`: &own.Out} {
			r, err := a.st.db.Query(q, id)
			if err != nil {
				return b, err
			}
			for r.Next() {
				var k string
				if err := r.Scan(&k); err != nil {
					r.Close()
					return b, err
				}
				*to = append(*to, k)
			}
			r.Close()
		}
		b.Lists[i].Own = own
	}
	return b, nil
}

func (a *app) backupGet(c *call) (any, error) {
	b, err := a.makeBackup()
	if err != nil {
		return nil, err
	}
	c.w.Header().Set("Content-Disposition", `attachment; filename="frontarr-backup-`+time.Now().Format("2006-01-02")+`.json"`)
	return b, nil
}

// readBackup takes the file from the request: {"file": {...}}.
func readBackup(c *call) (backupFile, error) {
	var in struct{ File backupFile }
	if err := json.NewDecoder(io.LimitReader(c.r.Body, 32<<20)).Decode(&in); err != nil {
		return in.File, bad("That file couldn't be read. Choose a Frontarr backup.")
	}
	if in.File.Frontarr < 1 {
		return in.File, bad("That isn't a Frontarr backup.")
	}
	if in.File.Frontarr > backupVersion {
		return in.File, bad("That file was made by a newer Frontarr. Update this server first.")
	}
	for _, l := range in.File.Lists {
		if l.Name == "" || l.Kind == "" {
			return in.File, bad("A list in that file has no name. The file may be damaged.")
		}
	}
	return in.File, nil
}

type listID struct {
	user       int64
	kind, name string
}

func sameJSON(x, y json.RawMessage) bool {
	var a, b any
	if json.Unmarshal(x, &a) != nil || json.Unmarshal(y, &b) != nil {
		return bytes.Equal(x, y)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return bytes.Equal(ja, jb)
}

func sameList(x, y backupList) bool {
	if x.Rules != y.Rules || x.Plex != y.Plex || x.Note != y.Note || x.Hidden != y.Hidden || len(x.Items) != len(y.Items) {
		return false
	}
	if x.Own != nil && y.Own != nil && (x.Own.OffPlex != y.Own.OffPlex || !slices.Equal(x.Own.Order, y.Own.Order) || !slices.Equal(x.Own.Out, y.Own.Out)) {
		return false
	}
	for i := range x.Items {
		if x.Items[i].Key != y.Items[i].Key || x.Items[i].GUID != y.Items[i].GUID {
			return false
		}
	}
	return true
}

// backupPlan says, in plain words, what restoring the file would change.
// People who aren't on this server are skipped. Lists here that the file
// doesn't have are kept.
func (a *app) backupPlan(now, in backupFile) (changes, skipped []string) {
	here := map[int64]backupPerson{}
	for _, p := range now.People {
		here[p.ID] = p
	}
	name := func(id int64) string {
		if p, ok := here[id]; ok && p.Name != "" {
			return a.displayName(p.Name)
		}
		return "person " + strconv.FormatInt(id, 10)
	}
	for _, p := range in.People {
		h, ok := here[p.ID]
		if !ok {
			skipped = append(skipped, fmt.Sprintf("%s isn't on this server, so their settings are skipped.", p.Name))
			continue
		}
		if len(p.Prefs) > 0 && !sameJSON(p.Prefs, h.Prefs) {
			changes = append(changes, name(p.ID)+": settings (theme, playing, sidebar and the rest) go back to the file's.")
		}
		if len(p.Home) > 0 && !sameJSON(p.Home, h.Home) {
			changes = append(changes, name(p.ID)+": the rows on Home go back to the file's.")
		}
	}
	if in.Bedtimes != nil {
		x, _ := json.Marshal(in.Bedtimes)
		y, _ := json.Marshal(now.Bedtimes)
		if !bytes.Equal(x, y) {
			changes = append(changes, fmt.Sprintf("Bedtimes go back to the file's (%d %s).", len(in.Bedtimes), plural(len(in.Bedtimes), "child", "children")))
		}
	}
	if in.TimeZone != now.TimeZone {
		z := in.TimeZone
		if z == "" {
			z = "the server's own"
		}
		changes = append(changes, "Time zone: "+z+".")
	}
	have := map[listID]backupList{}
	for _, l := range now.Lists {
		have[listID{l.User, l.Kind, l.Name}] = l
	}
	for _, l := range in.Lists {
		if _, ok := here[l.User]; !ok {
			skipped = append(skipped, fmt.Sprintf("“%s” belongs to someone who isn't on this server.", l.Name))
			continue
		}
		old, ok := have[listID{l.User, l.Kind, l.Name}]
		switch {
		case !ok:
			changes = append(changes, fmt.Sprintf("%s: adds the %s “%s” (%d %s).", name(l.User), listWord(l.Kind), l.Name, len(l.Items), plural(len(l.Items), "title", "titles")))
		case !sameList(old, l) && l.Rules != "": // it fills itself, so a count of titles says nothing
			changes = append(changes, fmt.Sprintf("%s: the %s “%s” goes back to the file's.", name(l.User), listWord(l.Kind), l.Name))
		case !sameList(old, l):
			changes = append(changes, fmt.Sprintf("%s: the %s “%s” goes back to the file's (%d %s, now %d).", name(l.User), listWord(l.Kind), l.Name, len(l.Items), plural(len(l.Items), "title", "titles"), len(old.Items)))
		}
	}
	return changes, skipped
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func listWord(kind string) string {
	switch kind {
	case "collection":
		return "collection"
	case "watchlist":
		return "watchlist"
	}
	return "playlist"
}

// displayName is the name people are shown by, when the owner gave one.
func (a *app) displayName(n string) string {
	for _, x := range a.names() {
		if x.Name == n && x.Display != "" {
			return x.Display
		}
	}
	return n
}

func (a *app) backupCheck(c *call) (any, error) {
	in, err := readBackup(c)
	if err != nil {
		return nil, err
	}
	now, err := a.makeBackup()
	if err != nil {
		return nil, err
	}
	changes, skipped := a.backupPlan(now, in)
	return map[string]any{"made": in.Made, "server": in.Server, "changes": nonNil(changes), "skipped": nonNil(skipped)}, nil
}

func nonNil(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

func (a *app) backupRestore(c *call) (any, error) {
	in, err := readBackup(c)
	if err != nil {
		return nil, err
	}
	now, err := a.makeBackup()
	if err != nil {
		return nil, err
	}
	changes, skipped := a.backupPlan(now, in)
	if len(changes) == 0 {
		return map[string]any{"changes": []string{}, "skipped": nonNil(skipped)}, nil
	}
	added, err := a.applyBackup(now, in, false)
	if err != nil {
		return nil, err
	}
	u, _ := json.Marshal(backupUndo{At: time.Now().Unix(), Was: now, Added: added})
	if err := a.st.setKV("backup_undo", string(u)); err != nil {
		return nil, err
	}
	return map[string]any{"changes": changes, "skipped": nonNil(skipped), "undo": true}, nil
}

// applyBackup writes the file's settings and lists. exact (for undo) also
// removes the lists named in drop.
func (a *app) applyBackup(now, in backupFile, exact bool, drop ...int64) (added []int64, err error) {
	here := map[int64]bool{}
	for _, p := range now.People {
		here[p.ID] = true
	}
	err = a.st.tx(func(tx *sql.Tx) error {
		set := func(k, v string) error {
			_, err := tx.Exec(`INSERT INTO kv(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, k, v)
			return err
		}
		for _, p := range in.People {
			if !here[p.ID] {
				continue
			}
			if len(p.Prefs) > 0 {
				if err := set(fmt.Sprintf("prefs:%d", p.ID), string(p.Prefs)); err != nil {
					return err
				}
			} else if exact {
				tx.Exec(`DELETE FROM kv WHERE k=?`, fmt.Sprintf("prefs:%d", p.ID))
			}
			if len(p.Home) > 0 {
				if err := set(fmt.Sprintf("homelists:%d", p.ID), string(p.Home)); err != nil {
					return err
				}
			} else if exact {
				tx.Exec(`DELETE FROM kv WHERE k=?`, fmt.Sprintf("homelists:%d", p.ID))
			}
		}
		if in.Bedtimes != nil {
			b, _ := json.Marshal(in.Bedtimes)
			if err := set("bedtimes", string(b)); err != nil {
				return err
			}
		}
		if err := set("time_zone", in.TimeZone); err != nil {
			return err
		}
		for _, id := range drop {
			tx.Exec(`DELETE FROM list_items WHERE list_id=? AND list_id IN (SELECT id FROM lists WHERE source='own')`, id)
			tx.Exec(`DELETE FROM lists WHERE id=? AND source='own'`, id)
		}
		for _, l := range in.Lists {
			if !here[l.User] {
				continue
			}
			var id int64
			err := tx.QueryRow(`SELECT id FROM lists WHERE source='own' AND user_id=? AND kind=? AND name=? ORDER BY id LIMIT 1`, l.User, l.Kind, l.Name).Scan(&id)
			ts := time.Now().Unix()
			if err == sql.ErrNoRows {
				r, err := tx.Exec(`INSERT INTO lists(user_id,name,kind,source,source_key,rules,plex,note,hidden,updated_at) VALUES(?,?,?,'own','',?,?,?,?,?)`, l.User, l.Name, l.Kind, l.Rules, l.Plex, l.Note, l.Hidden, ts)
				if err != nil {
					return err
				}
				id, _ = r.LastInsertId()
				added = append(added, id)
			} else if err != nil {
				return err
			} else if _, err := tx.Exec(`UPDATE lists SET rules=?,plex=?,note=?,hidden=?,updated_at=? WHERE id=?`, l.Rules, l.Plex, l.Note, l.Hidden, ts, id); err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM list_items WHERE list_id=?`, id); err != nil {
				return err
			}
			if l.Own != nil {
				if err := restoreOwn(tx, id, l.Own); err != nil {
					return err
				}
			}
			for i, it := range l.Items {
				if _, err := tx.Exec(`INSERT INTO list_items VALUES(?,?,?,?,?,?,?)`, id, i, it.Key, it.GUID, it.Title, it.Year, it.Type); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err == nil {
		a.loadZone()
	}
	return added, err
}

// restoreOwn puts back a list's own order, what was left out by hand, and
// whether it is kept on Plex. A copy already on Plex is left there: a restore
// deletes nothing on Plex.
func restoreOwn(tx *sql.Tx, id int64, own *backupOwn) error {
	for _, q := range []string{`DELETE FROM list_order WHERE list_id=?`, `DELETE FROM list_out WHERE list_id=?`} {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	for i, k := range own.Order {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO list_order(list_id,pos,key) VALUES(?,?,?)`, id, i, k); err != nil {
			return err
		}
	}
	for _, k := range own.Out {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO list_out(list_id,key,at) VALUES(?,?,?)`, id, k, time.Now().Unix()); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`INSERT INTO list_mirror(list_id,off) VALUES(?,?) ON CONFLICT(list_id) DO UPDATE SET off=excluded.off`, id, own.OffPlex)
	return err
}

func (a *app) backupUndoInfo(c *call) (any, error) {
	var u backupUndo
	if json.Unmarshal([]byte(a.st.kv("backup_undo")), &u) != nil || u.At == 0 {
		return map[string]any{"at": 0}, nil
	}
	return map[string]any{"at": u.At}, nil
}

func (a *app) backupUndo(c *call) (any, error) {
	var u backupUndo
	if json.Unmarshal([]byte(a.st.kv("backup_undo")), &u) != nil || u.At == 0 {
		return nil, bad("There's no restore to undo.")
	}
	now, err := a.makeBackup()
	if err != nil {
		return nil, err
	}
	// Lists that were changed go back as they were; lists the restore added go.
	sort.Slice(u.Added, func(i, j int) bool { return u.Added[i] < u.Added[j] })
	if _, err := a.applyBackup(now, u.Was, true, u.Added...); err != nil {
		return nil, err
	}
	if _, err := a.st.db.Exec(`DELETE FROM kv WHERE k='backup_undo'`); err != nil {
		return nil, err
	}
	return map[string]any{"undone": true}, nil
}
