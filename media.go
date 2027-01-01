package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Music, audiobooks, photos, Live TV and the recording schedule.

// sectionKind tells audiobooks from music: Plex calls both "artist".
func sectionKind(s section) string {
	if s.Type == "artist" && (strings.Contains(strings.ToLower(s.Agent), "audnex") || regexp.MustCompile(`(?i)audio\s*-?books?`).MatchString(s.Title+" "+s.Agent)) {
		return "audiobook"
	}
	return s.Type
}

// ---- listening ----

func (a *app) listen(c *call) (any, error) {
	key := c.r.PathValue("key")
	if !keyRE.MatchString(key) {
		return nil, errNotFound
	}
	var in struct {
		Session string
		Quality string // "" for the original, or a top bitrate in kbps
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !sessionRE.MatchString(in.Session) {
		return nil, bad("That player session isn't valid.")
	}
	if err := a.awake(c.u); err != nil {
		return nil, err
	}
	p, err := a.plexFor(c.u, key)
	if err != nil {
		return nil, err
	}
	it, err := p.item(c.r.Context(), key)
	if err != nil {
		return nil, err
	}
	if it.Type != "track" || len(it.Media) == 0 || len(it.Media[0].Part) == 0 {
		return nil, bad("Plex has no sound file for this.")
	}
	md, pt := it.Media[0], it.Media[0].Part[0]
	plain := map[string]bool{"mp3": true, "aac": true, "flac": true}[md.AudioCodec] && map[string]bool{"mp3": true, "mp4": true, "m4a": true, "m4b": true, "flac": true, "aac": true}[pt.Container]
	u := p.streamBase() + pt.Key
	rate := musicQuality(in.Quality)
	if !plain || rate > 0 {
		if rate == 0 {
			rate = 320
		}
		u = p.streamBase() + "/music/:/transcode/universal/start.mp3?" + url.Values{"path": {"/library/metadata/" + key}, "mediaIndex": {"0"}, "partIndex": {"0"}, "protocol": {"http"}, "directPlay": {"0"}, "directStream": {"0"},
			"maxAudioBitrate": {strconv.Itoa(rate)}, "session": {in.Session}, "X-Plex-Session-Identifier": {in.Session}, "X-Plex-Platform": {"Chrome"},
			"X-Plex-Client-Profile-Extra": {"add-transcode-target(type=musicProfile&context=streaming&protocol=http&container=mp3&audioCodec=mp3)"}}.Encode()
	}
	// Plex forgets the place in most audio, so Frontarr keeps its own.
	off := int64(it.ViewOffset)
	a.st.db.QueryRow(`SELECT offset FROM listening WHERE user_id=? AND key=?`, c.u.ID, key).Scan(&off)
	thumb := it.ParentThumb
	if thumb == "" {
		thumb = it.ShowThumb
	}
	out := map[string]any{"url": u, "title": it.Title, "album": it.ParentTitle, "albumKey": it.ParentKey, "artist": it.ShowTitle, "thumb": thumb, "duration": it.Duration, "offset": off, "audiobook": a.isBook(c.u, p.mark+strconv.Itoa(int(it.SectionID))),
		"codec": md.AudioCodec, "bitrate": md.Bitrate, "converted": u != p.streamBase()+pt.Key}
	if l := soundInfo(pt); l != nil {
		out["loudness"] = l
	}
	if l := lyricsOf(pt); l != nil {
		out["lyrics"] = l
	}
	a.bedInfo(c.u, out)
	return out, nil
}

// sections are the libraries a person sees: Plex's, less any of this
// server's that BackTrackarr hides from them.
func (a *app) sections(u *user) []map[string]string {
	out := []map[string]string{}
	json.Unmarshal([]byte(a.st.kv(fmt.Sprintf("sections:%d", u.ID))), &out)
	if hide := a.hiddenFor(u); len(hide) > 0 {
		kept := out[:0]
		for _, s := range out {
			if !hide[s["id"]] {
				kept = append(kept, s)
			}
		}
		out = kept
	}
	return out
}

// sectionHidden: BackTrackarr hides this library from the person.
func (a *app) sectionHidden(u *user, id string) bool {
	return a.hiddenFor(u)[id]
}

func (a *app) isBook(u *user, section string) bool {
	for _, s := range a.sections(u) {
		if s["id"] == section {
			return s["kind"] == "audiobook"
		}
	}
	return false
}

// keepPlace remembers where somebody stopped listening.
func (a *app) keepPlace(u *user, key string, ms, duration int64) {
	if duration > 0 && ms > duration*97/100 {
		ms = 0
	}
	if _, err := a.st.db.Exec(`INSERT INTO listening SELECT ?,key,?,? FROM items WHERE key=? AND type='track' ON CONFLICT(user_id,key) DO UPDATE SET offset=excluded.offset,at=excluded.at`,
		u.ID, ms, time.Now().Unix(), key); err != nil {
		log.Printf("place in %s: %v", key, err)
	}
}

// ---- photos: albums are folders, so they are opened one level at a time ----

type photo struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Album bool   `json:"album"`
	Thumb string `json:"thumb"`
	Taken string `json:"taken"`
	Video bool   `json:"video,omitempty"`
}

