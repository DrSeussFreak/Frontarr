package main

import (
	"os"
	"sync"
	"time"
)

// ---- the server's own work ----
//
// Everything that keeps Frontarr current is done by this server by itself:
// copying the libraries, keeping watched and progress in step with Plex,
// smart playlists on Plex, BackTrackarr's lists and the link with it. No app
// has to be open. Each job says here when it last ran, so the owner can see
// that from any browser.

type workNote struct {
	At      int64
	Problem string
}

var work = struct {
	sync.Mutex
	started time.Time
	last    map[string]workNote
}{started: time.Now(), last: map[string]workNote{}}

// ran notes that a job just finished a turn, and what went wrong if anything.
func ran(job string, err error) {
	n := workNote{At: time.Now().Unix()}
	if err != nil {
		n.Problem = err.Error()
	}
	work.Lock()
	work.last[job] = n
	work.Unlock()
}

type workJob struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Every   string `json:"every"`
	At      int64  `json:"at"` // 0: not yet since the server started
	Problem string `json:"problem,omitempty"`
	Off     string `json:"off,omitempty"` // why it has nothing to do
}

// insideApp: the Mac app started this server and it stops with the app.
func insideApp() bool { return os.Getenv("EXIT_WITH_PARENT") != "" }

func (a *app) workReport(c *call) (any, error) {
	bt := a.btk().URL != ""
	off := func(on bool, why string) string {
		if on {
			return ""
		}
		return why
	}
	jobs := []workJob{
		{ID: "copy", Title: "Copying the libraries, lists, watchlist and history from Plex", Every: "every 6 hours, and when Plex says something was added"},
		{ID: "track", Title: "Watched, progress and ratings in step with Plex, both ways; recordings finished or failed", Every: "every 2 minutes"},
		{ID: "live", Title: "Listening to Plex, so what plays, what is added and what a scan finds shows at once", Every: "all the time; the 2-minute check covers for it when Plex's live events can't be reached"},
		{ID: "mirror", Title: "Smart playlists kept on Plex", Every: "every minute"},
		{ID: "btlists", Title: "BackTrackarr's watchlist and lists, and changes waiting to be sent", Every: "every 5 minutes", Off: off(bt, "BackTrackarr isn't connected.")},
		{ID: "btk", Title: "The link with BackTrackarr: is it answering, has it moved", Every: "every 15 minutes", Off: off(bt, "BackTrackarr isn't connected.")},
	}
	work.Lock()
	for i := range jobs {
		n := work.last[jobs[i].ID]
		jobs[i].At, jobs[i].Problem = n.At, n.Problem
	}
	started := work.started.Unix()
	work.Unlock()
	if u := a.owner(); u != nil && u.CopiedAt > jobs[0].At {
		jobs[0].At = u.CopiedAt // kept across restarts
	}
	out := map[string]any{"jobs": jobs, "started": started, "now": time.Now().Unix(), "insideApp": insideApp()}
	if insideApp() {
		out["line"] = "This server runs inside the Mac app and stops when the app quits. Run it in Docker to have it work all day by itself."
	} else {
		out["line"] = "This server runs on its own. No app has to be open for any of this."
	}
	return out, nil
}
