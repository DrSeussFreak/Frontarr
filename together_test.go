package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// someKey is a film both test people can see.
func someKey(t *testing.T, a *app) string {
	t.Helper()
	var k string
	if err := a.st.db.QueryRow(`SELECT key FROM items WHERE type='movie' ORDER BY key LIMIT 1`).Scan(&k); err != nil {
		t.Fatal(err)
	}
	return k
}

func tgDevices(t *testing.T) (*app, func(user int64, name string) func(method, path string, body any) (int, string)) {
	a, _, _, _ := setup(t)
	old := tgWait
	tgWait = 300 * time.Millisecond
	t.Cleanup(func() { tgWait = old })
	hs := a.handler()
	return a, func(user int64, name string) func(method, path string, body any) (int, string) {
		tok, _ := a.st.newSession(user)
		return func(method, path string, body any) (int, string) {
			b, _ := json.Marshal(body)
			r := httptest.NewRequest(method, path, bytes.NewReader(b))
			r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
			r.Header.Set("X-Frontarr-Device", name)
			w := httptest.NewRecorder()
			hs.ServeHTTP(w, r)
			return w.Code, w.Body.String()
		}
	}
}

// One device tells another of the same person what to do; nobody else's
// device can be told, and a command arrives once.
func TestRemoteControl(t *testing.T) {
	a, device := tgDevices(t)
	key := someKey(t, a)
	tv, phone, guest := device(7, "Living room"), device(7, "Phone"), device(8, "Guest phone")

	var first struct {
		Device string
		Cmds   []tgCmd
		After  int64
	}
	_, b := tv("GET", "/api/remote/wait?after=0", nil)
	json.Unmarshal([]byte(b), &first)
	if first.Device == "" || len(first.Cmds) != 0 {
		t.Fatal("first wait:", b)
	}
	tv("POST", "/api/progress", m{"key": key, "session": "11111111-2222-3333-4444-555555555555", "state": "playing", "time": 60000, "duration": 6000000})

	var list struct {
		Devices []remoteDevice
	}
	_, b = phone("GET", "/api/remote", nil)
	json.Unmarshal([]byte(b), &list)
	if len(list.Devices) != 2 || list.Devices[0].Name != "Living room" || list.Devices[0].Playing == nil || list.Devices[0].Playing.Title == "" || !list.Devices[0].Listening || list.Devices[0].Me || !list.Devices[1].Me {
		t.Fatal("the phone's list:", b)
	}
	if _, b := guest("GET", "/api/remote", nil); strings.Contains(b, "Living room") {
		t.Error("a guest sees the owner's devices:", b)
	}
	if code, _ := guest("POST", "/api/remote/"+first.Device, m{"do": "pause"}); code != 404 {
		t.Error("a guest told the owner's device what to do:", code)
	}
	if code, _ := phone("POST", "/api/remote/"+first.Device, m{"do": "format"}); code != 400 {
		t.Error("took a made-up command:", code)
	}

	// A command sent while the TV is waiting arrives at once.
	var wg sync.WaitGroup
	wg.Add(1)
	var got string
	go func() { defer wg.Done(); _, got = tv("GET", "/api/remote/wait?after=0", nil) }()
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	if code, b := phone("POST", "/api/remote/"+first.Device, m{"do": "seek", "pos": 90000}); code != 200 {
		t.Fatal(code, b)
	}
	wg.Wait()
	if !strings.Contains(got, `"do":"seek"`) || !strings.Contains(got, `"pos":90000`) || time.Since(start) > 250*time.Millisecond {
		t.Fatal("the TV got:", got, time.Since(start))
	}
	if _, b := tv("GET", "/api/remote/wait?after=1", nil); strings.Contains(b, "seek") {
		t.Error("the command came twice:", b)
	}
	phone("POST", "/api/remote/"+first.Device, m{"do": "open", "key": key, "pos": 5000})
	if _, b := tv("GET", "/api/remote/wait?after=1", nil); !strings.Contains(b, `"do":"open"`) || !strings.Contains(b, `"key":"`+key+`"`) {
		t.Error("open:", b)
	}

	// Opened again: what was sent before is dropped, what comes next isn't.
	phone("POST", "/api/remote/"+first.Device, m{"do": "pause"})
	_, b = tv("GET", "/api/remote/wait?after=new", nil)
	var again struct {
		Cmds  []tgCmd
		After int64
	}
	json.Unmarshal([]byte(b), &again)
	if len(again.Cmds) != 0 || again.After != 3 {
		t.Error("opened again:", b)
	}
	phone("POST", "/api/remote/"+first.Device, m{"do": "stop"})
	if _, b = tv("GET", "/api/remote/wait?after=3", nil); !strings.Contains(b, `"do":"stop"`) || strings.Contains(b, "pause") {
		t.Error("after opening again:", b)
	}

	// Stopped: nothing is playing there any more.
	tv("POST", "/api/progress", m{"key": key, "session": "11111111-2222-3333-4444-555555555555", "state": "stopped", "time": 61000, "duration": 6000000})
	if _, b := phone("GET", "/api/remote", nil); !strings.Contains(b, `"playing":null`) {
		t.Error("still playing after stop:", b)
	}

	// A device that stopped asking can't be told anything.
	h := a.hub()
	h.mu.Lock()
	h.devices[first.Device].Seen = time.Now().Add(-2 * time.Minute)
	h.mu.Unlock()
	if code, b := phone("POST", "/api/remote/"+first.Device, m{"do": "pause"}); code != 409 || !strings.Contains(b, "Living room") {
		t.Error("told a device that isn't listening:", code, b)
	}
}

