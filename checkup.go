package main

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The library checkup looks through the copy for things worth fixing:
// the same film twice, gaps between episodes, small pictures and titles
// without subtitles. Plex isn't asked; everything comes from the copy.

const checkupMax = 500

type checkRow struct {
	Key     string      `json:"key"`
	Title   string      `json:"title"`
	Year    int         `json:"year,omitempty"`
	Library string      `json:"library"`
	Note    string      `json:"note"`
	Copies  []checkCopy `json:"copies,omitempty"`
}

type checkCopy struct {
	Key     string `json:"key"`
	Library string `json:"library"`
	Note    string `json:"note"`
}

func (a *app) checkupRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/checkup", a.api(true, ownerOnly(a.checkup)))
}

var ownSection = regexp.MustCompile(`^\d+$`)

func (a *app) checkup(c *call) (any, error) {
	kind, only := c.r.FormValue("kind"), c.r.FormValue("section")
	// The owner's own libraries of films and shows; a friend's server isn't theirs to fix.
	names := map[string]string{}
	var libs []map[string]string
	for _, s := range a.sections(c.u) {
		if ownSection.MatchString(s["id"]) && (s["type"] == "movie" || s["type"] == "show") && s["kind"] != "audiobook" {
			names[s["id"]] = s["title"]
			libs = append(libs, map[string]string{"id": s["id"], "title": s["title"], "type": s["type"]})
		}
	}
	if only != "" {
		if names[only] == "" {
			return nil, bad("That library can't be checked.")
		}
		names = map[string]string{only: names[only]}
	}
	secs := make([]any, 0, len(names))
	for id := range names {
		secs = append(secs, id)
	}
	in := "i.section IN (''" + strings.Repeat(",?", len(secs)) + ")"
	var rows []checkRow
	unknown := 0
	var err error
	switch kind {
	case "duplicates":
		rows, err = a.duplicates(in, secs, names)
	case "missing":
		rows, err = a.missingEpisodes(in, secs, names)
	case "quality":
		rows, err = a.lowQuality(in, secs, names)
	case "subtitles":
		rows, unknown, err = a.noSubtitles(in, secs, names)
	default:
		return nil, bad("Pick something to check.")
	}
	if err != nil {
		return nil, err
	}
	total := len(rows)
	if total > checkupMax {
		rows = rows[:checkupMax]
	}
	if rows == nil {
		rows = []checkRow{}
	}
	return map[string]any{"kind": kind, "total": total, "rows": rows, "unknown": unknown, "libraries": libs}, nil
}

// quality is how tall the picture is, worked out from what Plex calls it.
const qualitySQL = `CASE WHEN lower(ifnull(i.resolution,''))='sd' THEN 480 WHEN lower(ifnull(i.resolution,'')) IN('4k','2160') THEN 2160 WHEN lower(ifnull(i.resolution,''))='2k' THEN 1440
 WHEN ifnull(i.resolution,'') GLOB '[0-9]*' THEN CAST(i.resolution AS INT) WHEN ifnull(i.height,0)>0 THEN i.height ELSE 0 END`

func qualityWord(res string, q int) string {
	switch {
	case strings.EqualFold(res, "sd"):
		return "SD"
	case q == 2160:
		return "4K"
	case q > 0:
		return strconv.Itoa(q) + "p"
	}
	return "unknown size"
}

func episodeName(show string, season, episode int, title string) string {
	return fmt.Sprintf("%s · S%d E%d · %s", show, season, episode, title)
}

