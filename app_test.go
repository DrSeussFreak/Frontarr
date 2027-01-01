package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakePlex is a small stand-in Plex server. Nothing here talks to a real one.
type fakePlex struct {
	slowDays  time.Duration // how long each "anything on that day?" takes
	gridAsks  atomic.Int32  // how often the listings were asked for
	dayAsks   atomic.Int32  // how often that was asked
	scanning  bool
	mu        sync.Mutex
	items     []map[string]any
	playlists []map[string]any
	contents  map[string][]string // playlist key -> item keys
	live      map[string][]string // filter query part -> item keys
	log       []string            // writes and playback calls
	down      bool
	grabs     string          // the DVR's list, when a test sets it
	stopped   map[string]bool // streams ended with /status/sessions/terminate
	libs      []m             // Plex's libraries, made on first use
	offDeck   []string        // taken off Continue watching
	slowDeck  chan struct{}   // Continue watching answers once this is closed

	// A test's own answers, tried first.
	extra func(w http.ResponseWriter, r *http.Request) bool
	// Plex's live events (a websocket), when a test offers them: see live_test.go.
	ws http.HandlerFunc
}

// libraries gives Plex's libraries, as /library/sections lists them.
func (f *fakePlex) libraries() []m {
	if f.libs == nil {
		agents := map[string][2]string{"movie": {"tv.plex.agents.movie", "Plex Movie"}, "show": {"tv.plex.agents.series", "Plex TV Series"}, "artist": {"tv.plex.agents.music", "Plex Music"}, "photo": {"com.plexapp.agents.none", "Plex Photo Scanner"}}
		for _, x := range [][3]string{{"1", "Films", "movie"}, {"2", "Series", "show"}, {"3", "Music", "artist"}, {"5", "Audiobooks", "artist"}, {"8", "Photos", "photo"}} {
			f.libs = append(f.libs, m{"key": x[0], "title": x[1], "type": x[2], "agent": agents[x[2]][0], "scanner": agents[x[2]][1], "language": "en-US",
				"Location": []m{{"id": 1, "path": "/data/" + strings.ToLower(x[1])}}})
		}
	}
	return f.libs
}

type m = map[string]any

func tagsOf(names ...string) []m {
	var out []m
	for _, n := range names {
		out = append(out, m{"tag": n})
	}
	return out
}

func newFake() *fakePlex {
	f := &fakePlex{contents: map[string][]string{}, live: map[string][]string{}}
	now := time.Now().Unix()
	movie := func(key, title string, year int, views int, rating float64, addedDays int, lang string, genres ...string) {
		it := m{"ratingKey": key, "type": "movie", "guid": "plex://movie/" + key, "title": title, "year": year, "duration": 6000000, "addedAt": now - int64(addedDays)*86400,
			"updatedAt": now - 99, "viewCount": views, "audienceRating": rating, "thumb": "/library/metadata/" + key + "/thumb/1", "summary": "About " + title, "librarySectionID": "1",
			"Genre": tagsOf(genres...), "Role": []m{{"tag": "Ana Star", "role": "Lead"}}, "Rating": []m{{"value": 7.5}}, "Guid": []m{{"id": "tmdb://" + key}},
			"Media": []m{{"videoResolution": "1080", "videoCodec": "h264", "audioCodec": "aac", "container": "mp4", "bitrate": 3000, "Part": []m{{"id": 900, "key": "/library/parts/" + key + "/1/file.mp4", "size": 4000000000, "container": "mp4", "file": "/secret/path.mp4",
				"Stream": []m{{"id": 1, "streamType": 2, "language": lang, "selected": true}}}}}}}
		if views > 0 {
			it["lastViewedAt"] = now - 1000
			it["userRating"] = "8.0" // Plex sometimes sends text
		}
		f.items = append(f.items, it)
	}
	movie("1", "Harbour Lights", 1994, 0, 8.1, 5, "English", "Comedy", "Drama")
	movie("2", "Night Orchard", 1998, 1, 6.2, 400, "English", "Drama")
	movie("3", "Paper Comet", 2011, 0, 7.7, 10, "French", "Comedy")
	movie("4", "The Quiet Tram", 2023, 2, 9.0, 900, "English", "Thriller")
	movie("5", "Salt & Static", 1991, 0, 5.0, 60, "English", "Thriller", "Comedy")
	show := func(key, title string, leaves, seen int, genre, network string) {
		f.items = append(f.items, m{"ratingKey": key, "type": "show", "guid": "plex://show/" + key, "title": title, "year": 2020, "studio": network, "updatedAt": 5, "addedAt": now - 9999, "leafCount": leaves, "viewedLeafCount": seen,
			"librarySectionID": "2", "Genre": tagsOf(genre), "thumb": "/library/metadata/" + key + "/thumb/1"},
			m{"ratingKey": key + "1", "type": "season", "title": "Season 1", "index": 1, "parentRatingKey": key, "updatedAt": 5, "leafCount": leaves, "viewedLeafCount": seen, "librarySectionID": "2"})
		for e := 1; e <= leaves; e++ {
			ep := m{"ratingKey": key + "1" + strconv.Itoa(e), "type": "episode", "title": fmt.Sprintf("Chapter %d", e), "index": e, "parentIndex": 1, "parentRatingKey": key + "1", "grandparentRatingKey": key, "grandparentTitle": title,
				"duration": 1500000, "updatedAt": 5, "addedAt": now - int64(e)*86400, "librarySectionID": "2", "Media": []m{{"videoResolution": "4k", "videoCodec": "hevc", "audioCodec": "eac3", "container": "mkv",
					"Part": []m{{"id": 901, "key": "/library/parts/9/1/file.mkv", "container": "mkv"}}}}}
			if e <= seen {
				ep["viewCount"] = 1
			}
			f.items = append(f.items, ep)
		}
	}
	show("20", "Lanternfish", 3, 1, "Mystery", "Channel Nine")
	show("30", "Second Shift", 2, 2, "Comedy", "Hilltop TV")
	// A second season, not yet filled, and the specials, which don't count.
	f.items = append(f.items, m{"ratingKey": "202", "type": "season", "title": "Season 2", "index": 2, "parentRatingKey": "20", "updatedAt": 5, "librarySectionID": "2"},
		m{"ratingKey": "200", "type": "season", "title": "Specials", "index": 0, "parentRatingKey": "20", "updatedAt": 5, "librarySectionID": "2"})

	for _, x := range [][3]string{{"60", "3", "The Tin Larks"}, {"70", "5", "Mara Quill"}} {
		k, sec := x[0], x[1]
		f.items = append(f.items, m{"ratingKey": k, "type": "artist", "title": x[2], "librarySectionID": sec, "updatedAt": 5, "thumb": "/library/metadata/" + k + "/thumb/1"},
			m{"ratingKey": k + "1", "type": "album", "title": "Volume One", "year": 2001, "parentRatingKey": k, "parentTitle": x[2], "librarySectionID": sec, "updatedAt": 5, "thumb": "/library/metadata/" + k + "1/thumb/1"})
		for t := 1; t <= 3; t++ {
			f.items = append(f.items, m{"ratingKey": k + "1" + strconv.Itoa(t), "type": "track", "title": fmt.Sprintf("Part %d", t), "index": t, "parentIndex": 1, "parentRatingKey": k + "1", "parentTitle": "Volume One", "grandparentRatingKey": k, "grandparentTitle": x[2],
				"duration": 200000, "librarySectionID": sec, "updatedAt": 5, "Media": []m{{"audioCodec": "mp3", "container": "mp3", "Part": []m{{"id": 7, "key": "/library/parts/7/1/file.mp3", "container": "mp3"}}}}})
		}
	}
	list := func(key, title, content string, keys ...string) {
		p := m{"ratingKey": key, "type": "playlist", "title": title, "playlistType": "video", "smart": content != ""}
		if content != "" {
			p["content"] = content
		}
		f.playlists = append(f.playlists, p)
		f.contents[key] = keys
	}
	srv := func(q string) string { return "server://abc/com.plexapp.plugins.library/library/sections/" + q }
	list("500", "Road trip", "", "4", "1")
	list("501", "Unwatched 90s comedies", srv("1/all?type=1&unwatched=1&genre=11&year>>=1989&year<<=2000&sort=year:desc"), "1", "5")
	// (comedy or thriller) and rated over 7, written with groups, escaped form.
	list("502", "Good fun", "library://x/directory/"+url.PathEscape("/library/sections/1/all?type=1&push=1&genre=11&or=1&genre=12&pop=1&and=1&audienceRating>>=7&sort=titleSort"), "1", "3", "4")
	list("503", "Episodes to watch in mysteries", srv("2/all?type=4&show.genre=21&episode.unwatched=1&sort=episode.addedAt"), "2012", "2013")
	list("504", "Duplicates", srv("1/all?type=1&duplicate=1"), "2")  // no such rule here
	list("505", "Plex disagrees", srv("1/all?type=1&genre=11"), "1") // translation finds 3
	list("506", "French or 2020s", srv("1/all?type=1&audioLanguage=fr&or=1&decade=2020"), "3", "4")
	list("507", "Two genres at once", srv("1/all?type=1&genre=11,12&limit=2&sort=addedAt:desc"), "1", "3")
	f.live["duplicate=1"] = []string{"2"}
	f.live["genre=11"] = []string{"1"}
	return f
}

func (f *fakePlex) find(keys []string) []m {
	out := []m{}
	for _, k := range keys {
		for _, it := range f.items {
			if it["ratingKey"] == k {
				out = append(out, it)
			}
		}
	}
	return out
}

// listWrites behaves as Plex does when lists are made and changed.
func (f *fakePlex) listWrites(w http.ResponseWriter, r *http.Request, part []string, send func([]m)) bool {
	q := r.URL.Query()
	col := len(part) > 1 && part[0] == "library" && part[1] == "collections"
	if col {
		part = part[1:]
	} else if part[0] != "playlists" {
		return false
	}
	if r.Method == "GET" && !col {
		return false
	}
	f.log = append(f.log, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
	keys := func() []string {
		u := q.Get("uri")
		if !strings.HasPrefix(u, "server://abc/com.plexapp.plugins.library/library/metadata/") {
			return nil
		}
		return strings.Split(u[strings.LastIndex(u, "/")+1:], ",")
	}
	at := func(row string) int {
		for i, k := range f.contents[part[1]] {
			if k == row && col || !col && strconv.Itoa(i+1000) == row {
				return i
			}
		}
		return -1
	}
	switch {
	case r.Method == "POST":
		k := strconv.Itoa(900 + len(f.playlists))
		l := m{"ratingKey": k, "type": "playlist", "title": q.Get("title"), "playlistType": "video", "smart": q.Get("smart") == "1", "collection": col, "librarySectionID": q.Get("sectionId")}
		if q.Get("smart") == "1" {
			l["content"] = q.Get("uri")
		}
		f.playlists, f.contents[k] = append(f.playlists, l), keys()
		send([]m{l})
	case r.Method == "DELETE" && len(part) == 2:
		f.playlists = slices.DeleteFunc(f.playlists, func(l m) bool { return l["ratingKey"] == part[1] })
	case r.Method == "DELETE":
		i := at(part[3])
		f.contents[part[1]] = slices.Delete(slices.Clone(f.contents[part[1]]), i, i+1)
	case r.Method == "PUT" && len(part) == 5:
		i := at(part[3])
		to := 0
		if a := q.Get("after"); a != "" {
			to = at(a) + 1
		}
		c := slices.Clone(f.contents[part[1]])
		k := c[i]
		c = slices.Delete(c, i, i+1)
		if to > i {
			to--
		}
		f.contents[part[1]] = slices.Insert(c, to, k)
	case r.Method == "PUT" && len(part) == 3:
		f.contents[part[1]] = append(slices.Clone(f.contents[part[1]]), keys()...)
	case r.Method == "PUT":
		for _, l := range f.playlists {
			if l["ratingKey"] == part[1] {
				l["title"] = q.Get("title")
			}
		}
	case len(part) == 2:
		for _, l := range f.playlists {
			if l["ratingKey"] == part[1] {
				send([]m{l})
			}
		}
	default:
		send(f.find(f.contents[part[1]]))
	}
	return true
}

func (f *fakePlex) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == liveRoute && f.ws != nil {
		f.ws(w, r) // stays open, so it can't hold the lock
		return
	}
	var offDeck []string // as it was when asked, however long the answer takes
	if r.URL.Path == "/hubs/continueWatching/items" {
		f.mu.Lock()
		slow := f.slowDeck
		offDeck = slices.Clone(f.offDeck)
		f.mu.Unlock()
		if slow != nil {
			<-slow
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p, q := r.URL.Path, r.URL.Query()
	if f.down {
		http.Error(w, "down", 503)
		return
	}
	if f.extra != nil && f.extra(w, r) {
		return
	}
	if p == "/identity" {
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"machineIdentifier": "abc"}})
		return
	}
	if p == "/library/sections/watchlist/all" {
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"Metadata": []m{{"ratingKey": "zz", "guid": "plex://movie/3", "title": "Paper Comet", "type": "movie"}, {"ratingKey": "zy", "guid": "plex://movie/none", "title": "Not Owned Yet", "year": 2025, "type": "movie"}}}})
		return
	}
	if r.Header.Get("X-Plex-Token") != "server-token" {
		http.Error(w, "no", 401)
		return
	}
	send := func(all []m) {
		start, _ := strconv.Atoi(q.Get("X-Plex-Container-Start"))
		size, _ := strconv.Atoi(q.Get("X-Plex-Container-Size"))
		total := len(all)
		all = all[min(start, total):]
		if size > 0 {
			all = all[:min(size, len(all))]
		}
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"totalSize": total, "size": len(all), "Metadata": all}})
	}
	dirs := func(kv ...string) {
		var d []m
		for i := 0; i < len(kv); i += 2 {
			d = append(d, m{"key": kv[i], "title": kv[i+1], "type": map[string]string{"1": "movie", "2": "show", "3": "artist", "5": "artist", "8": "photo"}[kv[i]]})
		}
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"Directory": d}})
	}
	part := strings.Split(strings.Trim(p, "/"), "/")
	if f.listWrites(w, r, part, send) {
		return
	}
	if f.meta(w, r, part) {
		return
	}
	switch {
	case p == "/status/sessions":
		all := []m{
			{"type": "episode", "title": "Chapter 2", "grandparentTitle": "Lanternfish", "parentIndex": 1, "index": 2, "thumb": "/library/metadata/2012/thumb/1", "grandparentThumb": "/library/metadata/20/thumb/1",
				"viewOffset": 600000, "duration": 1500000, "User": m{"title": "Guest"}, "Player": m{"title": "Living room TV", "product": "Plex for LG", "state": "playing", "local": true},
				"Session": m{"id": "s-one", "bandwidth": 21000, "location": "lan"}, "Media": []m{{"videoResolution": "4k", "bitrate": 20000, "selected": true}},
				"TranscodeSession": m{"videoDecision": "transcode", "audioDecision": "copy", "sourceVideoCodec": "hevc", "videoCodec": "h264", "transcodeHwRequested": true, "transcodeHwFullPipeline": true, "height": 1080}},
			{"type": "movie", "title": "Harbour Lights", "thumb": "/library/metadata/1/thumb/1", "viewOffset": "100000", "duration": 6000000, "User": m{"title": "Owner"},
				"Player": m{"title": "Phone", "product": "Plex for iOS", "state": "paused", "local": false}, "Session": m{"id": "s-two", "bandwidth": 8000, "location": "wan"},
				"Media": []m{{"videoResolution": "1080", "bitrate": 8000}}},
		}
		live := []m{}
		for _, x := range all {
			if !f.stopped[x["Session"].(m)["id"].(string)] {
				live = append(live, x)
			}
		}
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"size": len(live), "Metadata": live}})
	case p == "/services/browse":
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"Path": []m{{"path": "/media", "title": "media"}, {"path": "/data", "title": "data"}}}})
	case p == "/services/browse/"+base64.StdEncoding.EncodeToString([]byte("/data")):
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"Path": []m{{"path": "/data/tv", "title": "tv"}, {"path": "/data/Films", "title": "Films"}}}})
	case p == "/status/sessions/terminate":
		f.log = append(f.log, "GET "+p+"?"+q.Encode())
		if f.stopped == nil {
			f.stopped = map[string]bool{}
		}
		f.stopped[q.Get("sessionId")] = true
	case p == "/activities":
		act := []m{}
		if f.scanning {
			act = append(act, m{"title": "Scanning", "subtitle": "Films", "progress": 40, "Context": m{"librarySectionID": "1"}})
		}
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"Activity": act}})
	case p == "/library/sections/2/refresh" || p == "/library/sections/3/refresh":
		f.log = append(f.log, r.Method+" "+p+"?"+q.Encode())
	case p == "/library/sections/1/refresh" || p == "/library/sections/1/analyze" || p == "/library/sections/1/emptyTrash" || p == "/library/sections/1" && r.Method == "PUT" && !q.Has("location"):
		f.log = append(f.log, r.Method+" "+p+"?"+q.Encode())
		f.scanning = strings.HasSuffix(p, "/refresh") && r.Method == "GET"
	case p == "/library/sections/1/prefs":
		if r.Method == "PUT" {
			f.log = append(f.log, "PUT "+p+"?"+q.Encode())
			return
		}
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"Setting": []m{
			{"id": "enableTrailers", "label": "Find trailers", "summary": "Looks for trailers online.", "type": "bool", "value": true},
			{"id": "collectionMode", "label": "Collections", "summary": "", "type": "int", "value": 2, "enumValues": "0:Off|1:Hide items|2:Show both"},
			{"id": "secret", "label": "Hidden", "type": "text", "value": "", "hidden": true}}}})
	case p == "/library/sections" && r.Method == "POST":
		f.log = append(f.log, "POST "+p+"?"+q.Encode())
		var where []m
		for _, l := range q["location"] {
			where = append(where, m{"path": l})
		}
		f.libs = append(f.libraries(), m{"key": strconv.Itoa(20 + len(f.libs)), "title": q.Get("name"), "type": q.Get("type"), "agent": q.Get("agent"), "scanner": q.Get("scanner"), "language": q.Get("language"), "Location": where})
	case p == "/library/sections":
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"Directory": f.libraries()}})
	case p == "/library/sections/all/refresh":
		f.log = append(f.log, r.Method+" "+p+"?"+q.Encode())
	case len(part) == 3 && part[0] == "library" && part[1] == "sections" && (r.Method == "DELETE" || r.Method == "PUT" && q.Has("location")):
		f.log = append(f.log, r.Method+" "+p+"?"+q.Encode())
		f.libs = slices.DeleteFunc(f.libraries(), func(l m) bool {
			if l["key"] != part[2] {
				return false
			}
			if r.Method == "PUT" {
				var where []m
				for _, x := range q["location"] {
					where = append(where, m{"path": x})
				}
				l["Location"] = where
			}
			return r.Method == "DELETE"
		})
	case strings.HasPrefix(p, "/library/metadata/") && strings.HasSuffix(p, "/refresh"):
		f.log = append(f.log, r.Method+" "+p+"?"+q.Encode())
	case p == "/library/sections/1/genre":
		dirs("11", "Comedy", "12", "Thriller")
	case p == "/library/sections/2/genre":
		dirs("21", "Mystery")
	case p == "/library/sections/1/audioLanguage":
		dirs("fr", "French")
	case p == "/library/sections/8/all" && q.Get("type") == "":
		send([]m{{"ratingKey": "81", "type": "photo", "title": "Lake trip", "key": "/library/metadata/81/children"}})
	case p == "/library/sections/8/all" && (q.Get("type") == "13" || q.Get("type") == "12"):
		if q.Get("type") == "12" {
			send([]m{{"ratingKey": "85", "type": "clip", "title": "Waves", "key": "/library/metadata/85", "originallyAvailableAt": "2024-07-20", "thumb": "/library/metadata/85/thumb/1"}})
			return
		}
		send([]m{{"ratingKey": "82", "type": "photo", "title": "Dock", "key": "/library/metadata/82", "originallyAvailableAt": "2024-07-15", "thumb": "/library/metadata/82/thumb/1"},
			{"ratingKey": "83", "type": "photo", "title": "Snow", "key": "/library/metadata/83", "originallyAvailableAt": "2023-01-02 09:30:00", "thumb": "/library/metadata/83/thumb/1"}})
	case p == "/library/sections/1/folder" || p == "/library/sections/2/folder" || p == "/library/sections/8/folder":
		// Folders on disk: those below are named by their parent's number.
		sec, mc := part[2], m{}
		switch q.Get("parent") {
		case "":
			mc["Directory"] = []m{{"key": "/library/sections/" + sec + "/folder?parent=900", "title": "Favourites"}, {"key": "/somewhere/else", "title": "Not a folder"}}
			mc["Metadata"] = f.find([]string{"5"})
		case "900":
			// Folders among the titles, without a number.
			mc["Metadata"] = append(append([]m{{"key": "/library/sections/" + sec + "/folder?parent=901", "title": "Old ones"}, {"key": "/somewhere/else", "title": "Not a folder"}}, f.find([]string{"3", "1"})...), m{"ratingKey": "9999", "type": "movie", "title": "Loose file", "thumb": "/library/metadata/9999/thumb/1"})
		case "901":
			mc["Metadata"] = f.find([]string{"2"})
		default:
			http.Error(w, "no", 404)
			return
		}
		f.log = append(f.log, "GET "+p+"?"+r.URL.RawQuery)
		json.NewEncoder(w).Encode(m{"MediaContainer": mc})
	case p == "/library/metadata/81/children":
		send([]m{{"ratingKey": "82", "type": "photo", "title": "Dock", "key": "/library/metadata/82", "thumb": "/library/metadata/82/thumb/1"}})
	case p == "/livetv/dvrs":
		io.WriteString(w, `{"MediaContainer":{"Dvr":[{"key":"2","epgIdentifier":"tv.epg:2"}]}}`)
	case p == "/tv.epg:2/lineups/dvr/channels":
		io.WriteString(w, `{"MediaContainer":{"Channel":[{"id":"c-11","title":"Eleven","vcn":"11.1"},{"id":"c-2","title":"Two","vcn":"2.1","thumb":"https://provider-static.plex.tv/epg/two.png"}]}}`)
	case p == "/tv.epg:2/grid":
		if r.URL.Query().Get("X-Plex-Container-Size") != "1" {
			f.gridAsks.Add(1)
		}
		if r.URL.Query().Get("X-Plex-Container-Size") == "1" {
			f.dayAsks.Add(1)
			time.Sleep(f.slowDays) // "how many days ahead?" is the slow question
		}
		n := time.Now().Unix()
		at := func(ch, title string, from, to int64) m {
			return m{"type": "episode", "guid": "plex://episode/" + strings.ReplaceAll(title, " ", ""), "title": title, "grandparentTitle": "Show of " + title, "Media": []m{{"beginsAt": n + from*60, "endsAt": n + to*60, "channelIdentifier": ch, "channelTitle": ch}}}
		}
		send([]m{at("c-2", "Evening News", -20, 10), at("c-2", "Late Garden", 10, 70), at("c-11", "Old Bridges", -50, 40), at("c-2", "Over Already", -90, -20)})
	case p == "/media/subscriptions/scheduled" && f.grabs != "":
		io.WriteString(w, f.grabs)
	case p == "/media/subscriptions/scheduled":
		io.WriteString(w, `{"MediaContainer":{"MediaGrabOperation":[{"status":"scheduled","mediaSubscriptionID":31,"Metadata":{"type":"episode","title":"Finale","grandparentTitle":"Lanternfish","parentIndex":2,"index":4,"Media":[{"beginsAt":1798061400,"endsAt":1798063200,"channelTitle":"2.1 Two","channelIdentifier":"c-2"}]}}]}}`)
	case p == "/media/subscriptions" && r.Method == "GET":
		io.WriteString(w, `{"MediaContainer":{"MediaSubscription":[{"key":"/media/subscriptions/31","type":2,"title":"All Episodes","airingsType":"New Airings Only","librarySectionTitle":"Series","Directory":{"title":"Lanternfish"}}]}}`)
	case p == "/media/subscriptions/template":
		f.log = append(f.log, "GET "+p+"?"+r.URL.RawQuery)
		io.WriteString(w, `{"MediaContainer":{"SubscriptionTemplate":[{"MediaSubscription":[{"type":4,"targetLibrarySectionID":5,"targetSectionLocationID":7,"title":"This episode","parameters":"hints%5BgrandparentTitle%5D=Lanternfish&params%5BairingChannels%5D=c-2&evil=1","Setting":[{"id":"startOffsetMinutes","value":2},{"id":"oneShot","default":true}]},{"type":2,"targetLibrarySectionID":5,"targetSectionLocationID":7,"title":"All episodes","parameters":"hints%5BgrandparentTitle%5D=Lanternfish","Setting":[]}]}]}}`)
	case p == "/media/subscriptions" && r.Method == "POST" || strings.HasPrefix(p, "/media/subscriptions/") && r.Method == "DELETE":
		f.log = append(f.log, r.Method+" "+p+"?"+r.URL.RawQuery)
		io.WriteString(w, `{}`)
	case p == "/livetv/dvrs/2/channels/c-2/tune" && r.Method == "POST":
		io.WriteString(w, `{"MediaContainer":{"MediaSubscription":[{"MediaGrabOperation":[{"Metadata":{"key":"/livetv/sessions/aaaabbbb-1111"}}]}]}}`)
	case strings.HasSuffix(p, "/collections") || p == "/status/sessions/history/all":
		send(nil)
	case strings.HasPrefix(p, "/library/sections/"):
		best := ""
		for k := range f.live {
			if strings.Contains(r.URL.RawQuery, k) && len(k) > len(best) {
				best = k
			}
		}
		if best != "" {
			send(f.find(f.live[best]))
			return
		}
		typ := map[string]string{"1": "movie", "2": "show", "3": "season", "4": "episode", "8": "artist", "9": "album", "10": "track"}[q.Get("type")]
		var out []m
		for _, it := range f.items {
			if it["type"] == typ && it["librarySectionID"] == part[2] {
				// As Plex does, the library list shortens the genres.
				c := m{}
				for k, v := range it {
					c[k] = v
				}
				delete(c, "Genre")
				out = append(out, c)
			}
		}
		send(out)
	case p == "/playlists":
		var out []m
		for _, l := range f.playlists {
			if l["collection"] == true {
				continue
			}
			c := m{}
			for k, v := range l {
				if k != "content" { // only in the playlist's own record
					c[k] = v
				}
			}
			out = append(out, c)
		}
		send(out)
	case part[0] == "playlists" && len(part) == 2:
		i := slices.IndexFunc(f.playlists, func(l m) bool { return l["ratingKey"] == part[1] })
		if i < 0 {
			http.NotFound(w, r) // as Plex does for a deleted playlist
			return
		}
		send([]m{f.playlists[i]})
	case part[0] == "playlists":
		var rows []m
		for i, k := range f.contents[part[1]] {
			for _, it := range f.find([]string{k}) {
				c := m{"playlistItemID": i + 1000}
				for a, b := range it {
					c[a] = b
				}
				rows = append(rows, c)
			}
		}
		send(rows)
	case p == "/library/metadata/85": // a video among the photos
		send([]m{{"ratingKey": "85", "type": "clip", "title": "Waves", "duration": 12000, "librarySectionID": "8", "thumb": "/library/metadata/85/thumb/1", "Media": []m{{"videoResolution": "1080", "videoCodec": "h264", "audioCodec": "aac", "container": "mp4", "bitrate": 9000,
			"Part": []m{{"id": 85, "key": "/library/parts/85/1/file.mp4", "size": 13500000, "container": "mp4"}}}}}})
	case strings.HasPrefix(p, "/library/metadata/"):
		send(f.find(strings.Split(part[2], ",")))
	case p == "/hubs/continueWatching/items":
		// A song too: Plex keeps music there, Frontarr doesn't.
		send(f.find(slices.DeleteFunc([]string{"2012", "6011"}, func(k string) bool { return slices.Contains(offDeck, k) })))
	case p == "/actions/removeFromContinueWatching" && r.Method == "PUT":
		f.log = append(f.log, "PUT "+p+"?"+q.Encode())
		f.offDeck = append(f.offDeck, q.Get("ratingKey"))
	case p == "/photo/:/transcode":
		// A plain colour per title, so the demo pages have pictures.
		n := len(q.Get("url")) + int(q.Get("url")[len("/library/metadata/")])*37
		img := image.NewRGBA(image.Rect(0, 0, 40, 60))
		for i := range 2400 {
			img.Set(i%40, i/40, color.RGBA{uint8(60 + n%90), uint8(50 + i/40), uint8(90 + n*7%100), 255})
		}
		png.Encode(w, img)
	case strings.HasPrefix(p, "/library/parts/") && r.Method == "GET":
		http.ServeContent(w, r, "file.mp4", time.Time{}, strings.NewReader("0123456789"))
	default:
		f.log = append(f.log, r.Method+" "+p+"?"+r.URL.RawQuery)
		if p == "/:/scrobble" || p == "/:/unscrobble" {
			for _, it := range f.find([]string{q.Get("key")}) {
				it["viewCount"] = map[bool]int{true: 1, false: 0}[p == "/:/scrobble"]
			}
		}
		io.WriteString(w, "{}")
	}
}

