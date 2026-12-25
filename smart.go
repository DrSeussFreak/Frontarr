package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Smart lists: rules that are answered from the local copy, so they are always
// current and never wait for Plex.

// A rule is either one comparison, or a group of rules with its own all/any.
type rule struct {
	Field string `json:"field,omitempty"`
	Op    string `json:"op,omitempty"`
	Value string `json:"value,omitempty"`
	// Scope looks at another level: "show" for an episode's show, "episode"
	// for a show that has such an episode.
	Scope string `json:"scope,omitempty"`
	Match string `json:"match,omitempty"` // set on a group
	Rules []rule `json:"rules,omitempty"`
	// Kind makes the rule apply to one kind only, in a mixed list.
	Kind string `json:"kind,omitempty"`
}

type smart struct {
	Type  string `json:"type"`  // movie, show, episode, or "" for movies and shows
	Match string `json:"match"` // all or any
	Rules []rule `json:"rules"`
	Sort  string `json:"sort"`
	Desc  bool   `json:"desc"`
	Limit int    `json:"limit"`
	// Then decides between titles that are equal in Sort.
	Then     string `json:"then,omitempty"`
	ThenDesc bool   `json:"thenDesc,omitempty"`
	// For "mixed": which of films, series, seasons and episodes it holds.
	Kinds []string `json:"kinds,omitempty"`
	// Unwatched hides what's watched; a half-watched title stays.
	Unwatched bool `json:"unwatched,omitempty"`
	// NewAt is where new matches go in an own order (Sort "own"): "" the
	// end, "start", or "series" next to their series.
	NewAt string `json:"newAt,omitempty"`
}

// Each kind of field has its own comparisons; the web page and the apps build
// their menus from these tables too. A show's studio is its network, and an
// episode takes its show's network and number of seasons (specials don't count).
var smartFields = map[string]struct{ kind, sql string }{
	"title":             {"text", "{i}.title"},
	"originalTitle":     {"text", "{i}.original"},
	"show":              {"text", "{i}.show_title"},
	"album":             {"text", "(SELECT pa.title FROM items pa WHERE pa.key={i}.parent_key)"},
	"summary":           {"text", "{i}.summary"},
	"studio":            {"text", "{i}.studio"},
	"network":           {"choice", "ifnull(nullif({i}.studio,''),(SELECT x.studio FROM items x WHERE x.key={i}.show_key))"},
	"edition":           {"text", "{i}.edition"},
	"letter":            {"choice", "(CASE WHEN upper(substr({i}.sort_title,1,1)) BETWEEN 'A' AND 'Z' THEN upper(substr({i}.sort_title,1,1)) ELSE '#' END)"},
	"library":           {"choice", "(SELECT title FROM sections WHERE id={i}.section)"},
	"collection":        {"collection", ""},
	"label":             {"tag", "label"},
	"genre":             {"tag", "genre"},
	"contentRating":     {"choice", "{i}.content_rating"},
	"age":               {"number", "{i}.age"},
	"country":           {"tag", "country"},
	"year":              {"number", "{i}.year"},
	"decade":            {"number", "({i}.year/10*10)"},
	"released":          {"date", "CAST(strftime('%s',nullif({i}.released,'')) AS INT)"},
	"runtime":           {"number", "{i}.duration/60000.0"},
	"season":            {"number", "{i}.season"},
	"episodeNumber":     {"number", "{i}.episode"},
	"episodes":          {"number", "{i}.leaf_count"},
	"seasons":           {"number", "(SELECT count(*) FROM items x WHERE x.show_key=(CASE WHEN {i}.type='show' THEN {i}.key ELSE {i}.show_key END) AND x.type='season' AND x.season>0)"},
	"actor":             {"tag", "actor"},
	"director":          {"tag", "director"},
	"writer":            {"tag", "writer"},
	"producer":          {"tag", "producer"},
	"rating":            {"number", "{i}.rating"},
	"audienceRating":    {"number", "{i}.audience"},
	"myRating":          {"number", "{s}.rating"},
	"imdb":              {"number", "{i}.r_imdb"},
	"tmdb":              {"number", "{i}.r_tmdb"},
	"rtCritics":         {"number", "{i}.r_critics"},
	"rtAudience":        {"number", "{i}.r_audience"},
	"popularity":        {"number", "{i}.popularity"},
	"lastRated":         {"date", "{s}.last_rated"},
	"watched":           {"yesno", "(CASE WHEN {i}.type IN('show','season') THEN {i}.leaf_count>0 AND {s}.viewed_leaves>={i}.leaf_count ELSE {s}.views>0 END)"},
	"inProgress":        {"yesno", "(CASE WHEN {i}.type IN('show','season') THEN {s}.viewed_leaves>0 AND {s}.viewed_leaves<{i}.leaf_count ELSE {s}.offset>0 END)"},
	"progress":          {"number", "(CASE WHEN {i}.type IN('show','season') THEN 100.0*{s}.viewed_leaves/nullif({i}.leaf_count,0) WHEN {s}.offset>0 THEN 100.0*{s}.offset/nullif({i}.duration,0) WHEN {s}.views>0 THEN 100 ELSE 0 END)"},
	"unwatchedEpisodes": {"number", "({i}.leaf_count-{s}.viewed_leaves)"},
	"plays":             {"number", "{s}.views"},
	"lastWatched":       {"date", "{s}.last_viewed"},
	"skips":             {"number", "{s}.skips"},
	"watchlist":         {"yesno", "EXISTS(SELECT 1 FROM list_items li JOIN lists l ON l.id=li.list_id WHERE l.user_id={s}.user_id AND l.kind='watchlist' AND li.guid={i}.guid)"},
	"resolution":        {"choice", "{i}.resolution"},
	"height":            {"number", "{i}.height"},
	"hdr":               {"yesno", "EXISTS(SELECT 1 FROM tags t WHERE t.key={i}.key AND t.kind='hdr')"},
	"hdrFormat":         {"tag", "hdrFormat"},
	"dolbyVision":       {"yesno", "EXISTS(SELECT 1 FROM tags t WHERE t.key={i}.key AND t.kind='hdrFormat' AND t.value='Dolby Vision')"},
	"hdr10plus":         {"yesno", "EXISTS(SELECT 1 FROM tags t WHERE t.key={i}.key AND t.kind='hdrFormat' AND t.value='HDR10+')"},
	"videoCodec":        {"choice", "{i}.vcodec"},
	"audioLanguage":     {"tag", "audioLanguage"},
	"audioCodec":        {"choice", "{i}.acodec"},
	"audioLayout":       {"tag", "audioLayout"},
	"channels":          {"number", "{i}.channels"},
	"atmos":             {"yesno", "EXISTS(SELECT 1 FROM tags t WHERE t.key={i}.key AND t.kind='atmos')"},
	"subtitleLanguage":  {"tag", "subtitleLanguage"},
	"subtitleFormat":    {"tag", "subtitleFormat"},
	"subtitles":         {"yesno", "EXISTS(SELECT 1 FROM tags t WHERE t.key={i}.key AND t.kind='subtitleFormat')"},
	"mood":              {"tag", "mood"},
	"style":             {"tag", "style"},
	"format":            {"tag", "format"},
	"albumType":         {"tag", "albumType"},
	"added":             {"date", "{i}.added_at"},
	"updated":           {"date", "{i}.updated_at"},
	"sizeGB":            {"number", "{i}.size/1e9"},
	"bitrate":           {"number", "{i}.bitrate/1000.0"},
	"container":         {"choice", "{i}.container"},
	"file":              {"text", "{i}.file"},
	"versions":          {"number", "{i}.versions"},
	"duplicate":         {"yesno", "ifnull({i}.versions,0)>1"},
	"unmatched":         {"yesno", "({i}.guid='' OR {i}.guid LIKE 'local://%' OR {i}.guid LIKE '%agents.none://%')"},
	"trash":             {"yesno", "ifnull({i}.trashed,0)>0"},
}

