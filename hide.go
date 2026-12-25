package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// Plex libraries BackTrackarr hides from someone never show for them here:
// not in Home's rows, search, lists, For you, related titles or anything
// else an app is sent, and opening one is refused. Every answer of the API
// passes through one filter that goes by each title's library, so a new
// page can't forget it.

var metaKeyRE = regexp.MustCompile(`/library/metadata/(\d{1,12})`)

// itemFields are the fields that name a title, in anything the API sends.
var itemFields = []string{"key", "ratingKey", "showKey", "parentKey", "grandparentKey", "albumKey", "artistKey", "show_key"}

// sectionFields name a library.
var sectionFields = []string{"librarySectionID", "section", "sectionId", "section_id"}

type hider struct {
	a      *app
	libs   map[string]bool // hidden library ids
	memo   map[string]bool // title key → hidden
	titles map[string]bool // names of hidden libraries, for the library choice
}

// hiderFor is nil for anyone with nothing hidden.
func (a *app) hiderFor(u *user) *hider {
	libs := a.hiddenFor(u)
	if len(libs) == 0 {
		return nil
	}
	return &hider{a: a, libs: libs, memo: map[string]bool{}}
}

// key says whether a title belongs to a hidden library. Episodes, seasons,
// albums and tracks carry their library like the show or artist does.
func (h *hider) key(k string) bool {
	if k == "" || !keyRE.MatchString(k) {
		return false
	}
	if v, ok := h.memo[k]; ok {
		return v
	}
	var sec, show string
	h.a.st.db.QueryRow(`SELECT COALESCE(section,''), COALESCE(show_key,'') FROM items WHERE key=?`, k).Scan(&sec, &show)
	v := h.libs[sec]
	if !v && show != "" && show != k {
		h.a.st.db.QueryRow(`SELECT COALESCE(section,'') FROM items WHERE key=?`, show).Scan(&sec)
		v = h.libs[sec]
	}
	h.memo[k] = v
	return v
}

// refuses says whether a request opens something in a hidden library.
func (h *hider) refuses(r *http.Request) bool {
	q := r.URL.Query()
	for _, k := range []string{r.PathValue("key"), q.Get("key")} {
		if h.key(k) {
			return true
		}
	}
	if h.libs[q.Get("section")] {
		return true
	}
	for _, v := range []string{r.URL.Path, q.Get("p"), q.Get("path")} {
		for _, m := range metaKeyRE.FindAllStringSubmatch(v, -1) {
			if h.key(m[1]) {
				return true
			}
		}
	}
	return false
}

// clean takes out of an answer everything that belongs to a hidden library.
func (h *hider) clean(r *http.Request, v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var x any
	if d.Decode(&x) != nil {
		return v
	}
	if r.URL.Path == "/api/smart/values" && r.URL.Query().Get("field") == "library" {
		h.titles = map[string]bool{}
		for id := range h.libs {
			var t string
			if h.a.st.db.QueryRow(`SELECT title FROM sections WHERE id=?`, id).Scan(&t) == nil {
				h.titles[strings.ToLower(t)] = true
			}
		}
	}
	return h.walk(x)
}

func (h *hider) hides(x any) bool {
	switch m := x.(type) {
	case map[string]any:
		for _, f := range itemFields {
			if s, ok := m[f].(string); ok && h.key(s) {
				return true
			}
		}
		for _, f := range sectionFields {
			if s := m[f]; s != nil && h.libs[fmt.Sprint(s)] {
				return true
			}
		}
		if s, ok := m["href"].(string); ok {
			if id, ok := strings.CutPrefix(s, "#/library/"); ok && h.libs[id] {
				return true
			}
		}
		for _, f := range []string{"thumb", "art", "path", "url"} {
			if s, ok := m[f].(string); ok {
				for _, mm := range metaKeyRE.FindAllStringSubmatch(s, -1) {
					if h.key(mm[1]) {
						return true
					}
				}
			}
		}
	case string:
		return h.titles[strings.ToLower(m)]
	}
	return false
}

func (h *hider) walk(x any) any {
	switch v := x.(type) {
	case map[string]any:
		for k, e := range v {
			if h.hides(e) {
				delete(v, k)
				continue
			}
			v[k] = h.walk(e)
		}
		return v
	case []any:
		out := v[:0]
		for _, e := range v {
			if !h.hides(e) {
				out = append(out, h.walk(e))
			}
		}
		return out
	}
	return x
}
