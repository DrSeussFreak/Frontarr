package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Managing Plex's own libraries: look for new files, refresh, tidy up, rename
// and change settings. Only the server's owner may, and only on their server.

type libChoice struct {
	Value string `json:"value"`
	Title string `json:"title"`
}

type libSetting struct {
	ID      string      `json:"id"`
	Label   string      `json:"label"`
	Summary string      `json:"summary"`
	Kind    string      `json:"kind"` // bool, choice or text
	Value   string      `json:"value"`
	Options []libChoice `json:"options"`
}

type libInfo struct {
	ID       string       `json:"id"`
	Title    string       `json:"title"`
	Type     string       `json:"type"`
	Kind     string       `json:"kind"` // as libKinds names them
	Folders  []string     `json:"folders"`
	Busy     bool         `json:"busy"`
	Doing    string       `json:"doing"`
	Progress int          `json:"progress"`
	Scanned  int64        `json:"scanned"`
	Settings []libSetting `json:"settings"`
	agent    string
	scanner  string
	language string
}

var ownSectionRE = regexp.MustCompile(`^\d{1,6}$`)

// plexLibraries is what Plex says about each of its libraries.
func plexLibraries(ctx context.Context, p *plexClient) ([]libInfo, error) {
	var r struct {
		MediaContainer struct {
			Directory []struct {
				Key, Title, Type, Agent, Scanner, Language string
				Refreshing                                 bool
				ScannedAt                                  num
				Location                                   []struct{ Path string }
			}
		}
	}
	if err := p.call(ctx, "GET", "/library/sections", nil, &r); err != nil {
		return nil, err
	}
	out := []libInfo{}
	for _, d := range r.MediaContainer.Directory {
		l := libInfo{ID: d.Key, Title: d.Title, Type: d.Type, Busy: d.Refreshing, Scanned: int64(d.ScannedAt), Folders: []string{}, Settings: []libSetting{},
			agent: d.Agent, scanner: d.Scanner, language: d.Language, Kind: d.Type}
		if d.Type == "movie" && d.Agent == "com.plexapp.agents.none" {
			l.Kind = "video"
		}
		for _, f := range d.Location {
			l.Folders = append(l.Folders, f.Path)
		}
		out = append(out, l)
	}
	return out, nil
}

// plexWork tells which libraries Plex is working on, and at what.
func plexWork(ctx context.Context, p *plexClient, libs []libInfo) {
	var act struct {
		MediaContainer struct {
			Activity []struct {
				Title, Subtitle string
				Progress        num
				Context         struct{ LibrarySectionID any }
			}
		}
	}
	// What it's doing is an extra; without it the rest still works.
	if err := p.call(ctx, "GET", "/activities", nil, &act); err != nil {
		return
	}
	for _, x := range act.MediaContainer.Activity {
		for i := range libs {
			if fmt.Sprint(x.Context.LibrarySectionID) == libs[i].ID {
				libs[i].Busy, libs[i].Progress = true, int(x.Progress)
				libs[i].Doing = strings.TrimSpace(x.Title + " " + x.Subtitle)
			}
		}
	}
}

func (a *app) libraryInfo(ctx context.Context, p *plexClient, id string) (*libInfo, error) {
	all, err := plexLibraries(ctx, p)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(all, func(l libInfo) bool { return l.ID == id })
	if i < 0 {
		return nil, httpErr{404, "That library isn't on your Plex server any more."}
	}
	l := all[i : i+1]
	plexWork(ctx, p, l)
	return &l[0], nil
}

func librarySettings(ctx context.Context, p *plexClient, id string) ([]libSetting, error) {
	var r struct {
		MediaContainer struct {
			Setting []struct {
				ID, Label, Summary, Type, EnumValues string
				Value                                any
				Hidden                               bool
			}
		}
	}
	if err := p.call(ctx, "GET", "/library/sections/"+id+"/prefs", nil, &r); err != nil {
		return nil, err
	}
	out := []libSetting{}
	for _, s := range r.MediaContainer.Setting {
		if s.Hidden || s.ID == "" || s.Label == "" {
			continue
		}
		v := libSetting{ID: s.ID, Label: s.Label, Summary: s.Summary, Kind: "text", Options: []libChoice{}}
		if s.Value != nil {
			v.Value = fmt.Sprint(s.Value)
		}
		if s.EnumValues != "" {
			v.Kind = "choice"
			for _, o := range strings.Split(s.EnumValues, "|") {
				val, title, ok := strings.Cut(o, ":")
				if !ok {
					title = val
				}
				v.Options = append(v.Options, libChoice{val, title})
			}
		} else if s.Type == "bool" {
			v.Kind = "bool"
			v.Value = map[bool]string{true: "1", false: "0"}[v.Value == "true" || v.Value == "1"]
		}
		out = append(out, v)
	}
	return out, nil
}