var smartNames = map[string]string{
	"title":             "Title",
	"originalTitle":     "Original title",
	"show":              "Show or artist",
	"album":             "Album",
	"summary":           "Description",
	"studio":            "Studio or network",
	"network":           "Network",
	"edition":           "Edition",
	"letter":            "First letter",
	"library":           "Library",
	"collection":        "Collection",
	"label":             "Label",
	"genre":             "Genre",
	"contentRating":     "Age rating",
	"age":               "Suitable from age",
	"country":           "Country",
	"year":              "Year",
	"decade":            "Decade",
	"released":          "Release date",
	"runtime":           "Length in minutes",
	"season":            "Season",
	"episodeNumber":     "Episode or track number",
	"episodes":          "Number of episodes",
	"seasons":           "Number of seasons",
	"actor":             "Actor",
	"director":          "Director",
	"writer":            "Writer",
	"producer":          "Producer",
	"rating":            "Critic rating",
	"audienceRating":    "Audience rating",
	"myRating":          "My rating (of 10)",
	"imdb":              "IMDb rating",
	"tmdb":              "TMDB rating",
	"rtCritics":         "Rotten Tomatoes critics (of 10)",
	"rtAudience":        "Rotten Tomatoes audience (of 10)",
	"popularity":        "Popularity (music)",
	"lastRated":         "Date I rated it",
	"watched":           "Watched",
	"inProgress":        "In progress",
	"progress":          "Percent watched",
	"unwatchedEpisodes": "Unwatched episodes",
	"plays":             "Times watched or played",
	"lastWatched":       "Last watched or played",
	"skips":             "Times skipped (music)",
	"watchlist":         "On my watchlist",
	"resolution":        "Resolution",
	"height":            "Picture height in lines",
	"hdr":               "HDR",
	"hdrFormat":         "HDR format",
	"dolbyVision":       "Dolby Vision",
	"hdr10plus":         "HDR10+",
	"videoCodec":        "Video format",
	"audioLanguage":     "Sound language",
	"audioCodec":        "Sound format",
	"audioLayout":       "Speaker layout",
	"channels":          "Number of speakers",
	"atmos":             "Dolby Atmos",
	"subtitleLanguage":  "Subtitle language",
	"subtitleFormat":    "Subtitle format",
	"subtitles":         "Has subtitles",
	"mood":              "Mood",
	"style":             "Style",
	"format":            "Release format",
	"albumType":         "Album type",
	"added":             "Date added",
	"updated":           "Date changed",
	"sizeGB":            "File size in GB",
	"bitrate":           "Bitrate in Mbps",
	"container":         "File type",
	"file":              "Folder or file name",
	"versions":          "Number of versions",
	"duplicate":         "More than one version",
	"unmatched":         "Not matched by Plex",
	"trash":             "File missing",
}

