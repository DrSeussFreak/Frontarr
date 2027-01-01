package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

// The guide's listings are kept a few minutes: opening the guide again does
// not ask Plex again, an older answer is given at once and renewed behind
// the scenes, and a very old one is not used.
func TestGuideKeepsItsListings(t *testing.T) {
	_, f, _, do := setup(t)
	open := func() {
		t.Helper()
		if code, body := do("GET", "/api/guide?hours=2", nil); code != 200 || !strings.Contains(body, "Late Garden") {
			t.Fatalf("no guide: %d %.200s", code, body)
		}
	}
	age := func(by time.Duration) {
		gridKeptAt.Lock()
		for _, g := range gridKeptAt.m {
			g.at = g.at.Add(-by)
		}
		gridKeptAt.Unlock()
	}
	open()
	first := f.gridAsks.Load()
	if first == 0 {
		t.Fatal("Plex was never asked for the listings")
	}
	open()
	open()
	if n := f.gridAsks.Load(); n != first {
		t.Errorf("the listings were asked for again at once: %d, then %d", first, n)
	}
	age(gridFresh + time.Second) // older: given at once, renewed behind the scenes
	open()
	for i := 0; i < 200 && f.gridAsks.Load() == first; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if n := f.gridAsks.Load(); n != first+1 {
		t.Errorf("an older answer wasn't renewed once: %d, then %d", first, n)
	}
	time.Sleep(50 * time.Millisecond)
	age(gridOld + time.Second) // too old: asked for before answering
	before := f.gridAsks.Load()
	open()
	if n := f.gridAsks.Load(); n != before+1 {
		t.Errorf("a very old answer was used: %d, then %d", before, n)
	}
}

// For those who use the guide, a longer stretch is kept ready, and what an
// app asks for is taken out of it: nobody waits, and nothing outside the time
// asked for shows.
func TestGuideIsReadyBeforeItIsOpened(t *testing.T) {
	a, f, _, do := setup(t)
	gridKeptAt.Lock()
	clear(gridKeptAt.m)
	gridKeptAt.Unlock()
	if err := a.guideReady(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := f.gridAsks.Load(); n != 0 {
		t.Errorf("Plex was asked %d times though nobody uses the guide", n)
	}
	_, plain := do("GET", "/api/guide?hours=1", nil)
	if a.st.kv(guideUsed) == "" {
		t.Error("opening the guide isn't remembered")
	}
	gridKeptAt.Lock()
	clear(gridKeptAt.m)
	gridKeptAt.Unlock()
	if err := a.guideReady(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	asked := f.gridAsks.Load()
	_, ready := do("GET", "/api/guide?hours=1", nil)
	do("GET", "/api/guide?hours=6", nil)
	if n := f.gridAsks.Load(); n != asked {
		t.Errorf("the guide asked Plex %d more times though it was ready", n-asked)
	}
	titles := func(s string) (out []string) {
		for _, x := range []string{"Evening News", "Late Garden", "Old Bridges", "Over Already"} {
			if strings.Contains(s, x) {
				out = append(out, x)
			}
		}
		return
	}
	if a, b := strings.Join(titles(plain), ","), strings.Join(titles(ready), ","); a != b || strings.Contains(b, "Over Already") {
		t.Errorf("the ready guide shows %q, asked directly it is %q", b, a)
	}
}