func setup(t *testing.T) (*app, *fakePlex, *user, func(method, path string, body any) (int, string)) {
	t.Helper()
	f := newFake()
	ps := httptest.NewServer(f)
	t.Cleanup(ps.Close)
	old := plexDiscover
	plexDiscover = ps.URL
	t.Cleanup(func() { plexDiscover = old })
	dir := t.TempDir()
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.db.Close() })
	a, err := newApp(st, dir)
	if err != nil {
		t.Fatal(err)
	}
	a.posters.warm = false // no test asks a real picture server
	// What is kept by the server's address in memory goes with it: the next
	// test's server may get the same address. Runs after the wait below.
	t.Cleanup(func() {
		mine := fmt.Sprintf("%p|", a)
		listsKept.Range(func(k, _ any) bool {
			if strings.HasPrefix(k.(string), mine) {
				listsKept.Delete(k)
			}
			return true
		})
	})
	t.Cleanup(a.saving.Wait) // before the database closes and its folder goes
	st.setKV("plex_url", ps.URL)
	st.setKV("machine_id", "abc")
	st.setKV("server_name", "Test server")
	st.db.Exec(`INSERT INTO users(id,name,owner,account_token,server_token) VALUES(7,'Owner',1,'acct','server-token'),(8,'Guest',0,'acct2','bad-token')`)
	us, _ := st.users()
	if err := a.copier.copy(context.Background(), us[0], false); err != nil {
		t.Fatal(err)
	}
	tok, _ := st.newSession(7)
	hs := a.handler()
	return a, f, us[0], func(method, path string, body any) (int, string) {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		w := httptest.NewRecorder()
		hs.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
}

func keysOf(cs []card) string {
	var k []string
	for _, c := range cs {
		k = append(k, c.Key)
	}
	return strings.Join(k, ",")
}

func TestSmartPlaylistsKeepTheirLogic(t *testing.T) {
	a, f, u, do := setup(t)
	get := func(name string) *list {
		ls, err := a.st.userLists(u.ID, "name=?", name)
		if err != nil || len(ls) != 1 {
			t.Fatalf("%s: %v %v", name, ls, err)
		}
		return ls[0]
	}
	for name, want := range map[string]string{
		"Unwatched 90s comedies":         "1,5",
		"Good fun":                       "1,3,4",
		"Episodes to watch in mysteries": "2013,2012",
		"French or 2020s":                "3,4",
		"Two genres at once":             "1,3",
	} {
		l := get(name)
		if l.Kind != "smart" || len(l.Rules) == 0 || l.Plex == "" {
			t.Errorf("%s wasn't copied as rules: %s", name, l.Note)
			continue
		}
		cs, _, err := a.st.listCards(u.ID, l, 100)
		if err != nil || keysOf(cs) != want {
			t.Errorf("%s: got %s want %s (%v)", name, keysOf(cs), want, err)
		}
	}
	// The logic is live: a newly watched film leaves the list without a copy.
	if code, b := do("POST", "/api/watched/1", m{"Watched": true}); code != 200 {
		t.Fatal(b)
	}
	if cs, _, _ := a.st.listCards(u.ID, get("Unwatched 90s comedies"), 100); keysOf(cs) != "5" {
		t.Errorf("rules weren't applied again: %s", keysOf(cs))
	}
	// No equivalent, or a translation Plex disagrees with: Plex's own filter
	// is kept and run again every time, never frozen.
	for _, name := range []string{"Duplicates", "Plex disagrees"} {
		l := get(name)
		if l.Kind != "smart" || len(l.Rules) != 0 || l.Plex == "" || l.Note == "" {
			t.Errorf("%s: %+v", name, l)
		}
	}
	f.mu.Lock()
	f.live["duplicate=1"] = []string{"3", "4"}
	f.mu.Unlock()
	l := get("Duplicates")
	path := "/api/list/" + strconv.FormatInt(l.ID, 10)
	if _, b := do("GET", path, nil); !strings.Contains(b, `"total":2`) || !strings.Contains(b, "Paper Comet") {
		t.Errorf("Plex's filter wasn't run again: %s", b)
	}
	f.mu.Lock()
	f.down = true
	f.mu.Unlock()
	if _, b := do("GET", path, nil); !strings.Contains(b, `"total":2`) || !strings.Contains(b, "last time") {
		t.Errorf("with Plex off: %s", b)
	}
	if l := get("Road trip"); l.Kind != "fixed" {
		t.Errorf("plain playlist: %+v", l)
	}
}

func TestEditedListSurvivesCopy(t *testing.T) {
	a, _, u, do := setup(t)
	ls, _ := a.st.userLists(u.ID, "name='Good fun'")
	id := ls[0].ID
	if code, b := do("POST", "/api/lists", m{"id": id, "name": "My fun", "rules": m{"type": "movie", "match": "any", "rules": []m{{"match": "all", "rules": []m{{"field": "genre", "op": "is", "value": "thriller"}, {"field": "watched", "op": "is", "value": "no"}}}}}}); code != 200 {
		t.Fatal(b)
	}
	if err := a.copier.copy(context.Background(), u, true); err != nil {
		t.Fatal(err)
	}
	ls, _ = a.st.userLists(u.ID, "id=?", id)
	cs, _, err := a.st.listCards(u.ID, ls[0], 10)
	if ls[0].Name != "My fun" || keysOf(cs) != "5" || err != nil {
		t.Fatalf("%+v %s %v", ls[0], keysOf(cs), err)
	}
	for _, bad := range []m{{"field": "title); DROP TABLE items", "op": "is", "value": "x"}, {"field": "year", "op": "is", "value": "abc"}, {"field": "added", "op": "in the last", "value": "soon"}, {"match": "any"}} {
		if code, _ := do("POST", "/api/smart/preview", m{"rules": []m{bad}}); code != 400 {
			t.Errorf("accepted %v", bad)
		}
	}
	do("DELETE", "/api/list/"+strconv.FormatInt(id, 10), nil)
	a.copier.copy(context.Background(), u, false)
	if ls, _ = a.st.userLists(u.ID, "source_key='502'"); len(ls) != 0 {
		t.Error("a removed list came back")
	}
}

func TestCopyKeepsEverything(t *testing.T) {
	a, f, u, do := setup(t)
	var rating float64
	a.st.db.QueryRow(`SELECT rating FROM state WHERE user_id=7 AND key='4'`).Scan(&rating)
	if rating != 8 {
		t.Errorf("rating %v", rating)
	}
	raw, err := a.st.detail("1")
	if err != nil || !bytes.Contains(raw, []byte("Ana Star")) || !bytes.Contains(raw, []byte(`"value":7.5`)) {
		t.Errorf("full record: %v %s", err, raw)
	}
	ls, _ := a.st.userLists(7, "kind='watchlist'")
	if cs, n, _ := a.st.listCards(7, ls[0], 10); n != 2 || keysOf(cs) != "3" {
		t.Errorf("watchlist %d %s", n, keysOf(cs))
	}
	// Browsing works from the copy alone, and never shows file paths.
	f.mu.Lock()
	f.down = true
	f.mu.Unlock()
	for _, p := range []string{"/api/home", "/api/items?section=1&type=movie&genre=Comedy", "/api/title/1", "/api/title/20", "/api/search?q=ana", "/api/lists", "/api/copy", "/img?k=poster&p=/library/metadata/1/thumb/1"} {
		code, b := do("GET", p, nil)
		if code != 200 || strings.Contains(b, "/secret/") || strings.Contains(b, "server-token") {
			t.Errorf("%s: %d %.200s", p, code, b)
		}
	}
	// A failed copy removes nothing.
	if a.copier.copy(context.Background(), u, false) == nil {
		t.Error("copy worked with Plex off")
	}
	if _, b := do("GET", "/api/copy", nil); !strings.Contains(b, `"movies":5`) {
		t.Error(b)
	}
	f.mu.Lock()
	f.down, f.items = false, f.items[1:]
	f.mu.Unlock()
	a.copier.copy(context.Background(), u, false)
	if code, _ := do("GET", "/api/title/1", nil); code != 404 {
		t.Error("a film removed from Plex is still here")
	}
}

func TestPlaybackAndAccess(t *testing.T) {
	a, f, _, do := setup(t)
	s := "0123456789abcdef0123"
	if _, b := do("POST", "/api/play/1", m{"session": s}); !strings.Contains(b, `"direct":true`) || !strings.Contains(b, "/stream/library/parts/1/1/file.mp4") {
		t.Error(b)
	}
	// Downloads: a small file the device plays as it is stays as it is;
	// anything else is converted to phone size, from the start.
	dev := m{"session": s, "containers": []string{"mp4"}, "video": []string{"h264"}, "audio": []string{"aac"}, "offset": 600}
	if _, b := do("POST", "/api/download/1", dev); !strings.Contains(b, `"direct":true`) || !strings.Contains(b, "/stream/library/parts/1/1/file.mp4") || !strings.Contains(b, `"size":4000000000`) {
		t.Error("download direct:", b)
	}
	dev["containers"] = []string{"mkv"}
	if _, b := do("POST", "/api/download/1", dev); !strings.Contains(b, "start.mkv") || !strings.Contains(b, "protocol=http") || !strings.Contains(b, "maxVideoBitrate=2000") || !strings.Contains(b, "videoResolution=1280x720") || !strings.Contains(b, `"converted":true`) || strings.Contains(b, "token") ||
		!strings.Contains(b, "context%3Dstreaming") || strings.Contains(b, "offlineTranscode") {
		t.Error("download converted:", b)
	}
	// HEVC when the device plays it: smaller still.
	dev["video"] = []string{"h264", "hevc"}
	if _, b := do("POST", "/api/download/1", dev); !strings.Contains(b, "videoCodec%3Dhevc%2Ch264") || !strings.Contains(b, "maxVideoBitrate=1500") {
		t.Error("download hevc:", b)
	}
	// Over the home network a file up to 4 GB is copied as it is; asked for, the original always is.
	dev["containers"], dev["home"] = []string{"mp4"}, true
	if _, b := do("POST", "/api/download/1", dev); !strings.Contains(b, `"direct":true`) {
		t.Error("download at home:", b)
	}
	dev["home"], dev["quality"] = false, "original"
	if _, b := do("POST", "/api/download/1", dev); !strings.Contains(b, `"direct":true`) {
		t.Error("download original:", b)
	}
	// An app that joins MP4 pieces gets a file it can't open repackaged, not converted, with no subtitles burnt in.
	dev["quality"], dev["containers"], dev["remux"] = "", []string{"mkv"}, true
	if _, b := do("POST", "/api/download/1", dev); !strings.Contains(b, `"remux":true`) || !strings.Contains(b, "start.m3u8") || !strings.Contains(b, "subtitles=none") || !strings.Contains(b, "maxVideoBitrate=200000") {
		t.Error("download repackaged:", b)
	}
	// A smaller copy asked for is always converted; for such an app, as MP4 pieces.
	dev["smaller"], dev["containers"] = true, []string{"mp4"}
	if _, b := do("POST", "/api/download/1", dev); !strings.Contains(b, "start.m3u8") || !strings.Contains(b, "maxVideoBitrate=2000") || !strings.Contains(b, `"converted":true`) || strings.Contains(b, `"remux"`) {
		t.Error("download smaller:", b)
	}
	delete(dev, "quality")
	delete(dev, "remux")
	delete(dev, "smaller")
	dev["video"] = []string{"h264"}
	dev["containers"] = []string{"mkv"}
	if _, b := do("POST", "/api/download/1", m{"session": s}); !strings.Contains(b, "maxVideoBitrate=2000") {
		t.Error("download for a browser:", b)
	}
	if _, b := do("POST", "/api/play/2011", m{"session": s}); !strings.Contains(b, "start.m3u8") || !strings.Contains(b, `"next":{"key":"2012"`) || strings.Contains(b, "token") {
		t.Error(b)
	}
	if code, b := do("GET", "/stream/library/parts/1/1/file.mp4?save=..%2FHarbour%20Lights%3A%20Cut.mp4", nil); code != 200 || b != "0123456789" {
		t.Error("saving a file:", code, b)
	}
	if saveName("../a/b:c?.mkv") != "-a-b-c-.mkv" || saveName("Harbour Lights (1994).mp4") != "Harbour Lights (1994).mp4" {
		t.Error("save names:", saveName("../a/b:c?.mkv"))
	}
	if code, b := do("GET", "/stream/library/parts/1/1/file.mp4", nil); code != 200 || b != "0123456789" {
		t.Error(code, b)
	}
	for _, p := range []string{"/stream/library/sections", "/stream/library/parts/../sections", "/stream/library/parts/%2e%2e/sections", "/stream/:/prefs"} {
		if code, _ := do("GET", p, nil); code == 200 {
			t.Errorf("%s was let through", p)
		}
	}
	// A download that ended stops Plex's copy and tells Plex nothing about watching.
	f.log = nil
	if code, _ := do("POST", "/api/progress", m{"key": "1", "session": s, "state": "ended"}); code != 200 {
		t.Error("ended:", code)
	}
	if l := strings.Join(f.log, "\n"); strings.Contains(l, "/:/timeline?") || !strings.Contains(l, "universal/stop") {
		t.Error("ended:", l)
	}
	do("POST", "/api/progress", m{"key": "1", "session": s, "state": "stopped", "time": 5000, "duration": 6000000})
	if l := strings.Join(f.log, "\n"); !strings.Contains(l, "/:/timeline?") || !strings.Contains(l, "universal/stop") {
		t.Error(l)
	}
	// A guest with nothing copied sees none of the owner's titles.
	tok, _ := a.st.newSession(8)
	for path, cookie := range map[string]string{"/api/title/1": tok, "/api/home": "nonsense", "/stream/library/parts/1/1/file.mp4": tok} {
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: cookie})
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		if w.Code == 200 {
			t.Errorf("%s was open", path)
		}
	}
	r := httptest.NewRequest("POST", "/api/copy", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Error("another site could press buttons here")
	}
}

