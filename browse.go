package main

import (
	"encoding/base64"
	"slices"
	"strings"
)

// Plex's own folder browser: the folders the computer running Plex can see,
// for choosing a library's folders without typing them. It only reads.

type plexFolder struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

// browseFolders lists the folders inside one folder on the Plex server, or
// the drives and starting places when no folder is named.
func (a *app) browseFolders(c *call) (any, error) {
	at := strings.TrimSpace(c.r.FormValue("path"))
	if len(at) > 1000 || strings.ContainsAny(at, "\r\n\x00") {
		return nil, bad("That folder can't be read.")
	}
	path := "/services/browse"
	if at != "" {
		path += "/" + base64.StdEncoding.EncodeToString([]byte(at))
	}
	var r struct {
		MediaContainer struct {
			Path []struct{ Path, Title string }
		}
	}
	if err := a.plex(c.u).call(c.r.Context(), "GET", path, nil, &r); err != nil {
		return nil, err
	}
	out := []plexFolder{}
	for _, f := range r.MediaContainer.Path {
		if f.Path == "" {
			continue
		}
		if f.Title == "" {
			f.Title = f.Path
		}
		out = append(out, plexFolder{f.Path, f.Title})
	}
	slices.SortFunc(out, func(x, y plexFolder) int { return strings.Compare(strings.ToLower(x.Title), strings.ToLower(y.Title)) })
	return map[string]any{"path": at, "up": folderAbove(at), "folders": out}, nil
}

// folderAbove is the folder one step up, the way Plex's computer writes it:
// "/data/films" gives "/data", "D:\Films\Kids" gives "D:\Films", and the top
// of a drive gives "" (the list of drives and starting places).
func folderAbove(p string) string {
	sep := "/"
	if strings.Contains(p, `\`) && !strings.HasPrefix(p, "/") {
		sep = `\`
	}
	t := strings.TrimRight(p, sep)
	i := strings.LastIndex(t, sep)
	switch {
	case t == "" || i < 0:
		return ""
	case i == 0:
		if t == sep || len(t) == 1 {
			return ""
		}
		return sep
	case sep == `\` && i == 2 && len(t) > 3 && t[1] == ':':
		return t[:3] // D:\
	}
	return t[:i]
}
