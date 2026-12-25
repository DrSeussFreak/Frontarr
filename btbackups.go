package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// BackTrackarr backs itself up; Frontarr only says how that is going, on
// Connections beside BackTrackarr's status. When BackTrackarr can't say
// (too old, not answering), nothing is shown.

type btkBackup struct {
	Line string `json:"line"`
	Warn bool   `json:"warn"`
}

// btkBackups asks BackTrackarr about its own backups. nil means there is
// nothing to say.
func (b btkConn) backups(ctx context.Context, now time.Time) *btkBackup {
	var in struct {
		LastAt     json.RawMessage `json:"last_at"`
		LastGood   json.RawMessage `json:"last_good"`
		EveryHours float64         `json:"every_hours"`
	}
	if b.call(ctx, "GET", "/api/frontarr/backups", nil, &in) != nil {
		return nil
	}
	if len(in.LastGood) == 0 && len(in.LastAt) == 0 && in.EveryHours == 0 {
		return nil // answered, but not about backups
	}
	// last_good names the newest backup that passed its check; empty when
	// none has. The name itself stays in BackTrackarr.
	good := strings.Trim(strings.TrimSpace(string(in.LastGood)), `"`)
	line, warn := backupLine(backupTime(in.LastAt), good != "" && good != "false" && good != "null", in.EveryHours, now)
	return &btkBackup{Line: line, Warn: warn}
}

// backupTime reads a time sent as seconds, milliseconds or written out.
func backupTime(raw json.RawMessage) time.Time {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if s == "" || s == "null" {
		return time.Time{}
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		switch {
		case n <= 0:
			return time.Time{}
		case n > 1e11:
			return time.UnixMilli(int64(n))
		}
		return time.Unix(int64(n), 0)
	}
	for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(f, s); err == nil && t.Year() > 1 {
			return t
		}
	}
	return time.Time{}
}

// backupLine is the one line shown, and whether it's a warning: no backup
// has passed its check, or the next one is well past due. good only counts
// once there has been a backup.
func backupLine(last time.Time, good bool, every float64, now time.Time) (string, bool) {
	often := ""
	if every > 0 {
		often = "every " + hours(every)
	}
	if last.IsZero() {
		if often == "" {
			return "BackTrackarr hasn't backed up yet, and its backups are turned off.", false
		}
		return "BackTrackarr hasn't backed up yet. It backs up " + often + ".", false
	}
	age := now.Sub(last)
	when := "last backed up " + agoWords(age)
	if often != "" {
		when += ", " + often
	}
	switch {
	case !good:
		return "None of BackTrackarr's backups has passed its check (" + when + "). Open BackTrackarr and check its backups.", true
	case every > 0 && age.Hours() > every*1.5+1:
		return "BackTrackarr's backup is overdue: " + when + ". Open BackTrackarr and check its backups.", true
	case often == "":
		return "BackTrackarr " + when + ". Its backups are turned off now.", false
	}
	return "BackTrackarr " + when + ".", false
}

func hours(h float64) string {
	switch {
	case h == 1:
		return "hour"
	case h >= 48 && h == float64(int(h)) && int(h)%24 == 0:
		return fmt.Sprintf("%d days", int(h)/24)
	}
	return strconv.FormatFloat(h, 'f', -1, 64) + " hours"
}

func agoWords(d time.Duration) string {
	count := func(n int, one string) string {
		if n == 1 {
			return "1 " + one + " ago"
		}
		return fmt.Sprintf("%d %ss ago", n, one)
	}
	m := int(d.Minutes() + 0.5)
	switch {
	case m < 1:
		return "just now"
	case m < 60:
		return count(m, "minute")
	case m < 48*60:
		return count((m+30)/60, "hour")
	}
	return count((m+720)/1440, "day")
}