func TestMusicPhotosAndTV(t *testing.T) {
	a, f, _, do := setup(t)
	s := "0123456789abcdef0123"
	want := func(method, path string, body any, parts ...string) {
		t.Helper()
		code, b := do(method, path, body)
		for _, p := range parts {
			if code != 200 || !strings.Contains(b, p) {
				t.Errorf("%s: %d, no %s in %.400s", path, code, p, b)
			}
		}
	}
	want("GET", "/api/me", nil, `"kind":"audiobook"`, `"kind":"artist"`, `"kind":"photo"`, `"live":true`)
	want("GET", "/api/items?section=3&type=artist", nil, "The Tin Larks", `"total":1`)
	want("GET", "/api/title/60", nil, `"albums":[{"key":"601"`)
	want("GET", "/api/title/601", nil, `"tracks":[{"key":"6011"`, `"show":"The Tin Larks"`)
	want("POST", "/api/listen/7012", m{"session": s}, "/stream/library/parts/7/1/file.mp3", `"audiobook":true`, `"offset":0`)
	// The place in a book is kept here, through a new copy from Plex too.
	do("POST", "/api/progress", m{"key": "7012", "session": s, "state": "stopped", "time": 90000, "duration": 200000})
	us, _ := a.st.users()
	a.copier.copy(context.Background(), us[0], false)
	want("POST", "/api/listen/7012", m{"session": s}, `"offset":90000`)
	want("GET", "/api/title/701", nil, `"resume":"7012"`)
	want("GET", "/api/home", nil, "Continue listening", "New in Music")
	want("GET", "/api/photos?section=8", nil, "Lake trip", `"album":true`)
	want("GET", "/api/photos?key=81", nil, "Dock", `"album":false`)
	want("GET", "/api/guide", nil, `"number":"2.1","name":"Two","logo":"https://provider-static.plex.tv/epg/two.png","airings":[{"title":"Evening News"`, "Late Garden", "Old Bridges")
	want("GET", fmt.Sprintf("/api/guide?days=1&hours=2&from=%d", time.Now().Unix()+3600), nil, `"days":`, "Late Garden")
	if _, b := do("GET", fmt.Sprintf("/api/guide?hours=2&from=%d", time.Now().Unix()+3600), nil); strings.Contains(b, "Evening News") {
		t.Error("the guide's later window shows what ended before it")
	}
	want("POST", "/api/record", m{"guid": "plex://episode/abc", "series": false}, `"ok":true`)
	want("POST", "/api/record", m{"guid": "plex://episode/abc", "series": true}, "series will record")
	want("POST", "/api/unrecord", m{"sub": "31"}, `"ok":true`)
	if code, _ := do("POST", "/api/record", m{"guid": "x/../y"}); code != 400 {
		t.Error("accepted a bad programme")
	}
	if code, _ := do("POST", "/api/unrecord", m{"sub": "../1"}); code != 400 {
		t.Error("accepted a bad recording")
	}
	f.mu.Lock()
	posts := strings.Join(f.log, "\n")
	f.mu.Unlock()
	for _, x := range []string{"POST /media/subscriptions?", "params%5BairingChannels%5D=c-2", "prefs%5BstartOffsetMinutes%5D=2", "prefs%5BoneShot%5D=true", "targetLibrarySectionID=5", "type=4", "type=2", "DELETE /media/subscriptions/31"} {
		if !strings.Contains(posts, x) {
			t.Errorf("Plex wasn't sent %s:\n%s", x, posts)
		}
	}
	if strings.Contains(posts, "evil=1") {
		t.Error("passed on an unknown setting")
	}
	if _, b := do("GET", "/api/guide", nil); strings.Contains(b, "Over Already") {
		t.Error("the guide shows a finished show")
	}
	want("GET", "/api/recordings", nil, "Finale", "New Airings Only", `"logo":"https://provider-static.plex.tv/epg/two.png"`, `"number":"2.1"`, `"sub":"31","series":true`)
	want("POST", "/api/tune", m{"dvr": "2", "channel": "c-2", "session": s}, "start.m3u8", "/livetv/sessions/aaaabbbb-1111")
	if code, _ := do("POST", "/api/tune", m{"dvr": "2", "channel": "../../x", "session": s}); code != 400 {
		t.Error("accepted a bad channel")
	}
	if code, _ := do("GET", "/img?k=guide&p="+url.QueryEscape("https://evil.example/a.png"), nil); code != 404 {
		t.Error("fetched a picture from elsewhere")
	}
}

func TestSharedServer(t *testing.T) {
	a, _, u, do := setup(t)
	f2 := newFake()
	f2.items = f2.items[2:] // a different library, with the same key numbers
	ps := httptest.NewServer(f2)
	defer ps.Close()
	a.st.db.Exec(`INSERT INTO servers VALUES(1,'zzz','Robin''s server',?)`, ps.URL)
	a.st.db.Exec(`INSERT INTO user_servers VALUES(7,1,'server-token')`)
	if err := a.copier.copy(context.Background(), u, false); err != nil {
		t.Fatal(err)
	}
	has := func(method, path string, body any, parts ...string) {
		t.Helper()
		code, b := do(method, path, body)
		for _, p := range parts {
			if code != 200 || !strings.Contains(b, p) {
				t.Errorf("%s: %d, no %s in %.500s", path, code, p, b)
			}
		}
	}
	s := "0123456789abcdef0123"
	has("GET", "/api/me", nil, "Films · Robin's server", `"id":"s1_1"`, `"title":"Films"`)
	has("GET", "/api/items?section=1&type=movie", nil, `"total":5`)
	has("GET", "/api/items?section=s1_1&type=movie", nil, `"total":3`, `"key":"s1_3"`)
	has("GET", "/api/title/s1_20", nil, `"key":"s1_2011"`, "Mystery")
	has("POST", "/api/play/s1_3", m{"session": s}, "/stream/s1_/library/parts/3/1/file.mp4")
	has("POST", "/api/play/s1_2011", m{"session": s}, "/stream/s1_/video/", `"next":{"key":"s1_2012"`)
	has("GET", "/stream/s1_/library/parts/3/1/file.mp4", nil, "0123456789")
	has("GET", "/img?k=poster&p=s1_/library/metadata/3/thumb/1", nil, "PNG")
	if code, _ := do("GET", "/stream/s1_/library/sections", nil); code == 200 {
		t.Error("a path outside video was let through")
	}
	// Watching there is reported there, not to the main server.
	has("POST", "/api/watched/s1_3", m{"watched": true}, "ok")
	if l := strings.Join(f2.log, " "); !strings.Contains(l, "scrobble") || !strings.Contains(l, "key=3") {
		t.Errorf("shared server heard: %s", l)
	}
	// Smart playlists there keep their logic about their own library.
	ls, _ := a.st.userLists(7, "source_key='s1_506'")
	if cs, _, _ := a.st.listCards(7, ls[0], 10); keysOf(cs) != "s1_3,s1_4" || len(ls[0].Rules) == 0 {
		t.Errorf("shared smart list: %s %s", keysOf(cs), ls[0].Note)
	}
	// Off for a while: everything stays, and the main server still copies.
	f2.mu.Lock()
	f2.down = true
	f2.mu.Unlock()
	if err := a.copier.copy(context.Background(), u, false); err == nil {
		t.Error("no word about the server that's off")
	}
	has("GET", "/api/items?section=s1_1&type=movie", nil, `"total":3`)
	has("GET", "/api/me", nil, "Films · Robin's server")
	// Somebody who hasn't added it can't use it, and removing it clears it.
	a.st.db.Exec(`DELETE FROM user_servers`)
	if code, _ := do("GET", "/stream/s1_/library/parts/3/1/file.mp4", nil); code == 200 {
		t.Error("a removed server was still used")
	}
	a.copier.copy(context.Background(), u, false)
	if code, _ := do("GET", "/api/title/s1_3", nil); code != 404 {
		t.Error("a removed server's titles are still here")
	}
	has("GET", "/api/items?section=1&type=movie", nil, `"total":5`)
	has("POST", "/api/prefs", m{"theme": "ink", "side": m{"hidden": []string{"dvr"}}}, "ok")
	has("GET", "/api/me", nil, `"theme":"ink"`)
	// Somebody's own themes are kept as they are, thirty of them with CSS too.
	own := []m{}
	for i := range 30 {
		own = append(own, m{"id": fmt.Sprintf("own-abcd%02d", i), "name": "Mine", "bg": "#102030", "css": strings.Repeat("h1 { color: red }\n", 200)})
	}
	has("POST", "/api/prefs", m{"theme": "own-abcd07", "themes": own}, "ok")
	has("GET", "/api/me", nil, `"theme":"own-abcd07"`, `"id":"own-abcd29"`)
	if code, _ := do("POST", "/api/prefs", m{"themes": strings.Repeat("x", 300<<10)}); code == 200 {
		t.Error("settings of any size were saved")
	}
	has("POST", "/api/rate/1", m{"rating": 9}, "ok")
	has("GET", "/api/title/1", nil, `"myRating":9`)
	has("GET", "/api/more/1", nil, `"similar":[{`)
}

func TestArr(t *testing.T) {
	_, _, _, do := setup(t)
	var added m
	ps := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "k1" {
			http.Error(w, "", 401)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v3/system/status":
			io.WriteString(w, `{"appName":"Radarr"}`)
		case "GET /api/v3/health":
			io.WriteString(w, `[{"message":"Indexer is down"}]`)
		case "GET /api/v3/queue":
			io.WriteString(w, `{"totalRecords":1,"records":[{"title":"Salt.Static.1991","status":"downloading","size":100,"sizeleft":25,"timeleft":"00:04:00"}]}`)
		case "GET /api/v3/wanted/missing":
			io.WriteString(w, `{"totalRecords":12}`)
		case "GET /api/v3/movie/lookup":
			io.WriteString(w, `[{"title":"Tin Harbour","year":2024,"tmdbId":55,"extra":"kept"},{"title":"Tin Harbour II","tmdbId":56,"id":4}]`)
		case "GET /api/v3/qualityprofile":
			io.WriteString(w, `[{"id":3,"name":"HD"}]`)
		case "GET /api/v3/rootfolder":
			io.WriteString(w, `[{"id":1,"path":"/movies"}]`)
		case "POST /api/v3/movie":
			json.NewDecoder(r.Body).Decode(&added)
			io.WriteString(w, `{"id":9}`)
		default:
			http.Error(w, "", 404)
		}
	}))
	defer ps.Close()
	if code, b := do("POST", "/api/arr/connect", m{"name": "radarr", "url": ps.URL, "key": "wrong"}); code == 200 || !strings.Contains(b, "refused") {
		t.Error(b)
	}
	if code, b := do("POST", "/api/arr/connect", m{"name": "radarr", "url": ps.URL, "key": "k1"}); code != 200 {
		t.Fatal(b)
	}
	if _, b := do("GET", "/api/arr", nil); !strings.Contains(b, "Salt.Static") || !strings.Contains(b, `"done":0.75`) || !strings.Contains(b, `"missing":12`) || !strings.Contains(b, "Indexer is down") || strings.Contains(b, "k1") {
		t.Error(b)
	}
	// A saved key is never sent to a new address.
	if code, _ := do("POST", "/api/arr/connect", m{"name": "radarr", "url": "http://127.0.0.1:1"}); code != 400 {
		t.Error("reused the key for another address")
	}
	if _, b := do("GET", "/api/arr/find?app=radarr&q=tin", nil); !strings.Contains(b, `"ref":"tmdbId:55"`) || !strings.Contains(b, `"have":true`) {
		t.Error(b)
	}
	if code, b := do("POST", "/api/arr/add", m{"app": "radarr", "q": "tin", "ref": "tmdbId:55", "profile": 3, "folder": 1, "search": true}); code != 200 || added["rootFolderPath"] != "/movies" || added["extra"] != "kept" || added["qualityProfileId"] != 3.0 {
		t.Error(b, added)
	}
}

func TestTrackingBothWays(t *testing.T) {
	a, f, u, do := setup(t)
	ctx := context.Background()
	at := func(key string) (views, offset, leaves int) {
		a.st.db.QueryRow(`SELECT views,offset,viewed_leaves FROM state WHERE user_id=7 AND key=?`, key).Scan(&views, &offset, &leaves)
		return
	}
	set := func(key string, kv m) {
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, it := range f.find([]string{key}) {
			for k, v := range kv {
				it[k] = v
			}
		}
	}
	down := func(v bool) { f.mu.Lock(); f.down, f.log = v, nil; f.mu.Unlock() }
	// From Plex: watched, started and rated in another app.
	set("3", m{"viewOffset": 1200000, "lastViewedAt": time.Now().Unix(), "userRating": 6})
	set("2012", m{"viewCount": 1, "lastViewedAt": time.Now().Unix()})
	set("20", m{"viewedLeafCount": 2})
	a.trackOnce(ctx, u)
	if _, o, _ := at("3"); o != 1200000 {
		t.Error("a film started elsewhere isn't known here", o)
	}
	if v, _, _ := at("2012"); v != 1 {
		t.Error("an episode watched elsewhere isn't known here")
	}
	if _, _, l := at("20"); l != 2 {
		t.Error("the show's count wasn't updated", l)
	}
	// To Plex while it's off: right here at once, kept, then delivered.
	down(true)
	s := "0123456789abcdef0123"
	if code, b := do("POST", "/api/watched/2013", m{"watched": true}); code != 200 {
		t.Fatal(b)
	}
	do("POST", "/api/progress", m{"key": "1", "session": s, "state": "stopped", "time": 900000, "duration": 6000000})
	do("POST", "/api/progress", m{"key": "5", "session": s, "state": "stopped", "time": 800000, "duration": 6000000})
	do("POST", "/api/rate/4", m{"rating": 7})
	if _, _, l := at("20"); l != 3 {
		t.Error("the show should be finished here", l)
	}
	if _, o, _ := at("1"); o != 900000 {
		t.Error("the place was lost", o)
	}
	if err := a.trackOnce(ctx, u); err == nil {
		t.Error("Plex was away and the server's own work says nothing")
	}
	down(false)
	set("5", m{"lastViewedAt": time.Now().Unix() + 60, "viewOffset": 3000000}) // newer, from another app
	a.trackOnce(ctx, u)
	l := strings.Join(f.log, "\n")
	for _, want := range []string{"/:/scrobble?identifier=com.plexapp.plugins.library&key=2013", "/:/progress?identifier=com.plexapp.plugins.library&key=1&state=stopped&time=900000", "/:/rate?identifier=com.plexapp.plugins.library&key=4&rating=7"} {
		if !strings.Contains(l, want) {
			t.Errorf("Plex wasn't told %s in\n%s", want, l)
		}
	}
	if strings.Contains(l, "key=5&") {
		t.Error("an old place overwrote a newer one")
	}
	if _, o, _ := at("5"); o != 3000000 {
		t.Error("the newer place isn't here", o)
	}
	var n int
	if a.st.db.QueryRow(`SELECT count(*) FROM outbox`).Scan(&n); n != 0 {
		t.Error("still waiting:", n)
	}
}

