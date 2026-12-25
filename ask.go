package main

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Search with plain words: "90s comedies under 2 hours", "unwatched horror
// films after 2015", "short kids shows". The words are read here, with no AI
// and no cost; what was understood is said back. Words it doesn't know are
// left out, and said so.

var (
	askDecade   = regexp.MustCompile(`\b(?:(19|20)?(\d)0)'?s\b`)
	askAfter    = regexp.MustCompile(`\b(?:after|since|from|newer than)\s+((?:19|20)\d\d)\b`)
	askBefore   = regexp.MustCompile(`\b(?:before|older than|until)\s+((?:19|20)\d\d)\b`)
	askYear     = regexp.MustCompile(`\b(?:in|from)?\s*((?:19|20)\d\d)\b`)
	askUnder    = regexp.MustCompile(`\b(?:under|less than|shorter than|below|at most)\s+(\d+(?:\.\d+)?|an?|one|two|three)\s*(h|hours?|hrs?|m|min|mins|minutes?)\b`)
	askOver     = regexp.MustCompile(`\b(?:over|more than|longer than|at least)\s+(\d+(?:\.\d+)?|an?|one|two|three)\s*(h|hours?|hrs?|m|min|mins|minutes?)\b`)
	askWord     = regexp.MustCompile(`[a-z0-9'&-]+`)
	askNumbers  = map[string]float64{"a": 1, "an": 1, "one": 1, "two": 2, "three": 3}
	askGenreFor = map[string]string{"comedy": "Comedy", "comedies": "Comedy", "funny": "Comedy", "horror": "Horror", "scary": "Horror", "drama": "Drama", "dramas": "Drama", "action": "Action",
		"thriller": "Thriller", "thrillers": "Thriller", "romance": "Romance", "romantic": "Romance", "romcom": "Comedy", "animated": "Animation", "animation": "Animation", "cartoons": "Animation",
		"documentary": "Documentary", "documentaries": "Documentary", "sci-fi": "Science Fiction", "scifi": "Science Fiction", "fantasy": "Fantasy", "mystery": "Mystery", "crime": "Crime",
		"family": "Family", "kids": "Family", "children": "Family", "war": "War", "western": "Western", "westerns": "Western", "musical": "Music", "adventure": "Adventure", "history": "History", "historical": "History"}
	askSkip = map[string]bool{"a": true, "an": true, "the": true, "and": true, "or": true, "with": true, "of": true, "to": true, "me": true, "show": true, "find": true, "something": true, "some": true, "good": true, "i": true, "want": true, "like": true, "that": true, "are": true, "is": true, "in": true, "for": true, "on": true, "my": true, "from": true, "s": true}
)

type askPlan struct {
	where  []string
	args   []any
	said   []string
	order  string
	titles []string // named by the AI, best first
}

func (p *askPlan) add(w string, said string, args ...any) {
	p.where, p.args, p.said = append(p.where, w), append(p.args, args...), append(p.said, said)
}

func askMinutes(n, unit string) int {
	v, err := strconv.ParseFloat(n, 64)
	if err != nil {
		v = askNumbers[n]
	}
	if strings.HasPrefix(unit, "h") {
		v *= 60
	}
	return int(v)
}