func (a *app) duplicates(in string, secs []any, names map[string]string) ([]checkRow, error) {
	r, err := a.st.db.Query(`SELECT i.key,i.title,ifnull(i.year,0),i.section,ifnull(i.guid,''),ifnull(i.versions,0),ifnull(i.resolution,''),`+qualitySQL+`
 FROM items i WHERE i.type='movie' AND `+in+` ORDER BY i.sort_title,i.year,i.key`, secs...)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	type film struct {
		key, title, section, guid, res string
		year, versions, q              int
	}
	var films []film
	for r.Next() {
		var f film
		if err := r.Scan(&f.key, &f.title, &f.year, &f.section, &f.guid, &f.versions, &f.res, &f.q); err != nil {
			return nil, err
		}
		films = append(films, f)
	}
	if err := r.Err(); err != nil {
		return nil, err
	}
	// The same film is the same Plex match, or else the same name and year.
	parent := make([]int, len(films))
	for i := range parent {
		parent[i] = i
	}
	var root func(int) int
	root = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	seen := map[string]int{}
	join := func(id string, i int) {
		if j, ok := seen[id]; ok {
			parent[root(i)] = root(j)
		} else {
			seen[id] = i
		}
	}
	for i, f := range films {
		join("t|"+strings.ToLower(strings.TrimSpace(f.title))+"|"+strconv.Itoa(f.year), i)
		if f.guid != "" && !strings.HasPrefix(f.guid, "local://") {
			join("g|"+f.guid, i)
		}
	}
	group := map[int][]film{}
	var order []int
	for i, f := range films {
		r := root(i)
		if _, ok := group[r]; !ok {
			order = append(order, r)
		}
		group[r] = append(group[r], f)
	}
	var out []checkRow
	for _, id := range order {
		g := group[id]
		copies := 0
		for _, f := range g {
			copies += max(f.versions, 1)
		}
		if copies < 2 {
			continue
		}
		row := checkRow{Key: g[0].key, Title: g[0].title, Year: g[0].year, Library: names[g[0].section], Note: strconv.Itoa(copies) + " copies"}
		for _, f := range g {
			note := qualityWord(f.res, f.q)
			if f.versions > 1 {
				note = strconv.Itoa(f.versions) + " files in one title"
			}
			row.Copies = append(row.Copies, checkCopy{Key: f.key, Library: names[f.section], Note: note})
		}
		out = append(out, row)
	}
	// Episodes kept twice show up as one episode with two files.
	r2, err := a.st.db.Query(`SELECT i.key,i.show_title,i.season,i.episode,i.title,i.section,i.versions FROM items i
 WHERE i.type='episode' AND ifnull(i.versions,0)>1 AND `+in+` ORDER BY i.show_title COLLATE NOCASE,i.season,i.episode`, secs...)
	if err != nil {
		return nil, err
	}
	defer r2.Close()
	for r2.Next() {
		var key, show, title, sec string
		var season, ep, v int
		if err := r2.Scan(&key, &show, &season, &ep, &title, &sec, &v); err != nil {
			return nil, err
		}
		out = append(out, checkRow{Key: key, Title: episodeName(show, season, ep, title), Library: names[sec], Note: strconv.Itoa(v) + " copies"})
	}
	return out, r2.Err()
}

func (a *app) missingEpisodes(in string, secs []any, names map[string]string) ([]checkRow, error) {
	r, err := a.st.db.Query(`SELECT i.show_key,ifnull(s.title,i.show_title),ifnull(s.year,0),i.section,i.season,i.episode FROM items i LEFT JOIN items s ON s.key=i.show_key
 WHERE i.type='episode' AND i.season>0 AND i.episode>0 AND `+in+` ORDER BY ifnull(s.sort_title,i.show_title) COLLATE NOCASE,i.show_key,i.season,i.episode`, secs...)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var out []checkRow
	var cur *checkRow
	var parts []string
	season, last := -1, 0
	have := map[int]bool{}
	endSeason := func() {
		if season < 0 {
			return
		}
		var gone []string
		for n := 1; n < last; n++ {
			if !have[n] {
				gone = append(gone, strconv.Itoa(n))
			}
		}
		if len(gone) > 0 {
			if len(gone) > 30 {
				gone = append(gone[:30], "and "+strconv.Itoa(len(gone)-30)+" more")
			}
			parts = append(parts, fmt.Sprintf("Season %d: %s missing", season, strings.Join(gone, ", ")))
		}
		season, last, have = -1, 0, map[int]bool{}
	}
	endShow := func() {
		endSeason()
		if cur != nil && len(parts) > 0 {
			cur.Note = strings.Join(parts, " · ")
			out = append(out, *cur)
		}
		cur, parts = nil, nil
	}
	for r.Next() {
		var key, title, sec string
		var year, s, e int
		if err := r.Scan(&key, &title, &year, &sec, &s, &e); err != nil {
			return nil, err
		}
		if cur == nil || cur.Key != key {
			endShow()
			cur = &checkRow{Key: key, Title: title, Year: year, Library: names[sec]}
		}
		if s != season {
			endSeason()
			season = s
		}
		have[e], last = true, max(last, e)
	}
	endShow()
	return out, r.Err()
}

