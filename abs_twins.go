package main

import (
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

// The same audiobook in Plex and in Audiobookshelf is shown once, in the
// Audiobookshelf library, and its page lets you choose which one plays. Books
// that are only in Plex come after Audiobookshelf's own, so one page has
// every audiobook.

var absEdition = regexp.MustCompile(`(?i)[\(\[][^\)\]]*(unabridged|abridged|audiobook|edition|narrated|read by)[^\)\]]*[\)\]]`)

// absWords is a name reduced to its letters and digits, to compare by.
func absWords(s string) string {
	s = strings.ToLower(absEdition.ReplaceAllString(s, ""))
	s = strings.TrimPrefix(strings.TrimSpace(s), "the ")
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}

// absSameBook: the same title, and one author's name inside the other's. A
// missing author isn't enough to call two books the same.
func absSameBook(title1, author1, title2, author2 string) bool {
	t1, a1, a2 := absWords(title1), absWords(author1), absWords(author2)
	return t1 != "" && t1 == absWords(title2) && a1 != "" && a2 != "" && (strings.Contains(a1, a2) || strings.Contains(a2, a1))
}

// absPlexBooks are the Plex audiobooks this person can see, by title.
func (a *app) absPlexBooks(u *user) ([]card, map[string][]card) {
	var ids []any
	for _, s := range a.sections(u) {
		if s["kind"] == "audiobook" && ownSection.MatchString(s["id"]) {
			ids = append(ids, s["id"])
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	cs, err := a.st.cards(`SELECT `+cardCols+` FROM items i JOIN state s ON s.key=i.key AND s.user_id=? WHERE i.type='album' AND i.section IN(?`+strings.Repeat(",?", len(ids)-1)+`) ORDER BY i.sort_title`, append([]any{u.ID}, ids...)...)
	if err != nil {
		return nil, nil
	}
	by := map[string][]card{}
	for _, c := range cs {
		by[absWords(c.Title)] = append(by[absWords(c.Title)], c)
	}
	return cs, by
}

func absTwin(by map[string][]card, k shelfCard) string {
	if k.Kind != "book" {
		return ""
	}
	for _, p := range by[absWords(k.Title)] {
		if absSameBook(k.Title, k.Author, p.Title, p.Show) {
			return p.Key
		}
	}
	return ""
}

var absTitles = struct {
	sync.Mutex
	at map[string]time.Time
	m  map[string][]absItem
}{at: map[string]time.Time{}, m: map[string][]absItem{}}

// absPlexOnly are the Plex audiobooks an Audiobookshelf library doesn't have.
func (a *app) absPlexOnly(c *call, lib string) []card {
	all, _ := a.absPlexBooks(c.u)
	if len(all) == 0 {
		return nil
	}
	key := a.btkFor(c.u).As + "/" + lib
	absTitles.Lock()
	have, fresh := absTitles.m[key], time.Since(absTitles.at[key]) < 10*time.Minute
	absTitles.Unlock()
	if !fresh {
		var res struct {
			Results []absItem `json:"results"`
		}
		if a.absGet(c, "/libraries/"+lib+"/items", url.Values{"limit": {"0"}, "minified": {"1"}}, &res) != nil {
			return nil // better none than every one of them twice
		}
		have = res.Results
		absTitles.Lock()
		absTitles.at[key], absTitles.m[key] = time.Now(), have
		absTitles.Unlock()
	}
	by := map[string][]shelfCard{}
	for _, it := range have {
		k := it.card()
		by[absWords(k.Title)] = append(by[absWords(k.Title)], k)
	}
	out := []card{}
next:
	for _, p := range all {
		for _, k := range by[absWords(p.Title)] {
			if absSameBook(k.Title, k.Author, p.Title, p.Show) {
				continue next
			}
		}
		out = append(out, p)
	}
	return out
}
