package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// BackTrackarr's admin chose Pair there: the invite goes along and the
// pairing finishes without waiting for anyone.
func TestBtkPairInvited(t *testing.T) {
	a, _, _, ask := setup(t)
	var got map[string]string
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/healthz":
			w.Header().Set("X-Backtrackarr-Boot", "1")
			io.WriteString(w, "ok")
		case r.URL.Path == "/pair/frontarr":
			json.NewDecoder(r.Body).Decode(&got)
			io.WriteString(w, `{"id":"p1"}`)
		case r.URL.Path == "/pair/frontarr/p1":
			io.WriteString(w, `{"state":"allowed","token":"bt_new"}`)
		case r.URL.Path == "/api/me" && r.Header.Get("Authorization") == "Bearer bt_new":
			io.WriteString(w, `{"version":"9.9"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer bt.Close()
	if c, b := ask("POST", "/api/backtrackarr/pair", m{"url": bt.URL, "self": "http://frontarr.test:8788", "invite": "inv123"}); c != 200 {
		t.Fatal(c, b)
	}
	if got["invite"] != "inv123" || got["url"] != "http://frontarr.test:8788" || !strings.HasPrefix(got["key"], "fr_") {
		t.Fatalf("BackTrackarr was asked with %v", got)
	}
	if _, b := ask("GET", "/api/backtrackarr/pair", nil); !strings.Contains(b, "paired") {
		t.Fatal(b)
	}
	if a.btk().Key != "bt_new" || a.btk().URL != bt.URL {
		t.Fatalf("not kept: %+v", a.btk().URL)
	}
}

// Home first, away when home doesn't answer, quietly.
func TestBtkAway(t *testing.T) {
	a, _, _, ask := setup(t)
	var told map[string]string
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/me":
			io.WriteString(w, `{"version":"9.9"}`)
		case "/api/frontarr/addresses":
			json.NewDecoder(r.Body).Decode(&told)
			io.WriteString(w, `{"ok":true}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer bt.Close()
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	if c, b := ask("POST", "/api/backtrackarr", m{"url": deadURL, "away": bt.URL, "key": "good"}); c != 200 {
		t.Fatal("away wasn't tried:", c, b)
	}
	if got := a.btk(); got.URL != deadURL || got.Away != bt.URL {
		t.Fatalf("%+v", got)
	}
	if _, b := ask("GET", "/api/backtrackarr", nil); strings.Contains(b, "problem") || !strings.Contains(b, `"using":"away"`) {
		t.Fatal(b)
	}
	if c, b := ask("POST", "/api/backtrackarr/self", m{"home": "http://frontarr.lan:8788", "away": "frontarr.example.com"}); c != 200 || strings.Contains(b, "problem") {
		t.Fatal(c, b)
	}
	if told["home"] != "http://frontarr.lan:8788" || told["away"] != "http://frontarr.example.com" {
		t.Fatalf("BackTrackarr was told %v", told)
	}
	if c, _ := ask("POST", "/api/backtrackarr/self", m{"away": "ftp://x"}); c != 400 {
		t.Error("a bad address was taken")
	}
}

func TestHomeAddress(t *testing.T) {
	for addr, want := range map[string]bool{"http://192.168.1.4:8788": true, "http://nas:8788": true, "http://box.local": true, "https://fr.example.com": false, "http://203.0.113.5": false} {
		if homeAddress(addr) != want {
			t.Error(addr)
		}
	}
}

// BackTrackarr moved: found again from its own word over the away address,
// or on the network, and the new address is kept.
func TestBtkRefind(t *testing.T) {
	a, _, _, ask := setup(t)
	btkScanLAN = false
	t.Cleanup(func() { btkScanLAN = true })
	var bt *httptest.Server
	bt = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/healthz":
			w.Header().Set("X-Backtrackarr-Boot", "1")
			io.WriteString(w, "ok")
		case r.Header.Get("Authorization") != "Bearer good":
			http.Error(w, "no", 401)
		case r.URL.Path == "/api/me":
			io.WriteString(w, `{"version":"9.9"}`)
		case r.URL.Path == "/api/frontarr/addresses" && r.Method == "GET":
			io.WriteString(w, `{"home":"`+bt.URL+`","away":"https://bt.example.com"}`)
		default:
			io.WriteString(w, `{}`)
		}
	}))
	defer bt.Close()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 401) }))
	defer other.Close()

	set := func(c btkConn) { j, _ := json.Marshal(c); a.st.setKV("backtrackarr", string(j)) }
	set(btkConn{URL: other.URL, Key: "good", Away: bt.URL})
	if _, b := ask("POST", "/api/backtrackarr/refind", nil); !strings.Contains(b, "moved from "+other.URL+" to "+bt.URL) {
		t.Fatal("not found from its own word:", b)
	}
	if got := a.btk(); got.URL != bt.URL || got.Away != "https://bt.example.com" {
		t.Fatalf("%+v", got)
	}
	if _, b := ask("GET", "/api/backtrackarr", nil); !strings.Contains(b, "BackTrackarr moved") {
		t.Error("the move isn't shown:", b)
	}

	// No away address: the network, on the same port.
	port := bt.URL[strings.LastIndex(bt.URL, ":")+1:]
	set(btkConn{URL: "http://old.invalid:" + port, Key: "good"})
	if _, b := ask("POST", "/api/backtrackarr/refind", nil); !strings.Contains(b, "to http://127.0.0.1:"+port) {
		t.Fatal("not found on the network:", b)
	}
	if _, b := ask("POST", "/api/backtrackarr/refind", nil); !strings.Contains(b, "is right") {
		t.Error("a right address was searched again:", b)
	}
}
