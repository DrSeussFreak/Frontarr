package main

// More of Plex's own "Edit": dates, tags (genres, labels, collections,
// people), logos, a picture from a link, analysing, deleting a file, and
// changing several titles at once. The owner only, on the owner's server.

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// checkField refuses values Plex would take badly.
func checkField(id, v string) error {
	switch {
	case id == "year" && v != "":
		if n, err := strconv.Atoi(v); err != nil || n < 1800 || n > 2200 {
			return bad("A year is four digits, like 1994.")
		}
	case id == "originallyAvailableAt" && v != "":
		if t, err := time.Parse("2006-01-02", v); err != nil || t.Year() < 1800 || t.Year() > 2200 {
			return bad("A date is written like 1994-06-24.")
		}
	}
	return nil
}

// Tags each kind of title has, as Plex names them when editing.
var tagFieldsOf = map[string][]string{
	"movie":   {"genre", "label", "collection", "director", "writer", "producer", "actor", "country"},
	"show":    {"genre", "label", "collection", "actor"},
	"season":  {"label", "collection"},
	"episode": {"director", "writer", "label"},
	"artist":  {"genre", "style", "mood", "country", "label", "collection"},
	"album":   {"genre", "style", "mood", "label", "collection"},
	"track":   {"mood", "label"},
}

// Where each tag list is in Plex's answer, and what it is called here.
var tagKeys = map[string]string{"genre": "Genre", "label": "Label", "collection": "Collection", "director": "Director", "writer": "Writer",
	"producer": "Producer", "actor": "Role", "country": "Country", "style": "Style", "mood": "Mood"}
var tagLabels = map[string]string{"genre": "Genres", "label": "Labels", "collection": "Collections", "director": "Directors", "writer": "Writers",
	"producer": "Producers", "actor": "Cast", "country": "Countries", "style": "Styles", "mood": "Moods"}

type metaTag struct {
	Tag  string `json:"tag"`
	Role string `json:"role,omitempty"`
}

type metaTagList struct {
	ID     string    `json:"id"`
	Label  string    `json:"label"`
	Tags   []metaTag `json:"tags"`
	Locked bool      `json:"locked"`
	Roles  bool      `json:"roles,omitempty"` // each name can have a part played
}

func (r *metaRecord) tags(id string) []metaTag {
	var out []metaTag
	if raw, ok := r.raw[tagKeys[id]]; ok {
		var l []metaTag
		if json.Unmarshal(raw, &l) == nil {
			for _, t := range l {
				if t.Tag != "" {
					out = append(out, t)
				}
			}
		}
	}
	if out == nil {
		out = []metaTag{}
	}
	return out
}

func (r *metaRecord) tagLists() []metaTagList {
	out := []metaTagList{}
	for _, id := range tagFieldsOf[r.Type] {
		out = append(out, metaTagList{ID: id, Label: tagLabels[id], Tags: r.tags(id), Locked: r.locked(id) || id == "actor" && r.locked("role"), Roles: id == "actor"})
	}
	return out
}

// files lists a title's files, for deleting one.
func (r *metaRecord) files() []map[string]any {
	var media []struct {
		ID         num    `json:"id"`
		Resolution string `json:"videoResolution"`
		Container  string `json:"container"`
		Part       []struct {
			File string `json:"file"`
			Size num    `json:"size"`
		} `json:"Part"`
	}
	out := []map[string]any{}
	if raw, ok := r.raw["Media"]; ok && json.Unmarshal(raw, &media) == nil {
		for _, m := range media {
			var size int64
			name := ""
			for _, p := range m.Part {
				size += int64(p.Size)
				if name == "" {
					name = path.Base(strings.ReplaceAll(p.File, "\\", "/"))
				}
			}
			out = append(out, map[string]any{"id": int64(m.ID), "name": name, "size": size, "resolution": m.Resolution, "container": m.Container})
		}
	}
	return out
}