// readAsk turns the words into conditions on items (i) and the person's state (s).
func readAsk(q string) (p askPlan, unknown []string) {
	q = " " + strings.ToLower(q) + " "
	cut := func(re *regexp.Regexp, f func(m []string)) {
		for _, m := range re.FindAllStringSubmatch(q, -1) {
			f(m)
		}
		q = re.ReplaceAllString(q, " ")
	}
	cut(askUnder, func(m []string) {
		n := askMinutes(m[1], m[2])
		p.add("i.duration>0 AND i.duration<=?", "under "+mins(n), int64(n)*60000)
	})
	cut(askOver, func(m []string) {
		n := askMinutes(m[1], m[2])
		p.add("i.duration>=?", "over "+mins(n), int64(n)*60000)
	})
	cut(askAfter, func(m []string) { y, _ := strconv.Atoi(m[1]); p.add("i.year>=?", "from "+m[1], y) })
	cut(askBefore, func(m []string) { y, _ := strconv.Atoi(m[1]); p.add("i.year>0 AND i.year<?", "before "+m[1], y) })
	cut(askDecade, func(m []string) {
		c, d := m[1], m[2]
		if c == "" {
			c = map[bool]string{true: "20", false: "19"}[d <= "2"]
		}
		y, _ := strconv.Atoi(c + d + "0")
		p.add("i.year BETWEEN ? AND ?", "the "+strconv.Itoa(y)+"s", y, y+9)
	})
	cut(askYear, func(m []string) { y, _ := strconv.Atoi(m[1]); p.add("i.year=?", "from "+m[1], y) })
	kind := ""
	for _, w := range askWord.FindAllString(q, -1) {
		switch {
		case w == "film" || w == "films" || w == "movie" || w == "movies":
			kind = "movie"
		case w == "show" || w == "shows" || w == "series" || w == "tv":
			kind = "show"
		case w == "unwatched" || w == "unseen" || w == "new":
			p.add("ifnull(s.views,0)=0 AND ifnull(s.viewed_leaves,0)=0", "not watched yet")
		case w == "watched" || w == "seen" || w == "rewatch":
			p.add("(ifnull(s.views,0)>0 OR ifnull(s.viewed_leaves,0)>0)", "already watched")
		case w == "short":
			p.add("i.duration>0 AND i.duration<=?", "short (under 1 h 30 min)", int64(90*60000))
		case w == "long":
			p.add("i.duration>=?", "long (over 2 h 30 min)", int64(150*60000))
		case w == "4k" || w == "uhd":
			p.add("lower(ifnull(i.resolution,'')) IN ('4k','2160')", "in 4K")
		case w == "best" || w == "top" || w == "acclaimed" || w == "great":
			p.order = "ifnull(i.audience,ifnull(i.rating,0)) DESC"
			p.said = append(p.said, "best rated first")
		case w == "recent" || w == "latest" || w == "newest":
			p.order = "i.year DESC"
			p.said = append(p.said, "newest first")
		case askGenreFor[w] != "":
			g := askGenreFor[w]
			p.add("EXISTS(SELECT 1 FROM tags t WHERE t.key=i.key AND t.kind='genre' AND t.value LIKE ?)", strings.ToLower(g), "%"+g+"%")
		case askSkip[w] || w == "hours" || w == "hour" || w == "minutes":
		default:
			unknown = append(unknown, w)
		}
	}
	if kind == "" {
		p.where = append(p.where, "i.type IN ('movie','show')")
	} else {
		p.where = append(p.where, "i.type=?")
		p.args = append(p.args, kind)
		p.said = append([]string{map[string]string{"movie": "films", "show": "shows"}[kind]}, p.said...)
	}
	return p, unknown
}

func mins(n int) string {
	if n >= 60 && n%60 == 0 {
		return strconv.Itoa(n/60) + " h"
	}
	if n > 60 {
		return strconv.Itoa(n/60) + " h " + strconv.Itoa(n%60) + " min"
	}
	return strconv.Itoa(n) + " min"
}

func (a *app) askRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/ask", a.api(true, a.ask))
}

// askFilters is what BackTrackarr's AI made of the words (see its
// /api/frontarr/ask). Empty means "not said".
type askFilters struct {
	Kind       string   `json:"kind"`
	YearFrom   int      `json:"year_from"`
	YearTo     int      `json:"year_to"`
	MinMinutes int      `json:"min_minutes"`
	MaxMinutes int      `json:"max_minutes"`
	Genres     []string `json:"genres"`
	People     []string `json:"people"`
	Countries  []string `json:"countries"`
	Languages  []string `json:"languages"`
	Watched    string   `json:"watched"`
	Sort       string   `json:"sort"`
	UHD        bool     `json:"uhd"`
	Title      string   `json:"title"`
	Titles     []string `json:"titles"`
}

