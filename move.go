package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
)

// Moving from one Frontarr server to another, such as from the Mac app to a
// container. Only what can't be copied from Plex again goes along: the
// owner's look and Home, the *arr connections, webhooks and Plex's addresses.
// The app that moves it holds it in memory only; it is never written to a file.

type setupCopy struct {
	Version int               `json:"version"`
	Server  string            `json:"server"`
	Prefs   json.RawMessage   `json:"prefs,omitempty"`
	Arrs    json.RawMessage   `json:"arrs,omitempty"`
	Hooks   json.RawMessage   `json:"hooks,omitempty"`
	Plex    map[string]string `json:"plex,omitempty"`
}

var moveKeys = []string{"plex_home", "plex_away", "plex_mode"}

func (a *app) moveOut(c *call) (any, error) { return a.setupOf(c.u.ID), nil }

func (a *app) setupOf(uid int64) setupCopy {
	out := setupCopy{Version: 1, Server: a.st.kv("machine_id"), Plex: map[string]string{}}
	if v := a.st.kv(fmt.Sprintf("prefs:%d", uid)); v != "" {
		out.Prefs = json.RawMessage(v)
	}
	if v := a.st.kv("arrs"); v != "" && v != "{}" {
		out.Arrs = json.RawMessage(v)
	}
	if v := a.st.kv("hooks"); v != "" && v != "[]" && v != "null" {
		out.Hooks = json.RawMessage(v)
	}
	for _, k := range moveKeys {
		if v := a.st.kv(k); v != "" {
			out.Plex[k] = v
		}
	}
	return out
}

// exportSetup prints the owner's setup for the Mac app, which hands it to
// the new server itself. Nothing is written to a file.
func exportSetup(a *app) {
	us, err := a.st.users()
	if err != nil || len(us) == 0 || !us[0].Owner {
		log.Fatal("No owner has signed in here.")
	}
	json.NewEncoder(os.Stdout).Encode(a.setupOf(us[0].ID))
}

// moveIn shows what would change, or makes the change when apply is set. What
// was there before is kept, so "undo" puts it back.
func (a *app) moveIn(c *call) (any, error) {
	var in struct {
		Copy  setupCopy `json:"copy"`
		Apply bool      `json:"apply"`
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	s := in.Copy
	if s.Version != 1 {
		return nil, bad("This came from a different version of Frontarr. Update both first.")
	}
	if s.Server != "" && s.Server != a.st.kv("machine_id") {
		return nil, bad("That setup belongs to a different Plex server.")
	}
	set := map[string]string{}
	var what []string
	if len(s.Prefs) > 0 {
		var p map[string]any
		if json.Unmarshal(s.Prefs, &p) != nil {
			return nil, bad("The look and Home settings couldn't be read.")
		}
		set[fmt.Sprintf("prefs:%d", c.u.ID)] = string(s.Prefs)
		what = append(what, "Your theme, Home and sidebar")
	}
	if len(s.Arrs) > 0 {
		var m map[string]arrConn
		if json.Unmarshal(s.Arrs, &m) != nil {
			return nil, bad("The download apps couldn't be read.")
		}
		for name := range m {
			if !arrKnown(name) {
				return nil, bad("Frontarr doesn't know the app " + name + ".")
			}
		}
		set["arrs"] = string(s.Arrs)
		what = append(what, fmt.Sprintf("%d download app connections", len(m)))
	}
	if len(s.Hooks) > 0 {
		var h []hook
		if json.Unmarshal(s.Hooks, &h) != nil {
			return nil, bad("The webhooks couldn't be read.")
		}
		set["hooks"] = string(s.Hooks)
		what = append(what, fmt.Sprintf("%d webhooks", len(h)))
	}
	if len(s.Plex) > 0 {
		for _, k := range moveKeys {
			if v, ok := s.Plex[k]; ok {
				set[k] = v
			}
		}
		what = append(what, "Plex's home and away addresses")
	}
	if len(what) == 0 {
		return map[string]any{"changes": []string{}, "done": false}, nil
	}
	if !in.Apply {
		return map[string]any{"changes": what, "done": false}, nil
	}
	before := map[string]string{}
	for k := range set {
		before[k] = a.st.kv(k)
	}
	b, _ := json.Marshal(before)
	if err := a.st.setKV("move_undo", string(b)); err != nil {
		return nil, err
	}
	if err := a.putAll(set); err != nil {
		return nil, err
	}
	a.afterMove(set)
	return map[string]any{"changes": what, "done": true}, nil
}

func (a *app) moveUndo(c *call) (any, error) {
	var before map[string]string
	if json.Unmarshal([]byte(a.st.kv("move_undo")), &before) != nil || len(before) == 0 {
		return nil, bad("There is nothing to put back.")
	}
	if err := a.putAll(before); err != nil {
		return nil, err
	}
	a.st.setKV("move_undo", "")
	a.afterMove(before)
	return map[string]bool{"ok": true}, nil
}

func (a *app) putAll(m map[string]string) error {
	tx, err := a.st.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, v := range m {
		if v == "" {
			_, err = tx.Exec(`DELETE FROM kv WHERE k=?`, k)
		} else {
			_, err = tx.Exec(`INSERT INTO kv VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, k, v)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (a *app) afterMove(m map[string]string) {
	for _, k := range moveKeys {
		if _, ok := m[k]; ok {
			go a.chooseAddress(context.Background())
			return
		}
	}
}

func (a *app) moveRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/move", a.api(true, ownerOnly(a.moveOut)))
	m.HandleFunc("POST /api/move", a.api(true, ownerOnly(a.moveIn)))
	m.HandleFunc("POST /api/move/undo", a.api(true, ownerOnly(a.moveUndo)))
}
