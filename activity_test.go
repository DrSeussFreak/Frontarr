package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

// What starts and stops playing is written into the Activity history.
func TestPlaybackInHistory(t *testing.T) {
	a, f, owner, do := setup(t)
	plays := func() []actNote {
		var out []actNote
		for _, n := range a.history() {
			if n.Kind == "play" {
				out = append(out, n)
			}
		}
		return out
	}
	// The first look only notes what is playing: nobody knows when it began.
	a.watchStreams(context.Background(), owner)
	if p := plays(); len(p) != 0 {
		t.Fatalf("the first look wrote %+v", p)
	}
	// One stream ends between two looks.
	f.mu.Lock()
	f.stopped = map[string]bool{"s-one": true}
	f.mu.Unlock()
	if code, b := do("GET", "/api/activity", nil); code != 200 {
		t.Fatal(code, b)
	}
	p := plays()
	if len(p) != 1 || p[0].Who != "Guest" || !strings.HasPrefix(p[0].What, "Stopped Lanternfish S1E2: Chapter 2 on Living room TV") || !strings.Contains(p[0].What, "at 40%") {
		t.Fatalf("%+v", p)
	}
	// It starts again: said once, however often the page looks.
	f.mu.Lock()
	f.stopped = nil
	f.mu.Unlock()
	do("GET", "/api/activity", nil)
	do("GET", "/api/activity", nil)
	p = plays()
	if len(p) != 2 || !strings.HasPrefix(p[0].What, "Started Lanternfish S1E2: Chapter 2 on Living room TV") || !strings.Contains(p[0].What, "converted, at home") {
		t.Fatalf("%+v", p)
	}
	// A stream the owner stops is said once, as stopped by the owner.
	if code, b := do("POST", "/api/activity/stop", m{"session": "s-two"}); code != 200 {
		t.Fatal(code, b)
	}
	do("GET", "/api/activity", nil)
	if p = plays(); len(p) != 2 {
		t.Fatalf("said twice: %+v", p)
	}
	// The two-minute look does nothing when the page looked a moment ago...
	f.mu.Lock()
	f.stopped["s-one"] = true
	f.mu.Unlock()
	a.watchStreams(context.Background(), owner)
	if p = plays(); len(p) != 2 {
		t.Fatalf("looked twice: %+v", p)
	}
	// ...and after a long gap it starts over rather than guess.
	a.act.mu.Lock()
	a.act.seenAt = time.Now().Add(-time.Hour)
	a.act.mu.Unlock()
	a.watchStreams(context.Background(), owner)
	if p = plays(); len(p) != 2 {
		t.Fatalf("guessed after a gap: %+v", p)
	}
}