func (a *app) photos(c *call) (any, error) {
	f := c.r.URL.Query()
	// Every photo and video of a library at once, without albums, so they
	// can be picked by when they were taken and by kind.
	flat := f.Get("flat") == "1"
	year, month, kind := f.Get("year"), f.Get("month"), f.Get("kind")
	if flat {
		if y, err := strconv.Atoi(year); year != "" && (err != nil || y < 1800 || y > 9999) {
			return nil, bad("That year can't be used.")
		}
		if mo, err := strconv.Atoi(month); month != "" && (err != nil || mo < 1 || mo > 12) {
			return nil, bad("That month can't be used.")
		} else if month != "" {
			month = fmt.Sprintf("%02d", mo)
		}
		if kind != "" && kind != "photo" && kind != "video" {
			return nil, bad("Pick photos or videos.")
		}
	}
	paths, types := []string{}, []string{""}
	if k := f.Get("key"); keyRE.MatchString(k) && !flat {
		paths = append(paths, "/library/metadata/"+k+"/children")
	} else if s := f.Get("section"); keyRE.MatchString(s) && !a.sectionHidden(c.u, s) {
		paths = append(paths, "/library/sections/"+s+"/all")
		if flat {
			types = map[string][]string{"": {"13", "12"}, "photo": {"13"}, "video": {"12"}}[kind]
		}
	} else {
		return nil, errNotFound
	}
	out, whole, years := []photo{}, wantsWhole(c.r), map[string]bool{}
	p, err := a.plexFor(c.u, f.Get("key")+f.Get("section"))
	if err != nil {
		return nil, err
	}
	for _, t := range types {
		var q url.Values
		if t != "" {
			q = url.Values{"type": {t}, "sort": {"originallyAvailableAt:desc"}}
		}
		err = p.all(c.r.Context(), paths[0], q, func(items []plexItem, _ int) (bool, error) {
			for _, it := range items {
				video := it.Type == "clip"
				if it.Type != "photo" && !(flat && video) {
					continue
				}
				// Plex gives the day taken as 2024-07-15, sometimes with a time.
				if len(it.Released) >= 4 && it.Released[0] >= '1' { // every year there is, whatever is chosen
					years[it.Released[:4]] = true
				}
				if year != "" && !strings.HasPrefix(it.Released, year+"-") || month != "" && (len(it.Released) < 7 || it.Released[5:7] != month) {
					continue
				}
				out = append(out, photo{it.RatingKey, it.Title, !flat && strings.HasSuffix(it.Key, "/children"), it.Thumb, it.Released, video})
			}
			return whole || len(out) < 5000, nil
		})
		if err != nil {
			return nil, err
		}
	}
	if flat && len(types) > 1 { // newest first, photos and videos together
		sort.SliceStable(out, func(i, j int) bool { return out[i].Taken > out[j].Taken })
	}
	if whole {
		return a.wholePhotos(c.u, out, newestFirst(years)), nil
	}
	return out, nil
}

// ---- Live TV ----

type dvr struct {
	Key    string `json:"key"`
	EPG    string `json:"epgIdentifier"`
	Device []struct {
		Tuners num `json:"tuners"`
	} `json:"Device"`
}

var epgRE = regexp.MustCompile(`^[A-Za-z0-9.:_-]+$`)

