package main

import (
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
