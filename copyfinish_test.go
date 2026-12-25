package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// failing makes the stand-in Plex refuse paths that start with this.
func failing(f *fakePlex, path string, on *bool) {
	f.extra = func(w http.ResponseWriter, r *http.Request) bool {
		if *on && strings.HasPrefix(r.URL.Path, path) {
			http.Error(w, "no", 500)
			return true
		}
		return false
	}
}

// One part that fails every time must not keep someone out of the two-minute
// check and the live events, which skip people whose copy never counted.
func TestCopyCountsOnceLibrariesAreIn(t *testing.T) {
	for _, x := range []struct{ path, says string }{{"/playlists", "playlists"}, {"/status/sessions/history", "history"}, {"/library/metadata/", "full records"}} {
		a, f, u, do := setup(t)
		a.st.db.Exec(`UPDATE users SET copied_at=0`)
		a.st.db.Exec(`UPDATE items SET detail_at=0`)
		on := true
		failing(f, x.path, &on)
		if err := a.copier.copy(context.Background(), u, false); err == nil {
			t.Fatal(x.path, "failed, and the copy didn't say so")
		}
		if a.owner().CopiedAt == 0 {
			t.Error(x.path, "failed, and the libraries don't count")
		}
		_, b := do("GET", "/api/copy", nil)
		if !strings.Contains(b, x.says) {
			t.Error("the copy page doesn't say what failed:", x.says, b)
		}
		var last struct {
			CopiedAt int64
			LastCopy struct{ At int64 }
		}
		json.Unmarshal([]byte(b), &last)
		if last.LastCopy.At <= last.CopiedAt {
			t.Error("the page would hide the problem:", b)
		}
		on = false
		if err := a.copier.copy(context.Background(), u, false); err != nil {
			t.Fatal(err)
		}
		_, b = do("GET", "/api/copy", nil)
		json.Unmarshal([]byte(b), &last)
		if last.LastCopy.At > last.CopiedAt || strings.Contains(b, x.says+":") {
			t.Error("a good copy still shows a problem:", b)
		}
	}
}

// Libraries that can't be read are no copy at all.
func TestCopyWithoutLibrariesDoesntCount(t *testing.T) {
	a, f, u, _ := setup(t)
	a.st.db.Exec(`UPDATE users SET copied_at=0`)
	on := true
	failing(f, "/library/sections/1/all", &on)
	if err := a.copier.copy(context.Background(), u, false); err == nil || a.owner().CopiedAt != 0 {
		t.Error(err, a.owner().CopiedAt)
	}
}

// A restart in the middle of the rest is made good after the start, once.
func TestCutShortCopyIsFinished(t *testing.T) {
	a, f, u, _ := setup(t)
	if a.copyDue(a.owner()) {
		t.Fatal("a finished copy is due again at once")
	}
	a.st.db.Exec(`UPDATE users SET copied_at=0`)
	f.extra = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasPrefix(r.URL.Path, "/playlists") {
			if a.owner().CopiedAt == 0 {
				t.Error("the libraries don't count while the rest is being read")
			}
			if a.st.kv(copyOpen(u.ID)) == "" {
				t.Error("nothing would say that this copy was cut short")
			}
		}
		return false
	}
	a.copier.copy(context.Background(), u, false)
	f.extra = nil
	a.st.setKV(copyOpen(u.ID), "1") // as a restart leaves it
	if !a.copyDue(a.owner()) {
		t.Error("a copy that was cut short waits six hours")
	}
	a.tried = map[int64]int64{u.ID: time.Now().Unix()}
	if a.copyDue(a.owner()) {
		t.Error("it is tried again and again")
	}
	a.tried = nil
	if err := a.copier.copy(context.Background(), u, false); err != nil || a.copyDue(a.owner()) {
		t.Error("finished, and still due:", err)
	}
}

// The Plex copy page counts without going through the full records.
func TestCopyPageIsQuick(t *testing.T) {
	a, _, u, _ := setup(t)
	for name, q := range copyCounts {
		rows, err := a.st.db.Query(`EXPLAIN QUERY PLAN `+q, u.ID)
		if err != nil {
			t.Fatal(name, err)
		}
		n := 0
		for rows.Next() {
			var x, y, z int
			var plan string
			rows.Scan(&x, &y, &z, &plan)
			n++
			if f := strings.Fields(plan); len(f) > 1 && (f[1] == "d" || f[1] == "details" || f[1] == "i" && !strings.Contains(plan, "COVERING INDEX")) {
				t.Errorf("%s reads whole records: %s", name, plan)
			}
		}
		rows.Close()
		if n == 0 {
			t.Error(name, "has no plan")
		}
	}
	var kept, counted int
	a.st.db.QueryRow(`SELECT count(*) FROM details d JOIN state s ON s.key=d.key WHERE s.user_id=?`, u.ID).Scan(&kept)
	a.st.db.QueryRow(copyCounts["full"], u.ID).Scan(&counted)
	if kept == 0 || kept != counted {
		t.Errorf("%d full records kept, %d counted", kept, counted)
	}
}

// Plex's online service refuses to give many watchlist titles at once.
func TestWatchlistInSmallPages(t *testing.T) {
	a, f, u, do := setup(t)
	most, sent := 10, 0 // titles Plex gives at once, and requests
	f.extra = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/library/sections/watchlist/all" {
			return false
		}
		if sent++; sent > 100 {
			t.Error("it keeps asking")
			http.Error(w, "", 500)
			return true
		}
		start, _ := strconv.Atoi(r.URL.Query().Get("X-Plex-Container-Start"))
		size, _ := strconv.Atoi(r.URL.Query().Get("X-Plex-Container-Size"))
		w.Header().Set("Content-Type", "application/json")
		if size > most {
			w.WriteHeader(400)
			json.NewEncoder(w).Encode(m{"Error": m{"error": "Bad Request", "message": "Invalid value provided for x-plex-container-size!", "statusCode": 400}})
			return true
		}
		items := []m{}
		for i := start; i < min(start+size, 60); i++ {
			items = append(items, m{"ratingKey": "w" + strconv.Itoa(i), "type": "movie", "title": "Film " + strconv.Itoa(i), "guid": "plex://movie/w" + strconv.Itoa(i)})
		}
		json.NewEncoder(w).Encode(m{"MediaContainer": m{"totalSize": 60, "size": len(items), "Metadata": items}})
		return true
	}
	count := func() int {
		var n int
		a.st.db.QueryRow(copyCounts["watchlist"], u.ID).Scan(&n)
		return n
	}
	// BackTrackarr's own watchlist, older and empty, is not the one counted.
	a.st.db.Exec(`UPDATE lists SET source='backtrackarr',source_key='5' WHERE user_id=? AND kind='watchlist'`, u.ID)
	for _, most = range []int{10, 20, 50, 200} {
		a.st.db.Exec(`DELETE FROM list_items WHERE list_id=(SELECT id FROM lists WHERE user_id=? AND source='watchlist')`, u.ID)
		sent = 0
		if err := a.copier.copy(context.Background(), u, false); err != nil || count() != 60 {
			t.Errorf("Plex gives %d at once: %d of 60 copied, %v", most, count(), err)
		}
	}
	// Refused whatever is asked: what was there stays, and Plex's reason shows.
	most = 0
	if err := a.copier.copy(context.Background(), u, false); err == nil || count() != 60 {
		t.Error("the watchlist was lost:", count(), err)
	}
	if _, b := do("GET", "/api/copy", nil); !strings.Contains(b, "watchlist: Plex answered HTTP 400: Invalid value") {
		t.Error("Plex's reason doesn't show:", b)
	}
}