func dvrs(ctx context.Context, p *plexClient) ([]dvr, error) {
	var r struct {
		MediaContainer struct {
			Dvr []dvr `json:"Dvr"`
		} `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", "/livetv/dvrs", nil, &r); err != nil {
		return nil, err
	}
	var out []dvr
	for _, d := range r.MediaContainer.Dvr {
		if epgRE.MatchString(d.EPG) && keyRE.MatchString(d.Key) {
			out = append(out, d)
		}
	}
	return out, nil
}

type airing struct {
	Title     string `json:"title"`
	Show      string `json:"show"`
	Season    int    `json:"season"`
	Episode   int    `json:"episode"`
	Summary   string `json:"summary"`
	Thumb     string `json:"thumb"`
	Begins    int64  `json:"begins"`
	Ends      int64  `json:"ends"`
	Channel   string `json:"channel,omitempty"`
	New       bool   `json:"new"`
	GUID      string `json:"guid,omitempty"`
	Type      string `json:"type,omitempty"`
	ChannelID string `json:"channelId,omitempty"`
	Logo      string `json:"logo,omitempty"`
	Number    string `json:"number,omitempty"`
	Sub       string `json:"sub,omitempty"`    // the recording rule that records it
	Series    bool   `json:"series,omitempty"` // that rule is for the whole series
	Kind      string `json:"kind,omitempty"`   // film, sport or news, for the guide's filters
	Op        string `json:"op,omitempty"`     // Plex's planned recording, to skip just this one
	Clash     bool   `json:"clash,omitempty"`  // more recordings at once than there are tuners
}

type epgItem struct {
	plexItem
	Media []struct {
		Begins  num    `json:"beginsAt"`
		Ends    num    `json:"endsAt"`
		Channel string `json:"channelIdentifier"`
		Title   string `json:"channelTitle"`
		Thumb   string `json:"channelThumb"`
		VCN     string `json:"channelVcn"`
		New     num    `json:"premiere"`
	} `json:"Media"`
}

func (it *epgItem) airings() (out []airing, channels []string) {
	thumb := it.ShowThumb
	if thumb == "" {
		thumb = it.Thumb
	}
	for _, m := range it.Media {
		out = append(out, airing{Title: it.Title, Show: it.ShowTitle, Season: int(it.Season), Episode: int(it.Index), Summary: it.Summary, Thumb: thumb, Begins: int64(m.Begins), Ends: int64(m.Ends),
			Channel: m.Title, New: m.New != 0, GUID: it.GUID, Type: it.Type, ChannelID: m.Channel, Logo: m.Thumb, Number: m.VCN, Kind: kindOf(&it.plexItem)})
		channels = append(channels, m.Channel)
	}
	return
}

type guideChannel struct {
	ID      string   `json:"id"`
	DVR     string   `json:"dvr"`
	Number  string   `json:"number"`
	Name    string   `json:"name"`
	Logo    string   `json:"logo"`
	Fav     bool     `json:"fav,omitempty"`
	Hidden  bool     `json:"hidden,omitempty"`
	Airings []airing `json:"airings"`
}

// lineup lists a DVR's channels with their logos.
func lineup(ctx context.Context, p *plexClient, d dvr) ([]*guideChannel, error) {
	var r struct {
		MediaContainer struct {
			Channel []struct {
				ID    string `json:"id"`
				Title string `json:"title"`
				Sign  string `json:"callSign"`
				VCN   string `json:"vcn"`
				Thumb string `json:"thumb"`
			} `json:"Channel"`
		} `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", "/"+d.EPG+"/lineups/dvr/channels", nil, &r); err != nil {
		return nil, err
	}
	var out []*guideChannel
	for _, ch := range r.MediaContainer.Channel {
		name := ch.Title
		if name == "" {
			name = ch.Sign
		}
		out = append(out, &guideChannel{ID: ch.ID, DVR: d.Key, Number: ch.VCN, Name: name, Logo: ch.Thumb, Airings: []airing{}})
	}
	return out, nil
}

// grid goes through what a DVR's guide has between two times.
func grid(ctx context.Context, p *plexClient, d dvr, from, until int64, each func(*epgItem)) error {
	// Plex wants "beginsAt<=" written with the comparison in the name.
	for start := 0; ; start += 200 {
		var g struct {
			MediaContainer struct {
				Total    num       `json:"totalSize"`
				Metadata []epgItem `json:"Metadata"`
			} `json:"MediaContainer"`
		}
		q := fmt.Sprintf("/%s/grid?type=1,4&beginsAt%%3C=%d&endsAt%%3E=%d&X-Plex-Container-Start=%d&X-Plex-Container-Size=200", d.EPG, until, from, start)
		if err := p.call(ctx, "GET", q, nil, &g); err != nil {
			return err
		}
		for i := range g.MediaContainer.Metadata {
			each(&g.MediaContainer.Metadata[i])
		}
		if n := len(g.MediaContainer.Metadata); n < 200 || start+n >= int(g.MediaContainer.Total) {
			return nil
		}
	}
}

// gridKept is grid for the guide page, with Plex's answer kept a while: the
// listings are Plex's slowest answer, and they rarely change. Times are
// rounded out to half hours so that guides opened a minute apart share an
// answer. One under three minutes old is given as it is; up to half an hour
// old it is still given at once, and asked for again behind the scenes.
// What is kept is only read, never changed.
var gridKeptAt = struct {
	sync.Mutex
	m    map[string]*keptGrid
	busy map[string]bool
}{m: map[string]*keptGrid{}, busy: map[string]bool{}}

type keptGrid struct {
	guide       string // whose: the server and its guide
	from, until int64
	items       []*epgItem
	at          time.Time
}

const gridFresh, gridOld = 3 * time.Minute, 30 * time.Minute

func gridKept(ctx context.Context, p *plexClient, d dvr, from, until int64) ([]*epgItem, error) {
	from -= from % 1800
	until += (1800 - until%1800) % 1800
	guide := p.base + "|" + d.EPG
	k := fmt.Sprintf("%s|%d|%d", guide, from, until)
	gridKeptAt.Lock()
	// The newest answer that has all of this time in it, such as the longer one
	// guideOften keeps ready; whoever asks leaves out what is outside.
	var g *keptGrid
	for _, x := range gridKeptAt.m {
		if x.guide == guide && x.from <= from && x.until >= until && (g == nil || x.at.After(g.at)) {
			g = x
		}
	}
	again := g != nil && time.Since(g.at) >= gridFresh && time.Since(g.at) < gridOld && !gridKeptAt.busy[k]
	if again {
		gridKeptAt.busy[k] = true
	}
	gridKeptAt.Unlock()
	if g == nil || time.Since(g.at) >= gridOld {
		return gridAsk(ctx, p, d, from, until)
	}
	if again {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			gridAsk(ctx, p, d, from, until)
			gridKeptAt.Lock()
			delete(gridKeptAt.busy, k)
			gridKeptAt.Unlock()
		}()
	}
	return g.items, nil
}