func TestHooks(t *testing.T) {
	a, f, owner, do := setup(t)
	a.tellAdded(owner) // what's there already isn't news
	old, oldWaits := lookAfter, hookWaits
	lookAfter, hookWaits = map[string][]time.Duration{"add": {0}, "track": {0}, "arr": {0}}, []time.Duration{0, time.Millisecond}
	t.Cleanup(func() { lookAfter, hookWaits = old, oldWaits })
	got, fails := make(chan string, 50), 1
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/flaky" && fails > 0 {
			fails--
			http.Error(w, "", 503)
			return
		}
		mac := hmac.New(sha256.New, []byte("s3"))
		mac.Write(b)
		if r.URL.Path == "/json" && r.Header.Get("X-Frontarr-Signature") != "sha256="+hex.EncodeToString(mac.Sum(nil)) {
			t.Error("wrong signature")
		}
		got <- r.URL.Path + " " + string(b)
	}))
	defer hs.Close()
	next := func(wants ...string) {
		t.Helper()
		select {
		case g := <-got:
			for _, w := range wants {
				if !strings.Contains(g, w) {
					t.Errorf("%q isn't in %s", w, g)
				}
			}
		case <-time.After(5 * time.Second):
			t.Fatal("nothing arrived, wanted", wants)
		}
	}
	none := func() {
		t.Helper()
		select {
		case g := <-got:
			t.Error("unexpected:", g)
		case <-time.After(150 * time.Millisecond):
		}
	}
	for _, b := range []m{{"name": "x", "kind": "json", "url": "file:///etc/passwd", "events": []string{"added"}}, {"name": "x", "kind": "json", "url": hs.URL, "events": []string{"nope"}}, {"name": "", "kind": "json", "url": hs.URL, "events": []string{"added"}}} {
		if code, _ := do("POST", "/api/hooks", b); code != 400 {
			t.Error("accepted", b)
		}
	}
	code, b := do("POST", "/api/hooks", m{"name": "Mine", "kind": "json", "url": hs.URL + "/json?key=hidden", "secret": "s3", "on": true, "events": []string{"started", "paused", "resumed", "stopped", "watched", "rated", "added", "offline", "online"}})
	if code != 200 {
		t.Fatal(b)
	}
	var saved struct{ ID string }
	json.Unmarshal([]byte(b), &saved)
	if _, b := do("GET", "/api/hooks", nil); strings.Contains(b, "hidden") || strings.Contains(b, "s3") || !strings.Contains(b, `"signed":true`) {
		t.Error("the page gives secrets away:", b)
	}
	say := func(state string, at int) {
		do("POST", "/api/progress", m{"key": "1", "session": "0a1b2c3d-0000-4000-8000-000000000000", "state": state, "time": at, "duration": 6000000})
	}
	say("playing", 0)
	next(`"event":"started"`, "Owner started Harbour Lights (1994)")
	say("playing", 10000)
	none()
	say("paused", 20000)
	next(`"event":"paused"`, `"position":20000`)
	say("playing", 20000)
	next(`"event":"resumed"`)
	say("stopped", 30000)
	next(`"event":"stopped"`)
	none()
	do("POST", "/api/watched/1", m{"watched": true})
	next(`"event":"watched"`)
	do("POST", "/api/watched/1", m{"watched": true})
	none() // told a moment ago
	do("POST", "/api/rate/1", m{"rating": 9})
	next(`"rating":9`, "9 out of 10")

	// Leaving the address empty keeps it, and off means silent.
	do("POST", "/api/hooks", m{"id": saved.ID, "name": "Mine", "kind": "json", "on": false, "events": []string{"rated"}})
	do("POST", "/api/rate/1", m{"rating": 8})
	none()
	do("POST", "/api/hooks", m{"name": "Chat", "kind": "discord", "url": hs.URL + "/flaky", "on": true, "events": []string{"added", "watched", "offline", "online"}})
	if code, _ := do("POST", "/api/hooks/"+saved.ID+"/test", m{}); code != 200 {
		t.Error("the test wasn't sent")
	}
	next(`"event":"test"`)

	// Coming in: off until turned on, and only with the right address.
	in := func(path, typ, body string) int {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Content-Type", typ)
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		return w.Code
	}
	if in("/hook/x", "application/json", `{"eventType":"Download"}`) != 404 {
		t.Error("open before it was turned on")
	}
	do("POST", "/api/hooks/address", m{"on": true})
	addr := "/hook/" + a.st.kv("hook_in")
	if in(addr+"0", "application/json", `{"eventType":"Download"}`) != 404 || in(addr, "application/json", `nonsense`) != 400 {
		t.Error("accepted a wrong message")
	}
	f.mu.Lock()
	n := m{"ratingKey": "771", "type": "movie", "guid": "plex://movie/771", "title": "Tin Harbour", "year": 2024, "duration": 60000, "addedAt": time.Now().Unix(), "updatedAt": 5, "librarySectionID": "1"}
	f.items = append(f.items, n)
	f.mu.Unlock()
	if c := in(addr, "multipart/form-data; boundary=B", "--B\r\nContent-Disposition: form-data; name=\"payload\"\r\n\r\n{\"event\":\"library.new\"}\r\n--B--\r\n"); c != 204 {
		t.Fatal("Plex's message:", c)
	}
	next("/flaky", `"content":"Added Tin Harbour (2024)"`) // and it was tried twice
	if cs, _ := a.st.cardsByKeys(owner.ID, []string{"771"}); len(cs) != 1 {
		t.Error("the new film wasn't copied")
	}
	f.mu.Lock()
	n["viewCount"], n["lastViewedAt"] = 1, time.Now().Unix()
	f.mu.Unlock()
	in(addr, "application/json", `{"event":"media.scrobble"}`)
	next("Owner watched Tin Harbour (2024)")

	missed := 0
	f.mu.Lock()
	f.down = true
	f.mu.Unlock()
	a.watchServer(context.Background(), owner, &missed)
	none()
	a.watchServer(context.Background(), owner, &missed)
	next("Plex isn't answering")
	f.mu.Lock()
	f.down = false
	f.mu.Unlock()
	a.watchServer(context.Background(), owner, &missed)
	next("Plex is back")
	if _, b := do("DELETE", "/api/hooks/"+saved.ID, m{}); len(a.hookList()) != 1 {
		t.Error(b)
	}
	tok, _ := a.st.newSession(8)
	r := httptest.NewRequest("GET", "/api/hooks", nil)
	r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Error("a guest can see the webhooks")
	}
}

func TestPlexAddresses(t *testing.T) {
	a, _, _, do := setup(t)
	away := a.st.kv("plex_url") // answers as "abc" below
	who := func(id string) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Plex-Token") != "" {
				t.Error("a token was sent before the server was known")
			}
			json.NewEncoder(w).Encode(m{"MediaContainer": m{"machineIdentifier": id}})
		}))
		t.Cleanup(s.Close)
		return s
	}
	home, out, other := who("abc"), who("abc"), who("somebody else")
	a.st.setKV("plex_home", home.URL)
	a.st.setKV("plex_away", out.URL)
	using := func(want, why string) {
		t.Helper()
		a.chooseAddress(context.Background())
		if got := a.st.kv("plex_url"); got != want {
			t.Errorf("%s: using %s", why, got)
		}
	}
	using(home.URL, "both work")
	a.st.setKV("plex_mode", "away")
	using(out.URL, "away only")
	a.st.setKV("plex_mode", "auto")
	using(home.URL, "automatic again")
	home.Close()
	using(out.URL, "home is gone")
	a.st.setKV("plex_home", other.URL)
	using(out.URL, "a stranger at the home address")
	out.Close()
	using(out.URL, "nothing works")
	_ = away
	for _, x := range []struct {
		in   m
		want int
	}{
		{m{"home": other.URL}, 400},
		{m{"away": "http://plex.example.com"}, 400},
		{m{"home": "http://8.8.8.8:32400"}, 400},
		{m{"home": "", "away": ""}, 400},
		{m{"home": "ftp://x"}, 400},
	} {
		if code, b := do("POST", "/api/addresses", x.in); code != x.want {
			t.Error(x.in, code, b)
		}
	}
	a.st.db.Exec(`UPDATE users SET owner=0`)
	if code, _ := do("GET", "/api/addresses", nil); code != 403 {
		t.Error("somebody else could read the addresses:", code)
	}
}

// ownerFree makes the fake Plex let the owner switch without a PIN.
var ownerFree bool

// fakePlexTV is a Plex Home of three: the owner, a child with PIN 1234 and a guest.
func fakePlexTV() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-Plex-Token")
		switch {
		case r.URL.Path == "/api/v2/home/users" && tok == "acct":
			json.NewEncoder(w).Encode(m{"users": []m{{"id": 7, "uuid": "u-own", "title": "Owner", "admin": true},
				{"id": 9, "uuid": "u-kid", "title": "Kid", "protected": true, "restricted": true}, {"id": 5, "uuid": "u-g", "title": "Visitor", "guest": true}}})
		case r.URL.Path == "/api/v2/user" && tok == "acct":
			json.NewEncoder(w).Encode(m{"id": 7, "uuid": "u-own", "title": "Owner", "protected": false})
		case r.URL.Path == "/api/v2/user" && tok == "kidtok":
			json.NewEncoder(w).Encode(m{"id": 9, "uuid": "u-kid", "title": "Kid", "protected": true})
		case r.URL.Path == "/api/v2/home/users/u-kid/switch" && r.Method == "POST" && (tok == "acct" || tok == "kidtok"):
			if r.URL.Query().Get("pin") != "1234" && !(ownerFree && tok == "acct") {
				w.WriteHeader(401)
				return
			}
			json.NewEncoder(w).Encode(m{"id": 9, "title": "Kid", "authToken": "kidtok"})
		case r.URL.Path == "/api/v2/resources" && tok == "kidtok":
			json.NewEncoder(w).Encode([]m{{"name": "Test server", "clientIdentifier": "abc", "provides": "server", "owned": false, "accessToken": "kid-server"}})
		default:
			w.WriteHeader(404)
		}
	})
}

func TestPeople(t *testing.T) {
	a, _, _, ask := setup(t)
	tv := httptest.NewServer(fakePlexTV())
	defer tv.Close()
	old := plexTV
	plexTV = tv.URL
	defer func() { plexTV = old }()
	if c, b := ask("GET", "/api/people", nil); c != 200 || !strings.Contains(b, "Kid") || strings.Contains(b, "Visitor") {
		t.Fatal(c, b)
	}
	if c, b := ask("POST", "/api/people/switch", m{"uuid": "u-kid"}); c != 200 || !strings.Contains(b, `"pin":true`) {
		t.Fatal("no PIN asked:", c, b)
	}
	if c, _ := ask("POST", "/api/people/switch", m{"uuid": "u-kid", "pin": "9999"}); c != 403 {
		t.Fatal("wrong PIN let through:", c)
	}
	b, _ := json.Marshal(m{"uuid": "u-kid", "pin": "1234"})
	r := httptest.NewRequest("POST", "/api/people/switch", bytes.NewReader(b))
	tok, _ := a.st.newSession(7)
	r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var nt string
	for _, c := range w.Result().Cookies() {
		if c.Name == "frontarr" {
			nt = c.Value
		}
	}
	u, err := a.st.sessionUser(nt)
	if err != nil || u.ID != 9 || u.ServerToken != "kid-server" || u.Owner {
		t.Fatal("not switched to Kid:", u, err)
	}
	if _, err := a.st.sessionUser(tok); err == nil {
		t.Error("the old session still works")
	}
	// Plex lets the owner in without the PIN; Frontarr still asks for it.
	ownerFree = true
	if c, b := ask("POST", "/api/people/switch", m{"uuid": "u-kid"}); c != 200 || !strings.Contains(b, `"pin":true`) {
		t.Fatal("no PIN asked of the owner:", c, b)
	}
	ownerFree = false
	for i := 0; i < 5; i++ {
		ask("POST", "/api/people/switch", m{"uuid": "u-kid", "pin": "0000"})
	}
	if c, _ := ask("POST", "/api/people/switch", m{"uuid": "u-kid", "pin": "1234"}); c != 429 {
		t.Error("PIN guessing isn't slowed down:", c)
	}
}

func TestBackTrackarr(t *testing.T) {
	a, _, _, ask := setup(t)
	var key, tmdb string
	a.st.db.QueryRow(`SELECT key,tmdb FROM items WHERE type='movie' AND tmdb<>'' LIMIT 1`).Scan(&key, &tmdb)
	n, _ := strconv.Atoi(tmdb)
	added := false
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/api/me":
			json.NewEncoder(w).Encode(m{"version": "9.9", "people": []m{{"name": "owner"}}})
		case "/api/recs":
			if r.URL.Query().Get("user") != "owner" {
				t.Error("asked for", r.URL.Query())
			}
			json.NewEncoder(w).Encode(m{"user": "Owner", "items": []m{{"id": 5, "kind": "movie", "title": "Have it", "tmdb": n, "in_plex": true}, {"id": 6, "kind": "movie", "title": "Not here", "tmdb": 99999}}})
		case "/api/recs/6/arr":
			added = r.Method == "POST"
			json.NewEncoder(w).Encode(m{"ok": true, "message": "Added to Radarr."})
		}
	}))
	defer bt.Close()
	if c, b := ask("GET", "/api/backtrackarr/recs", nil); c != 409 {
		t.Fatal("not connected yet:", c, b)
	}
	if c, _ := ask("POST", "/api/backtrackarr", m{"url": bt.URL, "key": "wrong"}); c != 424 {
		t.Fatal("a wrong key was taken:", c)
	}
	if c, b := ask("POST", "/api/backtrackarr", m{"url": bt.URL, "key": "good"}); c != 200 || !strings.Contains(b, "9.9") {
		t.Fatal(c, b)
	}
	if _, b := ask("GET", "/api/backtrackarr", nil); !strings.Contains(b, "9.9") || strings.Contains(b, "good") {
		t.Fatal("status, or the key leaked:", b)
	}
	c, b := ask("GET", "/api/backtrackarr/recs?kind=movie", nil)
	if c != 200 || !strings.Contains(b, `"key":"`+key+`"`) || strings.Contains(b, "good") {
		t.Fatal(c, b)
	}
	if c, b := ask("POST", "/api/backtrackarr/recs/6/add", nil); c != 200 || !added {
		t.Fatal(c, b)
	}
	bt.Close()
	if _, b := ask("GET", "/api/backtrackarr", nil); !strings.Contains(b, "isn't answering") {
		t.Error("off, but not said:", b)
	}
}

