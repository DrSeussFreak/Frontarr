package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Connections shows the link both ways, and the owner hears once when
// BackTrackarr stops answering and once when it is back.
func TestBtkLinkBothWays(t *testing.T) {
	a, _, _, ask := setup(t)
	btkLink.Lock()
	btkLink.misses = 0
	btkLink.Unlock()
	var down, old atomic.Bool
	status := atomic.Value{}
	status.Store(`{"paired":true,"reaches":true,"using":"home","heard":1}`)
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case down.Load():
			http.Error(w, "gone", 502)
		case r.URL.Path == "/api/me":
			io.WriteString(w, `{"version":"9.9"}`)
		case r.URL.Path == "/api/frontarr/status" && !old.Load():
			io.WriteString(w, status.Load().(string))
		default:
			http.NotFound(w, r)
		}
	}))
	defer bt.Close()
	if c, b := ask("POST", "/api/backtrackarr", m{"url": bt.URL, "key": "good"}); c != 200 {
		t.Fatal(c, b)
	}
	if _, b := ask("GET", "/api/backtrackarr", nil); !strings.Contains(b, "BackTrackarr reaches this Frontarr too.") || !strings.Contains(b, `"warn":false`) {
		t.Fatal(b)
	}
	status.Store(`{"paired":true,"reaches":false,"problem":"Frontarr isn't answering.","heard":1}`)
	if _, b := ask("GET", "/api/backtrackarr", nil); !strings.Contains(b, "BackTrackarr can't reach this Frontarr: Frontarr isn't answering.") || !strings.Contains(b, `"warn":true`) {
		t.Fatal(b)
	}
	status.Store(`{"paired":false,"reaches":false}`)
	if _, b := ask("GET", "/api/backtrackarr", nil); !strings.Contains(b, "Pair again") {
		t.Fatal(b)
	}
	// An older BackTrackarr doesn't say: nothing is shown, and nothing fails.
	old.Store(true)
	if c, b := ask("GET", "/api/backtrackarr", nil); c != 200 || strings.Contains(b, `"back"`) || strings.Contains(b, "problem") {
		t.Fatal(c, b)
	}

	ctx := context.Background()
	said := func() string {
		var out []string
		for _, f := range a.feed() {
			out = append(out, f.Event)
		}
		return strings.Join(out, ",")
	}
	a.btkWatch(ctx)
	if said() != "" {
		t.Fatal("news while all is well:", said())
	}
	down.Store(true)
	for i := 1; i < btkMisses; i++ {
		a.btkWatch(ctx)
	}
	if said() != "" {
		t.Fatal("told too soon:", said())
	}
	a.btkWatch(ctx)
	a.btkWatch(ctx) // and only once
	if said() != "btgone" {
		t.Fatal("after three checks:", said())
	}
	if _, b := ask("GET", "/api/backtrackarr", nil); !strings.Contains(b, `"goneSince"`) {
		t.Error("Connections doesn't say since when:", b)
	}
	down.Store(false)
	a.btkWatch(ctx)
	a.btkWatch(ctx)
	if said() != "btgone,btback" {
		t.Fatal("back:", said())
	}
	if _, b := ask("GET", "/api/backtrackarr", nil); strings.Contains(b, `"goneSince"`) {
		t.Error("still shown as gone:", b)
	}
	// The news is the owner's.
	if f, ok := a.feedFor(&user{Owner: false}, a.feed()[0]); ok {
		t.Error("someone else was told:", f)
	}
	// Disconnected: nothing to watch, and no news about it.
	if c, b := ask("POST", "/api/backtrackarr", m{"url": "", "key": ""}); c != 200 {
		t.Fatal(c, b)
	}
	down.Store(true)
	for i := 0; i < btkMisses+1; i++ {
		a.btkWatch(ctx)
	}
	if said() != "btgone,btback" {
		t.Fatal("news about a BackTrackarr that isn't connected:", said())
	}
}

// The owner can see what the server does by itself and when each job ran.
func TestWorkReport(t *testing.T) {
	_, _, _, ask := setup(t)
	ran("track", nil)
	ran("btlists", io.ErrUnexpectedEOF)
	c, b := ask("GET", "/api/work", nil)
	if c != 200 {
		t.Fatal(c, b)
	}
	for _, want := range []string{`"id":"track"`, `"id":"copy"`, `"id":"mirror"`, "This server runs on its own", `"off":"BackTrackarr isn't connected."`, `"problem":"unexpected EOF"`, `"insideApp":false`} {
		if !strings.Contains(b, want) {
			t.Errorf("no %s in %s", want, b)
		}
	}
	t.Setenv("EXIT_WITH_PARENT", "1")
	if _, b := ask("GET", "/api/work", nil); !strings.Contains(b, "stops when the app quits") {
		t.Error("inside the Mac app isn't said:", b)
	}
}
