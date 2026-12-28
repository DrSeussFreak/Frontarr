package main

import (
	"net/url"
	"regexp"
	"strings"
)

// Browsing a library by its folders on disk, as Plex shows them. Plex lists a
// library's top folders at /library/sections/{id}/folder and each folder
// below with ?parent=; only those addresses are passed on.

type folder struct {
	Title string `json:"title"`
	Key   string `json:"key"`
}

var parentRE = regexp.MustCompile(`^\d{1,12}$`)

// folderPath checks a folder key Plex gave and rebuilds it from its parts,
// so nothing but a folder of this library can be asked for.
func folderPath(raw, key string) (string, url.Values, bool) {
	base := "/library/sections/" + raw + "/folder"
	if key == "" {
		return base, nil, true
	}
	u, err := url.Parse(key)
	if err != nil || u.Path != base || u.Scheme != "" || u.Host != "" || u.Fragment != "" {
		return "", nil, false
	}
	q := u.Query()
	if len(q) == 0 {
		return base, nil, true
	}
	if len(q) != 1 || len(q["parent"]) != 1 || !parentRE.MatchString(q.Get("parent")) {
		return "", nil, false
	}
	return base, url.Values{"parent": {q.Get("parent")}}, true
}

func (a *app) folders(c *call) (any, error) {
	section := c.r.FormValue("section")
	if !keyRE.MatchString(section) || !a.canSee(c.u, section) {
		return nil, errNotFound
	}
	p, err := a.plexFor(c.u, section)
	if err != nil {
		return nil, err
	}
	raw := strings.TrimPrefix(section, p.mark)
	path, q, ok := folderPath(raw, c.r.FormValue("key"))
	if !ok {
		return nil, bad("That folder can't be opened here.")
	}
	if q == nil {
		q = url.Values{}
	}
	q.Set("X-Plex-Container-Size", "100000")
	mc, err := p.get(c.r.Context(), path, q)
	if err != nil {
		return nil, err
	}
	out := struct {
		Folders []folder `json:"folders"`
		Items   []card   `json:"items"`
	}{[]folder{}, []card{}}
	add := func(k, title string) {
		if k == "" {
			return
		}
		if !strings.HasPrefix(k, "/") { // some Plex versions answer relative to the library
			k = "/library/sections/" + raw + "/" + k
		}
		if _, _, ok := folderPath(raw, k); ok && title != "" {
			out.Folders = append(out.Folders, folder{title, k})
		}
	}
	for _, d := range mc.Directory {
		add(d.Key, d.Title)
	}
	// Plex may also list folders among the titles; those have no number.
	for _, it := range mc.Metadata {
		if it.RatingKey == "" {
			add(it.Key, it.Title)
		}
	}
	// What the local copy has shows as usual; anything else plainly.
	var keys []string
	for _, it := range mc.Metadata {
		if it.RatingKey != "" {
			keys = append(keys, it.RatingKey)
		}
	}
	known := map[string]card{}
	if len(keys) > 0 {
		cs, err := a.st.cardsByKeys(c.u.ID, keys)
		if err != nil {
			return nil, err
		}
		for _, cd := range cs {
			known[cd.Key] = cd
		}
	}
	for _, it := range mc.Metadata {
		if it.RatingKey == "" {
			continue
		}
		if cd, ok := known[it.RatingKey]; ok {
			out.Items = append(out.Items, cd)
		} else {
			out.Items = append(out.Items, card{Key: it.RatingKey, Type: it.Type, Title: it.Title, Thumb: it.Thumb, Year: int(it.Year), Plain: true})
		}
	}
	return out, nil
}

// canSee says whether this person's copy has the library.
func (a *app) canSee(u *user, section string) bool {
	for _, s := range a.sections(u) {
		if s["id"] == section {
			return true
		}
	}
	return false
}
