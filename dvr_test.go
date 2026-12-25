package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// The stand-in Plex's DVR rules, as the real one gives them.
const ruleJSON = `{"MediaContainer":{"MediaSubscription":[{"key":"31","type":2,"title":"All Episodes","targetLibrarySectionID":2,"targetSectionLocationID":1,"locationPath":"/data/series","Directory":{"type":"show","title":"Lanternfish"},"Setting":[
{"id":"onlyNewAirings","label":"Airings","type":"int","value":"1","default":"0","enumValues":"0:New and Repeat Airings|1:New Airings Only"},
{"id":"lineupChannel","label":"Limit to channel","type":"text","value":"","default":"","enumValues":":Any|c-2:2.1 Two"},
{"id":"startOffsetMinutes","label":"Minutes before start","type":"int","value":"0","default":"0"},
{"id":"autoDeletionItemPolicyUnwatchedLibrary","label":"Keep","type":"int","value":"0","default":"0","enumValues":"0:All episodes|5:5 latest episodes"},
{"id":"oneShot","type":"bool","value":"false","hidden":true}]}]}}`

func TestDVRControl(t *testing.T) {
	a, f, _, do := setup(t)
	now := time.Now().Unix()
	f.mu.Lock()
	f.grabs = `{"MediaContainer":{"MediaGrabOperation":[
{"id":"aaaa0000bbbb1111","status":"scheduled","mediaSubscriptionID":31,"Metadata":{"type":"episode","guid":"plex://episode/fin","title":"Finale","grandparentTitle":"Lanternfish","Media":[{"beginsAt":` + itoa(now+3600) + `,"endsAt":` + itoa(now+7200) + `,"channelIdentifier":"c-2"}]}},
{"id":"cccc0000dddd2222","status":"scheduled","mediaSubscriptionID":32,"Metadata":{"type":"episode","title":"Other","grandparentTitle":"Second","Media":[{"beginsAt":` + itoa(now+3600) + `,"endsAt":` + itoa(now+5400) + `,"channelIdentifier":"c-11"}]}},
{"id":"eeee0000ffff3333","status":"error","mediaSubscriptionID":33,"Metadata":{"type":"episode","title":"Broken","grandparentTitle":"Third","Media":[{"beginsAt":` + itoa(now-3600) + `,"endsAt":` + itoa(now-1800) + `,"channelIdentifier":"c-11"}]}}]}}`
	tuners := "1"
	f.extra = func(w http.ResponseWriter, r *http.Request) bool {
		p := r.URL.Path
		switch {
		case p == "/livetv/dvrs":
			io.WriteString(w, `{"MediaContainer":{"Dvr":[{"key":"2","epgIdentifier":"tv.epg:2","Device":[{"tuners":"`+tuners+`"}]}]}}`)
		case p == "/media/subscriptions/31" && r.Method == "GET":
			io.WriteString(w, ruleJSON)
		case p == "/media/subscriptions/31" && r.Method == "PUT", p == "/media/subscriptions/31/move", strings.HasPrefix(p, "/media/grabbers/operations/") && r.Method == "DELETE":
			f.log = append(f.log, r.Method+" "+p+"?"+r.URL.RawQuery)
			io.WriteString(w, `{}`)
		case p == "/tv.epg:2/hubs/search":
			io.WriteString(w, `{"MediaContainer":{"Hub":[{"Metadata":[{"type":"show","guid":"plex://show/lantern","title":"Lanternfish","subscriptionID":"31"},{"type":"person","guid":"plex://person/x","title":"Someone"}]}]}}`)
		case p == "/tv.epg:2/metadata/plex:%2F%2Fshow%2Flantern/grandchildren", r.URL.RawPath == "/tv.epg:2/metadata/plex%3A%2F%2Fshow%2Flantern/grandchildren":
			io.WriteString(w, `{"MediaContainer":{"Metadata":[{"type":"episode","guid":"plex://episode/fin","title":"Finale","grandparentTitle":"Lanternfish","Media":[{"beginsAt":`+itoa(now+3600)+`,"endsAt":`+itoa(now+7200)+`,"channelIdentifier":"c-2"},{"beginsAt":`+itoa(now+90000)+`,"endsAt":`+itoa(now+93600)+`,"channelIdentifier":"c-11"}]},{"type":"episode","guid":"plex://episode/old","title":"Old","Media":[{"beginsAt":`+itoa(now-9000)+`,"endsAt":`+itoa(now-7200)+`,"channelIdentifier":"c-2"}]}]}}`)
		default:
			return false
		}
		return true
	}
	f.mu.Unlock()
	want := func(method, path string, body any, parts ...string) string {
		t.Helper()
		code, b := do(method, path, body)
		for _, p := range parts {
			if code != 200 || !strings.Contains(b, p) {
				t.Errorf("%s %s: %d, no %s in %.600s", method, path, code, p, b)
			}
		}
		return b
	}
	sent := func() string {
		f.mu.Lock()
		defer f.mu.Unlock()
		return strings.Join(f.log, "\n")
	}

	// The schedule: one tuner, two at once is a clash; the failed one apart.
	b := want("GET", "/api/recordings", nil, `"tuners":1`, `"op":"aaaa0000bbbb1111"`, `"clash":true`, `"failed":[{`, "Broken", `"canRecord":true`, `"order":1`)
	if strings.Count(b, `"clash":true`) != 2 {
		t.Errorf("both clashing recordings should be marked: %s", b)
	}
	tuners = "4"
	if b := want("GET", "/api/recordings", nil, `"tuners":4`); strings.Contains(b, `"clash":true`) {
		t.Error("a clash with tuners to spare")
	}

	// Choices for a rule in plain words; hidden ones aren't shown.
	b = want("GET", "/api/dvr/options?sub=31", nil, `"label":"Which episodes"`, `["1","New only"]`, `"label":"Channel"`, `["","Any channel"]`, `"label":"How many to keep"`, `"libraries":[{"id":2,"title":"Series","folders":[{"id":1,"path":"/data/series"}]}]`, `"title":"Lanternfish"`)
	if strings.Contains(b, "oneShot") || strings.Contains(b, `"title":"Films"`) {
		t.Errorf("shows a hidden setting or a film library: %s", b)
	}
	want("GET", "/api/dvr/options?guid=plex://episode/abc", nil, `"series":true`, `"series":false`)

	// Changing a rule keeps what wasn't chosen and checks what was.
	want("POST", "/api/dvr/rule", m{"sub": "31", "prefs": m{"onlyNewAirings": "0", "lineupChannel": "c-2", "startOffsetMinutes": "3"}, "library": 2, "folder": 1}, `"ok":true`)
	s := sent()
	for _, x := range []string{"PUT /media/subscriptions/31?", "prefs%5BonlyNewAirings%5D=0", "prefs%5BlineupChannel%5D=c-2", "prefs%5BstartOffsetMinutes%5D=3", "prefs%5BoneShot%5D=false", "prefs%5BautoDeletionItemPolicyUnwatchedLibrary%5D=0", "targetLibrarySectionID=2", "targetSectionLocationID=1"} {
		if !strings.Contains(s, x) {
			t.Errorf("Plex wasn't sent %s:\n%s", x, s)
		}
	}
	for _, bad := range []m{
		{"sub": "31", "prefs": m{"onlyNewAirings": "7"}},
		{"sub": "31", "prefs": m{"oneShot": "true"}},
		{"sub": "31", "prefs": m{"madeUp": "1"}},
		{"sub": "31", "prefs": m{"startOffsetMinutes": "lots"}},
		{"sub": "31", "library": 1},
		{"sub": "31", "library": 2, "folder": 99},
		{"sub": "../31"},
	} {
		if code, b := do("POST", "/api/dvr/rule", bad); code != 400 {
			t.Errorf("accepted %v: %d %s", bad, code, b)
		}
	}

	// Recording with choices.
	want("POST", "/api/record", m{"guid": "plex://episode/abc", "series": false, "prefs": m{"startOffsetMinutes": "5"}, "library": 2}, `"ok":true`)
	if s := sent(); !strings.Contains(s, "prefs%5BstartOffsetMinutes%5D=5") || !strings.Contains(s, "targetLibrarySectionID=2&targetSectionLocationID=1") {
		t.Errorf("the choices weren't sent:\n%s", s)
	}

	// Priority and skipping one.
	want("POST", "/api/dvr/move", m{"sub": "31", "after": "32"}, `"ok":true`)
	want("POST", "/api/dvr/move", m{"sub": "31"}, `"ok":true`)
	want("POST", "/api/dvr/skip", m{"op": "aaaa0000bbbb1111"}, `"ok":true`)
	s = sent()
	for _, x := range []string{"PUT /media/subscriptions/31/move?after=32", "PUT /media/subscriptions/31/move?\n", "DELETE /media/grabbers/operations/aaaa0000bbbb1111"} {
		if !strings.Contains(s+"\n", x) {
			t.Errorf("Plex wasn't sent %q:\n%s", x, s)
		}
	}
	for _, x := range []struct {
		path string
		body m
	}{{"/api/dvr/skip", m{"op": "../x"}}, {"/api/dvr/move", m{"sub": "31", "after": "31"}}, {"/api/dvr/move", m{"sub": "x"}}} {
		if code, _ := do("POST", x.path, x.body); code != 400 {
			t.Errorf("%s accepted %v", x.path, x.body)
		}
	}

	// Search finds the show and its coming showings, marked when planned.
	b = want("GET", "/api/guide/search?q=lantern", nil, `"title":"Lanternfish"`, `"sub":"31"`, `"number":"2.1"`, `"number":"11.1"`, `"op":"aaaa0000bbbb1111"`)
	if strings.Contains(b, "Someone") || strings.Contains(b, `"title":"Old"`) {
		t.Errorf("search shows a person or a past showing: %s", b)
	}
	want("GET", "/api/dvr/showings?guid=plex://episode/fin&show=plex://show/lantern", nil, `"number":"11.1"`)

	// Favourite and hidden channels are each person's own.
	want("POST", "/api/guide/channel", m{"id": "c-2", "fav": true}, `"fav":["c-2"],"hidden":[]`)
	want("POST", "/api/guide/channel", m{"id": "c-11", "hidden": true}, `"hidden":["c-11"]`)
	want("GET", "/api/guide", nil, `"id":"c-2","dvr":"2","number":"2.1","name":"Two","logo":"https://provider-static.plex.tv/epg/two.png","fav":true`, `"name":"Eleven","logo":"","hidden":true`)
	want("POST", "/api/guide/channel", m{"id": "c-2", "fav": false}, `"fav":[]`)
	if code, _ := do("POST", "/api/guide/channel", m{"id": "../x", "fav": true}); code != 400 {
		t.Error("accepted a bad channel")
	}
	// One channel's list, longer than the grid's window.
	b = want("GET", "/api/guide?channel=c-2&hours=24", nil, `"until":`, "Late Garden")
	if strings.Contains(b, "Old Bridges") {
		t.Error("one channel's list shows another channel")
	}

	// Others may record only when the owner says so, through the owner's Plex.
	tok, _ := a.st.newSession(8)
	hs := a.handler()
	guest := func(method, path string, body any) (int, string) {
		bb, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(bb))
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		w := httptest.NewRecorder()
		hs.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if code, _ := guest("POST", "/api/dvr/skip", m{"op": "aaaa0000bbbb1111"}); code != 403 {
		t.Errorf("a guest skipped a recording: %d", code)
	}
	if code, _ := guest("POST", "/api/record", m{"guid": "plex://episode/abc"}); code != 403 {
		t.Errorf("a guest recorded: %d", code)
	}
	if code, _ := guest("POST", "/api/dvr/people", m{"id": 8, "may": true}); code != 403 {
		t.Error("a guest let themself in")
	}
	want("GET", "/api/dvr/people", nil, `{"id":8,"may":false,"name":"Guest"}`)
	want("POST", "/api/dvr/people", m{"id": 8, "may": true}, `"ok":true`)
	want("GET", "/api/dvr/people", nil, `{"id":8,"may":true,"name":"Guest"}`)
	if code, b := guest("POST", "/api/dvr/skip", m{"op": "cccc0000dddd2222"}); code != 200 {
		t.Errorf("an allowed guest couldn't skip: %d %s", code, b)
	}
	if code, b := guest("GET", "/api/guide", nil); code != 200 || !strings.Contains(b, `"owner":true`) {
		t.Errorf("an allowed guest isn't offered recording: %d %.200s", code, b)
	}
	if code, _ := do("POST", "/api/dvr/people", m{"id": 7, "may": true}); code != 400 {
		t.Error("the owner was added to the others")
	}
}

