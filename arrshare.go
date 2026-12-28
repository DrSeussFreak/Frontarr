package main

import (
	"context"
	"encoding/json"
	"log"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// One set of *arr apps. Once BackTrackarr is paired it keeps them: Frontarr
// reads them from it (and keeps a copy for when it isn't answering), sends
// any change made here to it, and hands over its own when they pair.

type arrCache struct {
	sync.Mutex
	at  time.Time
	got map[string]arrConn
}

var arrShare = &arrCache{}

func (s *arrCache) forget() {
	s.Lock()
	s.at, s.got = time.Time{}, nil
	s.Unlock()
}

type sharedArr struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Key   string `json:"key"`
	Adult bool   `json:"adult"`
	Slot  string `json:"slot"`
}

func arrTitle(name string) string {
	if name == "" {
		return name
	}
	r := []rune(name) // it may already have its capital, or not start with a letter
	return string(unicode.ToUpper(r[0])) + string(r[1:])
}

// pickShared keeps every app BackTrackarr has, each copy under its own
// name: "radarr" for the first, "radarr-2" for the one in its second place.
func pickShared(l []sharedArr) map[string]arrConn {
	out := map[string]arrConn{}
	for _, x := range l {
		if _, ok := arrApps[x.Kind]; !ok || x.URL == "" {
			continue
		}
		name := x.Kind
		if i := strings.LastIndexByte(x.Slot, '_'); i > 0 {
			if n, err := strconv.Atoi(x.Slot[i+1:]); err == nil {
				name += "-" + strconv.Itoa(n)
			}
		}
		if _, taken := out[name]; taken || x.Slot == "" { // an older BackTrackarr: next free name
			for n := 1; n <= 9; n++ {
				try := x.Kind
				if n > 1 {
					try += "-" + strconv.Itoa(n)
				}
				if _, t := out[try]; !t {
					name = try
					break
				}
			}
		}
		title := x.Name
		if title == name {
			title = ""
		}
		out[name] = arrConn{URL: x.URL, Key: x.Key, Title: title, Slot: x.Slot, Adult: x.Adult}
	}
	return out
}

func (a *app) arrs() map[string]arrConn {
	b := a.btk()
	if b.URL == "" {
		return a.ownArrs()
	}
	arrShare.Lock()
	defer arrShare.Unlock()
	if time.Since(arrShare.at) < time.Minute && arrShare.got != nil {
		out := map[string]arrConn{}
		for k, v := range arrShare.got {
			out[k] = v
		}
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var in struct {
		Apps  []sharedArr
		Proxy bool // it makes the calls itself, and keeps the keys
	}
	if err := b.call(ctx, "GET", "/api/arr/shared", url.Values{"keys": {"0"}}, &in); err != nil {
		arrShare.at = time.Now() // try again in a minute; the copy works meanwhile
		return a.ownArrs()
	}
	got := pickShared(in.Apps)
	for n, c := range got {
		if in.Proxy {
			c.Key, c.Proxy, c.btk = "", true, b
			got[n] = c
		}
	}
	// The first time BackTrackarr answers, it gets the apps connected here
	// that it doesn't have yet. Only once: after that, removing one there
	// removes it here too.
	if a.st.kv("arrs_given") == "" {
		ok := true
		for name, c := range a.ownArrs() {
			if _, have := got[name]; have || !arrKnown(name) {
				continue
			}
			if err := b.send(ctx, "POST", "/api/arr/shared", nil, map[string]any{"kind": arrKind(name), "slot": c.Slot, "url": c.URL, "key": c.Key}, &map[string]any{}); err != nil {
				log.Printf("handing %s to BackTrackarr: %v", name, err)
				ok = false
				continue
			}
			got[name] = c
		}
		if ok {
			a.st.setKV("arrs_given", "1")
		}
	}
	arrShare.at, arrShare.got = time.Now(), got
	j, _ := json.Marshal(got)
	a.st.setKV("arrs", string(j))
	out := map[string]arrConn{}
	for k, v := range got {
		out[k] = v
	}
	return out
}

// arrHandOver makes the next read hand BackTrackarr the apps connected here
// that it doesn't have yet (on pairing).
func (a *app) arrHandOver() {
	a.st.setKV("arrs_given", "")
	arrShare.forget()
}

// arrsShared tells whether the last read came from BackTrackarr.
func arrsShared() bool {
	arrShare.Lock()
	defer arrShare.Unlock()
	return arrShare.got != nil
}