func (a *app) lowQuality(in string, secs []any, names map[string]string) ([]checkRow, error) {
	r, err := a.st.db.Query(`SELECT * FROM (SELECT i.key,i.type,i.title,ifnull(i.year,0),ifnull(i.show_title,''),ifnull(i.season,0),ifnull(i.episode,0),i.section,ifnull(i.resolution,''),`+qualitySQL+` q
 FROM items i WHERE i.type IN('movie','episode') AND `+in+`) WHERE q>0 AND q<720 ORDER BY q,title COLLATE NOCASE`, secs...)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var out []checkRow
	for r.Next() {
		var key, typ, title, show, sec, res string
		var year, season, ep, q int
		if err := r.Scan(&key, &typ, &title, &year, &show, &season, &ep, &sec, &res, &q); err != nil {
			return nil, err
		}
		row := checkRow{Key: key, Title: title, Year: year, Library: names[sec], Note: qualityWord(res, q)}
		if typ == "episode" {
			row.Title, row.Year = episodeName(show, season, ep, title), 0
		}
		out = append(out, row)
	}
	if err := r.Err(); err != nil {
		return nil, err
	}
	// Grouped by library, worst first within each.
	slices.SortStableFunc(out, func(x, y checkRow) int { return strings.Compare(x.Library, y.Library) })
	return out, nil
}

// noSubtitles covers only titles whose full record is in the copy: the
// library lists Plex sends don't say which subtitles there are.
func (a *app) noSubtitles(in string, secs []any, names map[string]string) ([]checkRow, int, error) {
	var unknown int
	if err := a.st.db.QueryRow(`SELECT count(*) FROM items i WHERE i.type IN('movie','episode') AND ifnull(i.detail_at,0)=0 AND `+in, secs...).Scan(&unknown); err != nil {
		return nil, 0, err
	}
	// Films one by one; episodes per show, since a show is usually all or nothing.
	r, err := a.st.db.Query(`SELECT CASE i.type WHEN 'episode' THEN i.show_key ELSE i.key END k,i.type,
 CASE i.type WHEN 'episode' THEN ifnull(s.title,i.show_title) ELSE i.title END t,CASE i.type WHEN 'episode' THEN ifnull(s.year,0) ELSE ifnull(i.year,0) END,i.section,count(*),
 (SELECT count(*) FROM items x WHERE x.show_key=i.show_key AND x.type='episode' AND i.type='episode')
 FROM items i LEFT JOIN items s ON s.key=i.show_key AND i.type='episode'
 WHERE i.type IN('movie','episode') AND ifnull(i.detail_at,0)>0 AND `+in+`
 AND NOT EXISTS(SELECT 1 FROM tags g WHERE g.key=i.key AND g.kind IN('subtitleFormat','subtitleLanguage'))
 GROUP BY k ORDER BY i.section,t COLLATE NOCASE`, secs...)
	if err != nil {
		return nil, 0, err
	}
	defer r.Close()
	var out []checkRow
	for r.Next() {
		var key, typ, title, sec string
		var year, n, all int
		if err := r.Scan(&key, &typ, &title, &year, &sec, &n, &all); err != nil {
			return nil, 0, err
		}
		note := "No subtitles"
		if typ == "episode" {
			if n == all {
				note = "No subtitles on any episode"
			} else {
				note = fmt.Sprintf("No subtitles on %d of %d episodes", n, all)
			}
		}
		out = append(out, checkRow{Key: key, Title: title, Year: year, Library: names[sec], Note: note})
	}
	return out, unknown, r.Err()
}