func TestBackTrackarrReads(t *testing.T) {
	a, _, _, _ := setup(t)
	h := a.handler()
	do := func(method, path, key string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if c, _ := do("GET", "/api/me", "fr_secret"); c == 200 {
		if _, b := do("GET", "/api/me", "fr_secret"); strings.Contains(b, `"signedIn":true`) {
			t.Fatal("a key worked before pairing")
		}
	}
	a.st.setKV("backtrackarr_back", hashToken("fr_secret"))
	if _, b := do("GET", "/api/me", "fr_secret"); !strings.Contains(b, `"signedIn":true`) || !strings.Contains(b, `"owner":true`) {
		t.Fatal("BackTrackarr's key doesn't read:", b)
	}
	if c, _ := do("GET", "/api/activity", "fr_wrong"); c != 401 {
		t.Error("a wrong key read:", c)
	}
	if c, _ := do("POST", "/api/prefs", "fr_secret"); c != 401 {
		t.Error("BackTrackarr's key changed something:", c)
	}
}

func TestMove(t *testing.T) {
	from, _, _, ask := setup(t)
	ask("POST", "/api/prefs", m{"theme": "matrix"})
	from.st.setKV("arrs", `{"radarr":{"url":"http://r:7878","key":"k"}}`)
	from.st.setKV("plex_home", "http://10.0.0.2:32400")
	code, out := ask("GET", "/api/move", nil)
	if code != 200 || !strings.Contains(out, "matrix") || !strings.Contains(out, "radarr") {
		t.Fatal(code, out)
	}
	to, _, _, ask2 := setup(t)
	to.st.setKV("arrs", `{"sonarr":{"url":"http://s:8989","key":"old"}}`)
	var cp any
	json.Unmarshal([]byte(out), &cp)
	if c, b := ask2("POST", "/api/move", m{"copy": cp}); c != 200 || !strings.Contains(b, `"done":false`) || to.st.kv("plex_home") != "" {
		t.Fatal("preview changed something:", c, b)
	}
	if c, b := ask2("POST", "/api/move", m{"copy": cp, "apply": true}); c != 200 || !strings.Contains(b, `"done":true`) {
		t.Fatal(c, b)
	}
	if _, b := ask2("GET", "/api/me", nil); !strings.Contains(b, "matrix") || !strings.Contains(to.st.kv("arrs"), "radarr") || to.st.kv("plex_home") != "http://10.0.0.2:32400" {
		t.Error("not moved:", b)
	}
	if c, _ := ask2("POST", "/api/move/undo", nil); c != 200 || !strings.Contains(to.st.kv("arrs"), "sonarr") || to.st.kv("plex_home") != "" {
		t.Error("undo:", c, to.st.kv("arrs"))
	}
	cp.(map[string]any)["server"] = "someone-else"
	if c, _ := ask2("POST", "/api/move", m{"copy": cp, "apply": true}); c != 400 {
		t.Error("another server's setup was taken:", c)
	}
}

// A proxy such as Cloudflare must not keep what needs a sign-in.
func TestNotKeptByProxies(t *testing.T) {
	a, _, _, _ := setup(t)
	tok, err := a.st.newSession(7)
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{"/stream/library/parts/1/1/file.mp4": "private, no-store", "/api/home": "no-store", "/app.js": "no-cache", "/": "no-cache", "/favicon.ico": "no-cache", "/apple-touch-icon.png": "no-cache", "/icon-512.png": "no-cache"} {
		w, r := httptest.NewRecorder(), httptest.NewRequest("GET", p, nil)
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		a.handler().ServeHTTP(w, r)
		if got := w.Header().Get("Cache-Control"); w.Code != 200 || got != want {
			t.Errorf("%s: %d %q", p, w.Code, got)
		}
	}
}

func TestHello(t *testing.T) {
	a, _, _, _ := setup(t)
	tok, err := a.st.newSession(1)
	if err != nil {
		t.Fatal(err)
	}
	h, n := hashToken(tok), strings.Repeat("ab", 16)
	ask := func(q string) (int, string) {
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/hello?"+q, nil))
		return w.Code, w.Body.String()
	}
	if c, b := ask("id=" + h[:16] + "&n=" + n); c != 200 || b != helloProof(h, n) || strings.Contains(b, h) {
		t.Error("known sign-in:", c, b)
	}
	if c, _ := ask("id=0000000000000000&n=" + n); c != 404 {
		t.Error("unknown sign-in:", c)
	}
	if c, b := ask(""); c != 200 || !strings.Contains(b, `"app":"frontarr"`) {
		t.Error("asked with nothing, it doesn't say it's Frontarr:", c, b)
	}
	for _, q := range []string{"id=" + h[:16], "n=" + n, "id=" + h[:14] + "&n=" + n + "ab", "id=%25&n=" + n} {
		if c, _ := ask(q); c != 400 {
			t.Error(q, c)
		}
	}
}

// Every theme has to be readable, in every app.
func TestThemes(t *testing.T) {
	b, err := webFiles.ReadFile("web/themes.json")
	if err != nil {
		t.Fatal(err)
	}
	var all []map[string]string
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	light := func(hex string) float64 {
		v, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
		if err != nil || len(hex) != 7 {
			t.Fatalf("bad colour %q", hex)
		}
		f := func(n uint64) float64 {
			x := float64(n&255) / 255
			if x <= .03928 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*f(v>>16) + .7152*f(v>>8) + .0722*f(v)
	}
	ids := map[string]bool{}
	for _, x := range all {
		if ids[x["id"]] || x["name"] == "" || !slices.Contains([]string{"Dark", "True black", "Light"}, x["group"]) {
			t.Error("bad theme", x)
		}
		ids[x["id"]] = true
		for _, c := range []struct {
			on, what string
			least    float64
		}{{"bg", "text", 7}, {"panel", "text", 7}, {"bg", "dim", 4.5}, {"panel", "dim", 4.5}, {"bg", "accent", 4.5}, {"panel", "accent", 4.4}} {
			p, q := light(x[c.on]), light(x[c.what])
			if r := (max(p, q) + .05) / (min(p, q) + .05); r < c.least {
				t.Errorf("%s: %s on %s is only %.1f to 1", x["name"], c.what, c.on, r)
			}
		}
	}
	if len(all) != 101 || !ids["matrix"] || !ids["plum"] {
		t.Error("only", len(all), "themes")
	}
}

func TestManageLibrary(t *testing.T) {
	a, f, owner, do := setup(t)
	defer func(d time.Duration) { libraryPoll = d }(libraryPoll)
	libraryPoll = 20 * time.Millisecond
	wrote := func(want string) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return slices.Contains(f.log, want)
	}
	var l libInfo
	code, b := do("GET", "/api/library/1", nil)
	json.Unmarshal([]byte(b), &l)
	if code != 200 || l.Title != "Films" || l.Busy || len(l.Settings) != 2 || l.Settings[0].Value != "1" || l.Settings[1].Value != "2" || len(l.Settings[1].Options) != 3 {
		t.Fatal(code, b)
	}
	for _, x := range []struct {
		in   m
		want string
	}{
		{m{"do": "scan"}, "GET /library/sections/1/refresh?"},
		{m{"do": "stop"}, "DELETE /library/sections/1/refresh?"},
		{m{"do": "refresh"}, "GET /library/sections/1/refresh?force=1"},
	} {
		if code, b := do("POST", "/api/library/1", x.in); code != 200 || !wrote(x.want) {
			t.Error(x.want, code, b)
		}
	}
	if _, b := do("GET", "/api/library/1?brief=1", nil); !strings.Contains(b, `"busy":true`) || !strings.Contains(b, `"progress":40`) {
		t.Error(b)
	}
	for _, x := range []struct {
		in   m
		want string
	}{
		{m{"do": "analyze"}, "PUT /library/sections/1/analyze?"},
		{m{"do": "trash"}, "PUT /library/sections/1/emptyTrash?"},
		{m{"do": "rename", "value": " Cinema "}, "PUT /library/sections/1?agent=tv.plex.agents.movie&name=Cinema"},
		{m{"do": "set", "id": "enableTrailers", "value": "0"}, "PUT /library/sections/1/prefs?enableTrailers=0"},
	} {
		if code, b := do("POST", "/api/library/1", x.in); code != 200 || !wrote(x.want) {
			t.Error(x.want, code, b)
		}
	}
	for _, in := range []m{{"do": "set", "id": "collectionMode", "value": "9"}, {"do": "set", "id": "secret", "value": "x"}, {"do": "rename"}, {"do": "explode"}} {
		if code, _ := do("POST", "/api/library/1", in); code != 400 {
			t.Error(in, code)
		}
	}
	// When Plex is done, the copy runs by itself.
	for i := 0; ; i++ {
		if _, busy := a.following.Load(fmt.Sprintf("%d/1", owner.ID)); !busy {
			break
		}
		if i > 200 {
			t.Fatal("still waiting for Plex")
		}
		time.Sleep(10 * time.Millisecond)
	}
	for i := 0; a.copier.get().Running && i < 500; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if code, _ := do("POST", "/api/library/s1_4", m{"do": "scan"}); code != 400 {
		t.Error("managed a shared library:", code)
	}
	a.st.db.Exec(`UPDATE users SET owner=0`)
	if code, _ := do("POST", "/api/library/1", m{"do": "trash"}); code != 403 {
		t.Error("somebody else could manage it:", code)
	}
}

// Changing which libraries there are, and their folders; refreshing one title.
func TestLibrariesAsAWhole(t *testing.T) {
	a, f, owner, do := setup(t)
	defer func(d time.Duration) { libraryPoll = d }(libraryPoll)
	libraryPoll = 10 * time.Millisecond
	wrote := func(want string) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return slices.Contains(f.log, want)
	}
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; !ok(); i++ {
			if i > 300 {
				t.Fatal("still waiting: " + what)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	var libs []libInfo
	code, b := do("GET", "/api/libraries", nil)
	json.Unmarshal([]byte(b), &libs)
	if code != 200 || len(libs) != 5 || libs[0].Title != "Films" || libs[0].Type != "movie" || len(libs[0].Folders) != 1 || libs[0].Folders[0] != "/data/films" {
		t.Fatal(code, b)
	}

	// Scan all at once.
	if code, b := do("POST", "/api/libraries/scan", m{}); code != 200 || !wrote("GET /library/sections/all/refresh?") {
		t.Error(code, b)
	}
	waitFor("the copy after scanning", func() bool { _, busy := a.following.Load(fmt.Sprintf("%d/", owner.ID)); return !busy })
	// Only the libraries chosen, each once; Full downloads details again.
	if code, b := do("POST", "/api/libraries/scan", m{"ids": []string{"1", "2", "1"}}); code != 200 || b != `{"started":2}`+"\n" ||
		!wrote("GET /library/sections/1/refresh?") || !wrote("GET /library/sections/2/refresh?") {
		t.Error(code, b)
	}
	if code, b := do("POST", "/api/libraries/scan", m{"ids": []string{"3"}, "full": true}); code != 200 || !wrote("GET /library/sections/3/refresh?force=1") {
		t.Error(code, b, f.log)
	}
	if code, _ := do("POST", "/api/libraries/scan", m{"ids": []string{"all"}}); code != 400 {
		t.Error("a library that isn't one:", code)
	}
	f.mu.Lock()
	f.scanning = false
	f.mu.Unlock()
	waitFor("the copies after scanning", func() bool {
		busy := false
		a.following.Range(func(k, _ any) bool { busy = true; return false })
		return !busy
	})

	// Folders: all of them in one call, with the library's agent, scanner and language.
	if code, b := do("POST", "/api/library/1", m{"do": "folders", "folders": []string{" /data/films ", "/mnt/more films", "/data/films", ""}}); code != 200 ||
		!wrote("PUT /library/sections/1?agent=tv.plex.agents.movie&language=en-US&location=%2Fdata%2Ffilms&location=%2Fmnt%2Fmore+films&scanner=Plex+Movie&type=movie") {
		t.Error(code, b, f.log)
	}
	if _, b := do("GET", "/api/library/1?brief=1", nil); !strings.Contains(b, `"folders":["/data/films","/mnt/more films"]`) {
		t.Error(b)
	}
	if code, _ := do("POST", "/api/library/1", m{"do": "folders", "folders": []string{"D:\\Films", `\\nas\films`}}); code != 200 {
		t.Error("Windows folders:", code)
	}
	for _, fs := range [][]string{{}, {"  "}, {"films"}, {"../x"}, {"/a\nb"}} {
		if code, _ := do("POST", "/api/library/1", m{"do": "folders", "folders": fs}); code != 400 {
			t.Error(fs, code)
		}
	}

	// Add a library, with Plex's own agents and scanners.
	for _, x := range []struct {
		in   m
		want string
	}{
		{m{"name": " Kids films ", "kind": "movie", "language": "en-GB", "folders": []string{"/data/kids"}},
			"POST /library/sections?agent=tv.plex.agents.movie&language=en-GB&location=%2Fdata%2Fkids&name=Kids+films&scanner=Plex+Movie&type=movie"},
		{m{"name": "Cartoons", "kind": "show", "language": "de-DE", "folders": []string{"/tv/a", "/tv/b"}},
			"POST /library/sections?agent=tv.plex.agents.series&language=de-DE&location=%2Ftv%2Fa&location=%2Ftv%2Fb&name=Cartoons&scanner=Plex+TV+Series&type=show"},
		{m{"name": "Songs", "kind": "artist", "language": "en-US", "folders": []string{"/music"}},
			"POST /library/sections?agent=tv.plex.agents.music&language=en-US&location=%2Fmusic&name=Songs&scanner=Plex+Music&type=artist"},
		{m{"name": "Pictures", "kind": "photo", "language": "en-US", "folders": []string{"/pics"}},
			"POST /library/sections?agent=com.plexapp.agents.none&language=xn&location=%2Fpics&name=Pictures&scanner=Plex+Photo+Scanner&type=photo"},
		{m{"name": "Home videos", "kind": "video", "folders": []string{"/home videos"}},
			"POST /library/sections?agent=com.plexapp.agents.none&language=xn&location=%2Fhome+videos&name=Home+videos&scanner=Plex+Video+Files+Scanner&type=movie"},
	} {
		if code, b := do("POST", "/api/libraries", x.in); code != 200 || !wrote(x.want) {
			t.Error(x.want, code, b, f.log)
		}
	}
	for _, in := range []m{{"name": "", "kind": "movie", "language": "en-US", "folders": []string{"/x"}}, {"name": "X", "kind": "book", "language": "en-US", "folders": []string{"/x"}},
		{"name": "X", "kind": "movie", "language": "en-US&x=1", "folders": []string{"/x"}}, {"name": "X", "kind": "movie", "language": "en-US"}} {
		if code, _ := do("POST", "/api/libraries", in); code != 400 {
			t.Error(in, code)
		}
	}
	waitFor("the copy after adding", func() bool { _, busy := a.following.Load(fmt.Sprintf("%d/", owner.ID)); return !busy })
	waitFor("the copy itself", func() bool { return !a.copier.get().Running })

	// Refresh one title: Plex is asked, then the title is copied again.
	f.mu.Lock()
	for _, it := range f.find([]string{"1"}) {
		it["title"], it["updatedAt"] = "Harbour Lights, refreshed", time.Now().Unix()
	}
	f.mu.Unlock()
	if code, b := do("POST", "/api/refresh/1", m{}); code != 200 || !wrote("PUT /library/metadata/1/refresh?") {
		t.Error(code, b)
	}
	waitFor("the refreshed title", func() bool {
		var title string
		a.st.db.QueryRow(`SELECT title FROM items WHERE key='1'`).Scan(&title)
		return title == "Harbour Lights, refreshed"
	})
	if code, _ := do("POST", "/api/refresh/s1_4", m{}); code != 400 {
		t.Error("refreshed a title on a shared server:", code)
	}

	// Delete: only with the library's name typed, and then it's gone here too.
	for _, in := range []m{{}, {"confirm": "films"}, {"confirm": "Series"}} {
		if code, _ := do("DELETE", "/api/library/1", in); code != 400 || wrote("DELETE /library/sections/1?") {
			t.Error("deleted without the name:", in, code)
		}
	}
	if code, b := do("DELETE", "/api/library/1", m{"confirm": " Films "}); code != 200 || !wrote("DELETE /library/sections/1?") {
		t.Fatal(code, b)
	}
	var left int
	a.st.db.QueryRow(`SELECT count(*) FROM items WHERE section='1'`).Scan(&left)
	if left != 0 || strings.Contains(a.st.kv(fmt.Sprintf("sections:%d", owner.ID)), `"id":"1"`) {
		t.Error("still in the copy:", left, a.st.kv(fmt.Sprintf("sections:%d", owner.ID)))
	}
	if code, _ := do("DELETE", "/api/library/1", m{"confirm": "Films"}); code != 404 {
		t.Error("deleted twice:", code)
	}

	// Only the owner.
	a.st.db.Exec(`UPDATE users SET owner=0`)
	for _, x := range []struct {
		method, path string
		body         m
	}{
		{"GET", "/api/libraries", nil}, {"POST", "/api/libraries/scan", m{}}, {"POST", "/api/refresh/2", m{}},
		{"POST", "/api/libraries", m{"name": "X", "kind": "movie", "language": "en-US", "folders": []string{"/x"}}},
		{"POST", "/api/library/2", m{"do": "folders", "folders": []string{"/x"}}}, {"DELETE", "/api/library/2", m{"confirm": "Series"}},
	} {
		if code, _ := do(x.method, x.path, x.body); code != 403 {
			t.Error("somebody else could:", x.method, x.path, code)
		}
	}
}

func TestHomeLists(t *testing.T) {
	_, _, _, do := setup(t)
	var made []int64
	for range 2 { // two lists may share a name; their rows may not
		var l struct{ ID int64 }
		code, b := do("POST", "/api/lists/new", m{"name": "Twins", "kind": "fixed", "keys": []string{"1"}, "plex": false})
		json.Unmarshal([]byte(b), &l)
		if code != 200 || l.ID == 0 {
			t.Fatal(b)
		}
		made = append(made, l.ID)
	}
	titles := func() (out []string) {
		var h struct{ Rows []struct{ Title string } }
		_, b := do("GET", "/api/home", nil)
		json.Unmarshal([]byte(b), &h)
		for _, r := range h.Rows {
			out = append(out, r.Title)
		}
		return
	}
	before := titles()
	if slices.Contains(before, "Twins") {
		t.Fatal("on Home without being asked")
	}
	do("POST", "/api/prefs", m{"theme": "x", "home": m{"hidden": []string{"Twins", "Other"}}})
	for _, id := range made {
		if code, b := do("POST", fmt.Sprintf("/api/list/%d/home", id), m{"on": true}); code != 200 || strings.Contains(b, `"Twins"`) || !strings.Contains(b, `"Other"`) || !strings.Contains(b, `"theme":"x"`) {
			t.Fatal(b)
		}
	}
	if got := titles(); !slices.Equal(got, append(slices.Clone(before), "Twins", "Twins (2)")) {
		t.Error(got)
	}
	if _, b := do("GET", fmt.Sprintf("/api/list/%d", made[0]), nil); !strings.Contains(b, `"home":true`) {
		t.Error(b)
	}
	for _, id := range made {
		do("POST", fmt.Sprintf("/api/list/%d/home", id), m{"on": false})
	}
	if got := titles(); !slices.Equal(got, before) {
		t.Error(got)
	}
	if code, _ := do("POST", "/api/list/99999/home", m{"on": true}); code != 404 {
		t.Error("a missing list gave", code)
	}
}

func TestListSections(t *testing.T) {
	a, _, owner, do := setup(t)
	typeKeys := func(typ string) (ks []string) {
		rows, _ := a.st.db.Query(`SELECT key FROM items WHERE type=? ORDER BY key`, typ)
		defer rows.Close()
		for rows.Next() {
			var k string
			rows.Scan(&k)
			ks = append(ks, k)
		}
		return
	}
	films, eps, songs := typeKeys("movie"), typeKeys("episode"), typeKeys("track")
	for name, keys := range map[string][]string{"F1": films[:2], "F2": films[1:3], "E": eps[:1], "S": songs[:1], "Both": {films[0], eps[0]}} {
		if code, b := do("POST", "/api/lists/new", m{"name": name, "kind": "fixed", "keys": keys, "plex": false}); code != 200 {
			t.Fatal(b)
		}
	}
	var ls []struct{ Name, Kind, Group string }
	_, b := do("GET", "/api/lists", nil)
	json.Unmarshal([]byte(b), &ls)
	got, last := map[string]string{}, 0
	for _, l := range ls {
		got[l.Name] = l.Group
		if i := slices.Index(listGroups, l.Group); i < last {
			t.Error("sections are out of order")
		} else {
			last = i
		}
	}
	for n, g := range map[string]string{"F1": "Movies", "F2": "Movies", "E": "TV", "Both": "Mixed"} {
		if got[n] != g {
			t.Errorf("%s is in %q", n, got[n])
		}
	}
	if got["S"] != "Music" && got["S"] != "Audiobooks" {
		t.Error("the song is in", got["S"])
	}
	// Two lists share a film; it plays once, and only this section's titles play.
	_, b = do("GET", "/api/lists/play?kind=fixed&group=Movies", nil)
	var cs []card
	json.Unmarshal([]byte(b), &cs)
	seen := map[string]int{}
	for _, c := range cs {
		seen[c.Key]++
		if c.Type != "movie" {
			t.Error("played a", c.Type)
		}
	}
	if seen[films[0]] != 1 || seen[films[1]] != 1 || seen[films[2]] != 1 {
		t.Error(seen)
	}
	_ = owner
}

func TestMakingLists(t *testing.T) {
	a, f, u, do := setup(t)
	made := func(path string, body m) int64 {
		t.Helper()
		code, b := do("POST", path, body)
		var r struct{ ID int64 }
		json.Unmarshal([]byte(b), &r)
		if code != 200 || r.ID == 0 {
			t.Fatalf("%s %v: %d %s", path, body, code, b)
		}
		return r.ID
	}
	holds := func(id int64, want string) {
		t.Helper()
		ls, _ := a.st.userLists(u.ID, "id=?", id)
		if len(ls) != 1 {
			t.Fatalf("list %d is gone", id)
		}
		if cs, _, err := a.st.listCards(u.ID, ls[0], 100); keysOf(cs) != want || err != nil {
			t.Errorf("%s holds %s, want %s (%v)", ls[0].Name, keysOf(cs), want, err)
		}
	}
	refused := func(path string, body m, why string) {
		t.Helper()
		if code, b := do("POST", path, body); code < 400 || !strings.Contains(b, why) {
			t.Errorf("%v: %d %s, want %q", body, code, b, why)
		}
	}
	for _, plex := range []bool{false, true} {
		id := made("/api/lists/new", m{"name": "Evening", "kind": "fixed", "plex": plex, "keys": []string{"1", "3"}})
		edit := fmt.Sprintf("/api/list/%d/edit", id)
		holds(id, "1,3")
		made(edit, m{"op": "add", "keys": []string{"4", "1"}})
		holds(id, "1,3,4,1")
		made(edit, m{"op": "move", "item": m{"key": "1", "nth": 1}, "next": m{"key": "4", "nth": 0}})
		holds(id, "1,3,1,4")
		made(edit, m{"op": "move", "item": m{"key": "3"}, "next": m{"key": "1", "nth": 1}, "after": true})
		holds(id, "1,1,3,4")
		made(edit, m{"op": "move", "item": m{"key": "4"}, "next": m{"key": "1"}})
		holds(id, "4,1,1,3")
		made(edit, m{"op": "remove", "item": m{"key": "1", "nth": 1}})
		holds(id, "4,1,3")
		made(edit, m{"op": "rename", "name": "Late evening"})
		refused(edit, m{"op": "remove", "item": m{"key": "2"}}, "changed")
		// A copy agrees with what was done, and brings nothing twice.
		if err := a.copier.copy(context.Background(), u, false); err != nil {
			t.Fatal(err)
		}
		holds(id, "4,1,3")
		if ls, _ := a.st.userLists(u.ID, "name='Late evening'"); len(ls) != 1 {
			t.Errorf("plex=%v: %d lists called that", plex, len(ls))
		}
		made(edit, m{"op": "delete"})
		a.copier.copy(context.Background(), u, false)
		if ls, _ := a.st.userLists(u.ID, "name='Late evening'"); len(ls) != 0 {
			t.Error("a deleted list came back")
		}
		col := made("/api/lists/new", m{"name": "Set", "kind": "collection", "plex": plex, "keys": []string{"1", "3"}})
		edit = fmt.Sprintf("/api/list/%d/edit", col)
		made(edit, m{"op": "move", "item": m{"key": "3"}, "next": m{"key": "1"}})
		holds(col, "3,1")
		made(edit, m{"op": "remove", "item": m{"key": "3"}})
		holds(col, "1")
	}
	// A show becomes its episodes; a list only here may be empty or mixed.
	holds(made("/api/lists/new", m{"name": "Show", "kind": "fixed", "keys": []string{"20", "601"}}), "2011,2012,2013,6011,6012,6013")
	made("/api/lists/new", m{"name": "Nothing yet", "kind": "fixed"})
	refused("/api/lists/new", m{"name": "Nothing", "kind": "fixed", "plex": true}, "at least one")
	refused("/api/lists/new", m{"name": "Mix", "kind": "fixed", "plex": true, "keys": []string{"1", "601"}}, "video and music")
	refused("/api/lists/new", m{"name": "Mix", "kind": "collection", "plex": true, "keys": []string{"1", "20"}}, "one kind")
	refused("/api/lists/new", m{"name": " ", "kind": "fixed"}, "name")
	if code, _ := do("POST", "/api/lists/new", m{"name": "X", "kind": "fixed", "keys": []string{"777"}}); code != 404 {
		t.Error("added a title that isn't there")
	}

	// Smart: saved on Plex only when Plex finds the same titles.
	rules := m{"type": "movie", "match": "all", "sort": "year", "desc": true, "rules": []m{{"field": "library", "op": "is", "value": "Films"}, {"field": "watched", "op": "is", "value": "no"},
		{"match": "any", "rules": []m{{"field": "genre", "op": "is", "value": "Comedy"}, {"field": "year", "op": "at least", "value": "2000"}}}}}
	refused("/api/lists", m{"name": "Laughs", "plex": true, "rules": rules}, "Plex can't hold these rules")
	f.mu.Lock()
	const part = "unwatched=1&and=1&push=1&genre=11&or=1&year%3E%3E=1999&pop=1"
	f.live[part] = []string{"1", "3", "5"}
	f.mu.Unlock()
	id := made("/api/lists", m{"name": "Laughs", "plex": true, "rules": rules})
	holds(id, "3,1,5")
	last := f.playlists[len(f.playlists)-1]
	if c, _ := last["content"].(string); !strings.HasPrefix(c, "server://abc/com.plexapp.plugins.library/library/sections/1/all?type=1&sort=year%3Adesc&") || !strings.HasSuffix(c, part) {
		t.Error(c)
	}
	// Copied back, Plex's filter gives the same rules again.
	if err := a.copier.copy(context.Background(), u, false); err != nil {
		t.Fatal(err)
	}
	holds(id, "3,1,5")
	made("/api/lists", m{"name": "Laughs col", "kind": "collection", "plex": true, "rules": rules})
	refused("/api/lists", m{"name": "Shows", "plex": true, "rules": m{"type": "show", "rules": []m{}}}, "movies, episodes or tracks")
	holds(made("/api/lists", m{"name": "Here", "rules": m{"type": "movie", "rules": []m{{"field": "decade", "op": "is", "value": "1990"}}, "sort": "decade", "then": "year", "thenDesc": true}}), "2,1,5")
}

// TestDemo serves the app with made-up titles, to look at the pages:
// FRONTARR_DEMO=127.0.0.1:8799 go test -run TestDemo -timeout 0
// Also: FRONTARR_LIVE=1 (something plays elsewhere), FRONTARR_BTK=1 (a stand-in
// BackTrackarr with auto-delete), FRONTARR_NOEVENTS=1 (no events line).
func TestDemo(t *testing.T) {
	addr := os.Getenv("FRONTARR_DEMO")
	if addr == "" {
		t.Skip("only on request")
	}
	a, f, _, _ := setup(t)
	if os.Getenv("FRONTARR_LIVE") != "" { // a film plays in another Plex app, a minute further every ten seconds
		l := &fakeLive{}
		f.ws = l.serve
		go a.liveOften(context.Background())
		go func() {
			for at := 600000; ; at += 60000 {
				time.Sleep(10 * time.Second)
				f.mu.Lock()
				for _, it := range f.find([]string{"3"}) {
					it["viewOffset"], it["lastViewedAt"] = at, time.Now().Unix()
				}
				f.mu.Unlock()
				if _, open := l.count(); open > 0 {
					l.say(t, "playing", "PlaySessionStateNotification", m{"sessionKey": "1", "ratingKey": "3", "state": "playing"})
				}
			}
		}()
	}
	if os.Getenv("FRONTARR_MANY") != "" { // three thousand songs in two playlists
		var key string
		a.st.db.QueryRow(`SELECT key FROM items WHERE type='track' LIMIT 1`).Scan(&key)
		a.st.tx(func(tx *sql.Tx) error {
			for _, l := range []int{901, 902} {
				tx.Exec(`INSERT INTO lists(id,user_id,name,kind,source,source_key) VALUES(?,7,?,'fixed','own','')`, l, fmt.Sprintf("Long list %d", l))
			}
			for i := 1; i <= 3000; i++ {
				k := strconv.Itoa(500000 + i)
				tx.Exec(`INSERT INTO items(key,section,type,title,sort_title,thumb,art,show_key,show_title,season,episode,duration,added_at,parent_key,leaf_count,studio,guid) SELECT ?,section,type,'Song '||?,title,thumb,art,show_key,show_title,season,episode,duration,added_at,parent_key,leaf_count,studio,'' FROM items WHERE key=?`, k, i, key)
				tx.Exec(`INSERT INTO state(user_id,key,views,offset,last_viewed,rating,viewed_leaves,run) VALUES(7,?,0,0,0,0,0,0)`, k)
				tx.Exec(`INSERT INTO list_items VALUES(?,?,?,'','Song',0,'track')`, 901+i%2, i, k)
			}
			return nil
		})
	}
	if os.Getenv("FRONTARR_PEOPLE") != "" {
		tv := httptest.NewServer(fakePlexTV())
		defer tv.Close()
		plexTV = tv.URL
	}
	tok, _ := a.st.newSession(7)
	h := a.handler()
	if os.Getenv("FRONTARR_BTK") != "" { // a stand-in BackTrackarr that keeps auto-delete rules: see demoBackTrackarr
		bt := httptest.NewServer(demoBackTrackarr())
		defer bt.Close()
		b, _ := json.Marshal(m{"url": bt.URL, "key": "good"})
		r := httptest.NewRequest("POST", "/api/backtrackarr", bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal("the stand-in BackTrackarr wasn't taken:", w.Code, w.Body.String())
		}
	}
	noEvents := os.Getenv("FRONTARR_NOEVENTS") != "" // as behind a proxy that holds the events line back: the apps' timer is all there is
	t.Fatal(http.ListenAndServe(addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if noEvents && r.URL.Path == "/api/events" {
			http.Error(w, "held back", 503)
			return
		}
		// Signed in as the owner, unless the browser holds a session of its own (after switching).
		if ck, err := r.Cookie("frontarr"); err != nil || a.st.device(ck.Value) == "" {
			r.Header.Del("Cookie")
			r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
			if r.URL.Path == "/api/me" {
				http.SetCookie(w, &http.Cookie{Name: "frontarr", Value: tok, Path: "/"})
			}
		}
		h.ServeHTTP(w, r)
	})))
}