type smartGroup struct {
	Name   string   `json:"name"`
	Fields []string `json:"fields"`
}

var smartGroups = []smartGroup{
	{"Titles", []string{"title", "originalTitle", "show", "album", "summary", "studio", "network", "edition", "letter", "library", "collection", "label"}},
	{"What it is", []string{"genre", "contentRating", "age", "country", "year", "decade", "released", "runtime", "season", "episodeNumber", "episodes", "seasons"}},
	{"People", []string{"actor", "director", "writer", "producer"}},
	{"Ratings", []string{"rating", "audienceRating", "myRating", "imdb", "tmdb", "rtCritics", "rtAudience", "popularity", "lastRated"}},
	{"My watching", []string{"watched", "inProgress", "progress", "unwatchedEpisodes", "plays", "lastWatched", "skips", "watchlist"}},
	{"Picture", []string{"resolution", "height", "hdr", "hdrFormat", "dolbyVision", "hdr10plus", "videoCodec"}},
	{"Sound and subtitles", []string{"audioLanguage", "audioCodec", "audioLayout", "channels", "atmos", "subtitleLanguage", "subtitleFormat", "subtitles"}},
	{"Music", []string{"mood", "style", "format", "albumType"}},
	{"File", []string{"added", "updated", "sizeGB", "bitrate", "container", "file", "versions", "duplicate", "unmatched", "trash"}},
}

// For these, 0 means nobody knows: an unrated film isn't rated below 7.
var unknownIsZero = map[string]bool{"rating": true, "audienceRating": true, "myRating": true, "imdb": true, "tmdb": true, "rtCritics": true, "rtAudience": true, "popularity": true,
	"age": true, "year": true, "decade": true, "bitrate": true, "height": true, "channels": true, "runtime": true, "sizeGB": true}

var smartOps = map[string][]string{
	"text":       {"contains", "not contains", "is", "is not", "starts with"},
	"choice":     {"is", "is not"},
	"tag":        {"is", "is not", "contains"},
	"collection": {"is", "is not"},
	"number":     {"at least", "at most", "is", "is not", "more than", "less than"},
	"date":       {"in the last", "not in the last", "after", "before"},
	"yesno":      {"is"},
}

// Each sort may look at several columns, in turn.
var smartSorts = map[string][]string{
	"title":             {"i.sort_title"},
	"show":              {"(SELECT p.sort_title FROM items p WHERE p.key=i.show_key)", "i.season", "i.parent_key", "i.episode"},
	"added":             {"i.added_at"},
	"released":          {"i.released"},
	"year":              {"i.year"},
	"updated":           {"i.updated_at"},
	"rating":            {"i.rating"},
	"audienceRating":    {"i.audience"},
	"myRating":          {"s.rating"},
	"imdb":              {"i.r_imdb"},
	"tmdb":              {"i.r_tmdb"},
	"rtCritics":         {"i.r_critics"},
	"rtAudience":        {"i.r_audience"},
	"popularity":        {"i.popularity"},
	"lastRated":         {"s.last_rated"},
	"lastWatched":       {"s.last_viewed"},
	"plays":             {"s.views"},
	"skips":             {"s.skips"},
	"progress":          {"(CASE WHEN i.type='show' THEN 1.0*s.viewed_leaves/nullif(i.leaf_count,0) ELSE 1.0*s.offset/nullif(i.duration,0) END)"},
	"unwatchedEpisodes": {"(i.leaf_count-s.viewed_leaves)"},
	"episodes":          {"i.leaf_count"},
	"runtime":           {"i.duration"},
	"studio":            {"i.studio COLLATE NOCASE"},
	"contentRating":     {"i.age", "i.content_rating"},
	"resolution":        {"i.height"},
	"bitrate":           {"i.bitrate"},
	"size":              {"i.size"},
	"channels":          {"i.channels"},
	"random":            {"random()"},
	"own":               {"(SELECT p.sort_title FROM items p WHERE p.key=ifnull(nullif(i.show_key,''),i.key))", "i.season", "i.episode"},
}

