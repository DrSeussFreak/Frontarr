package main

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"time"
)

// ---- how the link with BackTrackarr is doing, both ways ----
//
// This server reaches BackTrackarr, and BackTrackarr reaches this server:
// Connections shows both. BackTrackarr says how its side looks at
// /api/frontarr/status (an older BackTrackarr doesn't, and then only this
// side is shown). After three checks in a row without an answer the owner
// gets a notification, and another when it is back. Playing never waits for
// any of this.

// btkBack is BackTrackarr's own view of the link.
type btkBack struct {
	Paired  bool   `json:"paired"`
	Reaches bool   `json:"reaches"`           // BackTrackarr reaches this Frontarr
	Using   string `json:"using,omitempty"`   // at Frontarr's "home" or "away" address
	Problem string `json:"problem,omitempty"` // why not, in BackTrackarr's words
	Heard   int64  `json:"heard"`             // when this server last called there
	Since   int64  `json:"since,omitempty"`   // not reaching since
}

// btkBackNow asks BackTrackarr. nil: it didn't say (older, or not answering).
func (b btkConn) backNow(ctx context.Context) *btkBack {
	var out btkBack
	if b.call(ctx, "GET", "/api/frontarr/status", nil, &out) != nil {
		return nil
	}
	return &out
}

// line says it in a sentence for Connections; warn marks one to look at.
func (k *btkBack) line() (text string, warn bool) {
	switch {
	case k == nil:
		return "", false
	case k.Reaches && k.Using == "away":
		return "BackTrackarr reaches this Frontarr at its away address.", false
	case k.Reaches:
		return "BackTrackarr reaches this Frontarr too.", false
	case !k.Paired:
		return "BackTrackarr has no key for this Frontarr, so Play in Frontarr and its Health page can't use it. Pair again to give it one.", true
	}
	p := k.Problem
	if p == "" {
		p = "It doesn't answer."
	}
	return "BackTrackarr can't reach this Frontarr: " + p + " Check “This Frontarr at home” below.", true
}

const btkMisses = 3 // checks in a row before the owner hears of it

var btkLink struct {
	sync.Mutex
	misses int
}

// btkWatch is the regular check from this side. It tells the owner once
// when BackTrackarr has stopped answering, and once when it is back. The
// error is why it didn't answer this time.
func (a *app) btkWatch(ctx context.Context) error {
	b := a.btk()
	if b.URL == "" || b.Key == "" {
		btkLink.Lock()
		btkLink.misses = 0
		btkLink.Unlock()
		a.st.setKV("backtrackarr_gone", "")
		return nil
	}
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var me map[string]any
	err := b.call(c, "GET", "/api/me", nil, &me)
	ok := err == nil
	btkLink.Lock()
	if ok {
		btkLink.misses = 0
	} else {
		btkLink.misses++
	}
	misses := btkLink.misses
	btkLink.Unlock()
	gone := a.st.kv("backtrackarr_gone")
	switch {
	case ok && gone != "":
		a.st.setKV("backtrackarr_gone", "")
		a.feedSay("btback", "BackTrackarr is back", "It answers again. What was changed here meanwhile has been sent.")
	case !ok && gone == "" && misses >= btkMisses:
		a.st.setKV("backtrackarr_gone", strconv.FormatInt(time.Now().Unix(), 10))
		a.feedSay("btgone", "BackTrackarr isn't answering", "Playing carries on. History, Calendar, For you, requests and auto-delete wait until it is back, and changes made here are kept and sent then.")
	}
	return err
}

// feedSay puts a notice of this server's own in the apps' feed. The owner
// gets it (see feedFor).
func (a *app) feedSay(ev, title, text string) {
	feedMu.Lock()
	defer feedMu.Unlock()
	l := a.feed()
	f := feedItem{ID: 1, Event: ev, Title: title, Text: text, At: time.Now().Unix()}
	if len(l) > 0 {
		f.ID = l[len(l)-1].ID + 1
	}
	if l = append(l, f); len(l) > feedMax {
		l = l[len(l)-feedMax:]
	}
	j, _ := json.Marshal(l)
	a.st.setKV("feed", string(j))
}
