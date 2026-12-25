package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// What an answer may hold, checked in one place.
//
// Two things keep a title from a person. Plex does not give it to them (a
// library not shared, or a rating or label limit on a managed account: see
// guard.go), or BackTrackarr hides its library from them. Either way it
// never shows for them here: not in Home's rows, search, lists, For you,
// related titles or anything else an app is sent, and opening it is refused.
// Every request and every answer of the API passes through this one filter,
// so a new page can't forget it. The owner is not filtered: Plex gives the
// owner everything on their own server.

// cleanOff is for the tests alone: with the answers left as each page made
// them, they check that every page is right by itself as well.
var cleanOff bool

var metaKeyRE = regexp.MustCompile(`/library/metadata/(\d{1,12})`)

// itemFields are the fields that name a title, in anything the API sends.
var itemFields = []string{"key", "ratingKey", "showKey", "parentKey", "grandparentKey", "albumKey", "artistKey", "show_key"}

// pictureFields hold a picture's or a file's address at Plex, which names the title.
var pictureFields = []string{"thumb", "art", "path", "url", "poster", "banner", "showThumb", "parentThumb", "grandparentThumb", "lib_thumb"}

// keyLists are fields that hold many titles' keys.
var keyLists = map[string]bool{"keys": true, "Keys": true}

// sectionFields name a library.
var sectionFields = []string{"librarySectionID", "section", "sectionId", "section_id"}

type hider struct {
	a      *app
	u      *user
	libs   map[string]bool // hidden library ids
	memo   map[string]bool // title key → kept from this person
	not    map[string]bool // title key → in the copy, but Plex didn't give it to them
	titles map[string]bool // names of hidden libraries, for the library choice
}

// hiderFor is nil for the owner only.
func (a *app) hiderFor(u *user) *hider {
	if u == nil || u.Owner {
		return nil
	}
	return &hider{a: a, u: u, libs: a.hiddenFor(u), memo: map[string]bool{}, not: map[string]bool{}}
}

// notTheirs says whether a title is in the copy without Plex having given it
// to this person. What the copy doesn't have at all is Plex's to answer for,
// asked as this person.
func (h *hider) notTheirs(k string) bool {
	if k == "" || !keyRE.MatchString(k) {
		return false
	}
	if v, ok := h.not[k]; ok {
		return v
	}
	var known, theirs bool
	h.a.st.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM items WHERE key=?1),EXISTS(SELECT 1 FROM state WHERE user_id=?2 AND key=?1)`, k, h.u.ID).Scan(&known, &theirs)
	h.not[k] = known && !theirs
	return h.not[k]
}

// key says whether a title is kept from this person: Plex didn't give it to
// them, or it belongs to a hidden library. Episodes, seasons, albums and
// tracks carry their library like the show or artist does.
func (h *hider) key(k string) bool {
	if k == "" || !keyRE.MatchString(k) {
		return false
	}
	if v, ok := h.memo[k]; ok {
		return v
	}
	if h.notTheirs(k) {
		h.memo[k] = true
		return true
	}
	if len(h.libs) == 0 {
		h.memo[k] = false
		return false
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

// refuses says whether a request opens something kept from this person: by
// its address, or by a title named in what it sends.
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
	for _, v := range []string{r.URL.Path, q.Get("p"), q.Get("path"), q.Get("url")} {
		if h.path(v) {
			return true
		}
	}
	return h.sent(r)
}

var collectionKeyRE = regexp.MustCompile(`/library/collections/(\d{1,12})`)

// path says whether a Plex address (a picture's, mostly) belongs to a title
// kept from this person, or to a collection that isn't one of theirs.
func (h *hider) path(v string) bool {
	if !strings.Contains(v, "/library/") {
		return false
	}
	mark := markRE.FindString(v)
	for _, m := range metaKeyRE.FindAllStringSubmatch(v, -1) {
		if h.key(mark + m[1]) {
			return true
		}
	}
	for _, m := range collectionKeyRE.FindAllStringSubmatch(v, -1) {
		var n int
		h.a.st.db.QueryRow(`SELECT count(*) FROM lists WHERE user_id=? AND source_key=?`, h.u.ID, mark+m[1]).Scan(&n)
		if n == 0 {
			return true
		}
	}
	return false
}

// sent reads what a request sends, when it is JSON, and says whether it names
// a title kept from this person. A list of many (an app saying what it has
// downloaded, say) is left to the page it is for, and to the answer's filter.
func (h *hider) sent(r *http.Request) bool {
	if r.Body == nil || r.Method == "GET" || r.Method == "HEAD" {
		return false
	}
	const most = 1 << 20
	b, err := io.ReadAll(io.LimitReader(r.Body, most+1))
	r.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(b), r.Body), r.Body}
	if err != nil || len(b) > most || len(b) == 0 || b[0] != '{' {
		return false
	}
	var x any
	if json.Unmarshal(b, &x) != nil {
		return false
	}
	return h.names(x)
}

func (h *hider) names(x any) bool {
	m, ok := x.(map[string]any)
	if !ok {
		return false
	}
	for k, v := range m {
		if s, ok := v.(string); ok {
			for _, f := range itemFields {
				if strings.EqualFold(k, f) && h.key(s) {
					return true
				}
			}
		} else if h.names(v) {
			return true
		}
	}
	return false
}

// clean takes out of an answer everything kept from this person.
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
		for _, f := range pictureFields {
			if s, ok := m[f].(string); ok && h.path(s) {
				return true
			}
		}
	case string:
		return h.titles != nil && h.titles[strings.ToLower(m)]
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
			if ks, ok := e.([]any); ok && keyLists[k] {
				kept := ks[:0]
				for _, x := range ks {
					if s, ok := x.(string); !ok || !h.key(s) {
						kept = append(kept, x)
					}
				}
				v[k] = kept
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