// ownLibrary checks who asks and for what.
func (a *app) ownLibrary(c *call) (*plexClient, string, error) {
	id := c.r.PathValue("id")
	if !c.u.Owner {
		return nil, "", httpErr{403, "Only the owner of the Plex server can manage its libraries."}
	}
	if !ownSectionRE.MatchString(id) {
		return nil, "", bad("That library is on somebody else's server, so it can't be managed here.")
	}
	return a.plex(c.u), id, nil
}

func (a *app) library(c *call) (any, error) {
	p, id, err := a.ownLibrary(c)
	if err != nil {
		return nil, err
	}
	l, err := a.libraryInfo(c.r.Context(), p, id)
	if err != nil {
		return nil, err
	}
	if c.r.FormValue("brief") != "1" {
		if l.Settings, err = librarySettings(c.r.Context(), p, id); err != nil {
			l.Settings = []libSetting{}
			log.Printf("settings of library %s: %v", id, err)
		}
	}
	return l, nil
}

func (a *app) manageLibrary(c *call) (any, error) {
	var in struct {
		Do, ID, Value string
		Folders       []string
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	p, id, err := a.ownLibrary(c)
	if err != nil {
		return nil, err
	}
	ctx, at := c.r.Context(), "/library/sections/"+id
	l, err := a.libraryInfo(ctx, p, id)
	if err != nil {
		return nil, err
	}
	follow := true
	switch in.Do {
	case "scan":
		err = p.call(ctx, "GET", at+"/refresh", nil, nil)
	case "refresh":
		err = p.call(ctx, "GET", at+"/refresh", url.Values{"force": {"1"}}, nil)
	case "stop":
		follow = false
		err = p.call(ctx, "DELETE", at+"/refresh", nil, nil)
	case "analyze":
		err = p.call(ctx, "PUT", at+"/analyze", nil, nil)
	case "trash":
		err = p.call(ctx, "PUT", at+"/emptyTrash", nil, nil)
	case "rename":
		name := strings.TrimSpace(in.Value)
		if name == "" || len(name) > 200 {
			return nil, bad("Give the library a name.")
		}
		err = p.call(ctx, "PUT", at, url.Values{"agent": {l.agent}, "name": {name}}, nil)
	case "folders":
		var fs []string
		if fs, err = cleanFolders(in.Folders); err != nil {
			return nil, err
		}
		// Plex takes every folder at once, with the library's other choices.
		err = p.call(ctx, "PUT", at, url.Values{"agent": {l.agent}, "type": {l.Type}, "scanner": {l.scanner}, "language": {l.language}, "location": fs}, nil)
	case "set":
		follow = false
		var all []libSetting
		if all, err = librarySettings(ctx, p, id); err != nil {
			return nil, err
		}
		i := slices.IndexFunc(all, func(s libSetting) bool { return s.ID == in.ID })
		if i < 0 {
			return nil, bad("This library has no such setting.")
		}
		s := all[i]
		if s.Kind == "bool" && in.Value != "0" && in.Value != "1" || s.Kind == "choice" && !slices.ContainsFunc(s.Options, func(o libChoice) bool { return o.Value == in.Value }) {
			return nil, bad("That isn't one of the choices.")
		}
		err = p.call(ctx, "PUT", at+"/prefs", url.Values{in.ID: {in.Value}}, nil)
	default:
		return nil, bad("Frontarr doesn't know how to do that.")
	}
	if err != nil {
		return nil, err
	}
	if follow {
		go a.afterLibrary(c.u, p, id)
	}
	return map[string]bool{"ok": true}, nil
}

// afterLibrary waits until Plex is done with a library (or with all of them,
// for id ""), then copies what changed, so that new titles show up here by
// themselves.
func (a *app) afterLibrary(u *user, p *plexClient, id string) {
	key := fmt.Sprintf("%d/%s", u.ID, id)
	if _, busy := a.following.LoadOrStore(key, true); busy {
		return
	}
	defer a.following.Delete(key)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	defer cancel()
	for quiet := 0; quiet < 2; {
		select {
		case <-ctx.Done():
			return
		case <-time.After(libraryPoll):
		}
		libs, err := plexLibraries(ctx, p)
		if err != nil {
			return
		}
		if id != "" {
			libs = slices.DeleteFunc(libs, func(l libInfo) bool { return l.ID != id })
			if len(libs) == 0 {
				return
			}
		}
		plexWork(ctx, p, libs)
		if quiet++; slices.ContainsFunc(libs, func(l libInfo) bool { return l.Busy }) {
			quiet = 0
		}
	}
	for !a.copier.start(u, false) { // a copy already running may have missed it
		select {
		case <-ctx.Done():
			return
		case <-time.After(libraryPoll):
		}
	}
}

var libraryPoll = 5 * time.Second

// ---- the libraries as a whole ----

func (a *app) libraries(c *call) (any, error) {
	p := a.plex(c.u)
	libs, err := plexLibraries(c.r.Context(), p)
	if err != nil {
		return nil, err
	}
	plexWork(c.r.Context(), p, libs)
	return libs, nil
}

// scanAll looks for new files in the libraries chosen, or in all of them
// when none are named. Full also downloads posters and details again.
func (a *app) scanAll(c *call) (any, error) {
	var in struct {
		IDs  []string
		Full bool
	}
	if err := json.NewDecoder(io.LimitReader(c.r.Body, 1<<16)).Decode(&in); err != nil && err != io.EOF {
		return nil, bad("that request couldn't be read") // an empty body means all
	}
	p := a.plex(c.u)
	ctx := c.r.Context()
	var force url.Values
	if in.Full {
		force = url.Values{"force": {"1"}}
	}
	if len(in.IDs) == 0 {
		if err := p.call(ctx, "GET", "/library/sections/all/refresh", force, nil); err != nil {
			return nil, err
		}
		go a.afterLibrary(c.u, p, "")
		return map[string]int{"started": 0}, nil
	}
	seen := map[string]bool{}
	for _, id := range in.IDs {
		if !ownSection.MatchString(id) {
			return nil, bad("That isn't a library.")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		if err := p.call(ctx, "GET", "/library/sections/"+id+"/refresh", force, nil); err != nil {
			return nil, err
		}
		go a.afterLibrary(c.u, p, id)
	}
	return map[string]int{"started": len(seen)}, nil
}

// libKinds are the kinds of library Frontarr can make, with Plex's current
// agents and scanners for each.
var libKinds = map[string]struct{ typ, agent, scanner string }{
	"movie":  {"movie", "tv.plex.agents.movie", "Plex Movie"},
	"show":   {"show", "tv.plex.agents.series", "Plex TV Series"},
	"artist": {"artist", "tv.plex.agents.music", "Plex Music"},
	"photo":  {"photo", "com.plexapp.agents.none", "Plex Photo Scanner"},
	"video":  {"movie", "com.plexapp.agents.none", "Plex Video Files Scanner"},
}

var languageRE = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z]{2,4})?$`)

// cleanFolders checks folder paths as typed: whole paths on Plex's computer,
// each once.
func cleanFolders(in []string) ([]string, error) {
	out := []string{}
	for _, f := range in {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if len(f) > 1024 || strings.ContainsFunc(f, func(r rune) bool { return r < ' ' || r == 0x7f }) || !folderRE.MatchString(f) {
			return nil, bad("“" + f + "” isn't a whole folder path. Start it with / (or a drive letter like D:\\ on Windows).")
		}
		if !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return nil, bad("A library needs at least one folder.")
	}
	if len(out) > 50 {
		return nil, bad("That's too many folders for one library.")
	}
	return out, nil
}

var folderRE = regexp.MustCompile(`^(/|[A-Za-z]:[\\/]|\\\\[^\\])`)

func (a *app) addLibrary(c *call) (any, error) {
	var in struct {
		Name, Kind, Language string
		Folders              []string
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 200 {
		return nil, bad("Give the library a name.")
	}
	k, ok := libKinds[in.Kind]
	if !ok {
		return nil, bad("Choose what kind of library it is.")
	}
	lang := in.Language
	if k.agent == "com.plexapp.agents.none" {
		lang = "xn" // no agent, so no language
	} else if !languageRE.MatchString(lang) {
		return nil, bad("Choose a language.")
	}
	fs, err := cleanFolders(in.Folders)
	if err != nil {
		return nil, err
	}
	p := a.plex(c.u)
	q := url.Values{"name": {name}, "type": {k.typ}, "agent": {k.agent}, "scanner": {k.scanner}, "language": {lang}, "location": fs}
	if err := p.call(c.r.Context(), "POST", "/library/sections", q, nil); err != nil {
		return nil, err
	}
	// Plex looks through a new library by itself; copy it when that's done.
	go a.afterLibrary(c.u, p, "")
	return map[string]bool{"ok": true}, nil
}

func (a *app) deleteLibrary(c *call) (any, error) {
	var in struct{ Confirm string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	p, id, err := a.ownLibrary(c)
	if err != nil {
		return nil, err
	}
	ctx := c.r.Context()
	l, err := a.libraryInfo(ctx, p, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Confirm) != strings.TrimSpace(l.Title) {
		return nil, bad("Type the library's name, “" + l.Title + "”, to delete it.")
	}
	if err := p.call(ctx, "DELETE", "/library/sections/"+id, nil, nil); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, a.forgetLibrary(p.mark + id)
}

// forgetLibrary takes a library Plex no longer has out of Frontarr's copy
// and out of everyone's menu.
func (a *app) forgetLibrary(sec string) error {
	err := a.st.tx(func(tx *sql.Tx) error {
		for _, q := range []string{
			`DELETE FROM tags WHERE key IN (SELECT key FROM items WHERE section=?)`,
			`DELETE FROM details WHERE key IN (SELECT key FROM items WHERE section=?)`,
			`DELETE FROM state WHERE key IN (SELECT key FROM items WHERE section=?)`,
			`DELETE FROM listening WHERE key IN (SELECT key FROM items WHERE section=?)`,
			`DELETE FROM items WHERE section=?`,
			`DELETE FROM sections WHERE id=?`,
		} {
			if _, err := tx.Exec(q, sec); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	us, err := a.st.users()
	if err != nil {
		return err
	}
	for _, u := range us {
		k := fmt.Sprintf("sections:%d", u.ID)
		var secs []map[string]string
		if json.Unmarshal([]byte(a.st.kv(k)), &secs) != nil {
			continue
		}
		if err := a.st.setKV(k, asJSON(slices.DeleteFunc(secs, func(s map[string]string) bool { return s["id"] == sec }))); err != nil {
			return err
		}
	}
	return nil
}

var ownKeyRE = regexp.MustCompile(`^\d{1,12}$`)

// refreshTitle has Plex fetch one title's details again, then copies it
// once Plex has them.
func (a *app) refreshTitle(c *call) (any, error) {
	key := c.r.PathValue("key")
	if !ownKeyRE.MatchString(key) {
		return nil, bad("Only titles on your own server can be refreshed here.")
	}
	p := a.plex(c.u)
	var before int64
	a.st.db.QueryRow(`SELECT updated_at FROM items WHERE key=?`, key).Scan(&before)
	if err := p.call(c.r.Context(), "PUT", "/library/metadata/"+key+"/refresh", nil, nil); err != nil {
		return nil, err
	}
	go a.recopy(c.u, p, key, before)
	return map[string]bool{"ok": true}, nil
}

// recopy waits a little for Plex to change a title, then copies it, with its
// seasons and episodes, as the full copy would.
func (a *app) recopy(u *user, p *plexClient, key string, before int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var it *plexItem
	for try := 0; try < 24; try++ {
		select {
		case <-ctx.Done():
			return
		case <-time.After(libraryPoll):
		}
		got, err := p.item(ctx, key)
		if err != nil {
			continue
		}
		if it = got; int64(got.UpdatedAt) != before {
			break
		}
	}
	if it == nil {
		return
	}
	var sec string
	a.st.db.QueryRow(`SELECT section FROM items WHERE key=?`, key).Scan(&sec)
	if sec == "" {
		sec = p.mark + fmt.Sprint(int(it.SectionID))
	}
	items := []plexItem{*it}
	if it.Type == "show" || it.Type == "season" || it.Type == "artist" || it.Type == "album" {
		for _, kind := range []string{"/allLeaves", "/children"} {
			p.all(ctx, "/library/metadata/"+key+kind, nil, func(l []plexItem, _ int) (bool, error) {
				items = append(items, l...)
				return true, nil
			})
		}
	}
	err := a.st.tx(func(tx *sql.Tx) error {
		for i := range items {
			if err := saveItem(tx, &items[i], sec); err != nil {
				return err
			}
			// New episodes or tracks become this person's; others keep their state.
			var had int
			tx.QueryRow(`SELECT count(*) FROM state WHERE user_id=? AND key=?`, u.ID, items[i].RatingKey).Scan(&had)
			if had == 0 {
				if err := saveState(tx, u.ID, &items[i], 0); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err == nil {
		err = a.copier.details(ctx, p)
	}
	if err != nil {
		log.Printf("copy of %s after refreshing: %v", key, err)
	}
}
