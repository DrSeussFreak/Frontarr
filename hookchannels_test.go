package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// A webhook can go to a Discord channel through BackTrackarr: the channel is
// picked from BackTrackarr's list, added there when new, and nothing of
// Discord's is kept here. A channel BackTrackarr no longer has stops the
// webhook until another is chosen.
func TestHookChannels(t *testing.T) {
	a, _, _, do := setup(t)
	oldWaits := hookWaits
	hookWaits = []time.Duration{0, time.Millisecond, time.Millisecond}
	t.Cleanup(func() { hookWaits = oldWaits })

	// Not paired: the list says so, and nothing can be added or saved.
	if code, b := do("GET", "/api/hooks/channels", nil); code != 200 || !strings.Contains(b, `"paired":false`) {
		t.Fatal("not paired:", code, b)
	}
	if code, _ := do("POST", "/api/hooks/channels", m{"discord_id": "123"}); code != 409 {
		t.Error("added a channel without BackTrackarr:", code)
	}
	if code, _ := do("POST", "/api/hooks", m{"name": "Chat", "kind": "backtrackarr", "channel": "ab12cd34", "on": true, "events": []string{"rated"}}); code != 409 {
		t.Error("saved without BackTrackarr:", code)
	}

	var mu sync.Mutex
	chans := map[string]string{"ab12cd34": "#tv"}
	var sent []map[string]any
	adds, tries := 0, 0
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(401)
			return
		}
		switch {
		case r.URL.Path == "/api/frontarr/notify/channels" && r.Method == "GET":
			l := []m{}
			for _, id := range []string{"ab12cd34", "ef56ab78"} {
				if n, ok := chans[id]; ok {
					l = append(l, m{"id": id, "name": n})
				}
			}
			films := m{"discord_id": "456", "name": "films", "category": "Media"}
			if _, ok := chans["ef56ab78"]; ok {
				films["channel"] = "ef56ab78"
			}
			json.NewEncoder(w).Encode(m{"channels": l, "bot": true, "discord": []m{{"name": "Home", "channels": []m{{"discord_id": "123", "name": "tv", "category": "Media", "channel": "ab12cd34"}, films}}}})
		case r.URL.Path == "/api/frontarr/notify/channels" && r.Method == "POST":
			var in struct {
				DiscordID string `json:"discord_id"`
			}
			json.NewDecoder(r.Body).Decode(&in)
			if in.DiscordID != "456" {
				w.WriteHeader(400)
				json.NewEncoder(w).Encode(m{"error": "Discord has no such channel."})
				return
			}
			adds++
			chans["ef56ab78"] = "#films"
			json.NewEncoder(w).Encode(m{"id": "ef56ab78", "name": "#films"})
		case r.URL.Path == "/api/frontarr/notify" && r.Method == "POST":
			tries++
			var in map[string]any
			json.NewDecoder(r.Body).Decode(&in)
			id, _ := in["channel"].(string)
			if _, ok := chans[id]; !ok {
				w.WriteHeader(404)
				json.NewEncoder(w).Encode(m{"error": "no such channel"})
				return
			}
			if in["title"] == nil || in["title"] == "" {
				w.WriteHeader(400)
				json.NewEncoder(w).Encode(m{"error": "A title is needed."})
				return
			}
			sent = append(sent, in)
			json.NewEncoder(w).Encode(m{"queued": true})
		default:
			w.WriteHeader(404)
		}
	}))
	defer bt.Close()
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)

	// Listing: what's ready, and the rest of Discord by server.
	code, b := do("GET", "/api/hooks/channels", nil)
	var list struct {
		Paired   bool
		Bot      bool
		Channels []btkChannel
		Discord  []struct {
			Name     string
			Channels []struct {
				DiscordID string `json:"discord_id"`
				Name      string
				Channel   string
			}
		}
	}
	json.Unmarshal([]byte(b), &list)
	if code != 200 || !list.Paired || !list.Bot || len(list.Channels) != 1 || list.Channels[0].Name != "#tv" ||
		len(list.Discord) != 1 || list.Discord[0].Name != "Home" || len(list.Discord[0].Channels) != 2 || list.Discord[0].Channels[1].DiscordID != "456" || list.Discord[0].Channels[1].Channel != "" {
		t.Fatal("listing:", code, b)
	}

	// Adding a channel, then sending to it.
	if code, b := do("POST", "/api/hooks/channels", m{"discord_id": "999"}); code != 400 || !strings.Contains(b, "no such channel") {
		t.Error("BackTrackarr's own words were lost:", code, b)
	}
	code, b = do("POST", "/api/hooks/channels", m{"discord_id": "456"})
	var added btkChannel
	json.Unmarshal([]byte(b), &added)
	if code != 200 || added.ID != "ef56ab78" || added.Name != "#films" || adds != 1 {
		t.Fatal("adding:", code, b)
	}
	if code, _ := do("POST", "/api/hooks", m{"name": "x", "kind": "backtrackarr", "on": true, "events": []string{"rated"}}); code != 400 {
		t.Error("saved without a channel")
	}
	if code, _ := do("POST", "/api/hooks", m{"name": "x", "kind": "backtrackarr", "channel": "nope", "on": true, "events": []string{"rated"}}); code != 400 {
		t.Error("saved with a channel BackTrackarr doesn't have")
	}
	code, b = do("POST", "/api/hooks", m{"name": "Films chat", "kind": "backtrackarr", "channel": added.ID, "url": "https://discord.example/api/webhooks/1/secret", "secret": "s3", "on": true, "events": []string{"rated"}})
	if code != 200 {
		t.Fatal(code, b)
	}
	var saved struct{ ID string }
	json.Unmarshal([]byte(b), &saved)
	if raw := a.st.kv("hooks"); strings.Contains(raw, "discord.example") || strings.Contains(raw, "s3") {
		t.Error("an address or secret was kept:", raw)
	}
	if _, b := do("GET", "/api/hooks", nil); !strings.Contains(b, `"host":"#films"`) || !strings.Contains(b, `"channel":"ef56ab78"`) || !strings.Contains(b, `"gone":false`) {
		t.Error("the page:", b)
	}
	if code, b := do("POST", "/api/hooks/"+saved.ID+"/test", m{}); code != 200 {
		t.Fatal("the test wasn't sent:", code, b)
	}
	wait := func(want int) {
		t.Helper()
		for i := 0; i < 100; i++ {
			mu.Lock()
			got := len(sent)
			mu.Unlock()
			if got >= want {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("sent: want %d", want)
	}
	do("POST", "/api/rate/1", m{"rating": 9})
	wait(2)
	mu.Lock()
	if sent[0]["channel"] != "ef56ab78" || sent[0]["title"] != "Frontarr can reach this address" || !strings.Contains(sent[1]["title"].(string), "9 out of 10") {
		t.Error("sent:", sent)
	}
	// Changing only the events doesn't need BackTrackarr, and keeps the channel.
	mu.Unlock()
	a.st.setKV("backtrackarr", `{"url":"http://127.0.0.1:1","key":"k"}`)
	if code, b := do("POST", "/api/hooks", m{"id": saved.ID, "name": "Films chat", "kind": "backtrackarr", "channel": added.ID, "on": true, "events": []string{"rated", "watched"}}); code != 200 || a.hookList()[0].ChannelName != "#films" {
		t.Error("editing while BackTrackarr is off:", code, b)
	}
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)

	// The channel is deleted in BackTrackarr: one try, then the webhook waits
	// for a new channel instead of trying again and again.
	mu.Lock()
	delete(chans, "ef56ab78")
	tries = 0
	mu.Unlock()
	do("POST", "/api/rate/1", m{"rating": 7})
	for i := 0; i < 100 && !a.hookList()[0].Gone; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if !a.hookList()[0].Gone {
		t.Fatal("not marked as needing a new channel")
	}
	do("POST", "/api/rate/1", m{"rating": 6})
	time.Sleep(150 * time.Millisecond)
	mu.Lock()
	if tries != 1 {
		t.Error("tried a channel that is gone:", tries)
	}
	mu.Unlock()
	if _, b := do("GET", "/api/hooks", nil); !strings.Contains(b, `"gone":true`) {
		t.Error("the page doesn't say a new channel is needed:", b)
	}
	if code, _ := do("POST", "/api/hooks/"+saved.ID+"/test", m{}); code != 409 {
		t.Error("tested a channel that is gone:", code)
	}
	a.hooks.mu.Lock()
	if n := a.hooks.log[0]; n.OK || !strings.Contains(n.What, "Choose a new one") {
		t.Error("the log:", n)
	}
	a.hooks.mu.Unlock()
	// Choosing another channel puts it right.
	if code, b := do("POST", "/api/hooks", m{"id": saved.ID, "name": "Films chat", "kind": "backtrackarr", "channel": "ab12cd34", "on": true, "events": []string{"rated"}}); code != 200 {
		t.Fatal(code, b)
	}
	if h := a.hookList()[0]; h.Gone || h.ChannelName != "#tv" {
		t.Error("after choosing again:", h)
	}
	do("POST", "/api/rate/1", m{"rating": 5})
	wait(3)

	// Pasted addresses still work as before, and a guest sees none of this.
	if code, _ := do("POST", "/api/hooks", m{"name": "Old", "kind": "discord", "url": bt.URL + "/hook", "on": true, "events": []string{"added"}}); code != 200 {
		t.Error("a pasted Discord address was refused")
	}
	tok, _ := a.st.newSession(8)
	r := httptest.NewRequest("GET", "/api/hooks/channels", nil)
	r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Error("a guest can see the Discord channels")
	}
}
