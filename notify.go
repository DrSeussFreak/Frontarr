package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Notifications for the apps: the same news the webhooks get (new titles,
// recordings finished or failed), kept in a short feed. Each person gets only
// what concerns them: a new episode of a show they watch, a film from their
// watchlist that has arrived, and, for the owner, everything and the DVR.

type feedItem struct {
	ID      int64  `json:"id"`
	Event   string `json:"event"`
	Title   string `json:"title"`
	Text    string `json:"text"`
	At      int64  `json:"at"`
	Key     string `json:"key,omitempty"`
	Type    string `json:"type,omitempty"`
	ShowKey string `json:"sk,omitempty"` // kept, not sent
	GUID    string `json:"g,omitempty"`
	Told    bool   `json:"told,omitempty"` // BackTrackarr announces it
}

const feedMax = 300

var feedMu sync.Mutex

var feedEvents = map[string]bool{"added": true, "recorded": true, "recordfail": true}

func (a *app) feed() []feedItem {
	var l []feedItem
	json.Unmarshal([]byte(a.st.kv("feed")), &l)
	return l
}

// feedAdd keeps an event the apps may want to show.
func (a *app) feedAdd(e event, key string) {
	if !feedEvents[e.Event] {
		return
	}
	f := feedItem{Event: e.Event, Text: e.Text, At: time.Now().Unix(), Key: key}
	if key != "" {
		a.st.db.QueryRow(`SELECT ifnull(type,''),ifnull(show_key,''),ifnull(guid,'') FROM items WHERE key=?`, key).Scan(&f.Type, &f.ShowKey, &f.GUID)
	}
	f.Title = map[string]string{"added": "New on Plex", "recorded": "Recording finished", "recordfail": "Recording failed"}[e.Event]
	if f.Type == "episode" {
		f.Title = "New episode"
	}
	if e.Event != "added" && a.quietOn() && a.btk().URL != "" {
		a.saving.Add(1)
		go func() { // nobody waits for BackTrackarr
			defer a.saving.Done()
			f.Told = a.handRecording(e)
			a.feedPut(f)
		}()
		return
	}
	a.feedPut(f)
}

func (a *app) feedPut(f feedItem) {
	feedMu.Lock()
	defer feedMu.Unlock()
	l := a.feed()
	f.ID = 1
	if len(l) > 0 {
		f.ID = l[len(l)-1].ID + 1
	}
	l = append(l, f)
	if len(l) > feedMax {
		l = l[len(l)-feedMax:]
	}
	b, _ := json.Marshal(l)
	a.st.setKV("feed", string(b))
}

func (a *app) notifyRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/notifications", a.api(true, a.notifications))
	a.quietRoutes(m)
}

// notifications answers what is new since the given id. With no id it only
// says where the feed is, so a new device doesn't get a flood of old news.
func (a *app) notifications(c *call) (any, error) {
	since, _ := strconv.ParseInt(c.r.FormValue("since"), 10, 64)
	feedMu.Lock()
	l := a.feed()
	feedMu.Unlock()
	last := int64(0)
	if len(l) > 0 {
		last = l[len(l)-1].ID
	}
	out := []feedItem{}
	if since <= 0 || since > last {
		return map[string]any{"last": last, "items": out}, nil
	}
	asked, quiet := false, false
	for _, f := range l {
		if f.ID <= since || f.Told {
			continue
		}
		if g, ok := a.feedFor(c.u, f); ok {
			if f.Event == "added" {
				if !asked {
					asked, quiet = true, a.quietOn() && a.btNotifies(c.r.Context(), c.u)
				}
				if quiet {
					continue
				}
			}
			g.ShowKey, g.GUID = "", ""
			out = append(out, g)
		}
	}
	return map[string]any{"last": last, "items": out}, nil
}

func (a *app) feedFor(u *user, f feedItem) (feedItem, bool) {
	if f.Event != "added" {
		return f, u.Owner // the DVR is the owner's
	}
	if !u.Owner && !a.st.has(u.ID, f.Key) {
		return f, false // not a title Plex gives them
	}
	switch f.Type {
	case "episode":
		var n int
		a.st.db.QueryRow(`SELECT count(*) FROM state WHERE user_id=? AND key=? AND (views>0 OR viewed_leaves>0)`, u.ID, f.ShowKey).Scan(&n)
		if n > 0 {
			return f, true
		}
	case "movie":
		var n int
		a.st.db.QueryRow(`SELECT count(*) FROM list_items i JOIN lists l ON l.id=i.list_id WHERE l.user_id=? AND l.kind='watchlist' AND (i.key=? OR (i.guid<>'' AND i.guid=?))`, u.ID, f.Key, f.GUID).Scan(&n)
		if n > 0 {
			f.Title = "From your watchlist"
			f.Text = fmt.Sprintf("%s is ready to watch.", trimAdded(f.Text))
			return f, true
		}
	}
	return f, u.Owner
}

func trimAdded(s string) string {
	if len(s) > 6 && s[:6] == "Added " {
		return s[6:]
	}
	return s
}