// Two people in a room: what one does reaches the other at once, and each
// knows whether a change was their own.
func TestWatchTogether(t *testing.T) {
	a, device := tgDevices(t)
	plexGave(a, 8) // Plex shares everything with the guest
	key := someKey(t, a)
	host, guest := device(7, "Mac"), device(8, "Pixel")

	if code, _ := host("POST", "/api/together", m{"key": "nope"}); code != 400 {
		t.Error("a room with nothing to watch:", code)
	}
	var room roomView
	code, b := host("POST", "/api/together", m{"key": key, "pos": 30000, "state": "paused"})
	json.Unmarshal([]byte(b), &room)
	if code != 200 || len(room.ID) != 6 || room.Title == "" || room.State != "paused" || room.Pos != 30000 || len(room.Members) != 1 || !strings.HasSuffix(room.Link, "/#/together/"+room.ID) {
		t.Fatal("new room:", code, b)
	}
	if code, _ := guest("GET", "/api/together/ZZZZZZ", nil); code != 404 {
		t.Error("joined a room that doesn't exist:", code)
	}

	// The guest joins with the code typed in small letters.
	var seen roomView
	code, b = guest("GET", "/api/together/"+strings.ToLower(room.ID), nil)
	json.Unmarshal([]byte(b), &seen)
	me := 0
	for _, mb := range seen.Members {
		if mb.Me && mb.Name == "Guest" && mb.Device == "Pixel" {
			me++
		}
	}
	if code != 200 || len(seen.Members) != 2 || me != 1 || seen.ByMe || seen.Key != key {
		t.Fatal("guest joined:", code, b)
	}

	// The guest waits; the host presses play; the guest hears at once.
	var wg sync.WaitGroup
	wg.Add(1)
	var got roomView
	go func() {
		defer wg.Done()
		_, b := guest("GET", "/api/together/"+room.ID+"?v="+jsonInt(seen.V), nil)
		json.Unmarshal([]byte(b), &got)
	}()
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	var mine roomView
	_, b = host("POST", "/api/together/"+room.ID, m{"state": "playing", "pos": 31000, "what": "played"})
	json.Unmarshal([]byte(b), &mine)
	wg.Wait()
	if got.State != "playing" || got.Pos != 31000 || got.ByMe || got.By != "Owner" || got.What != "played" || time.Since(start) > 250*time.Millisecond {
		t.Fatalf("the guest heard: %+v after %v", got, time.Since(start))
	}
	if !mine.ByMe || mine.V != got.V {
		t.Errorf("the host's own change: %+v", mine)
	}
	if got.Now < got.At || got.Now-got.At > 2000 {
		t.Error("the clock in the answer:", got.Now, got.At)
	}

	// Nothing new: the answer comes when the wait ends, unchanged.
	_, b = guest("GET", "/api/together/"+room.ID+"?v="+jsonInt(got.V), nil)
	var same roomView
	json.Unmarshal([]byte(b), &same)
	if same.V != got.V {
		t.Error("changed by itself:", b)
	}

	// The guest leaves; the room says so.
	guest("DELETE", "/api/together/"+room.ID, nil)
	_, b = host("GET", "/api/together/"+room.ID, nil)
	json.Unmarshal([]byte(b), &same)
	if len(same.Members) != 1 {
		t.Error("after leaving:", b)
	}

	// Leaving while a question is held open doesn't bring them back.
	guest("GET", "/api/together/"+room.ID, nil)
	h := a.hub()
	h.mu.Lock()
	v := h.rooms[room.ID].V
	h.mu.Unlock()
	wg.Add(1)
	go func() {
		defer wg.Done()
		if code, b := guest("GET", "/api/together/"+room.ID+"?v="+jsonInt(v), nil); code != 409 {
			t.Error("the held question after leaving:", code, b)
		}
	}()
	time.Sleep(50 * time.Millisecond)
	guest("DELETE", "/api/together/"+room.ID, nil)
	wg.Wait()
	h.mu.Lock()
	n := len(h.rooms[room.ID].Members)
	h.mu.Unlock()
	if n != 1 {
		t.Error("back in the room after leaving:", n)
	}

	// Someone not heard from is dropped; an empty room closes after a while.
	h.mu.Lock()
	for _, mb := range h.rooms[room.ID].Members {
		mb.Seen = time.Now().Add(-2 * time.Minute)
	}
	h.sweep()
	h.rooms[room.ID].EmptyAt = time.Now().Add(-time.Hour)
	h.sweep()
	left := len(h.rooms)
	h.mu.Unlock()
	if left != 0 {
		t.Error("the empty room stayed")
	}
}