var smartSortNames = [][2]string{
	{"title", "Title"},
	{"show", "Show or artist, in order"},
	{"added", "Date added"},
	{"released", "Release date"},
	{"year", "Year"},
	{"updated", "Date changed"},
	{"rating", "Critic rating"},
	{"audienceRating", "Audience rating"},
	{"myRating", "My rating"},
	{"imdb", "IMDb rating"},
	{"tmdb", "TMDB rating"},
	{"rtCritics", "Rotten Tomatoes critics"},
	{"rtAudience", "Rotten Tomatoes audience"},
	{"popularity", "Popularity (music)"},
	{"lastRated", "Date I rated it"},
	{"lastWatched", "Last watched or played"},
	{"plays", "Times watched or played"},
	{"skips", "Times skipped (music)"},
	{"progress", "Progress"},
	{"unwatchedEpisodes", "Unwatched episodes"},
	{"episodes", "Number of episodes"},
	{"runtime", "Length"},
	{"studio", "Studio or network"},
	{"contentRating", "Age rating"},
	{"resolution", "Resolution"},
	{"bitrate", "Bitrate"},
	{"size", "File size"},
	{"channels", "Number of speakers"},
	{"random", "Shuffled"},
	{"own", "My own order"},
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// where turns a rule into SQL about the item i and this person's state s.
func (r rule) where(depth int) (string, []any, error) {
	if r.Match != "" || len(r.Rules) > 0 {
		if depth > 6 {
			return "", nil, errors.New("the groups are nested too deeply")
		}
		if len(r.Rules) == 0 {
			return "", nil, errors.New("a group has no rules in it")
		}
		return joinRules(r.Match, r.Rules, depth+1)
	}
	w, args, err := r.compare()
	if err != nil {
		return "", nil, err
	}
	fill := func(i, s string) string { return strings.NewReplacer("{i}", i, "{s}", s).Replace(w) }
	switch r.Scope {
	case "":
		return fill("i", "s"), args, nil
	case "show":
		// A rule about the series alone (its name, genre…) finds the
		// matching series once and then only their episodes, instead of
		// asking again for each of the library's episodes.
		if !strings.Contains(w, "{s}") {
			return `i.show_key IN(SELECT p.key FROM items p WHERE p.type='show' AND (` + fill("p", "") + `))`, args, nil
		}
		return `EXISTS(SELECT 1 FROM items p JOIN state ps ON ps.key=p.key AND ps.user_id=s.user_id WHERE p.key=i.show_key AND (` + fill("p", "ps") + `))`, args, nil
	case "episode":
		if !strings.Contains(w, "{s}") {
			return `i.key IN(SELECT p.show_key FROM items p WHERE p.type='episode' AND (` + fill("p", "") + `))`, args, nil
		}
		return `EXISTS(SELECT 1 FROM items p JOIN state ps ON ps.key=p.key AND ps.user_id=s.user_id WHERE p.show_key=i.key AND p.type='episode' AND (` + fill("p", "ps") + `))`, args, nil
	}
	return "", nil, fmt.Errorf("a rule can't look at %q", r.Scope)
}

func joinRules(match string, rules []rule, depth int) (string, []any, error) {
	var parts []string
	var args []any
	for _, r := range rules {
		w, a, err := r.where(depth)
		if err != nil {
			return "", nil, err
		}
		// A rule for one kind: with "all" it leaves other kinds alone, with
		// "any" it lets in only that kind.
		if r.Kind != "" {
			if !slices.Contains(mixedKinds, r.Kind) {
				return "", nil, fmt.Errorf("a rule can't be only for %q", r.Kind)
			}
			if match == "any" {
				w = `i.type='` + r.Kind + `' AND (` + w + `)`
			} else {
				w = `i.type<>'` + r.Kind + `' OR (` + w + `)`
			}
		}
		parts, args = append(parts, "("+w+")"), append(args, a...)
	}
	if match == "any" {
		return strings.Join(parts, " OR "), args, nil
	}
	return strings.Join(parts, " AND "), args, nil
}

func (r rule) compare() (string, []any, error) {
	f, ok := smartFields[r.Field]
	if !ok {
		return "", nil, fmt.Errorf("there's no rule called %q", r.Field)
	}
	okOp := false
	for _, o := range smartOps[f.kind] {
		okOp = okOp || o == r.Op
	}
	if !okOp {
		return "", nil, fmt.Errorf("%q can't be used with %q", r.Op, r.Field)
	}
	v := strings.TrimSpace(r.Value)
	if v == "" {
		return "", nil, fmt.Errorf("the %s rule has no value", r.Field)
	}
	switch f.kind {
	case "text":
		switch r.Op {
		case "contains":
			return f.sql + ` LIKE ? ESCAPE '\'`, []any{"%" + likeEscape(v) + "%"}, nil
		case "not contains":
			return f.sql + ` NOT LIKE ? ESCAPE '\'`, []any{"%" + likeEscape(v) + "%"}, nil
		case "starts with":
			return f.sql + ` LIKE ? ESCAPE '\'`, []any{likeEscape(v) + "%"}, nil
		case "is":
			return f.sql + `=? COLLATE NOCASE`, []any{v}, nil
		}
		return f.sql + `<>? COLLATE NOCASE`, []any{v}, nil
	case "choice":
		op := "="
		if r.Op == "is not" {
			op = "<>"
		}
		return "ifnull(" + f.sql + ",'')" + op + "? COLLATE NOCASE", []any{v}, nil
	case "tag":
		// Episodes take their show's tags as well as their own.
		not, cmp := "", "t.value=?"
		if r.Op == "is not" {
			not = "NOT "
		}
		if r.Op == "contains" {
			cmp, v = `t.value LIKE ? ESCAPE '\'`, "%"+likeEscape(v)+"%"
		}
		return not + "EXISTS(SELECT 1 FROM tags t WHERE t.key IN({i}.key,{i}.show_key,{i}.parent_key) AND t.kind='" + f.sql + "' AND " + cmp + ")", []any{v}, nil
	case "collection":
		not := ""
		if r.Op == "is not" {
			not = "NOT "
		}
		return not + `EXISTS(SELECT 1 FROM list_items li JOIN lists l ON l.id=li.list_id WHERE l.user_id={s}.user_id AND l.kind='collection' AND l.name=? COLLATE NOCASE AND li.key IN({i}.key,{i}.show_key,{i}.parent_key))`, []any{v}, nil
	case "number":
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return "", nil, fmt.Errorf("%q isn't a number", v)
		}
		op := map[string]string{"at least": ">=", "at most": "<=", "is": "=", "is not": "<>", "more than": ">", "less than": "<"}[r.Op]
		if unknownIsZero[r.Field] {
			return "nullif(" + f.sql + ",0)" + op + "?", []any{n}, nil
		}
		return "ifnull(" + f.sql + ",0)" + op + "?", []any{n}, nil
	case "date":
		if strings.HasSuffix(r.Op, "in the last") {
			t, err := ago(v)
			if err != nil {
				return "", nil, err
			}
			if r.Op == "in the last" {
				return "ifnull(" + f.sql + ",0)>=?", []any{t}, nil
			}
			return "ifnull(" + f.sql + ",0)<?", []any{t}, nil
		}
		t, err := time.ParseInLocation("2006-01-02", v, time.Local)
		if err != nil {
			return "", nil, fmt.Errorf("%q isn't a date like 2026-01-31", v)
		}
		if r.Op == "after" {
			return f.sql + ">=?", []any{t.AddDate(0, 0, 1).Unix()}, nil
		}
		// Dates before 1970 are negative; only 0 means there is none.
		return "nullif(" + f.sql + ",0)<?", []any{t.Unix()}, nil
	}
	if v == "yes" {
		return f.sql, nil, nil
	}
	return "NOT " + f.sql, nil, nil
}