// demoBackTrackarr is a stand-in BackTrackarr for TestDemo, enough for the
// auto-delete box: every film and show has one rule, kept while it runs. Like
// the real one it leaves out people it doesn't know without a word (here
// "Sam", who is offered but not known), and refuses "on" with nobody chosen.
func demoBackTrackarr() http.Handler {
	type rule struct {
		Instance    string   `json:"instance"`
		ArrID       int64    `json:"arr_id"`
		Enabled     bool     `json:"enabled"`
		Users       []string `json:"users"`
		WaitMinutes int      `json:"wait_minutes"`
		WholeSeries *bool    `json:"whole_series,omitempty"`
		KeepLast    *int     `json:"keep_last,omitempty"`
	}
	var mu sync.Mutex
	rules := map[string]*rule{} // instance|arr_id
	known := []string{"Owner", "Dana"}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/me":
			json.NewEncoder(w).Encode(m{"version": "9.9", "names": []m{}})
		case r.URL.Path == "/api/arr/shared":
			json.NewEncoder(w).Encode(m{"apps": []m{}})
		case r.URL.Path == "/api/frontarr/autodelete" && r.Method == "GET":
			q := r.URL.Query()
			inst, id := "radarr", q.Get("tmdb")
			if q.Get("kind") == "show" {
				inst, id = "sonarr", q.Get("tvdb")
			}
			n, _ := strconv.ParseInt(id, 10, 64)
			if n <= 0 { // not matched on Plex: BackTrackarr finds nothing
				json.NewEncoder(w).Encode(m{"on": true, "people": known, "rules": []m{}})
				return
			}
			k := fmt.Sprint(inst, "|", n)
			if rules[k] == nil {
				rules[k] = &rule{Instance: inst, ArrID: n, Users: []string{}, WaitMinutes: 60}
				if inst == "sonarr" {
					no, none := false, 0
					rules[k].WholeSeries, rules[k].KeepLast = &no, &none
				}
			}
			json.NewEncoder(w).Encode(m{"on": true, "people": append(slices.Clone(known), "Sam"), "names": []m{}, "default_wait": 60, "keep_in_playlists": false, "rules": []*rule{rules[k]}})
		case r.URL.Path == "/api/frontarr/autodelete/waiting":
			json.NewEncoder(w).Encode(m{"on": true, "files": []m{}})
		case r.URL.Path == "/api/frontarr/autodelete" && r.Method == "POST":
			var in rule
			json.NewDecoder(r.Body).Decode(&in)
			have := rules[fmt.Sprint(in.Instance, "|", in.ArrID)]
			users := []string{}
			for _, u := range in.Users {
				if slices.Contains(known, u) {
					users = append(users, u)
				}
			}
			if have == nil || (in.Enabled || in.WholeSeries != nil && *in.WholeSeries) && len(users) == 0 {
				w.WriteHeader(400)
				json.NewEncoder(w).Encode(m{"error": "Choose who has to watch it first."})
				return
			}
			have.Enabled, have.Users, have.WaitMinutes = in.Enabled, users, in.WaitMinutes
			if in.WholeSeries != nil {
				have.WholeSeries = in.WholeSeries
			}
			if in.KeepLast != nil {
				have.KeepLast = in.KeepLast
			}
			json.NewEncoder(w).Encode(m{"ok": true})
		default:
			w.WriteHeader(404)
			json.NewEncoder(w).Encode(m{"error": "not in the stand-in"})
		}
	})
}

// The Activity page: what's playing, Plex's own work, and stopping a stream.
func TestActivity(t *testing.T) {
	a, f, _, do := setup(t)
	f.mu.Lock()
	f.scanning = true
	f.mu.Unlock()
	code, b := do("GET", "/api/activity", nil)
	if code != 200 {
		t.Fatal(code, b)
	}
	var d struct {
		Streams []nowPlaying
		Tasks   []task
		History []actNote
		Copy    copyStatus
	}
	json.Unmarshal([]byte(b), &d)
	if len(d.Streams) != 2 || len(d.Tasks) != 1 || d.Tasks[0].Progress != 40 {
		t.Fatalf("%+v", d)
	}
	one, two := d.Streams[0], d.Streams[1]
	if one.ID != "s-one" || one.Who != "Guest" || one.Show != "Lanternfish" || one.Season != 1 || one.Episode != 2 || !one.Home || one.Mode != "convert" ||
		one.Quality != "4K to 1080p" || one.Mbps != 21 || one.Offset != 600000 || one.Thumb != "/library/metadata/20/thumb/1" ||
		!strings.Contains(one.Why, "HEVC to H264") || !strings.Contains(one.Why, "graphics chip") || one.Device != "Living room TV" || one.App != "Plex for LG" {
		t.Errorf("%+v", one)
	}
	if two.Home || two.Mode != "direct" || two.State != "paused" || two.Quality != "1080p" || two.Offset != 100000 {
		t.Errorf("%+v", two)
	}
	if code, b := do("POST", "/api/activity/stop", m{"session": "nope"}); code != 404 {
		t.Error("stopped a stream that isn't there:", code, b)
	}
	if code, b := do("POST", "/api/activity/stop", m{"session": "s-one", "reason": "Bed time"}); code != 200 {
		t.Fatal(code, b)
	}
	f.mu.Lock()
	got := strings.Join(f.log, "\n")
	f.mu.Unlock()
	if !strings.Contains(got, "/status/sessions/terminate?reason=Bed+time&sessionId=s-one") {
		t.Error(got)
	}
	_, b = do("GET", "/api/activity", nil)
	json.Unmarshal([]byte(b), &d)
	if len(d.Streams) != 1 || len(d.History) == 0 || d.History[0].Kind != "stop" || !strings.Contains(d.History[0].What, "Guest playing Lanternfish: Chapter 2") || !d.History[0].OK {
		t.Errorf("%+v", d)
	}
	for range actKeep + 20 {
		a.remember("error", "", "x", false)
	}
	if h := a.history(); len(h) != actKeep {
		t.Error("history kept", len(h))
	}
	a.st.db.Exec(`UPDATE users SET owner=0`)
	if code, _ := do("GET", "/api/activity", nil); code != 403 {
		t.Error("somebody else could see the activity:", code)
	}
	if code, _ := do("POST", "/api/activity/stop", m{"session": "s-two"}); code != 403 {
		t.Error("somebody else could stop a stream:", code)
	}
}

func TestCleanAddress(t *testing.T) {
	for _, x := range []struct {
		in   string
		away bool
		want string
	}{
		{" 192.168.1.20 ", false, "http://192.168.1.20:32400"},
		{"192.168.1.20:32400/", false, "http://192.168.1.20:32400"},
		{"http://192.168.1.20:8080", false, "http://192.168.1.20:8080"},
		{"plex.example.com", true, "https://plex.example.com"},
		{"https://plex.example.com/ ", true, "https://plex.example.com"},
		{"https://1-2-3-4.abc.plex.direct", true, "https://1-2-3-4.abc.plex.direct:32400"},
		{"192.168.1 .20", false, "http://192.168.1.20:32400"},
	} {
		if got, err := cleanAddress(x.in, x.away); err != nil || got != x.want {
			t.Errorf("%q: got %q, %v; want %q", x.in, got, err, x.want)
		}
	}
}

func TestTryAddresses(t *testing.T) {
	a, _, _, do := setup(t)
	right := a.st.kv("plex_url")
	notPlex := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>router</html>")) }))
	t.Cleanup(notPlex.Close)
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	for _, x := range []struct {
		home, away string
		ok         bool
		why        string
	}{
		{right, "", true, "Works"},
		{notPlex.URL, "", false, "isn't Plex"},
		{gone.URL, "", false, "No answer"},
		{"", "http://plex.example.com", false, "https"},
	} {
		code, b := do("POST", "/api/addresses/test", m{"home": x.home, "away": x.away})
		if code != 200 || !strings.Contains(b, x.why) {
			t.Errorf("%v: %d %s", x, code, b)
		}
	}
	// Saving keeps the old ones, to put them back.
	a.st.setKV("plex_home", right)
	if code, b := do("POST", "/api/addresses", m{"home": right, "away": "", "mode": "home"}); code != 200 || !strings.Contains(b, `"before"`) {
		t.Error(code, b)
	}
}

// The finish time of a copy is kept, so it survives a restart.
func TestCopyFinishKept(t *testing.T) {
	_, _, _, do := setup(t)
	code, b := do("GET", "/api/copy", nil)
	if code != 200 || !strings.Contains(b, `"lastCopy":{"at":`) || strings.Contains(b, `"lastCopy":{"at":0`) {
		t.Error(code, b)
	}
}

// The letter strip gets counts for the whole filtered list, even with a letter chosen.
func TestLetterCounts(t *testing.T) {
	_, _, _, do := setup(t)
	_, all := do("GET", "/api/items?section=1&type=movie&sort=title&letters=1", nil)
	_, one := do("GET", "/api/items?section=1&type=movie&sort=title&letters=1&letter=Z", nil)
	var a, b struct {
		Total   int            `json:"total"`
		Letters map[string]int `json:"letters"`
	}
	json.Unmarshal([]byte(all), &a)
	json.Unmarshal([]byte(one), &b)
	sum := 0
	for _, n := range a.Letters {
		sum += n
	}
	if a.Total == 0 || sum != a.Total || len(b.Letters) != len(a.Letters) {
		t.Errorf("%+v / %+v", a, b)
	}
}

// Plex sends no webhook for recordings, so Frontarr notices them itself.
func TestRecordingHooks(t *testing.T) {
	a, f, owner, do := setup(t)
	got := make(chan string, 10)
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- string(b)
	}))
	defer hs.Close()
	if code, b := do("POST", "/api/hooks", m{"name": "Rec", "kind": "json", "url": hs.URL, "on": true, "events": []string{"recorded", "recordfail"}}); code != 200 {
		t.Fatal(code, b)
	}
	a.st.setKV(fmt.Sprintf("live:%d", owner.ID), "1")
	grab := func(status, title string) string {
		return `{"status":"` + status + `","Metadata":{"type":"episode","title":"` + title + `","grandparentTitle":"Lanternfish","parentIndex":2,"index":4,"Media":[{"beginsAt":1798061400,"endsAt":1798063200}]}}`
	}
	set := func(ops ...string) {
		f.mu.Lock()
		f.grabs = `{"MediaContainer":{"MediaGrabOperation":[` + strings.Join(ops, ",") + `]}}`
		f.mu.Unlock()
		missed := 0
		a.watchServer(context.Background(), owner, &missed)
	}
	expect := func(want string) {
		t.Helper()
		select {
		case g := <-got:
			if !strings.Contains(g, want) {
				t.Errorf("%q isn't in %s", want, g)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("nothing arrived, wanted", want)
		}
	}
	quiet := func() {
		t.Helper()
		select {
		case g := <-got:
			t.Error("unexpected:", g)
		case <-time.After(150 * time.Millisecond):
		}
	}
	set(grab("inprogress", "Finale"), grab("error", "Old one")) // first look: nothing is news
	quiet()
	set(grab("inprogress", "Finale"))
	quiet()
	set() // gone: finished
	expect(`Recorded Lanternfish S2E4: Finale`)
	set(grab("inprogress", "Next"))
	set(grab("error", "Next"))
	expect(`Recording failed: Lanternfish S2E4: Next`)
	set(grab("error", "Next"))
	quiet()
}

func TestTimeZone(t *testing.T) {
	a, _, _, do := setup(t)
	t.Cleanup(func() { applyZone("") })
	if code, b := do("POST", "/api/timezone", m{"zone": "America/Chicago"}); code != 200 || !strings.Contains(b, `"using":"America/Chicago"`) {
		t.Error(code, b)
	}
	if code, _ := do("POST", "/api/timezone", m{"zone": "Mars/Base"}); code != 400 {
		t.Error("an unknown zone was taken")
	}
	applyZone("")
	a.loadZone()
	if time.Local.String() != "America/Chicago" {
		t.Error("not kept:", time.Local)
	}
	do("POST", "/api/timezone", m{"zone": ""})
	if time.Local != startZone {
		t.Error("not put back")
	}
}

// Several titles go into a list in one go, each only once, and Plex is asked once.
func TestAddingMany(t *testing.T) {
	a, f, u, do := setup(t)
	send := func(path string, body m) (r struct{ ID, Added, Already int64 }) {
		t.Helper()
		code, b := do("POST", path, body)
		if json.Unmarshal([]byte(b), &r); code != 200 || r.ID == 0 {
			t.Fatalf("%s %v: %d %s", path, body, code, b)
		}
		return
	}
	holds := func(id int64, want string) {
		t.Helper()
		ls, _ := a.st.userLists(u.ID, "id=?", id)
		if cs, _, err := a.st.listCards(u.ID, ls[0], 100); keysOf(cs) != want || err != nil {
			t.Errorf("%s holds %s, want %s (%v)", ls[0].Name, keysOf(cs), want, err)
		}
	}
	puts := func() (n int, last string) {
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, l := range f.log {
			if strings.HasPrefix(l, "PUT ") && strings.Contains(l, "/items?") {
				n, last = n+1, l
			}
		}
		return
	}
	for _, plex := range []bool{false, true} {
		id := send("/api/lists/new", m{"name": "Evening", "kind": "fixed", "plex": plex, "keys": []string{"1", "3"}}).ID
		edit := fmt.Sprintf("/api/list/%d/edit", id)
		before, _ := puts()
		r := send(edit, m{"op": "add", "once": true, "keys": []string{"1", "2", "4", "4", "5", "3"}})
		if r.Added != 3 || r.Already != 3 {
			t.Errorf("plex=%v: added %d, already %d", plex, r.Added, r.Already)
		}
		holds(id, "1,3,2,4,5")
		if n, last := puts(); plex && (n != before+1 || !strings.Contains(last, url.QueryEscape("/library/metadata/2,4,5"))) {
			t.Errorf("Plex was asked %d times: %s", n-before, last)
		}
		// Nothing new: Plex isn't asked at all.
		before, _ = puts()
		if r := send(edit, m{"op": "add", "once": true, "keys": []string{"5", "2"}}); r.Added != 0 || r.Already != 2 {
			t.Errorf("plex=%v: added %d, already %d", plex, r.Added, r.Already)
		}
		if n, _ := puts(); n != before {
			t.Error("Plex was asked to add nothing")
		}
		// The old form still adds a title again to a playlist.
		if r := send(edit, m{"op": "add", "keys": []string{"1"}}); r.Added != 1 {
			t.Errorf("plex=%v: old form added %d", plex, r.Added)
		}
		holds(id, "1,3,2,4,5,1")

		col := send("/api/lists/new", m{"name": "Set", "kind": "collection", "plex": plex, "keys": []string{"1"}}).ID
		if r := send(fmt.Sprintf("/api/list/%d/edit", col), m{"op": "add", "once": true, "keys": []string{"3", "1", "4"}}); r.Added != 2 || r.Already != 1 {
			t.Errorf("plex=%v collection: added %d, already %d", plex, r.Added, r.Already)
		}
		holds(col, "1,3,4")
	}
	// A show counts as one title, there once all its episodes are.
	id := send("/api/lists/new", m{"name": "Shows", "kind": "fixed", "keys": []string{"2011"}}).ID
	edit := fmt.Sprintf("/api/list/%d/edit", id)
	if r := send(edit, m{"op": "add", "once": true, "keys": []string{"20", "30"}}); r.Added != 2 || r.Already != 0 {
		t.Errorf("shows: added %d, already %d", r.Added, r.Already)
	}
	holds(id, "2011,2012,2013,3011,3012")
	if r := send(edit, m{"op": "add", "once": true, "keys": []string{"20", "30", "1"}}); r.Added != 1 || r.Already != 2 {
		t.Errorf("shows again: added %d, already %d", r.Added, r.Already)
	}
}

func TestCheckup(t *testing.T) {
	a, f, owner, do := setup(t)
	now := time.Now().Unix()
	film := func(key, title string, year int, res string, subs bool, versions int) m {
		streams := []m{{"id": 1, "streamType": 2, "language": "English"}}
		if subs {
			streams = append(streams, m{"id": 2, "streamType": 3, "language": "English", "codec": "srt"})
		}
		var media []m
		for range versions {
			media = append(media, m{"videoResolution": res, "videoCodec": "h264", "Part": []m{{"id": 5, "key": "/library/parts/" + key + "/1/f.mkv", "Stream": streams}}})
		}
		return m{"ratingKey": key, "type": "movie", "guid": "plex://movie/" + key, "title": title, "year": year, "addedAt": now, "updatedAt": 5, "librarySectionID": "1", "Media": media}
	}
	f.mu.Lock()
	f.items = append(f.items,
		film("801", "Harbour Lights", 1994, "sd", true, 1), // the same as film 1
		film("802", "Low Tide", 2001, "480", true, 1),
		film("803", "Two Cuts", 2005, "1080", true, 2),
		m{"ratingKey": "90", "type": "show", "guid": "plex://show/90", "title": "Gap Year", "year": 2019, "updatedAt": 5, "addedAt": now, "librarySectionID": "2"})
	for _, se := range [][2]int{{0, 1}, {1, 1}, {1, 2}, {1, 5}, {2, 3}} {
		f.items = append(f.items, m{"ratingKey": fmt.Sprintf("9%d%d", se[0], se[1]), "type": "episode", "title": "Part", "index": se[1], "parentIndex": se[0], "grandparentRatingKey": "90", "grandparentTitle": "Gap Year",
			"updatedAt": 5, "addedAt": now, "librarySectionID": "2", "Media": []m{{"videoResolution": "720", "Part": []m{{"id": 6, "key": "/library/parts/6/1/f.mkv"}}}}})
	}
	f.mu.Unlock()
	if err := a.copier.copy(context.Background(), owner, false); err != nil {
		t.Fatal(err)
	}
	type res struct {
		Total, Unknown int
		Rows           []checkRow
	}
	get := func(q string) res {
		t.Helper()
		code, b := do("GET", "/api/checkup?"+q, nil)
		var r res
		if code != 200 || json.Unmarshal([]byte(b), &r) != nil {
			t.Fatalf("%s: %d %s", q, code, b)
		}
		return r
	}
	notes := func(r res) string {
		var s []string
		for _, x := range r.Rows {
			s = append(s, x.Title+": "+x.Note)
		}
		return strings.Join(s, "; ")
	}
	if r := get("kind=duplicates"); r.Total != 2 || notes(r) != "Harbour Lights: 2 copies; Two Cuts: 2 copies" || len(r.Rows[0].Copies) != 2 || r.Rows[0].Copies[1].Note != "SD" {
		t.Errorf("duplicates: %+v", r)
	}
	if r := get("kind=missing"); notes(r) != "Gap Year: Season 1: 3, 4 missing · Season 2: 1, 2 missing" || r.Rows[0].Key != "90" {
		t.Errorf("missing: %s", notes(r))
	}
	if r := get("kind=quality"); notes(r) != "Low Tide: 480p; Harbour Lights: SD" && notes(r) != "Harbour Lights: SD; Low Tide: 480p" {
		t.Errorf("quality: %s", notes(r))
	}
	r := get("kind=subtitles")
	if n := notes(r); !strings.Contains(n, "Night Orchard: No subtitles") || strings.Contains(n, "Low Tide") || strings.Contains(n, "Two Cuts") || !strings.Contains(n, "Gap Year: No subtitles on any episode") {
		t.Errorf("subtitles: %s", n)
	}
	if r := get("kind=subtitles&section=2"); strings.Contains(notes(r), "Night Orchard") {
		t.Errorf("one library: %s", notes(r))
	}
	if code, _ := do("GET", "/api/checkup?kind=nonsense", nil); code != 400 {
		t.Error("an unknown check:", code)
	}
	if code, _ := do("GET", "/api/checkup?kind=missing&section=99", nil); code != 400 {
		t.Error("an unknown library:", code)
	}
	tok, _ := a.st.newSession(8)
	req := httptest.NewRequest("GET", "/api/checkup?kind=duplicates", nil)
	req.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, req)
	if w.Code != 403 {
		t.Error("a guest could look:", w.Code)
	}
}