func jsonInt(n int64) string { b, _ := json.Marshal(n); return string(b) }

// A link to a title uses the address other people reach this server at.
func TestShareLink(t *testing.T) {
	a, device := tgDevices(t)
	key := someKey(t, a)
	do := device(7, "Mac")
	if code, _ := do("GET", "/api/share/999999999", nil); code != 404 {
		t.Error("a link to nothing:", code)
	}
	_, b := do("GET", "/api/share/"+key+"?t=75", nil)
	if !strings.Contains(b, `/#/title/`+key+`/at/75"`) || !strings.Contains(b, `"title":"`) {
		t.Error("link:", b)
	}
	a.st.setKV("self_home", "http://frontarr.lan:8788")
	if _, b := do("GET", "/api/share/"+key, nil); !strings.Contains(b, `"url":"http://frontarr.lan:8788/#/title/`+key+`"`) || strings.Contains(b, "note") {
		t.Error("home address:", b)
	}
	a.st.setKV("self_away", "https://tv.example.org/")
	if _, b := do("GET", "/api/share/"+key, nil); !strings.Contains(b, `"url":"https://tv.example.org/#/title/`+key+`"`) {
		t.Error("away address:", b)
	}
}

// Discord status goes to BackTrackarr only for people who turned it on,
// only when something changes, and comes down when they stop.
func TestDiscordStatus(t *testing.T) {
	a, device := tgDevices(t)
	key := someKey(t, a)
	owner, guest := device(7, "Mac"), device(8, "Pixel")
	var mu sync.Mutex
	var sent []map[string]any
	old := statusSender
	statusSender = func(_ *app, body map[string]any) error { mu.Lock(); sent = append(sent, body); mu.Unlock(); return nil }
	t.Cleanup(func() { statusSender = old })
	count := func() int {
		time.Sleep(60 * time.Millisecond) // sending is on its own
		mu.Lock()
		defer mu.Unlock()
		return len(sent)
	}
	last := func() map[string]any { mu.Lock(); defer mu.Unlock(); return sent[len(sent)-1] }
	play := func(do func(string, string, any) (int, string), state string, at int) {
		do("POST", "/api/progress", m{"key": key, "session": "11111111-2222-3333-4444-555555555555", "state": state, "time": at, "duration": 6000000})
	}

	if code, _ := guest("POST", "/api/status", m{"channel": "ab12cd34"}); code != 403 {
		t.Error("a guest chose the channel:", code)
	}
	if code, _ := owner("POST", "/api/status", m{"channel": "ab12cd34", "channelName": "#tv"}); code != 409 {
		t.Error("chose a channel without BackTrackarr:", code)
	}
	a.st.setKV("backtrackarr", `{"url":"http://127.0.0.1:1","key":"k"}`)
	if code, b := owner("POST", "/api/status", m{"channel": "ab12cd34", "channelName": "#tv"}); code != 200 || !strings.Contains(b, `"channelName":"#tv"`) || !strings.Contains(b, `"on":false`) {
		t.Fatal(code, b)
	}
	play(owner, "playing", 1000)
	if n := count(); n != 0 {
		t.Fatal("sent for someone who never turned it on:", n)
	}
	owner("POST", "/api/status", m{"on": true})
	play(owner, "playing", 2000)
	if n := count(); n != 1 || last()["state"] != "playing" || last()["person"] != "Owner" || last()["title"] == "" || last()["channel"] != "ab12cd34" || last()["kind"] != "movie" {
		t.Fatal("playing:", n, sent)
	}
	play(owner, "playing", 12000)
	if n := count(); n != 1 {
		t.Error("sent again with nothing changed:", n)
	}
	play(guest, "playing", 1000)
	if n := count(); n != 1 {
		t.Error("the guest's watching went out:", n)
	}
	play(owner, "paused", 13000)
	if n := count(); n != 2 || last()["state"] != "paused" {
		t.Error("paused:", n)
	}
	play(owner, "stopped", 14000)
	if n := count(); n != 3 || last()["state"] != "stopped" {
		t.Error("stopped:", n)
	}
	// Turned off while playing: it comes down.
	play(owner, "playing", 15000)
	owner("POST", "/api/status", m{"on": false})
	if n := count(); n != 5 || last()["state"] != "stopped" {
		t.Error("turned off:", n, sent)
	}
	play(owner, "playing", 16000)
	if n := count(); n != 5 {
		t.Error("sent after being turned off:", n)
	}
}