var agoRE = regexp.MustCompile(`^(\d{1,5})\s*(h|d|w|mon|y|hours?|days?|weeks?|months?|years?)?$`)

func ago(v string) (int64, error) {
	m := agoRE.FindStringSubmatch(strings.ToLower(v))
	if m == nil {
		return 0, fmt.Errorf("%q isn't a length of time like \"30 days\"", v)
	}
	n, _ := strconv.Atoi(m[1])
	now := time.Now()
	switch {
	case strings.HasPrefix(m[2], "h"):
		now = now.Add(-time.Duration(n) * time.Hour)
	case strings.HasPrefix(m[2], "w"):
		now = now.AddDate(0, 0, -7*n)
	case strings.HasPrefix(m[2], "m"):
		now = now.AddDate(0, -n, 0)
	case strings.HasPrefix(m[2], "y"):
		now = now.AddDate(-n, 0, 0)
	default:
		now = now.AddDate(0, 0, -n)
	}
	return now.Unix(), nil
}

// from builds everything after SELECT's columns, without the limit.
func (sm *smart) from(userID int64) (string, []any, error) {
	// CROSS JOIN keeps SQLite starting from the items, where the kind and
	// the series can use an index, instead of from all of a person's state.
	q, args := ` FROM items i CROSS JOIN state s ON s.key=i.key AND s.user_id=? WHERE `, []any{userID}
	switch sm.Type {
	case "movie", "show", "episode", "artist", "album", "track":
		q += `i.type='` + sm.Type + `'`
	case "":
		q += `i.type IN('movie','show')`
	case "mixed":
		kinds := sm.Kinds
		if len(kinds) == 0 {
			kinds = []string{"movie", "show"}
		}
		for _, k := range kinds {
			if !slices.Contains(mixedKinds, k) {
				return "", nil, errors.New("a films-and-TV list can hold films, series, seasons and episodes")
			}
		}
		q += `i.type IN('` + strings.Join(kinds, "','") + `')`
	default:
		return "", nil, errors.New("a smart list can hold movies, shows, episodes, artists, albums or tracks")
	}
	if len(sm.Rules) > 0 {
		w, a, err := joinRules(sm.Match, sm.Rules, 0)
		if err != nil {
			return "", nil, err
		}
		q, args = q+" AND ("+w+")", append(args, a...)
	}
	return q, args, nil
}

func (sm *smart) order() string {
	var cols []string
	add := func(by string, desc bool) {
		for _, c := range smartSorts[by] {
			if desc {
				c += " DESC"
			}
			cols = append(cols, c)
		}
	}
	add(sm.Sort, sm.Desc)
	add(sm.Then, sm.ThenDesc)
	return " ORDER BY " + strings.Join(append(cols, "i.sort_title", "i.show_title COLLATE NOCASE", "i.season", "i.episode", "i.key"), ",")
}

func (s *store) smartCount(userID int64, sm *smart) (int, error) {
	q, args, err := sm.from(userID)
	if err != nil {
		return 0, err
	}
	var n int
	err = s.db.QueryRow(`SELECT count(*)`+q, args...).Scan(&n)
	if sm.Limit > 0 {
		n = min(n, sm.Limit)
	}
	return n, err
}

func (s *store) smartCards(userID int64, sm *smart, max int) ([]card, error) {
	q, args, err := sm.from(userID)
	if err != nil {
		return nil, err
	}
	if sm.Limit > 0 {
		max = min(max, sm.Limit)
	}
	return s.cards(`SELECT `+cardCols+q+sm.order()+` LIMIT ?`, append(args, max)...)
}

func (s *store) smartKeys(userID int64, sm *smart) (map[string]bool, error) {
	cs, err := s.smartCards(userID, sm, 1<<30)
	out := map[string]bool{}
	for _, c := range cs {
		out[c.Key] = true
	}
	return out, err
}

