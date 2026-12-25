package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Full control of the DVR: the choices for a recording (which episodes,
// channel, library and folder, quality, start early and end late, how many to
// keep), changing a rule, its priority, skipping one showing, finding a
// programme in the guide, and each person's favourite and hidden channels.
//
// Writing to Plex is only allowed here for recording rules: making, changing,
// ordering and removing them, and skipping one planned recording. The owner
// may let others do this.

func (a *app) dvrRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/dvr/options", a.api(true, a.dvrOptions))
	m.HandleFunc("POST /api/dvr/rule", a.api(true, a.dvrChange))
	m.HandleFunc("POST /api/dvr/move", a.api(true, a.dvrMove))
	m.HandleFunc("POST /api/dvr/skip", a.api(true, a.dvrSkip))
	m.HandleFunc("GET /api/dvr/showings", a.api(true, a.dvrShowings))
	m.HandleFunc("GET /api/dvr/people", a.api(true, ownerOnly(a.dvrPeople)))
	m.HandleFunc("POST /api/dvr/people", a.api(true, ownerOnly(a.dvrPeopleSave)))
	m.HandleFunc("GET /api/guide/search", a.api(true, a.guideSearch))
	m.HandleFunc("POST /api/guide/channel", a.api(true, a.guideChannelSave))
}

// ---- who may change recordings ----

func (a *app) dvrOthers() []int64 {
	var l []int64
	json.Unmarshal([]byte(a.st.kv("dvr_others")), &l)
	return l
}

func (a *app) dvrMay(u *user) bool {
	return u != nil && (u.Owner || slices.Contains(a.dvrOthers(), u.ID))
}

// dvrPlex is the Plex sign-in that changes recordings: the DVR is the
// owner's, so someone the owner lets in works through the owner's.
func (a *app) dvrPlex(u *user) (*plexClient, error) {
	if !a.dvrMay(u) {
		return nil, httpErr{403, "Only the owner can change recordings."}
	}
	if u.Owner {
		return a.plex(u), nil
	}
	us, err := a.st.users()
	if err != nil {
		return nil, err
	}
	for _, x := range us {
		if x.Owner {
			return a.plex(x), nil
		}
	}
	return nil, httpErr{403, "Only the owner can change recordings."}
}

// dvrRead is the sign-in for reading the guide and the schedule.
func (a *app) dvrRead(u *user) *plexClient {
	if !u.Owner && a.dvrMay(u) {
		if p, err := a.dvrPlex(u); err == nil {
			return p
		}
	}
	return a.plex(u)
}

func (a *app) dvrPeople(c *call) (any, error) {
	us, err := a.st.users()
	if err != nil {
		return nil, err
	}
	allowed := a.dvrOthers()
	out := []map[string]any{}
	for _, u := range us {
		if !u.Owner {
			out = append(out, map[string]any{"id": u.ID, "name": u.Name, "may": slices.Contains(allowed, u.ID)})
		}
	}
	return map[string]any{"people": out}, nil
}