// gridAsk asks Plex for the listings of a time and keeps the answer.
func gridAsk(ctx context.Context, p *plexClient, d dvr, from, until int64) ([]*epgItem, error) {
	from -= from % 1800
	until += (1800 - until%1800) % 1800
	items := []*epgItem{}
	if err := grid(ctx, p, d, from, until, func(it *epgItem) { items = append(items, it) }); err != nil {
		return nil, err
	}
	guide := p.base + "|" + d.EPG
	gridKeptAt.Lock()
	defer gridKeptAt.Unlock()
	for old, g := range gridKeptAt.m {
		if time.Since(g.at) > gridOld {
			delete(gridKeptAt.m, old)
		}
	}
	gridKeptAt.m[fmt.Sprintf("%s|%d|%d", guide, from, until)] = &keptGrid{guide, from, until, items, time.Now()}
	return items, nil
}

// guideOften keeps what every app opens the guide with ready, for those who
// use the guide: from an hour back to eight hours ahead. Without it the first
// to open the guide in a while waited for Plex.
const guideUsed = "guide_used" // when the guide was last opened

func (a *app) guideOften() {
	for {
		time.Sleep(time.Minute)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		if err := a.guideReady(ctx, time.Now()); err != nil {
			log.Println("keeping the TV guide ready:", err)
		}
		cancel()
		time.Sleep(14 * time.Minute)
	}
}

func (a *app) guideReady(ctx context.Context, now time.Time) error {
	if used, _ := strconv.ParseInt(a.st.kv(guideUsed), 10, 64); now.Unix()-used > 14*86400 {
		return nil // nobody here looks at the guide
	}
	u := a.owner()
	if u == nil {
		return nil
	}
	p := a.plex(u)
	ds, err := dvrs(ctx, p)
	if err != nil {
		return err
	}
	for _, d := range ds {
		if _, err := gridAsk(ctx, p, d, now.Unix()-3600, now.Unix()+8*3600); err != nil {
			return err
		}
	}
	return nil
}

// guideDays says how many days ahead the guide has anything. Finding out
// takes Plex several questions, and each can take seconds on a full guide, so
// nobody waits for them: the last answer is given at once (it is kept over a
// restart too), and one older than an hour is found again behind the scenes.
// Only when there has never been an answer is it waited for, and then briefly:
// the guide opens with today alone and has its days the next time.
var guideDaysKept = struct {
	sync.Mutex
	m    map[string][2]int64 // DVR's guide: days, when found (0: from before the restart)
	busy map[string]chan struct{}
}{m: map[string][2]int64{}, busy: map[string]chan struct{}{}}

var guideDaysWait = 2 * time.Second

func (a *app) guideDays(p *plexClient, d dvr, now int64) int {
	k, saved := p.base+d.EPG, "guide_days:"+d.EPG
	guideDaysKept.Lock()
	x, ok := guideDaysKept.m[k]
	if !ok {
		if n, _ := strconv.Atoi(a.st.kv(saved)); n > 0 {
			x, ok = [2]int64{int64(n), 0}, true
			guideDaysKept.m[k] = x
		}
	}
	var done chan struct{}
	if !ok || now-x[1] >= 3600 {
		if done = guideDaysKept.busy[k]; done == nil {
			done = make(chan struct{})
			guideDaysKept.busy[k] = done
			a.saving.Add(1)
			go func() {
				defer a.saving.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				n, sure := countGuideDays(ctx, p, d, now)
				guideDaysKept.Lock()
				if sure {
					guideDaysKept.m[k] = [2]int64{int64(n), now}
				}
				delete(guideDaysKept.busy, k)
				guideDaysKept.Unlock()
				if sure {
					a.st.setKV(saved, strconv.Itoa(n))
				}
				close(done)
			}()
		}
	}
	guideDaysKept.Unlock()
	if ok {
		return int(x[0])
	}
	select {
	case <-done:
	case <-time.After(guideDaysWait):
	}
	guideDaysKept.Lock()
	x, ok = guideDaysKept.m[k]
	guideDaysKept.Unlock()
	if ok {
		return int(x[0])
	}
	return 1
}