// planFromFilters turns the AI's reading into the same kind of plan the
// no-AI reader makes. Only fixed SQL is used; every value is an argument.
func planFromFilters(f askFilters) (p askPlan) {
	tagged := func(kinds, _ string) string {
		return "EXISTS(SELECT 1 FROM tags t WHERE t.key=i.key AND t.kind IN (" + kinds + ") AND t.value LIKE ?)"
	}
	switch {
	case f.YearFrom > 0 && f.YearTo > 0 && f.YearFrom == f.YearTo:
		p.add("i.year=?", "from "+strconv.Itoa(f.YearFrom), f.YearFrom)
	case f.YearFrom > 0 && f.YearTo > 0:
		p.add("i.year BETWEEN ? AND ?", strconv.Itoa(f.YearFrom)+" to "+strconv.Itoa(f.YearTo), f.YearFrom, f.YearTo)
	case f.YearFrom > 0:
		p.add("i.year>=?", "from "+strconv.Itoa(f.YearFrom), f.YearFrom)
	case f.YearTo > 0:
		p.add("i.year>0 AND i.year<=?", "up to "+strconv.Itoa(f.YearTo), f.YearTo)
	}
	if f.MaxMinutes > 0 {
		p.add("i.duration>0 AND i.duration<=?", "under "+mins(f.MaxMinutes), int64(f.MaxMinutes)*60000)
	}
	if f.MinMinutes > 0 {
		p.add("i.duration>=?", "over "+mins(f.MinMinutes), int64(f.MinMinutes)*60000)
	}
	for _, g := range f.Genres {
		p.add(tagged("'genre'", g), strings.ToLower(g), "%"+g+"%")
	}
	for _, n := range f.People {
		p.add(tagged("'actor','director','writer'", n), "with "+n, "%"+n+"%")
	}
	for _, n := range f.Countries {
		p.add(tagged("'country'", n), "from "+n, "%"+n+"%")
	}
	for _, n := range f.Languages {
		p.add(tagged("'audioLanguage'", n), "in "+n, "%"+n+"%")
	}
	switch f.Watched {
	case "no":
		p.add("ifnull(s.views,0)=0 AND ifnull(s.viewed_leaves,0)=0", "not watched yet")
	case "yes":
		p.add("(ifnull(s.views,0)>0 OR ifnull(s.viewed_leaves,0)>0)", "already watched")
	}
	if f.UHD {
		p.add("lower(ifnull(i.resolution,'')) IN ('4k','2160')", "in 4K")
	}
	if f.Title != "" {
		p.add("i.title LIKE ?", "“"+f.Title+"” in the title", "%"+f.Title+"%")
	}
	if len(f.Titles) > 0 {
		args := make([]any, len(f.Titles))
		for i, t := range f.Titles {
			args[i] = t
		}
		p.add("i.title COLLATE NOCASE IN (?"+strings.Repeat(",?", len(args)-1)+")", strconv.Itoa(len(args))+" "+plural(len(args), "title", "titles")+" it thought of", args...)
		p.titles = f.Titles
	}
	if o, ok := map[string][2]string{"best": {"ifnull(i.audience,ifnull(i.rating,0)) DESC", "best rated first"}, "newest": {"i.year DESC", "newest first"}, "oldest": {"i.year>0 DESC, i.year", "oldest first"},
		"shortest": {"i.duration>0 DESC, i.duration", "shortest first"}, "longest": {"i.duration DESC", "longest first"}}[f.Sort]; ok {
		p.order = o[0]
		p.said = append(p.said, o[1])
	}
	if f.Kind == "movie" || f.Kind == "show" {
		p.where = append(p.where, "i.type=?")
		p.args = append(p.args, f.Kind)
		p.said = append([]string{map[string]string{"movie": "films", "show": "shows"}[f.Kind]}, p.said...)
	} else {
		p.where = append(p.where, "i.type IN ('movie','show')")
	}
	return p
}