func (a *app) dvrPeopleSave(c *call) (any, error) {
	var in struct {
		ID  int64
		May bool
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	l := slices.DeleteFunc(a.dvrOthers(), func(x int64) bool { return x == in.ID })
	if in.May {
		us, err := a.st.users()
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(us, func(u *user) bool { return u.ID == in.ID && !u.Owner }) {
			return nil, bad("That person isn't known here.")
		}
		l = append(l, in.ID)
	}
	b, _ := json.Marshal(l)
	return map[string]any{"ok": true}, a.st.setKV("dvr_others", string(b))
}

// ---- favourite and hidden channels, each person's own ----

type myChannels struct {
	Fav    []string `json:"fav"`
	Hidden []string `json:"hidden"`
}

func (a *app) guideChannels(u *user) myChannels {
	var x myChannels
	json.Unmarshal([]byte(a.st.kv(fmt.Sprintf("guidech:%d", u.ID))), &x)
	if x.Fav == nil {
		x.Fav = []string{}
	}
	if x.Hidden == nil {
		x.Hidden = []string{}
	}
	return x
}

func (a *app) guideChannelSave(c *call) (any, error) {
	var in struct {
		ID          string
		Fav, Hidden *bool
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !channelRE.MatchString(in.ID) {
		return nil, bad("That channel isn't valid.")
	}
	x := a.guideChannels(c.u)
	set := func(l []string, on *bool) []string {
		if on == nil {
			return l
		}
		l = slices.DeleteFunc(l, func(s string) bool { return s == in.ID })
		if *on && len(l) < 500 {
			l = append(l, in.ID)
		}
		return l
	}
	x.Fav, x.Hidden = set(x.Fav, in.Fav), set(x.Hidden, in.Hidden)
	b, _ := json.Marshal(x)
	return x, a.st.setKV(fmt.Sprintf("guidech:%d", c.u.ID), string(b))
}

// kindOf sorts a programme for the guide's filters.
func kindOf(it *plexItem) string {
	if it.Type == "movie" {
		return "film"
	}
	for _, g := range it.Genre {
		t := strings.ToLower(g.Tag)
		switch {
		case strings.Contains(t, "sport") || strings.Contains(t, "football") || strings.Contains(t, "basketball") || strings.Contains(t, "baseball") || strings.Contains(t, "hockey") || strings.Contains(t, "soccer"):
			return "sport"
		case t == "news" || strings.Contains(t, "news"):
			return "news"
		}
	}
	return ""
}

// ---- the choices for a recording ----

type plexSetting struct {
	ID      string          `json:"id"`
	Label   string          `json:"label"`
	Type    string          `json:"type"`
	Enum    string          `json:"enumValues"`
	Hidden  bool            `json:"hidden"`
	Value   json.RawMessage `json:"value"`
	Default json.RawMessage `json:"default"`
}

func rawText(v json.RawMessage) string {
	var s string
	if json.Unmarshal(v, &s) != nil {
		if s = string(v); s == "null" {
			s = ""
		}
	}
	return s
}

func (s plexSetting) value() string {
	if len(s.Value) == 0 || string(s.Value) == "null" {
		return rawText(s.Default)
	}
	return rawText(s.Value)
}

// options gives Plex's list of values: "0:New and Repeat Airings|1:New…".
func (s plexSetting) options() [][2]string {
	if s.Enum == "" {
		return nil
	}
	var out [][2]string
	for _, x := range strings.Split(s.Enum, "|") {
		k, label, _ := strings.Cut(x, ":")
		if l, err := url.QueryUnescape(label); err == nil {
			label = l
		}
		if p, ok := plainOption[s.ID+"="+k]; ok {
			label = p
		}
		out = append(out, [2]string{k, label})
	}
	return out
}

// Plain words for Plex's settings, in the order they are shown. Settings
// Plex hides keep their value and aren't shown.
var plainSetting = []struct{ id, label string }{
	{"onlyNewAirings", "Which episodes"},
	{"lineupChannel", "Channel"},
	{"startTimeslot", "Time of day"},
	{"startOffsetMinutes", "Start early (minutes)"},
	{"endOffsetMinutes", "End late (minutes)"},
	{"autoDeletionItemPolicyUnwatchedLibrary", "How many to keep"},
	{"autoDeletionItemPolicyWatchedLibrary", "Delete after watching"},
	{"minVideoQuality", "Picture"},
	{"comskipMethod", "Adverts"},
	{"recordPartials", "Record it even if it has already started"},
	{"replaceLowerQuality", "Swap for a sharper copy when one comes"},
}

var plainOption = map[string]string{
	"onlyNewAirings=0": "New and repeats", "onlyNewAirings=1": "New only",
	"lineupChannel=": "Any channel", "startTimeslot=-1": "Any time",
	"minVideoQuality=0": "HD when there is one", "minVideoQuality=720": "HD only",
	"comskipMethod=-1": "As the DVR is set", "comskipMethod=0": "Leave them in", "comskipMethod=1": "Cut them out", "comskipMethod=2": "Mark them so they can be skipped",
	"autoDeletionItemPolicyUnwatchedLibrary=0": "All of them", "autoDeletionItemPolicyWatchedLibrary=0": "Never",
}

type shownSetting struct {
	ID      string      `json:"id"`
	Label   string      `json:"label"`
	Type    string      `json:"type"`
	Value   string      `json:"value"`
	Options [][2]string `json:"options,omitempty"`
	More    bool        `json:"more,omitempty"` // under "More choices"
}

func showSettings(l []plexSetting) []shownSetting {
	rank := map[string]int{}
	for i, x := range plainSetting {
		rank[x.id] = i + 1
	}
	out := []shownSetting{}
	for _, s := range l {
		if s.Hidden || s.ID == "" {
			continue
		}
		label := s.Label
		if r := rank[s.ID]; r > 0 {
			label = plainSetting[r-1].label
		}
		if label == "" {
			continue
		}
		out = append(out, shownSetting{ID: s.ID, Label: label, Type: s.Type, Value: s.value(), Options: s.options(), More: rank[s.ID] == 0 || rank[s.ID] > 7})
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := rank[out[i].ID], rank[out[j].ID]
		return x != 0 && (y == 0 || x < y)
	})
	return out
}

var prefIDRE = regexp.MustCompile(`^[A-Za-z0-9_]{1,60}$`)

// setPrefs puts every setting on the request: the person's choice where
// given, else what Plex has. A choice must be one Plex offers.
func setPrefs(q url.Values, known []plexSetting, chosen map[string]string) error {
	for id := range chosen {
		if !slices.ContainsFunc(known, func(s plexSetting) bool { return s.ID == id && !s.Hidden }) {
			return bad("That recording choice isn't one Plex offers.")
		}
	}
	for _, s := range known {
		if !prefIDRE.MatchString(s.ID) {
			continue
		}
		v := s.value()
		if x, ok := chosen[s.ID]; ok {
			if err := s.check(x); err != nil {
				return err
			}
			v = x
		}
		if len(v) < 200 {
			q.Set("prefs["+s.ID+"]", v)
		}
	}
	return nil
}

func (s plexSetting) check(v string) error {
	if o := s.options(); o != nil {
		if !slices.ContainsFunc(o, func(x [2]string) bool { return x[0] == v }) {
			return bad("That choice for “" + s.Label + "” isn't one Plex offers.")
		}
		return nil
	}
	switch s.Type {
	case "int":
		n, err := strconv.Atoi(v)
		if err != nil || n < -1000 || n > 1000 {
			return bad("“" + s.Label + "” needs a number.")
		}
	case "bool":
		if v != "true" && v != "false" {
			return bad("“" + s.Label + "” is yes or no.")
		}
	default:
		if len(v) > 120 || strings.ContainsAny(v, "\r\n") {
			return bad("“" + s.Label + "” is too long.")
		}
	}
	return nil
}

// subOption is one way Plex can record something: this one, or the series.
type subOption struct {
	Type      num           `json:"type"`
	Library   num           `json:"targetLibrarySectionID"`
	Location  num           `json:"targetSectionLocationID"`
	Params    string        `json:"parameters"`
	Title     string        `json:"title"`
	LibTitle  string        `json:"librarySectionTitle"`
	Setting   []plexSetting `json:"Setting"`
	Directory struct {
		Type  string `json:"type"`
		Title string `json:"title"`
	} `json:"Directory"`
	Video struct {
		Type string `json:"type"`
	} `json:"Video"`
}

// kind is the kind of library it goes to.
func (o *subOption) kind() string {
	if q, err := url.ParseQuery(o.Params); err == nil && q.Get("params[libraryType]") != "" {
		if q.Get("params[libraryType]") == "1" {
			return "movie"
		}
		return "show"
	}
	if o.Type == 1 || o.Directory.Type == "movie" || o.Video.Type == "movie" {
		return "movie"
	}
	return "show"
}

func templates(ctx context.Context, p *plexClient, guid string) ([]subOption, error) {
	var t struct {
		MediaContainer struct {
			Templates []struct {
				Subs []subOption `json:"MediaSubscription"`
			} `json:"SubscriptionTemplate"`
		} `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", "/media/subscriptions/template", url.Values{"guid": {guid}}, &t); err != nil {
		return nil, err
	}
	var out []subOption
	for _, x := range t.MediaContainer.Templates {
		out = append(out, x.Subs...)
	}
	return out, nil
}

type dvrFolder struct {
	ID   int    `json:"id"`
	Path string `json:"path"`
}

type dvrLibrary struct {
	ID      int         `json:"id"`
	Title   string      `json:"title"`
	Folders []dvrFolder `json:"folders"`
}

// libraries lists where recordings of a kind can go: each library and its
// folders.
func libraries(ctx context.Context, p *plexClient, kind string) ([]dvrLibrary, error) {
	var r struct {
		MediaContainer struct {
			Directory []struct {
				Key      string `json:"key"`
				Title    string `json:"title"`
				Type     string `json:"type"`
				Location []struct {
					ID   num    `json:"id"`
					Path string `json:"path"`
				} `json:"Location"`
			} `json:"Directory"`
		} `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", "/library/sections", nil, &r); err != nil {
		return nil, err
	}
	out := []dvrLibrary{}
	for _, d := range r.MediaContainer.Directory {
		id, err := strconv.Atoi(d.Key)
		if d.Type != kind || err != nil {
			continue
		}
		l := dvrLibrary{ID: id, Title: d.Title, Folders: []dvrFolder{}}
		for _, x := range d.Location {
			l.Folders = append(l.Folders, dvrFolder{int(x.ID), x.Path})
		}
		out = append(out, l)
	}
	return out, nil
}

// pickFolder checks a library and folder chosen for recordings. No folder
// means the library's first.
func pickFolder(ctx context.Context, p *plexClient, kind string, lib, folder int) (int, int, error) {
	ls, err := libraries(ctx, p, kind)
	if err != nil {
		return 0, 0, err
	}
	for _, l := range ls {
		if l.ID != lib {
			continue
		}
		for _, f := range l.Folders {
			if folder == 0 || f.ID == folder {
				return lib, f.ID, nil
			}
		}
	}
	return 0, 0, bad("That library or folder isn't one recordings can go to.")
}

type shownChoice struct {
	Type     int            `json:"type"`
	Title    string         `json:"title"`
	Series   bool           `json:"series"`
	Settings []shownSetting `json:"settings"`
	Library  int            `json:"library"`
	Folder   int            `json:"folder"`
}

// dvrOptions gives the choices for recording a programme (guid) or for
// changing a rule (sub), with the libraries and folders it can go to.
func (a *app) dvrOptions(c *call) (any, error) {
	p, err := a.dvrPlex(c.u)
	if err != nil {
		return nil, err
	}
	ctx := c.r.Context()
	var opts []subOption
	title := ""
	if sub := c.r.FormValue("sub"); sub != "" {
		if !subRE.MatchString(sub) {
			return nil, bad("That recording isn't valid.")
		}
		o, err := dvrRule(ctx, p, sub)
		if err != nil {
			return nil, err
		}
		opts, title = []subOption{o}, o.Directory.Title
	} else {
		guid := c.r.FormValue("guid")
		if !guidRE.MatchString(guid) {
			return nil, bad("That programme isn't valid.")
		}
		if opts, err = templates(ctx, p, guid); err != nil {
			return nil, err
		}
	}
	if len(opts) == 0 {
		return nil, bad("Plex can't record this.")
	}
	out := []shownChoice{}
	for _, o := range opts {
		out = append(out, shownChoice{Type: int(o.Type), Title: o.Title, Series: o.Type == 2, Settings: showSettings(o.Setting), Library: int(o.Library), Folder: int(o.Location)})
		if title == "" {
			title = o.Directory.Title
		}
	}
	libs, err := libraries(ctx, p, opts[0].kind())
	if err != nil {
		return nil, err
	}
	return map[string]any{"title": title, "choices": out, "libraries": libs}, nil
}

func dvrRule(ctx context.Context, p *plexClient, sub string) (subOption, error) {
	var r struct {
		MediaContainer struct {
			Subs []subOption `json:"MediaSubscription"`
		} `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", "/media/subscriptions/"+sub, url.Values{"includeSettings": {"1"}}, &r); err != nil {
		return subOption{}, err
	}
	if len(r.MediaContainer.Subs) == 0 {
		return subOption{}, httpErr{404, "That recording rule has gone."}
	}
	return r.MediaContainer.Subs[0], nil
}

// dvrChange changes a rule's choices and where its recordings go.
func (a *app) dvrChange(c *call) (any, error) {
	var in struct {
		Sub             string
		Prefs           map[string]string
		Library, Folder int
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !subRE.MatchString(in.Sub) {
		return nil, bad("That recording isn't valid.")
	}
	p, err := a.dvrPlex(c.u)
	if err != nil {
		return nil, err
	}
	ctx := c.r.Context()
	o, err := dvrRule(ctx, p, in.Sub)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	if err := setPrefs(q, o.Setting, in.Prefs); err != nil {
		return nil, err
	}
	if in.Library > 0 {
		lib, folder, err := pickFolder(ctx, p, o.kind(), in.Library, in.Folder)
		if err != nil {
			return nil, err
		}
		q.Set("targetLibrarySectionID", strconv.Itoa(lib))
		q.Set("targetSectionLocationID", strconv.Itoa(folder))
	}
	if err := p.call(ctx, "PUT", "/media/subscriptions/"+in.Sub, q, nil); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "message": "Changed."}, nil
}

// dvrMove changes a rule's priority: it goes just after another one, or
// first when none is given. When two clash, the higher one records.
func (a *app) dvrMove(c *call) (any, error) {
	var in struct{ Sub, After string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !subRE.MatchString(in.Sub) || in.After != "" && !subRE.MatchString(in.After) || in.Sub == in.After {
		return nil, bad("That recording isn't valid.")
	}
	p, err := a.dvrPlex(c.u)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	if in.After != "" {
		q.Set("after", in.After)
	}
	if err := p.call(c.r.Context(), "PUT", "/media/subscriptions/"+in.Sub+"/move", q, nil); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

var opRE = regexp.MustCompile(`^[0-9a-f]{16,64}$`)

// dvrSkip leaves out one planned recording; the rest of the series stays.
func (a *app) dvrSkip(c *call) (any, error) {
	var in struct{ Op string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !opRE.MatchString(in.Op) {
		return nil, bad("That recording isn't valid.")
	}
	p, err := a.dvrPlex(c.u)
	if err != nil {
		return nil, err
	}
	if err := p.call(c.r.Context(), "DELETE", "/media/grabbers/operations/"+in.Op, nil, nil); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "message": "It won't record this one."}, nil
}

// clashes says which recordings meet more others at one moment than there
// are tuners: one of them would be missed.
func clashes(l []airing, tuners int) []bool {
	out := make([]bool, len(l))
	if tuners <= 0 {
		return out
	}
	busy := func(t int64) (n int) {
		for _, x := range l {
			if x.Begins <= t && t < x.Ends {
				n++
			}
		}
		return
	}
	for i, x := range l {
		for _, y := range l {
			if t := max(x.Begins, y.Begins); t < x.Ends && t < y.Ends && busy(t) > tuners {
				out[i] = true
				break
			}
		}
	}
	return out
}

// recentlyRecorded lists what came into the library lately for the rules: of
// it, what Plex gave this person.
func (a *app) recentlyRecorded(ctx context.Context, u *user, titles []string) []map[string]any {
	out := []map[string]any{}
	if len(titles) == 0 {
		return out
	}
	b, _ := json.Marshal(titles)
	rows, err := a.st.db.QueryContext(ctx, `SELECT key,type,ifnull(title,''),ifnull(show_title,''),ifnull(season,0),ifnull(episode,0),ifnull(added_at,0),ifnull(thumb,'') FROM items
		WHERE type IN ('episode','movie') AND added_at>?1 AND (CASE type WHEN 'episode' THEN show_title ELSE title END) COLLATE NOCASE IN (SELECT value FROM json_each(?2))
		AND EXISTS(SELECT 1 FROM state g WHERE g.user_id=?3 AND g.key=items.key) ORDER BY added_at DESC LIMIT 5000`, time.Now().Unix()-30*86400, string(b), u.ID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var key, typ, title, show, thumb string
		var season, ep, at int64
		if rows.Scan(&key, &typ, &title, &show, &season, &ep, &at, &thumb) == nil {
			out = append(out, map[string]any{"key": key, "type": typ, "title": title, "show": show, "season": season, "episode": ep, "added": at, "thumb": thumb})
		}
	}
	return out
}

// ---- finding programmes ----

// showings lists the coming showings of a show or film in the guide.
func showings(ctx context.Context, p *plexClient, d dvr, guid string, chans map[string]*guideChannel, now int64) ([]airing, error) {
	path := "/" + d.EPG + "/metadata/" + url.QueryEscape(guid)
	if strings.Contains(guid, "/show/") {
		path += "/grandchildren"
	}
	var r struct {
		MediaContainer struct {
			Metadata []epgItem `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", path, nil, &r); err != nil {
		return nil, err
	}
	out := []airing{}
	for i := range r.MediaContainer.Metadata {
		as, _ := r.MediaContainer.Metadata[i].airings()
		for _, x := range as {
			if x.Ends <= now {
				continue
			}
			if ch := chans[x.ChannelID]; ch != nil {
				x.Number, x.Channel, x.Logo = ch.Number, ch.Name, ch.Logo
				x.ChannelID = ch.ID
			}
			out = append(out, x)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Begins < out[j].Begins })
	return out, nil
}

func allChannels(ctx context.Context, p *plexClient, ds []dvr) map[string]*guideChannel {
	chans := map[string]*guideChannel{}
	for _, d := range ds {
		if chs, err := lineup(ctx, p, d); err == nil {
			for _, ch := range chs {
				chans[ch.ID] = ch
			}
		}
	}
	return chans
}

// markPlanned marks the showings that are set to record.
func markPlanned(ctx context.Context, p *plexClient, l []airing) {
	ops, series, err := scheduled(ctx, p)
	if err != nil {
		return
	}
	rec := map[string]plannedOp{}
	for _, op := range ops {
		for _, m := range op.Meta.Media {
			rec[m.Channel+"|"+strconv.FormatInt(int64(m.Begins), 10)] = op
		}
	}
	for i := range l {
		if op, ok := rec[l[i].ChannelID+"|"+strconv.FormatInt(l[i].Begins, 10)]; ok {
			l[i].Sub = subID(op.Sub)
			l[i].Series = series[l[i].Sub]
			if opRE.MatchString(op.ID) {
				l[i].Op = op.ID
			}
			if l[i].Sub == "" {
				l[i].Sub = "?"
			}
		}
	}
}

// dvrShowings gives the other showings of one programme, for a clash.
func (a *app) dvrShowings(c *call) (any, error) {
	guid, show := c.r.FormValue("guid"), c.r.FormValue("show")
	if !guidRE.MatchString(guid) || show != "" && !guidRE.MatchString(show) {
		return nil, bad("That programme isn't valid.")
	}
	p, ctx := a.dvrRead(c.u), c.r.Context()
	ds, err := dvrs(ctx, p)
	if err != nil {
		return nil, err
	}
	chans, now, out := allChannels(ctx, p, ds), time.Now().Unix(), []airing{}
	look := guid
	if show != "" {
		look = show
	}
	for _, d := range ds {
		l, err := showings(ctx, p, d, look, chans, now)
		if err != nil {
			return nil, err
		}
		for _, x := range l {
			if x.GUID == guid {
				out = append(out, x)
			}
		}
	}
	markPlanned(ctx, p, out)
	return map[string]any{"showings": out}, nil
}

// guideSearch finds shows and films in the guide and their coming showings.
func (a *app) guideSearch(c *call) (any, error) {
	q := strings.TrimSpace(c.r.FormValue("q"))
	if q == "" || len(q) > 100 {
		return map[string]any{"results": []any{}}, nil
	}
	p, ctx := a.dvrRead(c.u), c.r.Context()
	ds, err := dvrs(ctx, p)
	if err != nil {
		return nil, err
	}
	type found struct {
		GUID     string   `json:"guid"`
		Title    string   `json:"title"`
		Type     string   `json:"type"`
		Year     int      `json:"year,omitempty"`
		Thumb    string   `json:"thumb,omitempty"`
		Sub      string   `json:"sub,omitempty"` // a rule already records it
		Showings []airing `json:"showings"`
	}
	chans, now, out, seen := allChannels(ctx, p, ds), time.Now().Unix(), []found{}, map[string]bool{}
	for _, d := range ds {
		var r struct {
			MediaContainer struct {
				Hub []struct {
					Metadata []struct {
						plexItem
						Sub string `json:"subscriptionID"`
					} `json:"Metadata"`
				} `json:"Hub"`
			} `json:"MediaContainer"`
		}
		if err := p.call(ctx, "GET", "/"+d.EPG+"/hubs/search", url.Values{"query": {q}, "limit": {"10"}}, &r); err != nil {
			return nil, err
		}
		for _, h := range r.MediaContainer.Hub {
			for _, it := range h.Metadata {
				if (it.Type != "show" && it.Type != "movie") || !guidRE.MatchString(it.GUID) || seen[it.GUID] || len(out) >= 12 {
					continue
				}
				seen[it.GUID] = true
				f := found{GUID: it.GUID, Title: it.Title, Type: it.Type, Year: int(it.Year), Thumb: it.Thumb}
				if subRE.MatchString(it.Sub) {
					f.Sub = it.Sub
				}
				if f.Showings, err = showings(ctx, p, d, it.GUID, chans, now); err != nil {
					f.Showings = []airing{}
				}
				if len(f.Showings) > 30 {
					f.Showings = f.Showings[:30]
				}
				out = append(out, f)
			}
		}
	}
	all := []airing{}
	for _, f := range out {
		all = append(all, f.Showings...)
	}
	markPlanned(ctx, p, all)
	for i, k := range out {
		out[i].Showings, all = all[:len(k.Showings)], all[len(k.Showings):]
	}
	// Those on soon come first; those with nothing coming go last.
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i].Showings, out[j].Showings
		return len(x) > 0 && (len(y) == 0 || x[0].Begins < y[0].Begins)
	})
	return map[string]any{"results": out, "owner": a.dvrMay(c.u)}, nil
}

// oneShowing narrows Plex's recording to one of a programme's showings.
// Plex lists them as params[airingTimes] (times) and params[airingChannels]
// (channel=name, each escaped).
func oneShowing(q url.Values, at int64, channel string) error {
	var keep []string
	for _, x := range strings.Split(q.Get("params[airingChannels]"), ",") {
		y, err := url.QueryUnescape(x)
		if id, _, _ := strings.Cut(y, "="); err == nil && id == channel {
			keep = append(keep, x)
		}
	}
	times := strings.Split(q.Get("params[airingTimes]"), ",")
	if len(keep) == 0 || !slices.Contains(times, strconv.FormatInt(at, 10)) {
		return bad("Plex doesn't offer that showing.")
	}
	q.Set("params[airingChannels]", keep[0])
	q.Set("params[airingTimes]", strconv.FormatInt(at, 10))
	return nil
}
