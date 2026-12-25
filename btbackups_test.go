package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The one line about BackTrackarr's backups: plain when all is well, a
// warning when none has passed its check or the next is well past due.
func TestBackupLine(t *testing.T) {
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		ago   time.Duration
		good  bool
		every float64
		want  string
		warn  bool
	}{
		{3 * time.Hour, true, 24, "BackTrackarr last backed up 3 hours ago, every 24 hours.", false},
		{time.Hour, true, 1, "BackTrackarr last backed up 1 hour ago, every hour.", false},
		{20 * time.Second, true, 0, "BackTrackarr last backed up just now. Its backups are turned off now.", false},
		{2 * time.Hour, true, 0.5, "BackTrackarr's backup is overdue: last backed up 2 hours ago, every 0.5 hours. Open BackTrackarr and check its backups.", true},
		{30 * time.Hour, true, 24, "BackTrackarr last backed up 30 hours ago, every 24 hours.", false},
		{72 * time.Hour, true, 24, "BackTrackarr's backup is overdue: last backed up 3 days ago, every 24 hours. Open BackTrackarr and check its backups.", true},
		{3 * time.Hour, false, 168, "None of BackTrackarr's backups has passed its check (last backed up 3 hours ago, every 7 days). Open BackTrackarr and check its backups.", true},
		{-1, false, 24, "BackTrackarr hasn't backed up yet. It backs up every 24 hours.", false},
		{-1, false, 0, "BackTrackarr hasn't backed up yet, and its backups are turned off.", false},
	} {
		last := now.Add(-c.ago)
		if c.ago < 0 {
			last = time.Time{}
		}
		if got, warn := backupLine(last, c.good, c.every, now); got != c.want || warn != c.warn {
			t.Errorf("%v good=%v every=%v: %q warn=%v", c.ago, c.good, c.every, got, warn)
		}
	}
	at := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	for _, raw := range []string{`1768035600`, `1768035600000`, `"2026-01-10T09:00:00Z"`, `"2026-01-10T03:00:00-06:00"`} {
		if got := backupTime(json.RawMessage(raw)); !got.Equal(at) {
			t.Errorf("%s read as %v", raw, got)
		}
	}
	for _, raw := range []string{``, `null`, `0`, `""`, `"0001-01-01T00:00:00Z"`, `"soon"`} {
		if got := backupTime(json.RawMessage(raw)); !got.IsZero() {
			t.Errorf("%s read as %v", raw, got)
		}
	}
}

// Connections shows the line to the owner; when BackTrackarr can't say,
// its status is still there and nothing is said about backups.
func TestBackupStatus(t *testing.T) {
	a, _, _, do := setup(t)
	answer := ""
	set := func(s string) { answer = s }
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Authorization") != "Bearer k":
			w.WriteHeader(401)
		case r.URL.Path == "/api/me":
			json.NewEncoder(w).Encode(m{"version": "1.2.3"})
		case r.URL.Path == "/api/frontarr/backups" && answer != "":
			w.Write([]byte(answer))
		default:
			w.WriteHeader(404)
		}
	}))
	defer bt.Close()
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)
	status := func() (out struct {
		Version, Problem string
		Backup           *btkBackup
	}) {
		code, b := do("GET", "/api/backtrackarr", nil)
		if code != 200 {
			t.Fatal(code, b)
		}
		json.Unmarshal([]byte(b), &out)
		return out
	}

	// An older BackTrackarr has no such page: quiet.
	if s := status(); s.Version != "1.2.3" || s.Problem != "" || s.Backup != nil {
		t.Errorf("old BackTrackarr: %+v", s)
	}
	// What BackTrackarr sends: seconds, the newest good backup's file name
	// (never shown here), and how often.
	stamp := func(ago time.Duration, good string, every string) string {
		return fmt.Sprintf(`{"last_at":%d,"last_good":%q,"every_hours":%s}`, time.Now().Add(-ago).Unix(), good, every)
	}
	set(stamp(3*time.Hour, "backup-20260110.db", "24"))
	if s := status(); s.Backup == nil || s.Backup.Warn || s.Backup.Line != "BackTrackarr last backed up 3 hours ago, every 24 hours." {
		t.Errorf("fine: %+v", s.Backup)
	}
	set(stamp(3*time.Hour, "", "24"))
	if s := status(); s.Backup == nil || !s.Backup.Warn || !strings.Contains(s.Backup.Line, "passed its check") {
		t.Errorf("none good: %+v", s.Backup)
	}
	set(stamp(100*time.Hour, "backup-20260106.db", "24"))
	if s := status(); s.Backup == nil || !s.Backup.Warn || !strings.Contains(s.Backup.Line, "overdue") || strings.Contains(s.Backup.Line, "20260106") {
		t.Errorf("overdue: %+v", s.Backup)
	}
	set(`{"last_at":0,"last_good":"","every_hours":0.5}`)
	if s := status(); s.Backup == nil || s.Backup.Warn || s.Backup.Line != "BackTrackarr hasn't backed up yet. It backs up every 0.5 hours." {
		t.Errorf("never: %+v", s.Backup)
	}
	set(`{"last_at":0,"last_good":"","every_hours":0}`)
	if s := status(); s.Backup == nil || s.Backup.Warn || !strings.Contains(s.Backup.Line, "turned off") {
		t.Errorf("off: %+v", s.Backup)
	}
	set(`<html>not this</html>`)
	if s := status(); s.Version != "1.2.3" || s.Backup != nil {
		t.Errorf("nonsense: %+v", s)
	}
	set(`{}`)
	if s := status(); s.Backup != nil {
		t.Errorf("empty: %+v", s.Backup)
	}

	// Not answering at all: the usual problem, and no backup line.
	a.st.setKV("backtrackarr", `{"url":"http://127.0.0.1:1","key":"k"}`)
	if s := status(); s.Problem == "" || s.Backup != nil {
		t.Errorf("unreachable: %+v", s)
	}
}
