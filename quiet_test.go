package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Frontarr is quiet while BackTrackarr notifies, and only then.
func TestQuietWhileBackTrackarrNotifies(t *testing.T) {
	a, _, owner, do := setup(t)
	a.st.db.Exec(`INSERT INTO users(id,name,owner,account_token,server_token) VALUES(9,'Kid',0,'k','s')`)
	a.st.db.Exec(`INSERT INTO items(key,type,title,show_key,show_title) VALUES('e9','episode','Pilot','s9','Show')`)
	a.st.db.Exec(`INSERT INTO state(user_id,key,views,viewed_leaves) VALUES(9,'s9',0,3),(9,'e9',0,0)`)
	kid := asUser(t, a, 9)
	var down, old, off atomic.Bool
	var handed atomic.Value
	handed.Store("")
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who := r.Header.Get("X-Frontarr-Person")
		switch {
		case down.Load():
			http.Error(w, "gone", 502)
		case r.URL.Path == "/api/me" && who == "Kid":
			w.WriteHeader(403)
		case r.URL.Path == "/api/me" && old.Load():
			io.WriteString(w, `{"version":"1"}`)
		case r.URL.Path == "/api/me":
			json.NewEncoder(w).Encode(m{"notifies": !off.Load()})
		case r.URL.Path == "/api/frontarr/notify" && !old.Load():
			b, _ := io.ReadAll(r.Body)
			handed.Store(string(b))
			json.NewEncoder(w).Encode(m{"taken": !off.Load()})
		default:
			http.NotFound(w, r)
		}
	}))
	defer bt.Close()
	forget := func(d time.Duration) { // as if the last answers came d ago
		btNotifies.Lock()
		for k, n := range btNotifies.by {
			n.at = n.at.Add(-d)
			btNotifies.by[k] = n
		}
		btNotifies.Unlock()
	}
	a.tell(event{Event: "added", Text: "Old news"}, owner, "e9")
	a.tell(event{Event: "added", Text: "Added Show"}, owner, "e9")
	news := func(ask func(string, string, any) (int, string)) string {
		t.Helper()
		c, b := ask("GET", "/api/notifications?since=1", nil)
		if c != 200 {
			t.Fatal(c, b)
		}
		return b
	}
	if b := news(do); !strings.Contains(b, "Added Show") {
		t.Fatal("not paired, so Frontarr tells:", b)
	}
	j, _ := json.Marshal(btkConn{URL: bt.URL, Key: "k"})
	a.st.setKV("backtrackarr", string(j))

	if b := news(do); strings.Contains(b, "Added Show") || !strings.Contains(b, `"last":2`) {
		t.Fatal("on by default, and the place in the feed moves on:", b)
	}
	if b := news(kid); !strings.Contains(b, "Added Show") {
		t.Fatal("BackTrackarr doesn't notify them, so Frontarr does:", b)
	}
	if c, b := do("GET", "/api/notifications/quiet", nil); c != 200 || !strings.Contains(b, `"on":true`) || !strings.Contains(b, `"now":true`) {
		t.Fatal(c, b)
	}
	if c, _ := kid("POST", "/api/notifications/quiet", m{"on": false}); c != 403 {
		t.Fatal("only the owner may:", c)
	}

	// Recordings go to BackTrackarr, and Frontarr doesn't repeat them.
	a.tell(recording("recorded", "News|Evening|5", "Recorded News: Evening"), nil, "")
	a.saving.Wait()
	if h := handed.Load().(string); !strings.Contains(h, `"event":"recorded"`) || !strings.Contains(h, `"show":"News"`) {
		t.Fatal(h)
	}
	if b := news(do); strings.Contains(b, "Evening") {
		t.Fatal(b)
	}
	// Its own word about BackTrackarr always comes.
	a.feedSay("btgone", "BackTrackarr isn't answering", "x")
	if b := news(do); !strings.Contains(b, "btgone") {
		t.Fatal(b)
	}

	// Not answering: the last answer holds for a while, then Frontarr speaks.
	down.Store(true)
	forget(5 * time.Minute)
	if b := news(do); strings.Contains(b, "Added Show") {
		t.Fatal("a short restart:", b)
	}
	forget(10 * time.Minute)
	if b := news(do); !strings.Contains(b, "Added Show") {
		t.Fatal("gone for long:", b)
	}
	a.tell(recording("recordfail", "|Heat|5", "Recording failed: Heat"), nil, "")
	a.saving.Wait()
	if b := news(do); !strings.Contains(b, "Recording failed: Heat") {
		t.Fatal("nobody took it:", b)
	}

	// Its notifications off, or too old to say: Frontarr speaks.
	down.Store(false)
	off.Store(true)
	forget(time.Hour)
	if b := news(do); !strings.Contains(b, "Added Show") {
		t.Fatal(b)
	}
	off.Store(false)
	old.Store(true)
	forget(time.Hour)
	if b := news(do); !strings.Contains(b, "Added Show") {
		t.Fatal(b)
	}

	// Switched off here: both send.
	old.Store(false)
	forget(time.Hour)
	if c, b := do("POST", "/api/notifications/quiet", m{"on": false}); c != 200 || !strings.Contains(b, `"on":false`) {
		t.Fatal(c, b)
	}
	if b := news(do); !strings.Contains(b, "Added Show") {
		t.Fatal(b)
	}
	handed.Store("")
	a.tell(recording("recorded", "|Heat|6", "Recorded Heat"), nil, "")
	a.saving.Wait()
	if b := news(do); !strings.Contains(b, "Recorded Heat") || handed.Load() != "" {
		t.Fatal(b, handed.Load())
	}
}
