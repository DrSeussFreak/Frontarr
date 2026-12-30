package main

import (
	"strings"
	"testing"
	"time"
)

// Plex is slow to say how many days of guide there are. The guide never waits
// for that: it opens at once, has its days the next time, and still has them
// after a restart.
func TestGuideDoesntWaitForItsDays(t *testing.T) {
	a, f, _, do := setup(t)
	f.slowDays = 400 * time.Millisecond // five questions: two seconds
	old := guideDaysWait
	guideDaysWait = 50 * time.Millisecond
	t.Cleanup(func() { guideDaysWait = old })
	open := func(want string) time.Duration {
		t.Helper()
		start := time.Now()
		code, body := do("GET", "/api/guide?days=1&hours=2", nil)
		if code != 200 || !strings.Contains(body, want) || !strings.Contains(body, "Late Garden") {
			t.Fatalf("wanted %s in the guide, got %d %.200s", want, code, body)
		}
		return time.Since(start)
	}
	if took := open(`"days":1,`); took > time.Second {
		t.Errorf("the first guide waited %v for its days", took)
	}
	a.saving.Wait()
	if took := open(`"days":22,`); took > time.Second {
		t.Errorf("the second guide took %v", took)
	}
	if a.st.kv("guide_days:tv.epg:2") != "22" {
		t.Errorf("the days weren't kept for after a restart: %q", a.st.kv("guide_days:tv.epg:2"))
	}
	// After a restart nothing is in memory: the kept answer is used at once,
	// and found again behind the scenes.
	guideDaysKept.Lock()
	clear(guideDaysKept.m)
	guideDaysKept.Unlock()
	if took := open(`"days":22,`); took > time.Second {
		t.Errorf("the guide after a restart waited %v for its days", took)
	}
	a.saving.Wait()
	// Within the hour Plex isn't asked again.
	asked := f.dayAsks.Load()
	if asked < 8 {
		t.Errorf("Plex was asked for the days %d times, wanted at least twice five", asked)
	}
	open(`"days":22,`)
	a.saving.Wait()
	if n := f.dayAsks.Load(); n != asked {
		t.Errorf("asked Plex for the days again within the hour: %d more questions", n-asked)
	}
}