// smartValues offers what exists for a rule's value box; with a section,
// only what that library has.
func (s *store) smartValues(userID int64, field, section string) ([]string, error) {
	f := smartFields[field]
	in, args := "", []any{userID}
	if section != "" {
		in, args = " AND i.section=?", []any{userID, section}
	}
	var rows *sql.Rows
	var err error
	switch {
	case f.kind == "tag":
		rows, err = s.db.Query(`SELECT value FROM tags t JOIN state s ON s.key=t.key AND s.user_id=? JOIN items i ON i.key=t.key WHERE kind='`+f.sql+`'`+in+` GROUP BY value ORDER BY count(*) DESC LIMIT 400`, args...)
	case f.kind == "choice":
		rows, err = s.db.Query(`SELECT `+strings.ReplaceAll(f.sql, "{i}", "i")+` v FROM items i JOIN state s ON s.key=i.key AND s.user_id=? WHERE v<>''`+in+` GROUP BY v ORDER BY count(*) DESC LIMIT 100`, args...)
	case field == "seasons":
		rows, err = s.db.Query(`SELECT DISTINCT `+strings.ReplaceAll(f.sql, "{i}", "i")+` v FROM items i JOIN state s ON s.key=i.key AND s.user_id=? WHERE i.type='show'`+in+` ORDER BY v`, args...)
	case f.kind == "collection":
		rows, err = s.db.Query(`SELECT name FROM lists WHERE user_id=? AND kind='collection' AND hidden=0 AND rules='' AND plex='' ORDER BY name`, userID)
	default:
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if f.kind != "number" { // numbers come in order already
		sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	}
	return out, rows.Err()
}

// ---- translating a Plex smart playlist ----

var plexSorts = map[string]string{"titleSort": "title", "year": "year", "addedAt": "added", "originallyAvailableAt": "released", "rating": "rating",
	"audienceRating": "audienceRating", "userRating": "myRating", "lastViewedAt": "lastWatched", "viewCount": "plays", "duration": "runtime", "random": "random", "mediaSize": "size",
	"mediaHeight": "resolution", "unviewedLeafCount": "unwatchedEpisodes", "lastRatedAt": "lastRated", "ratingCount": "popularity", "mediaBitrate": "bitrate"}

// plexRules maps Plex's filter names to ours.
var plexRules = map[string]string{"title": "title", "studio": "studio", "contentRating": "contentRating", "resolution": "resolution", "genre": "genre",
	"actor": "actor", "director": "director", "writer": "writer", "producer": "producer", "country": "country", "label": "label", "collection": "collection", "year": "year",
	"audioLanguage": "audioLanguage", "subtitleLanguage": "subtitleLanguage", "hdr": "hdr", "summary": "summary", "duration": "runtime", "mediaSize": "sizeGB",
	"rating": "rating", "audienceRating": "audienceRating", "userRating": "myRating", "viewCount": "plays", "addedAt": "added",
	"lastViewedAt": "lastWatched", "originallyAvailableAt": "released", "unwatched": "watched", "unwatchedLeaves": "watched", "inProgress": "inProgress",
	"unmatched": "unmatched", "duplicate": "duplicate", "dovi": "dolbyVision", "hdr10plus": "hdr10plus", "atmos": "atmos", "mediaBitrate": "bitrate", "videoCodec": "videoCodec", "audioCodec": "audioCodec", "subtitleCodec": "subtitleFormat", "audioLayout": "audioLayout",
	"trash": "trash", "editionTitle": "edition", "contentRatingAge": "age", "mood": "mood", "style": "style", "format": "format", "subformat": "albumType", "skipCount": "skips", "lastRatedAt": "lastRated"}

// plexUnits turns our numbers into Plex's: milliseconds, bytes and bits.
var plexUnits = map[string]float64{"runtime": 60000, "sizeGB": 1e9, "bitrate": 1e6}

// plexFilterPath finds the library address and filter inside a smart
// playlist's "content", which Plex writes in two forms: plain after
// server://…, or escaped inside library://….
func plexFilterPath(content string) (path, query string, ok bool) {
	if !strings.Contains(content, "/library/sections/") {
		u, err := url.PathUnescape(content)
		if err != nil {
			return "", "", false
		}
		content = u
	}
	i := strings.Index(content, "/library/sections/")
	if i < 0 {
		return "", "", false
	}
	path, query, _ = strings.Cut(content[i:], "?")
	if !plexFilterRE.MatchString(path) {
		return "", "", false
	}
	return path, query, true
}

var plexFilterRE = regexp.MustCompile(`^/library/sections/\d+/[A-Za-z]+$`)

// plexLive runs a smart playlist's own filter on Plex. It is how a filter
// keeps working as logic when it has no equivalent rules here.
func plexLive(ctx context.Context, p *plexClient, content string) ([]plexItem, error) {
	path, query, ok := plexFilterPath(content)
	if !ok {
		return nil, errors.New("Plex didn't give a filter for this list")
	}
	// The filter is passed on exactly as Plex wrote it: order and repeats
	// matter in it. "limit" is enforced here because paging overrides it.
	limit := 0
	for _, kv := range strings.Split(query, "&") {
		if v, ok := strings.CutPrefix(kv, "limit="); ok {
			limit, _ = strconv.Atoi(v)
		}
	}
	var out []plexItem
	err := p.all(ctx, path+"?"+query, nil, func(items []plexItem, _ int) (bool, error) {
		out = append(out, items...)
		return limit == 0 || len(out) < limit, nil
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, err
}

// fromPlexFilter turns a Plex smart filter into rules, or says which part it
// can't express. It never guesses: the caller also compares the results.
func fromPlexFilter(ctx context.Context, p *plexClient, content string) (*smart, error) {
	path, raw, ok := plexFilterPath(content)
	if !ok {
		return nil, errors.New("Plex didn't give its filter")
	}
	sectionID := strings.Split(strings.TrimPrefix(path, "/library/sections/"), "/")[0]
	sm := &smart{Match: "all", Type: "movie", Sort: "title"}
	// The library is part of the filter: a playlist covers one library.
	mc, err := p.get(ctx, "/library/sections", nil)
	if err != nil {
		return nil, err
	}
	library := rule{}
	for _, s := range mc.Directory {
		if s.Key == sectionID {
			library = rule{Field: "library", Op: "is", Value: p.library(s.Title)}
			if s.Type == "show" || s.Type == "artist" {
				sm.Type = s.Type
			}
		}
	}
	if library.Field == "" {
		return nil, errors.New("its library isn't available")
	}
	type pair struct{ k, v string }
	var pairs []pair
	for _, kv := range strings.Split(raw, "&") {
		// "year>>=1990" splits at the first "=" into "year>>" and "1990".
		k, v, _ := strings.Cut(kv, "=")
		k, _ = url.QueryUnescape(k)
		v, _ = url.QueryUnescape(v)
		// The kind of item decides what the other parts mean, so it goes first.
		if k == "type" {
			t, ok := map[string]string{"1": "movie", "2": "show", "4": "episode", "8": "artist", "9": "album", "10": "track"}[v]
			if !ok {
				return nil, errors.New("it lists a kind of item Frontarr doesn't know")
			}
			sm.Type = t
			continue
		}
		pairs = append(pairs, pair{k, v})
	}
	// Plex writes groups as push=1 … pop=1, with or=1 / and=1 between rules.
	stack := []*rule{{}}
	joined := func(m string) error {
		g := stack[len(stack)-1]
		if g.Match != "" && g.Match != m {
			return errors.New(`it mixes "and" with "or" in one group`)
		}
		g.Match = m
		return nil
	}
	lastWasRule := false
	add := func(r rule) error {
		// Two rules with nothing between them mean "and".
		if lastWasRule {
			if err := joined("all"); err != nil {
				return err
			}
		}
		g := stack[len(stack)-1]
		g.Rules = append(g.Rules, r)
		lastWasRule = true
		return nil
	}
	for _, kv := range pairs {
		k, v := kv.k, kv.v
		switch k {
		case "", "includeGuids", "X-Plex-Container-Start", "includeCollections", "includeExternalMedia", "includeAdvanced", "includeMeta":
			continue
		case "push":
			if lastWasRule {
				if err := joined("all"); err != nil {
					return nil, err
				}
			}
			stack, lastWasRule = append(stack, &rule{}), false
			continue
		case "pop":
			if len(stack) < 2 {
				return nil, errors.New("its groups don't add up")
			}
			g := *stack[len(stack)-1]
			stack, lastWasRule = stack[:len(stack)-1], false
			if len(g.Rules) == 0 {
				continue
			}
			if len(g.Rules) == 1 {
				g = g.Rules[0]
			} else if g.Match == "" {
				g.Match = "all"
			}
			if err := add(g); err != nil {
				return nil, err
			}
			continue
		case "or", "and":
			if err := joined(map[string]string{"or": "any", "and": "all"}[k]); err != nil {
				return nil, err
			}
			lastWasRule = false
			continue
		case "limit", "X-Plex-Container-Size":
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, errors.New("its limit isn't a number")
			}
			sm.Limit = n
			continue
		case "sort":
			if strings.HasPrefix(v, "show.titleSort") && sm.Type == "episode" || strings.HasPrefix(v, "artist.titleSort") && audio(sm.Type) && sm.Type != "artist" {
				sm.Sort, sm.Desc = "show", strings.HasPrefix(v[strings.Index(v, ".titleSort")+10:], ":desc")
				continue
			}
			if _, then, ok := strings.Cut(v, ","); ok && !strings.Contains(then, ".") {
				by, dir, _ := strings.Cut(strings.Split(then, ",")[0], ":")
				sm.Then, sm.ThenDesc = plexSorts[by], dir == "desc"
			}
			name, dir, _ := strings.Cut(strings.Split(v, ",")[0], ":")
			if scope, rest, ok := strings.Cut(name, "."); ok {
				if scope != sm.Type {
					return nil, fmt.Errorf("it sorts by %q", name)
				}
				name = rest
			}
			s, ok := plexSorts[name]
			if !ok {
				return nil, fmt.Errorf("it sorts by %q", name)
			}
			sm.Sort, sm.Desc = s, dir == "desc"
			continue
		}
		r, err := plexRule(ctx, p, sm.Type, sectionID, k, v)
		if err != nil {
			return nil, err
		}
		if err := add(r); err != nil {
			return nil, err
		}
	}
	if len(stack) != 1 {
		return nil, errors.New("its groups don't add up")
	}
	top := *stack[0]
	sm.Rules = []rule{library}
	if top.Match == "any" && len(top.Rules) > 1 {
		sm.Rules = append(sm.Rules, top) // the library and (any of these)
	} else {
		sm.Rules = append(sm.Rules, top.Rules...)
	}
	if _, _, err := sm.from(0); err != nil {
		return nil, err
	}
	return sm, nil
}

// plexRule translates one part of a filter, such as show.genre!=12,15.
func plexRule(ctx context.Context, p *plexClient, typ, sectionID, k, v string) (rule, error) {
	// "Is exactly" arrives as title==x or, escaped, as title%3D=x.
	if t, ok := strings.CutSuffix(k, "="); ok {
		k, v = t, "="+v
	}
	full := strings.TrimRight(k, "!<>")
	op, name, scope := k[len(full):], full, ""
	if sc, rest, ok := strings.Cut(full, "."); ok {
		name = rest
		switch {
		case sc == typ:
		case sc == "show" && typ == "episode", sc == "episode" && typ == "show":
			scope = sc
		default:
			return rule{}, fmt.Errorf("it uses %q, which has no match here", full)
		}
	}
	if name == "decade" && op == "" && !strings.Contains(v, ",") {
		n, err := strconv.Atoi(v)
		if err != nil {
			return rule{}, errors.New("its decade isn't a number")
		}
		return rule{Match: "all", Rules: []rule{{Field: "year", Op: "at least", Value: v, Scope: scope}, {Field: "year", Op: "at most", Value: strconv.Itoa(n + 9), Scope: scope}}}, nil
	}
	field, ok := plexRules[name]
	if !ok {
		return rule{}, fmt.Errorf("it uses %q, which has no match here", full)
	}
	if smartFields[field].kind != "text" {
		v = strings.TrimPrefix(v, "=")
	}
	one := func(v string) (rule, error) {
		r := rule{Field: field, Value: v, Scope: scope}
		unknown := fmt.Errorf("it uses %q in a way that has no match here", full)
		switch smartFields[field].kind {
		case "yesno":
			if (v != "0" && v != "1") || (op != "" && op != "!") {
				return r, unknown
			}
			r.Op = "is"
			yes := (v == "1") != (op == "!")
			if field == "watched" {
				yes = !yes // Plex asks "unwatched"
			}
			r.Value = map[bool]string{true: "yes", false: "no"}[yes]
		case "number":
			r.Op = map[string]string{"": "is", "!": "is not", ">>": "more than", "<<": "less than"}[op]
			if unit, ok := plexUnits[field]; ok {
				n, err := strconv.ParseFloat(v, 64)
				if err != nil {
					return r, unknown
				}
				r.Value = strconv.FormatFloat(n/unit, 'f', -1, 64)
			}
		case "date":
			ago, relative := strings.CutPrefix(v, "-")
			switch {
			case relative && op == ">>":
				r.Op, r.Value = "in the last", ago
			case relative && op == "<<":
				r.Op, r.Value = "not in the last", ago
			case !relative && op == ">>":
				r.Op = "after"
			case !relative && op == "<<":
				r.Op = "before"
			}
		case "text":
			exact, isExact := strings.CutPrefix(v, "=")
			switch {
			case isExact && op == "":
				r.Op, r.Value = "is", exact
			case isExact && op == "!":
				r.Op, r.Value = "is not", exact
			case op == "":
				r.Op = "contains"
			case op == "!":
				r.Op = "not contains"
			case op == "<":
				r.Op = "starts with"
			}
		default: // tags and choices, which Plex may give as ids
			r.Op = map[string]string{"": "is", "!": "is not"}[op]
			var err error
			if r.Value, err = tagTitle(ctx, p, sectionID, name, v); err != nil {
				return r, err
			}
		}
		if r.Op == "" {
			return r, unknown
		}
		_, _, err := r.where(0)
		return r, err
	}
	if smartFields[field].kind == "text" || !strings.Contains(v, ",") {
		return one(v)
	}
	// Several values: any of them, or none of them.
	g := rule{Match: "any"}
	if op == "!" {
		g.Match = "all"
	} else if op != "" {
		return rule{}, fmt.Errorf("it uses %q in a way that has no match here", full)
	}
	for _, x := range strings.Split(v, ",") {
		r, err := one(x)
		if err != nil {
			return rule{}, err
		}
		g.Rules = append(g.Rules, r)
	}
	return g, nil
}

// tagTitle finds the name behind a Plex filter value such as genre=1234.
func tagTitle(ctx context.Context, p *plexClient, sectionID, name, value string) (string, error) {
	mc, err := p.get(ctx, "/library/sections/"+url.PathEscape(sectionID)+"/"+url.PathEscape(name), nil)
	if err != nil {
		return "", fmt.Errorf("couldn't look up its %s: %w", name, err)
	}
	for _, d := range mc.Directory {
		if d.Key == value || strings.HasSuffix(d.Key, "/"+value) || strings.EqualFold(d.Title, value) {
			if name == "resolution" || strings.HasSuffix(name, "Codec") {
				return d.Key, nil // the copy stores "1080", not "1080p"
			}
			return d.Title, nil
		}
	}
	return "", fmt.Errorf("its %s %q no longer exists", name, value)
}
