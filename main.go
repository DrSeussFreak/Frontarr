// Frontarr is a front end for a Plex server with its own copy of the
// library's data.
package main

import (
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	dropRoot()
	mindMemory()
	// The data holds Plex sign-ins, so by default it lives in this computer's
	// own app folder, not next to the code, which may be a synced folder.
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			log.Fatal(err)
		}
		dir = filepath.Join(base, "Frontarr")
	}
	st, err := openStore(dir)
	if err != nil {
		log.Fatal(err)
	}
	a, err := newApp(st, dir)
	if err != nil {
		log.Fatal(err)
	}
	a.loadZone()
	if len(os.Args) > 2 && os.Args[1] == "probe" {
		probe(a, os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "export" {
		exportSetup(a)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "check" {
		check(a)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "rules" {
		tryRules(a)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "filters" {
		filters(a)
		return
	}
	go func() {
		if err := a.st.refreshFacts(); err != nil {
			log.Printf("refresh facts: %v", err)
		}
		a.copyOften()
	}()
	a.chooseAddress(context.Background())
	go a.watchAddress()
	go a.trackOften()
	go a.liveOften(context.Background()) // Plex says what happens as it happens; trackOften stays as the net under it
	go a.btListsOften()
	go a.btkKeepOften()  // find BackTrackarr again when it moves
	go a.mirrorOften()   // smart playlists kept on Plex
	go a.continueOften() // Continue watching ready before Home is opened
	go a.guideOften()    // the TV guide ready before it is opened
	go a.warmLists()     // the lists page ready before it is first opened
	if os.Getenv("EXIT_WITH_PARENT") != "" {
		// The Mac app holds our input open; when the app is gone, so are we.
		go func() {
			io.Copy(io.Discard, os.Stdin)
			os.Exit(0)
		}()
	}
	addr := env("LISTEN", "127.0.0.1:8788")
	log.Printf("Frontarr %s on http://%s", version, addr)
	srv := &http.Server{Addr: addr, Handler: a.handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	log.Fatal(srv.ListenAndServe())
}

func newApp(st *store, dir string) (*app, error) {
	id, err := st.clientID()
	if err != nil {
		return nil, err
	}
	im, err := newImages(filepath.Join(dir, "images"))
	if err != nil {
		return nil, err
	}
	a := &app{st: st, clientID: id, images: im, posters: newPosters(filepath.Join(dir, "images", "explore")), pins: map[string]*pending{}, lost: make(chan struct{}, 1), live: newLive()}
	a.hooks.playing, a.hooks.seen, a.hooks.soon = map[string]string{}, map[string]time.Time{}, map[string]bool{}
	a.copier = &copier{st: st, images: im, plexOf: a.plex, shared: a.sharedClients, after: a.tellAdded}
	a.copier.ended = func(u *user, full bool, err error) {
		a.syncDirty()
		what := "Copied changes from Plex"
		if full {
			what = "Copied everything from Plex again"
		}
		if err != nil {
			what = "The copy from Plex stopped: " + err.Error()
		}
		a.remember("copy", u.Name, what, err == nil)
	}
	return a, nil
}

// copyDue: the last copy, or try, is over six hours old. A copy that a restart
// cut short after the libraries were in is finished soon after the start.
func (a *app) copyDue(u *user) bool {
	tried := a.tried[u.ID]
	if tried == 0 && a.st.kv(copyOpen(u.ID)) != "" {
		return true
	}
	return time.Since(time.Unix(max(u.CopiedAt, tried), 0)) > 6*time.Hour
}

// copyOften refreshes everybody's copy every six hours.
func (a *app) copyOften() {
	for {
		time.Sleep(time.Minute)
		us, err := a.st.users()
		if err != nil {
			continue
		}
		for _, u := range us {
			if a.copyDue(u) && a.copier.start(u, false) {
				if a.tried == nil {
					a.tried = map[int64]int64{}
				}
				a.tried[u.ID] = time.Now().Unix()
				break
			}
		}
	}
}
