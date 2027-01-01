package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

// While BackTrackarr notifies a person, Frontarr doesn't as well: the same
// news would come twice. The owner can switch that off (Settings,
// Notifications). Frontarr still speaks up when BackTrackarr can't: when it
// isn't answering, for people it doesn't notify, and about recordings it
// didn't take over.

const quietKey = "bt_quiet" // "off": send both

func (a *app) quietOn() bool { return a.st.kv(quietKey) != "off" }

var btNotifies = struct {
	sync.Mutex
	by map[string]notifies
}{by: map[string]notifies{}}

type notifies struct {
	yes bool
	at  time.Time // of the last answer
}

const (
	notifiesFresh = 3 * time.Minute  // how old an answer may be before it's asked again
	notifiesKeep  = 10 * time.Minute // how long it holds while BackTrackarr doesn't answer
)

// btNotifies asks BackTrackarr whether its notices reach this person. One
// that is too old to say, or isn't there, doesn't.
func (a *app) btNotifies(ctx context.Context, u *user) bool {
	b := a.btkFor(u)
	if b.URL == "" {
		return false
	}
	who := fmt.Sprint(b.URL, "|", b.As)
	btNotifies.Lock()
	n := btNotifies.by[who]
	btNotifies.Unlock()
	if time.Since(n.at) < notifiesFresh {
		return n.yes
	}
	c, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	var me struct {
		Notifies bool `json:"notifies"`
	}
	err := b.call(c, "GET", "/api/me", nil, &me)
	if he, ok := err.(httpErr); err != nil && !(ok && he.code == 403) { // 403: nobody there is this person
		return n.yes && time.Since(n.at) < notifiesKeep
	}
	btNotifies.Lock()
	btNotifies.by[who] = notifies{me.Notifies, time.Now()}
	btNotifies.Unlock()
	return me.Notifies
}

// handRecording gives a recording's news to BackTrackarr, which doesn't see
// recordings end. false: Frontarr tells it itself.
func (a *app) handRecording(e event) bool {
	if !a.quietOn() {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	in := map[string]any{"event": "recorded", "title": "Recording finished", "description": e.Text, "show": e.show, "movie": e.movie}
	if e.Event == "recordfail" {
		in["event"], in["title"] = "record_failed", "Recording failed"
	}
	var out struct {
		Taken bool `json:"taken"`
	}
	if err := a.btkFor(&user{Owner: true}).send(ctx, "POST", "/api/frontarr/notify", nil, in, &out); err != nil {
		log.Printf("recording news: BackTrackarr didn't take it, so Frontarr tells it: %v", err)
		return false
	}
	return out.Taken
}

func (a *app) quietState(c *call) (any, error) {
	on, paired := a.quietOn(), a.btk().URL != ""
	return map[string]bool{"on": on, "paired": paired, "now": on && paired && a.btNotifies(c.r.Context(), c.u)}, nil
}

func (a *app) quietSet(c *call) (any, error) {
	var in struct {
		On *bool `json:"on"`
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.On == nil {
		return nil, bad("On or off?")
	}
	v := "off"
	if *in.On {
		v = ""
	}
	if err := a.st.setKV(quietKey, v); err != nil {
		return nil, err
	}
	return a.quietState(c)
}

func (a *app) quietRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/notifications/quiet", a.api(true, ownerOnly(a.quietState)))
	m.HandleFunc("POST /api/notifications/quiet", a.api(true, ownerOnly(a.quietSet)))
}