func TestFoldersSeasonsNetworksAndPhotoFilters(t *testing.T) {
	_, f, _, do := setup(t)
	type got struct {
		Folders []folder `json:"folders"`
		Items   []card   `json:"items"`
	}
	open := func(path string) got {
		t.Helper()
		code, b := do("GET", path, nil)
		var g got
		if code != 200 || json.Unmarshal([]byte(b), &g) != nil {
			t.Fatalf("%s: %d %s", path, code, b)
		}
		return g
	}
	// The top: one folder (the address that isn't a folder is left out) and a title from the copy.
	top := open("/api/folders?section=1")
	if len(top.Folders) != 1 || top.Folders[0].Title != "Favourites" || len(top.Items) != 1 || top.Items[0].Title != "Salt & Static" || top.Items[0].Year != 1991 {
		t.Fatalf("top: %+v", top)
	}
	in := open("/api/folders?section=1&key=" + url.QueryEscape(top.Folders[0].Key))
	if len(in.Folders) != 1 || in.Folders[0].Key != "/library/sections/1/folder?parent=901" || len(in.Items) != 3 {
		t.Fatalf("inside: %+v", in)
	}
	// Known titles carry what a poster needs; one Plex has but the copy doesn't is shown plainly.
	if in.Items[0].Key != "3" || in.Items[0].Duration == 0 || in.Items[2].Title != "Loose file" || in.Items[2].Duration != 0 {
		t.Errorf("inside items: %+v", in.Items)
	}
	if old := open("/api/folders?section=1&key=" + url.QueryEscape(in.Folders[0].Key)); len(old.Items) != 1 || old.Items[0].Title != "Night Orchard" {
		t.Errorf("old ones: %+v", old)
	}
	// Only this library's folders are passed on to Plex.
	f.mu.Lock()
	before := len(f.log)
	f.mu.Unlock()
	for _, k := range []string{"/library/sections/2/folder", "/library/metadata/1", "/library/sections/1/folder/../../metadata/1", "/library/sections/1/folder?parent=900&x=1",
		"/library/sections/1/folder?parent=../1", "http://evil.example/library/sections/1/folder", "//evil.example/library/sections/1/folder", "/library/sections/1/all"} {
		if code, b := do("GET", "/api/folders?section=1&key="+url.QueryEscape(k), nil); code != 400 {
			t.Errorf("%s: %d %s", k, code, b)
		}
	}
	for _, s := range []string{"99", "../1", "1/x"} {
		if code, _ := do("GET", "/api/folders?section="+url.QueryEscape(s), nil); code != 404 {
			t.Errorf("section %s: %d", s, code)
		}
	}
	f.mu.Lock()
	if len(f.log) != before {
		t.Errorf("Plex was asked: %v", f.log[before:])
	}
	f.mu.Unlock()

	// Seasons: Lanternfish has two (specials don't count), Second Shift one.
	titles := func(path string) string {
		t.Helper()
		code, b := do("GET", path, nil)
		var d struct{ Cards []card }
		json.Unmarshal([]byte(b), &d)
		var out []string
		for _, c := range d.Cards {
			out = append(out, c.Title)
		}
		if code != 200 {
			t.Errorf("%s: %d %s", path, code, b)
		}
		return strings.Join(out, ",")
	}
	rules := func(field, op, value string) string {
		b, _ := json.Marshal(rule{Match: "all", Rules: []rule{{Field: field, Op: op, Value: value}}})
		return url.QueryEscape(string(b))
	}
	for _, x := range [][4]string{
		{"show", "seasons", "is", "2"}, {"show", "seasons", "at least", "1"}, {"show", "network", "is", "hilltop tv"}, {"episode", "network", "is", "Channel Nine"}, {"episode", "seasons", "is", "1"},
	} {
		want := map[string]string{"seasons is 2": "Lanternfish", "seasons at least 1": "Lanternfish,Second Shift", "network is hilltop tv": "Second Shift",
			"network is Channel Nine": "Chapter 1,Chapter 2,Chapter 3", "seasons is 1": "Chapter 1,Chapter 2"}[x[1]+" "+x[2]+" "+x[3]]
		if g := titles("/api/items?section=2&type=" + x[0] + "&rules=" + rules(x[1], x[2], x[3])); g != want {
			t.Errorf("%v: %q, want %q", x, g, want)
		}
	}
	for path, want := range map[string]string{
		"/api/smart/values?field=network&section=2": `["Channel Nine","Hilltop TV"]`,
		"/api/smart/values?field=network&section=1": `[]`,
		"/api/smart/values?field=seasons&section=2": `["1","2"]`,
		"/api/smart/values?field=genre&section=2":   `["Comedy","Mystery"]`,
	} {
		if _, b := do("GET", path, nil); strings.TrimSpace(b) != want {
			t.Errorf("%s: %s, want %s", path, b, want)
		}
	}

	// Photos: all at once, newest first, by year, month and kind.
	for q, want := range map[string]string{
		"flat=1":                      "Waves,Dock,Snow",
		"flat=1&year=2024":            "Waves,Dock",
		"flat=1&year=2024&kind=photo": "Dock",
		"flat=1&month=1":              "Snow",
		"flat=1&kind=video":           "Waves",
		"":                            "Lake trip",
	} {
		code, b := do("GET", "/api/photos?section=8&"+q, nil)
		var ps []struct{ Title string }
		json.Unmarshal([]byte(b), &ps)
		var names []string
		for _, p := range ps {
			names = append(names, p.Title)
		}
		if code != 200 || strings.Join(names, ",") != want {
			t.Errorf("photos %s: %d %s", q, code, b)
		}
	}
	for _, q := range []string{"year=12", "month=13", "kind=sound"} {
		if code, _ := do("GET", "/api/photos?section=8&flat=1&"+q, nil); code != 400 {
			t.Errorf("photos %s: %d", q, code)
		}
	}
	// A video among them plays, though Frontarr keeps no copy of it.
	if code, b := do("POST", "/api/play/85", m{"session": "0123456789abcdef0123"}); code != 200 || !strings.Contains(b, "/stream/library/parts/85/1/file.mp4") || !strings.Contains(b, `"type":"clip"`) {
		t.Errorf("a video among photos: %d %s", code, b)
	}
	if g := open("/api/folders?section=8"); len(g.Folders) != 1 {
		t.Errorf("photo folders: %+v", g)
	}
}

// Bedtime hours: the owner sets them for a child, and Frontarr won't play
// for that child inside them, crossing midnight too.
func TestBedtime(t *testing.T) {
	a, _, _, do := setup(t)
	plexGave(a, 8, 9) // Plex shares everything with them
	tv := httptest.NewServer(fakePlexTV())
	defer tv.Close()
	oldTV, oldClock, oldZone := plexTV, bedClock, time.Local
	plexTV = tv.URL
	time.Local = time.UTC
	defer func() { plexTV, bedClock, time.Local = oldTV, oldClock, oldZone }()
	a.st.db.Exec(`INSERT INTO users(id,name,owner,account_token,server_token) VALUES(9,'Kid',0,'kidtok','server-token')`)
	as := func(id int64) func(method, path string, body any) (int, string) {
		tok, _ := a.st.newSession(id)
		h := a.handler()
		return func(method, path string, body any) (int, string) {
			b, _ := json.Marshal(body)
			r := httptest.NewRequest(method, path, bytes.NewReader(b))
			r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			return w.Code, w.Body.String()
		}
	}
	kid, guest := as(9), as(8)
	if c, _ := kid("POST", "/api/bedtime", m{"id": 9, "from": "20:00", "to": "07:00"}); c != 403 {
		t.Fatal("a child set their own bedtime:", c)
	}
	for _, in := range []m{{"id": 9, "from": "8pm", "to": "07:00"}, {"id": 9, "from": "20:00", "to": "20:00"}, {"id": 8, "from": "20:00", "to": "07:00"}, {"id": 7, "from": "20:00", "to": "07:00"}} {
		if c, b := do("POST", "/api/bedtime", in); c != 400 {
			t.Error("taken:", in, c, b)
		}
	}
	if c, b := do("POST", "/api/bedtime", m{"id": 9, "from": "20:00", "to": "07:00"}); c != 200 || !strings.Contains(b, `"9":{"from":"20:00","to":"07:00"}`) {
		t.Fatal(c, b)
	}
	// The same window for the owner, set behind Frontarr's back, still doesn't limit them.
	a.st.setKV("bedtimes", `{"9":{"from":"20:00","to":"07:00"},"7":{"from":"20:00","to":"07:00"}}`)
	s := "0123456789abcdef0123"
	at := func(hm string) {
		bedClock = func() time.Time { t, _ := time.Parse("2006-01-02 15:04", "2026-12-13 "+hm); return t }
	}
	for hm, asleep := range map[string]bool{"19:59": false, "20:00": true, "23:30": true, "00:00": true, "06:59": true, "07:00": false, "12:00": false} {
		at(hm)
		c, b := kid("POST", "/api/play/1", m{"session": s})
		if asleep != (c == 403) || asleep && !strings.Contains(b, "It's past bedtime. Ask a grown-up.") {
			t.Errorf("%s: %d %s", hm, c, b)
		}
		if c, _ := kid("POST", "/api/listen/7012", m{"session": s}); asleep != (c == 403) {
			t.Errorf("music at %s: %d", hm, c)
		}
		if c, _ := kid("GET", "/stream/library/parts/1/1/file.mp4", nil); asleep != (c == 403) {
			t.Errorf("stream at %s: %d", hm, c)
		}
		if c, b := do("POST", "/api/play/1", m{"session": s}); c != 200 {
			t.Errorf("the owner was stopped at %s: %d %s", hm, c, b)
		}
		if c, _ := guest("POST", "/api/play/1", m{"session": s}); c == 403 {
			t.Errorf("somebody else was stopped at %s", hm)
		}
	}
	at("19:55")
	if _, b := kid("POST", "/api/play/1", m{"session": s}); !strings.Contains(b, `"bedtimeIn":300`) {
		t.Error("no warning time:", b)
	}
	if _, b := kid("GET", "/api/me", nil); !strings.Contains(b, `"bedtime":{"from":"20:00","in":300,"to":"07:00"}`) {
		t.Error(b)
	}
	if _, b := do("GET", "/api/me", nil); !strings.Contains(b, `"bedtime":null`) {
		t.Error("the owner has a bedtime:", b)
	}
	// A window inside one day.
	a.st.setKV("bedtimes", `{"9":{"from":"13:00","to":"15:00"}}`)
	for hm, asleep := range map[string]bool{"12:59": false, "13:00": true, "14:59": true, "15:00": false, "23:00": false} {
		at(hm)
		if c, _ := kid("POST", "/api/play/1", m{"session": s}); asleep != (c == 403) {
			t.Errorf("day window %s: %d", hm, c)
		}
	}
	if c, _ := do("POST", "/api/bedtime", m{"id": 9}); c != 200 {
		t.Fatal(c)
	}
	at("14:00")
	if c, _ := kid("POST", "/api/play/1", m{"session": s}); c != 200 {
		t.Error("bedtime still on after it was turned off:", c)
	}
}

// "Still watching?" is kept per person on the server.
func TestStillWatchingPref(t *testing.T) {
	a, _, _, do := setup(t)
	if c, _ := do("POST", "/api/prefs", m{"stillWatching": 4, "autoplay": true}); c != 200 {
		t.Fatal(c)
	}
	if _, b := do("GET", "/api/me", nil); !strings.Contains(b, `"stillWatching":4`) {
		t.Error("not kept:", b)
	}
	do("POST", "/api/prefs", m{"stillWatching": "off"})
	if _, b := do("GET", "/api/me", nil); !strings.Contains(b, `"stillWatching":"off"`) {
		t.Error("off not kept:", b)
	}
	tok, _ := a.st.newSession(8)
	r := httptest.NewRequest("GET", "/api/me", nil)
	r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if strings.Contains(w.Body.String(), "stillWatching") {
		t.Error("another person got the setting:", w.Body.String())
	}
}

// meta behaves as Plex does when a title is edited, given new pictures or
// matched again.
func (f *fakePlex) meta(w http.ResponseWriter, r *http.Request, part []string) bool {
	p, q := r.URL.Path, r.URL.Query()
	logIt := func() { f.log = append(f.log, r.Method+" "+p+"?"+q.Encode()) }
	if r.Method == "PUT" && len(part) == 4 && part[1] == "sections" && part[3] == "all" {
		logIt()
		for _, it := range f.find([]string{q.Get("id")}) {
			var fields []m
			for k, v := range q {
				if name, ok := strings.CutSuffix(k, ".value"); ok {
					it[name] = v[0]
				}
				if name, ok := strings.CutSuffix(k, ".locked"); ok {
					fields = append(fields, m{"name": name, "locked": v[0] == "1"})
				}
			}
			it["Field"] = fields
		}
		return true
	}
	if len(part) != 4 || part[1] != "metadata" {
		return false
	}
	key := part[2]
	switch {
	case r.Method == "GET" && (part[3] == "posters" || part[3] == "arts"):
		send := []m{{"key": "https://metadata-static.plex.tv/a/b/" + key + ".jpg", "ratingKey": "https://metadata-static.plex.tv/a/b/" + key + ".jpg", "thumb": "https://metadata-static.plex.tv/a/b/" + key + ".jpg", "provider": "tv.plex.agents.movie", "selected": true},
			{"key": "/library/metadata/" + key + "/file?url=upload%3A%2F%2Fposters%2Fabc", "ratingKey": "upload://posters/abc", "thumb": "/library/metadata/" + key + "/file?url=upload%3A%2F%2Fposters%2Fabc", "selected": false},
			{"key": "https://evil.example/x.jpg", "ratingKey": "https://evil.example/x.jpg", "thumb": "https://evil.example/x.jpg", "provider": "com.plexapp.agents.fanarttv"}}
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"size": len(send), "Metadata": send}})
	case r.Method == "PUT" && (part[3] == "poster" || part[3] == "art"):
		logIt()
		for _, it := range f.find([]string{key}) {
			it[map[string]string{"poster": "thumb", "art": "art"}[part[3]]] = "/library/metadata/" + key + "/" + map[string]string{"poster": "thumb", "art": "art"}[part[3]] + "/777"
		}
	case r.Method == "PUT" && part[3] == "analyze":
		logIt()
	case r.Method == "POST" && (part[3] == "posters" || part[3] == "arts" || part[3] == "clearLogos"):
		b, _ := io.ReadAll(r.Body)
		f.log = append(f.log, fmt.Sprintf("POST %s %s %d", p, r.Header.Get("Content-Type"), len(b)))
	case r.Method == "GET" && part[3] == "matches":
		logIt()
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"SearchResult": []m{{"guid": "plex://movie/abc", "name": "Harbor Lights", "year": 1995, "score": 98, "thumb": "https://metadata-static.plex.tv/m/abc.jpg"},
			{"guid": "plex://movie/def", "name": "Harbour Lights II", "year": 1999, "score": 70, "thumb": "https://evil.example/y.jpg"}}}})
	case r.Method == "PUT" && (part[3] == "match" || part[3] == "unmatch"):
		logIt()
		if part[3] == "match" {
			for _, it := range f.find([]string{key}) {
				it["title"], it["guid"] = q.Get("name"), q.Get("guid")
			}
		}
	default:
		return false
	}
	return true
}