// tagQuery adds one tag list to an edit: the tags given are set, those in
// drop removed, and the list locked so Plex keeps it.
func tagQuery(q url.Values, id string, set []metaTag, drop []string) {
	for i, t := range set {
		n := id + "[" + strconv.Itoa(i) + "]"
		q.Set(n+".tag.tag", t.Tag)
		if id == "actor" && t.Role != "" {
			q.Set(n+".tagging.text", t.Role)
		}
	}
	if len(drop) > 0 {
		// Plex reads each name escaped, then joined with commas.
		esc := make([]string, len(drop))
		for i, d := range drop {
			esc[i] = url.PathEscape(d)
		}
		q.Set(id+"[].tag.tag-", strings.Join(esc, ","))
	}
	q.Set(id+".locked", "1")
}

// cleanTags trims, drops empty and repeated names, and refuses silly ones.
func cleanTags(in []metaTag) ([]metaTag, error) {
	if len(in) > 500 {
		return nil, bad("That's too many.")
	}
	out := []metaTag{}
	seen := map[string]bool{}
	for _, t := range in {
		t.Tag, t.Role = strings.TrimSpace(t.Tag), strings.TrimSpace(t.Role)
		if t.Tag == "" || seen[strings.ToLower(t.Tag)] {
			continue
		}
		if len(t.Tag) > 200 || len(t.Role) > 200 {
			return nil, bad("A name is too long.")
		}
		seen[strings.ToLower(t.Tag)] = true
		out = append(out, t)
	}
	return out, nil
}

// metaTags replaces one tag list, such as the genres or the cast, and locks it;
// or unlocks it, so Plex fills it in again at the next refresh.
func (a *app) metaTags(c *call) (any, error) {
	var in struct {
		Field  string
		Tags   []metaTag
		Unlock bool
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	p, key, rec, err := a.ownTitle(c)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(tagFieldsOf[rec.Type], in.Field) {
		return nil, bad("That can't be changed for this title.")
	}
	q := url.Values{"type": {metaTypes[rec.Type]}, "id": {key}}
	if in.Unlock {
		q.Set(in.Field+".locked", "0")
	} else {
		set, err := cleanTags(in.Tags)
		if err != nil {
			return nil, err
		}
		var drop []string
		for _, t := range rec.tags(in.Field) {
			if !slices.ContainsFunc(set, func(x metaTag) bool { return strings.EqualFold(x.Tag, t.Tag) }) {
				drop = append(drop, t.Tag)
			}
		}
		tagQuery(q, in.Field, set, drop)
	}
	if err := p.call(c.r.Context(), "PUT", "/library/sections/"+strconv.Itoa(int(rec.SectionID))+"/all", q, nil); err != nil {
		return nil, err
	}
	a.recopyNow(c.r.Context(), p, key)
	return map[string]bool{"ok": true}, nil
}

// metaLink has Plex fetch a picture from a web address. Only ordinary public
// web addresses: never one on the home network or this computer.
func (a *app) metaLink(c *call) (any, error) {
	kind, err := pictureKind(c)
	if err != nil {
		return nil, err
	}
	var in struct{ URL string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if err := publicLink(in.URL); err != nil {
		return nil, err
	}
	p, key, _, err := a.ownTitle(c)
	if err != nil {
		return nil, err
	}
	if err := p.call(c.r.Context(), "POST", "/library/metadata/"+key+"/"+kind+"s", url.Values{"url": {in.URL}}, nil); err != nil {
		return nil, err
	}
	a.recopyNow(c.r.Context(), p, key)
	return map[string]bool{"ok": true}, nil
}

func publicLink(s string) error {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || len(s) > 2000 {
		return bad("Paste a picture's web address, starting with https://")
	}
	h := strings.ToLower(u.Hostname())
	if ip := net.ParseIP(h); ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()) || h == "localhost" || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".lan") || !strings.Contains(h, ".") {
		return bad("That address is on a private network. Use a picture on the web.")
	}
	return nil
}