// countGuideDays asks Plex, with a few small questions. It isn't sure when
// one of them wasn't answered.
func countGuideDays(ctx context.Context, p *plexClient, d dvr, now int64) (int, bool) {
	sure := true
	has := func(day int) bool {
		var g struct {
			MediaContainer struct {
				Total    num       `json:"totalSize"`
				Metadata []epgItem `json:"Metadata"`
			} `json:"MediaContainer"`
		}
		at := now + int64(day)*86400
		q := fmt.Sprintf("/%s/grid?type=1,4&beginsAt%%3E=%d&beginsAt%%3C=%d&X-Plex-Container-Start=0&X-Plex-Container-Size=1", d.EPG, at, at+86400)
		if err := p.call(ctx, "GET", q, nil, &g); err != nil {
			sure = false
			return false
		}
		return g.MediaContainer.Total > 0 || len(g.MediaContainer.Metadata) > 0
	}
	lo, hi := 0, 21 // today always counts; Plex keeps two weeks or so
	for lo < hi && sure {
		mid := (lo + hi + 1) / 2
		if has(mid) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo + 1, sure
}

// planned is what Plex is set to record, by channel and start, with the rule
// behind each.
type plannedOp struct {
	ID     string  `json:"id"`
	Status string  `json:"status"`
	Sub    num     `json:"mediaSubscriptionID"`
	Meta   epgItem `json:"Metadata"`
}

func scheduled(ctx context.Context, p *plexClient) ([]plannedOp, map[string]bool, error) {
	var s struct {
		MediaContainer struct {
			Ops []plannedOp `json:"MediaGrabOperation"`
		} `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", "/media/subscriptions/scheduled", nil, &s); err != nil {
		return nil, nil, err
	}
	var r struct {
		MediaContainer struct {
			Subs []struct {
				Key       string `json:"key"`
				RatingKey string `json:"ratingKey"`
				Type      num    `json:"type"`
			} `json:"MediaSubscription"`
		} `json:"MediaContainer"`
	}
	series := map[string]bool{}
	if p.call(ctx, "GET", "/media/subscriptions", nil, &r) == nil {
		for _, x := range r.MediaContainer.Subs {
			id := x.RatingKey
			if id == "" {
				id = x.Key[strings.LastIndex(x.Key, "/")+1:]
			}
			series[id] = x.Type == 2
		}
	}
	return s.MediaContainer.Ops, series, nil
}

func subID(n num) string {
	if n <= 0 {
		return ""
	}
	return strconv.FormatInt(int64(n), 10)
}

func (a *app) guide(c *call) (any, error) {
	p, ctx := a.dvrRead(c.u), c.r.Context()
	ds, err := dvrs(ctx, p)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	if used, _ := strconv.ParseInt(a.st.kv(guideUsed), 10, 64); now-used > 3600 {
		a.st.setKV(guideUsed, strconv.FormatInt(now, 10))
	}
	// A window of the guide: from (default now) for some hours (default 4).
	from, _ := strconv.ParseInt(c.r.FormValue("from"), 10, 64)
	if from == 0 {
		from = now
	}
	from = max(from, now-12*3600)
	from = min(from, now+22*86400)
	hours, _ := strconv.Atoi(c.r.FormValue("hours"))
	only := c.r.FormValue("channel") // one channel's list, up to two days
	if hours < 1 || hours > 12 && (only == "" || hours > 48) {
		hours = 4
	}
	until := from + int64(hours)*3600
	out := []*guideChannel{}
	days := 1
	// Plex is asked its questions side by side, not one after another: what
	// is set to record, and for each DVR its channels and its listings.
	type planned struct {
		ops    []plannedOp
		series map[string]bool
		err    error
	}
	plan := make(chan planned, 1)
	go func() {
		ops, series, err := scheduled(ctx, p)
		plan <- planned{ops, series, err}
	}()
	type listings struct {
		items []*epgItem
		err   error
	}
	grids := make([]chan listings, len(ds))
	for i, d := range ds {
		grids[i] = make(chan listings, 1)
		go func() {
			var l listings
			l.items, l.err = gridKept(ctx, p, d, from, until)
			grids[i] <- l
		}()
	}
	for i, d := range ds {
		chs, err := lineup(ctx, p, d)
		if err != nil {
			return nil, err
		}
		by := map[string]*guideChannel{}
		for _, ch := range chs {
			by[ch.ID] = ch
		}
		for _, ch := range chs {
			if only == "" || ch.ID == only {
				out = append(out, ch)
			}
		}
		l := <-grids[i]
		if l.err != nil {
			return nil, l.err
		}
		for _, it := range l.items {
			as, ids := it.airings()
			for j, x := range as {
				if ch := by[ids[j]]; ch != nil && x.Ends > from && x.Begins < until {
					if ch.Logo == "" {
						ch.Logo = x.Logo
					}
					x.Channel, x.ChannelID, x.Logo, x.Number = "", "", "", ""
					ch.Airings = append(ch.Airings, x)
				}
			}
		}
		if c.r.FormValue("days") != "" {
			days = max(days, a.guideDays(p, d, now))
		}
	}
	// What is set to record is marked.
	if pl := <-plan; pl.err == nil {
		ops, series := pl.ops, pl.series
		rec := map[string]plannedOp{}
		for _, op := range ops {
			for _, m := range op.Meta.Media {
				rec[m.Channel+"|"+strconv.FormatInt(int64(m.Begins), 10)] = op
			}
		}
		for _, ch := range out {
			for i := range ch.Airings {
				if op, ok := rec[ch.ID+"|"+strconv.FormatInt(ch.Airings[i].Begins, 10)]; ok {
					ch.Airings[i].Sub = subID(op.Sub)
					ch.Airings[i].Series = series[ch.Airings[i].Sub]
					if ch.Airings[i].Sub == "" {
						ch.Airings[i].Sub = "?"
					}
				}
			}
		}
	}
	mine := a.guideChannels(c.u)
	for _, ch := range out {
		sort.Slice(ch.Airings, func(i, j int) bool { return ch.Airings[i].Begins < ch.Airings[j].Begins })
		ch.Fav, ch.Hidden = slices.Contains(mine.Fav, ch.ID), slices.Contains(mine.Hidden, ch.ID)
	}
	sort.SliceStable(out, func(i, j int) bool { return channelNo(out[i].Number) < channelNo(out[j].Number) })
	// "owner" says whether this person may record; the apps already read it.
	res := map[string]any{"now": now, "from": from, "until": until, "channels": out, "owner": a.dvrMay(c.u)}
	if c.r.FormValue("days") != "" {
		res["days"] = days
	}
	return res, nil
}

var guidRE = regexp.MustCompile(`^[a-z][a-z0-9.+-]{0,40}://[A-Za-z0-9/._:%-]{1,200}$`)
var subRE = regexp.MustCompile(`^\d{1,12}$`)

// record asks Plex's DVR to record a programme: that one showing, or the
// whole series. Plex says which library it goes to and how.
func (a *app) record(c *call) (any, error) {
	// Prefs, Library and Folder are the choices from /api/dvr/options;
	// without them Plex's own suggestions are used.
	var in struct {
		GUID            string
		Series          bool
		Prefs           map[string]string
		Library, Folder int
		At              int64  // one showing of several: when
		Channel         string // and where
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !guidRE.MatchString(in.GUID) || in.Channel != "" && !channelRE.MatchString(in.Channel) {
		return nil, bad("That programme isn't valid.")
	}
	p, err := a.dvrPlex(c.u)
	if err != nil {
		return nil, err
	}
	ctx := c.r.Context()
	opts, err := templates(ctx, p, in.GUID)
	if err != nil {
		return nil, err
	}
	var pick *subOption
	for i := range opts {
		if o := &opts[i]; pick == nil && (o.Type == 2) == in.Series {
			pick = o
		}
	}
	if pick == nil {
		if in.Series {
			return nil, bad("Plex can only record this one showing, not a series.")
		}
		return nil, bad("Plex can't record this.")
	}
	q, err := url.ParseQuery(pick.Params)
	if err != nil {
		return nil, httpErr{502, "Plex's recording options didn't make sense."}
	}
	for k := range q {
		if !strings.HasPrefix(k, "hints[") && !strings.HasPrefix(k, "params[") {
			q.Del(k)
		}
	}
	if in.At > 0 && in.Channel != "" {
		if err := oneShowing(q, in.At, in.Channel); err != nil {
			return nil, err
		}
	}
	q.Set("type", strconv.Itoa(int(pick.Type)))
	lib, folder := int(pick.Library), int(pick.Location)
	if in.Library > 0 {
		if lib, folder, err = pickFolder(ctx, p, pick.kind(), in.Library, in.Folder); err != nil {
			return nil, err
		}
	}
	q.Set("targetLibrarySectionID", strconv.Itoa(lib))
	q.Set("targetSectionLocationID", strconv.Itoa(folder))
	q.Set("includeGrabs", "1")
	if err := setPrefs(q, pick.Setting, in.Prefs); err != nil {
		return nil, err
	}
	if err := p.call(ctx, "POST", "/media/subscriptions", q, nil); err != nil {
		return nil, err
	}
	what := "It will record."
	if in.Series {
		what = "The series will record."
	}
	return map[string]any{"ok": true, "message": what}, nil
}

// unrecord removes a recording rule: a single showing, or a whole series.
func (a *app) unrecord(c *call) (any, error) {
	var in struct{ Sub string }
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
	if err := p.call(c.r.Context(), "DELETE", "/media/subscriptions/"+in.Sub, nil, nil); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true}, nil
}

// channelNo sorts 9.1 before 11.1 and 7.2 before 7.10.
func channelNo(s string) int {
	a, b, _ := strings.Cut(s, ".")
	x, _ := strconv.Atoi(a)
	y, _ := strconv.Atoi(b)
	return x*1000 + y
}

func (a *app) recordings(c *call) (any, error) {
	p, ctx := a.dvrRead(c.u), c.r.Context()
	ops, series, err := scheduled(ctx, p)
	if errors.Is(err, errUnauthorized) && !a.dvrMay(c.u) {
		return nil, httpErr{403, "Recordings belong to the owner, who can let you in under Who else can record."}
	}
	if err != nil {
		return nil, err
	}
	var r struct {
		MediaContainer struct {
			Subs []struct {
				Key       string `json:"key"`
				RatingKey string `json:"ratingKey"`
				Title     string `json:"title"`
				Airings   string `json:"airingsType"`
				Library   string `json:"librarySectionTitle"`
				Folder    string `json:"locationPath"`
				Type      num    `json:"type"`
				Directory struct {
					Title string `json:"title"`
					Thumb string `json:"thumb"`
				} `json:"Directory"`
			} `json:"MediaSubscription"`
		} `json:"MediaContainer"`
	}
	if err := p.call(ctx, "GET", "/media/subscriptions", nil, &r); err != nil {
		return nil, err
	}
	// Each channel's logo and number, for the rows.
	chans, tuners := map[string]*guideChannel{}, 0
	if ds, err := dvrs(ctx, p); err == nil {
		for _, d := range ds {
			for _, dev := range d.Device {
				tuners += int(dev.Tuners)
			}
			if chs, err := lineup(ctx, p, d); err == nil {
				for _, ch := range chs {
					chans[ch.ID] = ch
				}
			}
		}
	}
	type planned struct {
		airing
		Status string `json:"status"`
	}
	plan := []planned{}
	for i := range ops {
		op := &ops[i]
		if as, _ := op.Meta.airings(); len(as) > 0 {
			x := as[0]
			if ch := chans[x.ChannelID]; ch != nil {
				if ch.Logo != "" {
					x.Logo = ch.Logo
				}
				if x.Number == "" {
					x.Number = ch.Number
				}
			}
			x.Sub = subID(op.Sub)
			x.Series = series[x.Sub]
			if opRE.MatchString(op.ID) {
				x.Op = op.ID
			}
			plan = append(plan, planned{x, op.Status})
		}
	}
	sort.Slice(plan, func(i, j int) bool { return plan[i].Begins < plan[j].Begins })
	// Failed ones go in their own list; the rest are checked for clashes.
	failed := []planned{}
	plan = slices.DeleteFunc(plan, func(x planned) bool {
		st := strings.ToLower(x.Status)
		if strings.Contains(st, "error") || strings.Contains(st, "fail") {
			failed = append(failed, x)
			return true
		}
		return false
	})
	at := make([]airing, len(plan))
	for i := range plan {
		at[i] = plan[i].airing
	}
	for i, cl := range clashes(at, tuners) {
		plan[i].Clash = cl
	}
	// A rule stays in Plex long after its show has ended, so each one says
	// whether it still does anything: active (something is planned), waiting
	// (nothing planned, but an episode came within a year) or old.
	type rule struct {
		Title   string `json:"title"`
		What    string `json:"what"`
		Airings string `json:"airings"`
		Library string `json:"library"`
		Thumb   string `json:"thumb"`
		State   string `json:"state"`
		Next    int64  `json:"next"`
		Last    int64  `json:"last"` // when the newest episode was added
		Sub     string `json:"sub,omitempty"`
		Folder  string `json:"folder,omitempty"`
		Series  bool   `json:"series"`
		Order   int    `json:"order"` // Plex's priority: the first wins a clash
	}
	rules, now := []rule{}, time.Now().Unix()
	for _, x := range r.MediaContainer.Subs {
		t := x.Directory.Title
		if t == "" {
			t = x.Title
		}
		id := x.RatingKey
		if id == "" && x.Key != "" {
			id = x.Key[strings.LastIndex(x.Key, "/")+1:]
		}
		if !subRE.MatchString(id) {
			id = ""
		}
		n := rule{Title: t, What: x.Title, Airings: x.Airings, Library: x.Library, Thumb: x.Directory.Thumb, State: "old", Sub: id, Folder: x.Folder, Series: x.Type == 2, Order: len(rules) + 1}
		// The library may call it "Ghosts (2021)".
		if err := a.st.db.QueryRowContext(ctx, `SELECT coalesce(max(added_at),0) FROM items WHERE type='episode' AND (show_title=?1 COLLATE NOCASE OR substr(show_title,1,length(?1)+2)=?1||' (' COLLATE NOCASE) OR type='movie' AND title=?1 COLLATE NOCASE`, t).Scan(&n.Last); err != nil {
			return nil, err
		}
		if n.Last > now-365*86400 {
			n.State = "waiting"
		}
		for _, y := range plan {
			// By the rule itself; by name only when Plex doesn't say which.
			if y.Ends > now && (y.Sub != "" && y.Sub != "?" && y.Sub == id || (y.Sub == "" || id == "") && (strings.EqualFold(y.Show, t) || strings.EqualFold(y.Title, t))) {
				n.State, n.Next = "active", y.Begins
				break
			}
		}
		rules = append(rules, n)
	}
	sort.SliceStable(rules, func(i, j int) bool {
		if x, y := rules[i].Next, rules[j].Next; x != y {
			return y == 0 || x != 0 && x < y
		}
		return rules[i].Last > rules[j].Last
	})
	titles := []string{}
	for _, x := range rules {
		titles = append(titles, x.Title)
	}
	return map[string]any{"now": now, "scheduled": plan, "rules": rules, "failed": failed, "recorded": a.recentlyRecorded(ctx, c.u, titles), "tuners": tuners, "canRecord": a.dvrMay(c.u), "owner": c.u.Owner}, nil
}

var channelRE = regexp.MustCompile(`^[A-Za-z0-9._-]{1,120}$`)
var liveRE = regexp.MustCompile(`^/livetv/sessions/[A-Za-z0-9-]{8,64}$`)

// tune asks Plex for a channel and returns the path of the live session. It
// uses one of the tuners until watching stops.
func tune(ctx context.Context, p *plexClient, dvrKey, channel, session string) (string, error) {
	var r struct {
		MediaContainer struct {
			Subs []struct {
				Ops []struct {
					Metadata struct {
						Key string `json:"key"`
					} `json:"Metadata"`
				} `json:"MediaGrabOperation"`
			} `json:"MediaSubscription"`
			Message string `json:"message"`
		} `json:"MediaContainer"`
	}
	err := p.call(ctx, "POST", "/livetv/dvrs/"+dvrKey+"/channels/"+url.PathEscape(channel)+"/tune", url.Values{"X-Plex-Session-Identifier": {session}}, &r)
	if err != nil {
		return "", err
	}
	for _, s := range r.MediaContainer.Subs {
		for _, o := range s.Ops {
			if liveRE.MatchString(o.Metadata.Key) {
				return o.Metadata.Key, nil
			}
		}
	}
	if r.MediaContainer.Message != "" {
		return "", errors.New("Plex couldn't tune that channel: " + r.MediaContainer.Message)
	}
	return "", errors.New("Plex couldn't tune that channel. All tuners may be busy.")
}

func (a *app) tuneIn(c *call) (any, error) {
	var in struct{ DVR, Channel, Session, Live, Quality string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !keyRE.MatchString(in.DVR) || !channelRE.MatchString(in.Channel) || !sessionRE.MatchString(in.Session) {
		return nil, bad("That channel isn't valid.")
	}
	if err := a.awake(c.u); err != nil {
		return nil, err
	}
	p := a.plex(c.u)
	// A quality change keeps the channel that is already tuned.
	live := in.Live
	if !liveRE.MatchString(live) {
		var err error
		if live, err = tune(c.r.Context(), p, in.DVR, in.Channel, in.Session); err != nil {
			return nil, err
		}
	}
	u, err := startHLS(c.r.Context(), p, live, in.Session, in.Quality, 0)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"url": u, "live": live}
	a.bedInfo(c.u, out)
	return out, nil
}

// startHLS has Plex prepare a video for browsers and returns its address.
// hlsFor says what the player can do beyond an ordinary browser.
type hlsFor struct {
	version int  // which of a title's files
	hevc    bool // can show HEVC, so Plex needn't convert it
	keep    bool // a download repackaged as it is: no subtitles burnt in, so Plex only copies
	noSubs  bool // the player draws the subtitles itself, from their text
}

// startFile asks Plex for a smaller copy as one file, for keeping on a
// device: 720p, in HEVC when the device plays it (half the size of H.264 at
// the same look). It also says about how big the file will be.
func startFile(ctx context.Context, p *plexClient, path, session string, version int, hevc bool, duration int64) (string, int64, error) {
	codec, rate := "h264", 2000
	if hevc {
		codec, rate = "hevc,h264", 1500
	}
	// A streaming target: Plex matches nothing to a "static" one or to
	// offlineTranscode on this route and answers 400 Bad Request.
	profile := "add-transcode-target(type=videoProfile&context=streaming&protocol=http&container=mkv&videoCodec=" + codec + "&audioCodec=aac&replace=true)"
	q := url.Values{"path": {path}, "mediaIndex": {strconv.Itoa(version)}, "partIndex": {"0"}, "protocol": {"http"},
		"directPlay": {"0"}, "directStream": {"1"}, "directStreamAudio": {"0"}, "subtitles": {"burn"}, "videoQuality": {"90"}, "videoResolution": {"1280x720"},
		"maxVideoBitrate": {strconv.Itoa(rate)}, "audioBoost": {"100"}, "session": {session}, "X-Plex-Session-Identifier": {session},
		"X-Plex-Platform": {"Android"}, "X-Plex-Client-Profile-Extra": {profile}}
	if err := p.call(ctx, "GET", "/video/:/transcode/universal/decision", q, nil); err != nil {
		return "", 0, err
	}
	// The picture at its most, plus about 160 kbps of sound.
	return p.streamBase() + "/video/:/transcode/universal/start.mkv?" + q.Encode(), int64(rate+160) * duration / 8, nil
}

func startHLS(ctx context.Context, p *plexClient, path, session, quality string, offset int, with ...hlsFor) (string, error) {
	var f hlsFor
	if len(with) > 0 {
		f = with[0]
	}
	profile := "add-transcode-target(type=videoProfile&context=streaming&protocol=hls&container=mpegts&videoCodec=h264&audioCodec=aac,mp3&replace=true)"
	if f.hevc {
		profile = "add-transcode-target(type=videoProfile&context=streaming&protocol=hls&container=mp4&videoCodec=h264,hevc&audioCodec=aac,ac3,eac3&replace=true)"
	}
	res, rate := "1920x1080", "20000"
	if f.hevc && quality == "" {
		res, rate = "3840x2160", "200000"
	}
	switch quality {
	case "1080":
		rate = "8000"
	case "720":
		res, rate = "1280x720", "4000"
	case "480":
		res, rate = "854x480", "1500"
	case "phone": // downloads: sharp on a phone, about 1 GB an hour
		res, rate = "1280x720", "2000"
	}
	subs := "burn"
	if f.keep || f.noSubs {
		subs = "none"
	}
	q := url.Values{"path": {path}, "mediaIndex": {strconv.Itoa(f.version)}, "partIndex": {"0"}, "protocol": {"hls"}, "fastSeek": {"1"},
		"directPlay": {"0"}, "directStream": {"1"}, "directStreamAudio": {"1"}, "subtitles": {subs}, "videoQuality": {"100"}, "videoResolution": {res},
		"maxVideoBitrate": {rate}, "offset": {strconv.Itoa(max(offset, 0))}, "copyts": {"1"}, "session": {session}, "X-Plex-Session-Identifier": {session},
		"X-Plex-Platform": {"Chrome"}, "X-Plex-Client-Profile-Extra": {profile}}
	if err := p.call(ctx, "GET", "/video/:/transcode/universal/decision", q, nil); err != nil {
		return "", err
	}
	return p.streamBase() + "/video/:/transcode/universal/start.m3u8?" + q.Encode(), nil
}