func TestMatchPlex(t *testing.T) {
	a, f, _, do := setup(t)
	defer func(d []time.Duration) { recopyAfter = d }(recopyAfter)
	recopyAfter = nil
	wrote := func(want string) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return slices.Contains(f.log, want)
	}
	code, b := do("GET", "/api/meta/1", nil)
	if code != 200 || !strings.Contains(b, `"id":"originalTitle"`) || !strings.Contains(b, `"value":"Harbour Lights"`) || !strings.Contains(b, `"canMatch":true`) {
		t.Fatal(code, b)
	}
	if _, b := do("GET", "/api/meta/2011", nil); strings.Contains(b, "tagline") || !strings.Contains(b, `"id":"summary"`) || !strings.Contains(b, `"canMatch":false`) {
		t.Error("episode:", b)
	}
	// Words: each change is locked; the page shows it at once.
	code, b = do("POST", "/api/meta/1", m{"values": m{"title": " Harbour Lights (Director's Cut) ", "summary": "New words & more", "year": "1995"}})
	if code != 200 || !wrote("PUT /library/sections/1/all?id=1&summary.locked=1&summary.value=New+words+%26+more&title.locked=1&title.value=Harbour+Lights+%28Director%27s+Cut%29&type=1&year.locked=1&year.value=1995") {
		t.Fatal(code, b, f.log)
	}
	if _, b := do("GET", "/api/title/1", nil); !strings.Contains(b, `"title":"Harbour Lights (Director's Cut)"`) || !strings.Contains(b, `"summary":"New words \u0026 more"`) || !strings.Contains(b, `"year":1995`) {
		t.Error("the copy wasn't updated:", b)
	}
	if _, b := do("GET", "/api/meta/1", nil); !strings.Contains(b, `{"id":"title","label":"Title","value":"Harbour Lights (Director's Cut)","locked":true}`) {
		t.Error("not locked:", b)
	}
	if code, _ := do("POST", "/api/meta/1", m{"unlock": "title"}); code != 200 || !wrote("PUT /library/sections/1/all?id=1&title.locked=0&type=1") {
		t.Error("unlock", code, f.log)
	}
	if code, _ := do("POST", "/api/meta/2012", m{"values": m{"title": "Pilot"}}); code != 200 || !wrote("PUT /library/sections/2/all?id=2012&title.locked=1&title.value=Pilot&type=4") {
		t.Error("episode", code, f.log)
	}
	for _, in := range []m{{"values": m{"title": " "}}, {"values": m{"year": "95"}}, {"values": m{"guid": "x"}}, {"values": m{"tagline": "x"}, "key": "2012"}, {}, {"unlock": "file"}} {
		k := "1"
		if in["key"] != nil {
			k = in["key"].(string)
		}
		if code, _ := do("POST", "/api/meta/"+k, in); code != 400 {
			t.Error(in, code)
		}
	}
	// Pictures: Plex's choices, shown through Frontarr, only from known sites.
	code, b = do("GET", "/api/meta/1/pictures?kind=poster", nil)
	var pics []picChoice
	json.Unmarshal([]byte(b), &pics)
	if code != 200 || len(pics) != 3 || !pics[0].Selected || pics[0].Src != "/img?k=choice&p="+url.QueryEscape("https://metadata-static.plex.tv/a/b/1.jpg") || pics[1].Provider != "Uploaded" ||
		pics[1].Src != "/img?k=choice&p="+url.QueryEscape("/library/metadata/1/file?url=upload%3A%2F%2Fposters%2Fabc") || pics[2].Src != "" {
		t.Fatal(code, b)
	}
	if code, _ := do("GET", pics[1].Src, nil); code != 200 {
		t.Error("choice picture", code)
	}
	if code, _ := do("GET", "/img?k=choice&p="+url.QueryEscape("https://evil.example/x.jpg"), nil); code != 404 {
		t.Error("any site's picture", code)
	}
	if code, _ := do("POST", "/api/meta/1/pictures?kind=poster", m{"url": "upload://posters/abc"}); code != 200 || !wrote("PUT /library/metadata/1/poster?url=upload%3A%2F%2Fposters%2Fabc") {
		t.Error("poster", code, f.log)
	}
	if _, b := do("GET", "/api/title/1", nil); !strings.Contains(b, `"thumb":"/library/metadata/1/thumb/777"`) {
		t.Error("the new poster isn't shown:", b)
	}
	if code, _ := do("POST", "/api/meta/1/pictures?kind=art", m{"url": "https://metadata-static.plex.tv/a/b/1.jpg"}); code != 200 || !wrote("PUT /library/metadata/1/art?url=https%3A%2F%2Fmetadata-static.plex.tv%2Fa%2Fb%2F1.jpg") {
		t.Error("background", code, f.log)
	}
	if code, _ := do("POST", "/api/meta/1/pictures?kind=poster", m{"url": "https://elsewhere.example/z.jpg"}); code != 400 {
		t.Error("a picture that wasn't offered", code)
	}
	// Uploads: pictures only, 15 MB at most.
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	tok, _ := a.st.newSession(7)
	hs := a.handler()
	upload := func(path, ctype string, body []byte) int {
		r := httptest.NewRequest("POST", path, bytes.NewReader(body))
		r.Header.Set("Content-Type", ctype)
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		w := httptest.NewRecorder()
		hs.ServeHTTP(w, r)
		return w.Code
	}
	if code := upload("/api/meta/1/upload?kind=poster", "image/png", buf.Bytes()); code != 200 || !wrote(fmt.Sprintf("POST /library/metadata/1/posters image/png %d", buf.Len())) {
		t.Error("upload", code, f.log)
	}
	if code := upload("/api/meta/1/upload?kind=art", "image/png", buf.Bytes()); code != 200 || !wrote(fmt.Sprintf("POST /library/metadata/1/arts image/png %d", buf.Len())) {
		t.Error("upload background", code, f.log)
	}
	if code := upload("/api/meta/1/upload?kind=poster", "text/html", []byte("<html>")); code != 415 {
		t.Error("not a picture type", code)
	}
	if code := upload("/api/meta/1/upload?kind=poster", "image/png", []byte("<html><script>")); code != 415 {
		t.Error("not a picture inside", code)
	}
	big := append(slices.Clone(buf.Bytes()), make([]byte, 15<<20)...)
	if code := upload("/api/meta/1/upload?kind=poster", "image/png", big); code != 413 {
		t.Error("too large", code)
	}
	// Fixing the match, with the library's agent.
	code, b = do("GET", "/api/meta/1/matches?title=Harbor+Lights&year=1995", nil)
	var res []matchResult
	json.Unmarshal([]byte(b), &res)
	if code != 200 || len(res) != 2 || res[0].GUID != "plex://movie/abc" || res[0].Score != 98 || res[0].Src == "" || res[1].Src != "" ||
		!wrote("GET /library/metadata/1/matches?agent=tv.plex.agents.movie&language=en-US&manual=1&title=Harbor+Lights&year=1995") {
		t.Fatal(code, b, f.log)
	}
	if code, _ := do("POST", "/api/meta/1/match", m{"guid": "plex://movie/abc", "name": "Harbor Lights", "year": 1995}); code != 200 || !wrote("PUT /library/metadata/1/match?guid=plex%3A%2F%2Fmovie%2Fabc&name=Harbor+Lights&year=1995") {
		t.Error("match", code, f.log)
	}
	if _, b := do("GET", "/api/title/1", nil); !strings.Contains(b, `"title":"Harbor Lights"`) {
		t.Error("the copy wasn't updated after matching:", b)
	}
	if code, _ := do("POST", "/api/meta/1/match", m{}); code != 400 {
		t.Error("match without a result", code)
	}
	if code, _ := do("POST", "/api/meta/1/unmatch", m{}); code != 200 || !wrote("PUT /library/metadata/1/unmatch?") {
		t.Error("unmatch", code, f.log)
	}
	if code, _ := do("GET", "/api/meta/2012/matches", nil); code != 400 {
		t.Error("an episode can't be matched", code)
	}
	if code, _ := do("GET", "/api/meta/s1_4", nil); code != 400 {
		t.Error("somebody else's server", code)
	}
	// Only the owner.
	a.st.db.Exec(`UPDATE users SET owner=0`)
	n := len(f.log)
	for _, x := range [][2]string{{"GET", "/api/meta/1"}, {"POST", "/api/meta/1"}, {"GET", "/api/meta/1/pictures"}, {"POST", "/api/meta/1/pictures"}, {"GET", "/api/meta/1/matches"}, {"POST", "/api/meta/1/match"}, {"POST", "/api/meta/1/unmatch"}} {
		if code, _ := do(x[0], x[1], m{"values": m{"title": "x"}, "url": "upload://posters/abc", "guid": "plex://movie/abc"}); code != 403 {
			t.Error(x, code)
		}
	}
	if code := upload("/api/meta/1/upload?kind=poster", "image/png", buf.Bytes()); code != 403 {
		t.Error("upload by somebody else", code)
	}
	if code, _ := do("GET", pics[1].Src, nil); code != 404 {
		t.Error("choice picture for somebody else", code)
	}
	if len(f.log) != n {
		t.Error("somebody else changed Plex:", f.log[n:])
	}
}

func TestSharedArrs(t *testing.T) {
	a, _, _, ask := setup(t)
	arrShare.forget()
	defer arrShare.forget()
	var mu sync.Mutex
	fakeArr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "new" {
			w.WriteHeader(401)
			return
		}
		json.NewEncoder(w).Encode(m{"version": "5"})
	}))
	defer fakeArr.Close()
	kept := []m{{"kind": "radarr", "name": "radarr", "url": "http://bt-radarr", "key": "rk", "slot": "RADARR"},
		{"kind": "radarr", "name": "rdarr2", "url": "http://other", "key": "x", "slot": "RADARR_2", "adult": true},
		{"kind": "mylar", "name": "mylar", "url": "http://bt-mylar", "key": "mk", "slot": "MYLAR"}}
	var posts []m
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/api/me":
			json.NewEncoder(w).Encode(m{"version": "9.9"})
		case "/api/arr/shared":
			if r.Method == "POST" {
				var in m
				json.NewDecoder(r.Body).Decode(&in)
				posts = append(posts, in)
				json.NewEncoder(w).Encode(m{"ok": true})
				return
			}
			json.NewEncoder(w).Encode(m{"apps": kept})
		}
	}))
	defer bt.Close()
	a.st.setKV("arrs", `{"sonarr":{"url":"http://own-sonarr","key":"sk"},"radarr":{"url":"http://own-radarr","key":"ok"}}`)
	if c, b := ask("POST", "/api/backtrackarr", m{"url": bt.URL, "key": "good"}); c != 200 {
		t.Fatal(c, b)
	}
	got := a.arrs()
	mu.Lock()
	if len(posts) != 1 || posts[0]["kind"] != "sonarr" || posts[0]["replace"] != nil {
		t.Fatalf("hand-over: %v", posts)
	}
	mu.Unlock()
	if got["sonarr"].URL != "http://own-sonarr" {
		t.Fatalf("the handed-over app isn't used: %+v", got)
	}
	// Every copy is kept, the adult one too, with BackTrackarr's name for it.
	if r2 := got["radarr-2"]; r2.URL != "http://other" || !r2.Adult || r2.Slot != "RADARR_2" || arrLabel("radarr-2", r2) != "Rdarr2" || got["mylar"].Key != "mk" {
		t.Fatalf("copies: %+v", got)
	}
	// Changing a copy here changes that same copy there.
	if c, b := ask("POST", "/api/arr/connect", m{"name": "radarr-2", "url": fakeArr.URL, "key": "new"}); c != 200 {
		t.Fatal(c, b)
	}
	mu.Lock()
	if last := posts[len(posts)-1]; last["kind"] != "radarr" || last["slot"] != "RADARR_2" || last["replace"] != true {
		t.Fatalf("sent %v", last)
	}
	posts = posts[:1]
	mu.Unlock()
	if c, _ := ask("POST", "/api/arr/connect", m{"name": "radarr-12", "url": fakeArr.URL, "key": "new"}); c != 400 {
		t.Fatal("an app name that can't be:", c)
	}
	mu.Lock()
	kept = kept[:1] // removed in BackTrackarr: it must not come back
	mu.Unlock()
	arrShare.forget()
	got = a.arrs()
	if got["radarr"].URL != "http://bt-radarr" || got["radarr"].Key != "rk" || len(got) != 1 || len(posts) != 1 {
		t.Fatalf("BackTrackarr's set wasn't used: %+v", got)
	}
	if !strings.Contains(a.st.kv("arrs"), "bt-radarr") {
		t.Fatal("no copy kept:", a.st.kv("arrs"))
	}
	// Disconnecting here removes it in BackTrackarr, by its place there.
	if c, b := ask("POST", "/api/arr/connect", m{"name": "radarr", "url": ""}); c != 200 || len(posts) != 2 || posts[1]["slot"] != "RADARR" || posts[1]["remove"] != true {
		t.Fatal("removing wasn't passed to BackTrackarr:", c, b, posts)
	}
}

func TestTellsBackTrackarr(t *testing.T) {
	_, _, _, ask := setup(t)
	got := make(chan m, 4)
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/me":
			json.NewEncoder(w).Encode(m{"version": "9.9"})
		case "/api/arr/shared":
			json.NewEncoder(w).Encode(m{"apps": []m{}})
		case "/api/frontarr/changed":
			var in m
			json.NewDecoder(r.Body).Decode(&in)
			got <- in
			json.NewEncoder(w).Encode(m{"ok": true})
		}
	}))
	defer bt.Close()
	if c, b := ask("POST", "/api/backtrackarr", m{"url": bt.URL, "key": "good"}); c != 200 {
		t.Fatal(c, b)
	}
	wait := func(what string) {
		select {
		case in := <-got:
			if in["what"] != what || in["key"] != "1" || in["user"] == "" {
				t.Fatalf("told %v, want %s", in, what)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("BackTrackarr wasn't told about", what)
		}
	}
	if c, b := ask("POST", "/api/watched/1", m{"watched": true}); c != 200 {
		t.Fatal(c, b)
	}
	wait("watched")
	if c, b := ask("POST", "/api/rate/1", m{"rating": 8}); c != 200 {
		t.Fatal(c, b)
	}
	wait("rating")
	if c, b := ask("POST", "/api/rate/1", m{"rating": -1}); c != 200 { // cleared
		t.Fatal(c, b)
	}
	wait("rating")
}

func TestBackTrackarrPages(t *testing.T) {
	_, _, _, ask := setup(t)
	var asked []string
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/me":
			json.NewEncoder(w).Encode(m{"version": "9.9"})
		case "/api/arr/shared":
			json.NewEncoder(w).Encode(m{"apps": []m{}})
		default:
			asked = append(asked, r.URL.RequestURI()+" "+r.Header.Get("X-View"))
			json.NewEncoder(w).Encode(m{"page": "history", "Blocks": []m{{"t": "h", "text": "History"}}})
		}
	}))
	defer bt.Close()
	if c, b := ask("GET", "/api/backtrackarr/page?path=/history", nil); c != 409 {
		t.Fatal("not connected yet:", c, b)
	}
	if c, b := ask("POST", "/api/backtrackarr", m{"url": bt.URL, "key": "good"}); c != 200 {
		t.Fatal(c, b)
	}
	if c, b := ask("GET", "/api/backtrackarr/page?path="+url.QueryEscape("/history?user=Dana"), nil); c != 200 || !strings.Contains(b, "History") {
		t.Fatal(c, b)
	}
	for _, p := range []string{"/settings", "/setup", "/api/me", "//evil.example/x", "http://evil.example/history", "/year/../settings", "/plays/1/delete"} {
		if c, _ := ask("GET", "/api/backtrackarr/page?path="+url.QueryEscape(p), nil); c != 404 {
			t.Errorf("%s: %d, want 404", p, c)
		}
	}
	// The Calendar can come as data; no other page can.
	ask("GET", "/api/backtrackarr/page?data=1&path=/calendar", nil)
	ask("GET", "/api/backtrackarr/page?data=1&path=/history", nil)
	if strings.Join(asked, "|") != "/history?user=Dana blocks|/calendar |/history blocks" {
		t.Fatalf("asked BackTrackarr for %v", asked)
	}
}

func TestDeviceName(t *testing.T) {
	for ua, want := range map[string]string{
		"Frontarr/1.0 CFNetwork/1500 Darwin/25.0":                                  "Mac",
		"Dalvik/2.1.0 (Linux; U; Android 16; Pixel 10)":                            "Android",
		"Mozilla/5.0 (Macintosh) AppleWebKit/605 Version/19.0 Safari/605.1.15":     "Safari",
		"Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537 Chrome/140.0 Safari/537.36": "Chrome",
		"": "Web",
	} {
		if got := deviceName(ua); got != want {
			t.Errorf("%q: %q, want %q", ua, got, want)
		}
	}
	var h = http.Header{}
	(&plexClient{device: "Mac"}).headers(h)
	if h.Get("X-Plex-Device-Name") != "Frontarr · Mac" {
		t.Fatal(h.Get("X-Plex-Device-Name"))
	}
}

func TestAutoDeleteThroughBackTrackarr(t *testing.T) {
	a, _, _, ask := setup(t)
	var sent m
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/me":
			json.NewEncoder(w).Encode(m{"version": "9.9", "names": []m{{"name": "dana", "display": "Mum"}, {"name": "Sam", "display": ""}}})
		case r.URL.Path == "/api/arr/shared":
			json.NewEncoder(w).Encode(m{"apps": []m{}})
		case r.URL.Path == "/api/frontarr/autodelete" && r.Method == "GET":
			if r.URL.Query().Get("kind") != "movie" || r.URL.Query().Get("tmdb") != "1" {
				http.Error(w, r.URL.RawQuery, 500)
				return
			}
			json.NewEncoder(w).Encode(m{"on": true, "people": []string{"Dana"}, "names": []m{{"name": "dana", "display": "Mum"}}, "rules": []m{{"instance": "radarr", "arr_id": 7, "enabled": false, "whole_series": true}}})
		case r.URL.Path == "/api/frontarr/autodelete/waiting":
			json.NewEncoder(w).Encode(m{"on": true, "files": []m{{"key": "arr|" + r.URL.Query().Get("instance") + "|" + r.URL.Query().Get("arr_id"), "item": "S01E01", "due": 5, "kept": false}}})
		case r.URL.Path == "/api/frontarr/autodelete/keep":
			sent = nil
			json.NewDecoder(r.Body).Decode(&sent)
			json.NewEncoder(w).Encode(m{"ok": true})
		case r.URL.Path == "/api/frontarr/autodelete":
			sent = nil
			json.NewDecoder(r.Body).Decode(&sent)
			if sent["users"] == nil {
				w.WriteHeader(400)
				json.NewEncoder(w).Encode(m{"error": "Choose who has to watch it first."})
				return
			}
			json.NewEncoder(w).Encode(m{"ok": true})
		}
	}))
	defer bt.Close()
	if c, b := ask("POST", "/api/backtrackarr", m{"url": bt.URL, "key": "good"}); c != 200 {
		t.Fatal(c, b)
	}
	if c, b := ask("GET", "/api/backtrackarr/autodelete?key=1", nil); c != 200 || !strings.Contains(b, `"radarr"`) || !strings.Contains(b, `"whole_series":true`) || !strings.Contains(b, `"display":"Mum"`) {
		t.Fatal(c, b)
	}
	if c, b := ask("POST", "/api/backtrackarr/autodelete", m{"instance": "radarr", "arr_id": 7, "enabled": true, "wait_minutes": 60}); c != 400 || !strings.Contains(b, "Choose who") {
		t.Fatal("BackTrackarr's own words come back:", c, b)
	}
	if c, b := ask("POST", "/api/backtrackarr/autodelete", m{"instance": "radarr", "arr_id": 7, "enabled": true, "users": []string{"Dana"}, "wait_minutes": 60}); c != 200 || sent["instance"] != "radarr" {
		t.Fatal(c, b, sent)
	}
	// An app that doesn't know "whole show" leaves it out, and it stays left out.
	if _, has := sent["whole_series"]; has {
		t.Fatal("whole_series was made up:", sent)
	}
	if _, has := sent["keep_last"]; has {
		t.Fatal("keep_last was made up:", sent)
	}
	if c, b := ask("POST", "/api/backtrackarr/autodelete", m{"instance": "sonarr", "arr_id": 7, "enabled": true, "users": []string{"Dana"}, "wait_minutes": 60, "keep_last": 0}); c != 200 || sent["keep_last"] != 0.0 {
		t.Fatal("keeping none isn't sent:", c, b, sent)
	}
	if c, _ := ask("POST", "/api/backtrackarr/autodelete", m{"instance": "sonarr", "arr_id": 7, "keep_last": -1}); c != 400 {
		t.Fatal("fewer than none was taken:", c)
	}
	// What is waiting to go, and keeping one of them.
	if c, b := ask("GET", "/api/backtrackarr/autodelete/waiting?instance=sonarr&arr_id=7", nil); c != 200 || !strings.Contains(b, `arr|sonarr|7`) {
		t.Fatal(c, b)
	}
	if c, _ := ask("GET", "/api/backtrackarr/autodelete/waiting?instance=sonarr", nil); c != 400 {
		t.Fatal("no title named:", c)
	}
	if c, b := ask("POST", "/api/backtrackarr/autodelete/keep", m{"instance": "sonarr", "arr_id": 7, "key": "arr|sonarr|7", "keep": true}); c != 200 || sent["key"] != "arr|sonarr|7" || sent["keep"] != true {
		t.Fatal(c, b, sent)
	}
	if c, _ := ask("POST", "/api/backtrackarr/autodelete/keep", m{"instance": "sonarr", "arr_id": 7}); c != 400 {
		t.Fatal("no file named:", c)
	}
	for _, on := range []bool{true, false} {
		if c, b := ask("POST", "/api/backtrackarr/autodelete", m{"instance": "sonarr", "arr_id": 7, "enabled": false, "users": []string{"Dana"}, "wait_minutes": 60, "whole_series": on}); c != 200 || sent["whole_series"] != on || sent["enabled"] != false {
			t.Fatal(c, b, sent)
		}
	}
	// The names people go by: shown, never sent.
	if c, b := ask("GET", "/api/me", nil); c != 200 || !strings.Contains(b, `"display":"Mum"`) || !strings.Contains(b, `"name":"Owner"`) {
		t.Fatal(c, b)
	}
	if a.shown("Dana") != "Mum" || a.shown("Sam") != "Sam" || a.shown("Someone") != "Someone" {
		t.Fatal(a.shown("Dana"), a.shown("Sam"), a.shown("Someone"))
	}
	if us := sent["users"].([]any); us[0] != "Dana" {
		t.Fatal("the real name is what's sent:", sent)
	}
	// BackTrackarr gone: real names, and nothing waits on it.
	if c, b := ask("POST", "/api/backtrackarr", m{"url": ""}); c != 200 {
		t.Fatal(c, b)
	}
	if a.shown("Dana") != "Dana" {
		t.Fatal(a.shown("Dana"))
	}
	if c, b := ask("GET", "/api/me", nil); c != 200 || strings.Contains(b, "Mum") {
		t.Fatal(c, b)
	}
}

func TestIndexVersionsScripts(t *testing.T) {
	page := string(versionedIndex(mustSub(t)))
	if !strings.Contains(page, `src="app.js?v=`) || !strings.Contains(page, `href="style.css?v=`) {
		t.Fatalf("index.html not versioned: %s", page)
	}
}

func mustSub(t *testing.T) fs.FS {
	static, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	return static
}