// metaAnalyze has Plex look at a title's files again (length, codecs, loudness).
func (a *app) metaAnalyze(c *call) (any, error) {
	p, key, _, err := a.ownTitle(c)
	if err != nil {
		return nil, err
	}
	if err := p.call(c.r.Context(), "PUT", "/library/metadata/"+key+"/analyze", nil, nil); err != nil {
		return nil, err
	}
	go a.recopyLater(c.u, key)
	return map[string]bool{"ok": true}, nil
}

// metaDeleteFile deletes one of a title's files from the disk, through Plex.
// Plex allows it only when "Allow media deletion" is on in its settings.
func (a *app) metaDeleteFile(c *call) (any, error) {
	var in struct{ Media int64 }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	p, key, rec, err := a.ownTitle(c)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(rec.files(), func(f map[string]any) bool { return f["id"] == in.Media }) || in.Media <= 0 {
		return nil, bad("That file isn't there any more.")
	}
	if err := p.call(c.r.Context(), "DELETE", "/library/metadata/"+key+"/media/"+strconv.FormatInt(in.Media, 10), nil, nil); err != nil {
		if errors.Is(err, errUnauthorized) {
			return nil, bad("Plex refused. Turn on \"Allow media deletion\" in Plex's settings (Library), then try again.")
		}
		return nil, err
	}
	a.recopyNow(c.r.Context(), p, key)
	return map[string]bool{"ok": true}, nil
}

// Words that can be set on several titles at once; titles and descriptions
// belong to one title each.
var batchFields = []string{"year", "contentRating", "studio", "originallyAvailableAt"}

// metaBatch changes several titles of one kind, in one library, at once:
// some words, and tags added or taken away.
func (a *app) metaBatch(c *call) (any, error) {
	var in struct {
		Keys        []string
		Values      map[string]string
		Add, Remove map[string][]string
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if len(in.Keys) == 0 || len(in.Keys) > 500 {
		return nil, bad("Choose between 1 and 500 titles.")
	}
	var p *plexClient
	var kind string
	section := -1
	for _, k := range in.Keys {
		pp, _, rec, err := a.ownTitleKey(c, k)
		if err != nil {
			return nil, err
		}
		if kind == "" {
			p, kind, section = pp, rec.Type, int(rec.SectionID)
		} else if rec.Type != kind || int(rec.SectionID) != section {
			return nil, bad("Choose titles of one kind, from one library.")
		}
	}
	q := url.Values{"type": {metaTypes[kind]}, "id": {strings.Join(in.Keys, ",")}}
	for id, v := range in.Values {
		if !slices.Contains(batchFields, id) || !slices.Contains(metaFieldsOf[kind], id) {
			return nil, bad("That can't be changed on several titles at once.")
		}
		v = strings.TrimSpace(v)
		if err := checkField(id, v); err != nil {
			return nil, err
		}
		if len(v) > 1000 {
			return nil, bad(metaLabels[id] + " is too long.")
		}
		q.Set(id+".value", v)
		q.Set(id+".locked", "1")
	}
	fields := map[string]bool{}
	for id := range in.Add {
		fields[id] = true
	}
	for id := range in.Remove {
		fields[id] = true
	}
	for id := range fields {
		if !slices.Contains(tagFieldsOf[kind], id) || id == "actor" {
			return nil, bad("That can't be changed on several titles at once.")
		}
		var add []metaTag
		for _, t := range in.Add[id] {
			add = append(add, metaTag{Tag: t})
		}
		set, err := cleanTags(add)
		if err != nil {
			return nil, err
		}
		var drop []string
		for _, t := range in.Remove[id] {
			if t = strings.TrimSpace(t); t != "" {
				drop = append(drop, t)
			}
		}
		tagQuery(q, id, set, drop)
	}
	if len(q) == 2 {
		return nil, bad("Nothing was changed.")
	}
	if err := p.call(c.r.Context(), "PUT", "/library/sections/"+strconv.Itoa(section)+"/all", q, nil); err != nil {
		return nil, err
	}
	for _, k := range in.Keys {
		a.recopyNow(c.r.Context(), p, k)
	}
	return map[string]any{"ok": true, "changed": len(in.Keys)}, nil
}