func TestClashes(t *testing.T) {
	at := func(b, e int64) airing { return airing{Begins: b, Ends: e} }
	got := clashes([]airing{at(0, 10), at(5, 15), at(10, 20), at(30, 40)}, 1)
	if got[0] != true || got[1] != true || got[2] != true || got[3] != false {
		t.Errorf("one tuner: %v", got)
	}
	// Two tuners: 0-10 and 10-20 never meet, so only two at once.
	if got := clashes([]airing{at(0, 10), at(5, 15), at(10, 20)}, 2); got[0] || got[1] || got[2] {
		t.Errorf("two tuners: %v", got)
	}
	if got := clashes([]airing{at(0, 10), at(0, 10), at(0, 10)}, 2); !got[0] || !got[2] {
		t.Errorf("three at once on two: %v", got)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestOneShowing(t *testing.T) {
	// As Plex writes them: escaped once more inside the parameters.
	q, _ := url.ParseQuery("params%5BairingChannels%5D=a-1%253D7%25252E1%252520One%2Cb-2%253D9%25252E1%252520Nine&params%5BairingTimes%5D=100%2C200")
	if err := oneShowing(q, 200, "b-2"); err != nil {
		t.Fatal(err)
	}
	if q.Get("params[airingTimes]") != "200" || !strings.HasPrefix(q.Get("params[airingChannels]"), "b-2%3D") {
		t.Errorf("not narrowed: %v", q)
	}
	q, _ = url.ParseQuery("params%5BairingChannels%5D=a-1%253D7%25252E1&params%5BairingTimes%5D=100")
	if oneShowing(q, 300, "a-1") == nil || oneShowing(q, 100, "c-3") == nil {
		t.Error("accepted a showing Plex doesn't offer")
	}
}