// askAI has BackTrackarr read the words with AI: Gemini first, then OpenAI.
// Claude is asked only when allowClaude, which only the owner's own yes sets.
func (a *app) askAI(c *call, q string, allowClaude bool) (f askFilters, by string, needsClaude bool, err error) {
	var out struct {
		Filters     askFilters `json:"filters"`
		By          string     `json:"by"`
		NeedsClaude bool       `json:"needs_claude"`
	}
	ctx, cancel := context.WithTimeout(c.r.Context(), 90*time.Second)
	defer cancel()
	if err = a.btk().send(ctx, "POST", "/api/frontarr/ask", nil, map[string]any{"q": q, "allow_claude": allowClaude}, &out); err != nil {
		var he httpErr
		if errors.As(err, &he) && he.code == 404 {
			err = httpErr{404, "BackTrackarr is too old to read plain words with AI. Update BackTrackarr."}
		}
		return f, "", false, err
	}
	return out.Filters, out.By, out.NeedsClaude, nil
}

// ask answers /api/ask. With no "ai" it reads the words itself, at no cost.
// ai=1 has an AI read them through BackTrackarr. claude=1 is the person's yes
// to Claude for this one question; it counts only from the owner, whose AI
// keys these are, and is never kept.
func (a *app) ask(c *call) (any, error) {
	q := strings.TrimSpace(c.r.FormValue("q"))
	if q == "" {
		return nil, bad("Say what you'd like, like “90s comedies under 2 hours”.")
	}
	p, unknown := readAsk(q)
	out := map[string]any{"can_ai": a.btk().URL != "", "ai": "", "needs_claude": false, "ai_problem": ""}
	if c.r.FormValue("ai") == "1" {
		f, by, needs, err := a.askAI(c, q, c.u.Owner && c.r.FormValue("claude") == "1")
		switch {
		case err != nil:
			out["ai_problem"] = err.Error()
		case needs && !c.u.Owner:
			out["ai_problem"] = "The other AI services aren't answering, and only the owner can say yes to Claude."
		case needs:
			out["needs_claude"] = true
		default:
			p, unknown = planFromFilters(f), nil
			out["ai"] = by
		}
	}
	keys, err := a.askRun(c.u, p)
	if err != nil {
		return nil, err
	}
	out["understood"], out["unknown"] = nonNil(p.said), nonNil(unknown)
	if wantsWhole(c.r) {
		return out, a.whole(c.u, keys, out)
	}
	if out["results"], err = a.st.cardsByKeys(c.u.ID, keys[:min(60, len(keys))]); err != nil {
		return nil, err
	}
	return out, nil
}

// askRun finds the titles a plan describes, in the person's own libraries.
func (a *app) askRun(u *user, p askPlan) ([]string, error) {
	var secs []any
	for _, s := range a.sections(u) {
		if ownSection.MatchString(s["id"]) && (s["type"] == "movie" || s["type"] == "show") {
			secs = append(secs, s["id"])
		}
	}
	if len(secs) == 0 {
		return []string{}, nil
	}
	order := p.order
	if order == "" {
		order = "ifnull(i.audience,ifnull(i.rating,0)) DESC, i.year DESC"
	}
	sqlq := `SELECT i.key, i.title FROM items i LEFT JOIN state s ON s.user_id=? AND s.key=i.key WHERE i.section IN (?` + strings.Repeat(",?", len(secs)-1) + `) AND ` + strings.Join(p.where, " AND ") + ` ORDER BY ` + order + `, i.key`
	args := append(append([]any{u.ID}, secs...), p.args...)
	rows, err := a.st.db.Query(sqlq, args...)
	if err != nil {
		return nil, err
	}
	var keys, names []string
	for rows.Next() {
		var k, t string
		if rows.Scan(&k, &t) == nil {
			keys, names = append(keys, k), append(names, strings.ToLower(t))
		}
	}
	rows.Close()
	// Titles the AI named come in the order it named them, unless a sort was asked for.
	if len(p.titles) > 0 && p.order == "" {
		named, at := map[string]int{}, map[string]int{}
		for i, t := range p.titles {
			if _, ok := named[strings.ToLower(t)]; !ok {
				named[strings.ToLower(t)] = i
			}
		}
		for i, k := range keys {
			at[k] = named[names[i]]
		}
		sort.SliceStable(keys, func(i, j int) bool { return at[keys[i]] < at[keys[j]] })
	}
	return nonNil(keys), nil
}