// TestTogetherDemo serves the app to two browsers at once, with a film that
// really plays, to try watching together and the remote by hand:
//
//	FRONTARR_TG_DEMO=127.0.0.1:8801 FRONTARR_TG_VIDEO=/path/film.mp4 go test -run TestTogetherDemo -timeout 0
//
// Open http://127.0.0.1:8801 in one tab and http://localhost:8801 in another:
// browsers keep the two apart, so each is its own device. FRONTARR_TG_SECOND=8
// signs the second one in as the guest instead of the owner.
func TestTogetherDemo(t *testing.T) {
	addr := os.Getenv("FRONTARR_TG_DEMO")
	if addr == "" {
		t.Skip("only on request")
	}
	a, _, _, _ := setup(t)
	plexGave(a, 8, 9) // Plex shares everything with them
	film := os.Getenv("FRONTARR_TG_VIDEO")
	second := int64(7)
	if os.Getenv("FRONTARR_TG_SECOND") == "8" {
		second = 8
	}
	if bt := os.Getenv("FRONTARR_TG_BT"); bt != "" { // a stand-in BackTrackarr, for the Discord part
		a.st.setKV("backtrackarr", `{"url":"`+bt+`","key":"k"}`)
	}
	one, _ := a.st.newSession(7)
	two, _ := a.st.newSession(second)
	h := a.handler()
	t.Fatal(http.ListenAndServe(addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := one
		if strings.HasPrefix(r.Host, "localhost") {
			tok = two
		}
		r.Header.Del("Cookie")
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		if strings.HasPrefix(r.URL.Path, "/stream/library/parts/") && film != "" {
			http.ServeFile(w, r, film)
			return
		}
		h.ServeHTTP(w, r)
	})))
}
