package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// posterStore fetches Explore's posters from the services' picture servers
// and keeps them on disk. Those servers can be slow to answer, so:
//   - a poster is kept, and comes at once the next time, for everyone;
//   - one that was begun is finished, also when the page stopped waiting
//     (scrolled past, or asking again): the next request finds it;
//   - a server that doesn't answer in time is asked again on a new connection;
//   - the posters of a page are begun when the page is asked for.
type posterStore struct {
	dir  string
	slot chan struct{} // for posters a page is waiting for
	soon chan struct{} // for posters begun ahead of time
	warm bool          // begin them ahead of time

	mu      sync.Mutex
	coming  map[string]*comingPoster
	cleaned time.Time
}

type comingPoster struct {
	done chan struct{}
	err  error
}

const (
	posterTries = 3
	posterKeep  = 60 * 24 * time.Hour // a poster nobody looked at for this long goes
	posterMost  = 8 << 20
)

var errNoPoster = errors.New("not a picture")

// posterClient uses several plain connections and not one shared HTTP/2
// connection, so a connection that hangs holds up one poster and not all.
var posterClient = &http.Client{
	Timeout:       20 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   4 * time.Second,
		ResponseHeaderTimeout: 4 * time.Second,
		MaxIdleConnsPerHost:   12,
		IdleConnTimeout:       2 * time.Minute,
	},
}

func newPosters(dir string) *posterStore {
	return &posterStore{dir: dir, slot: make(chan struct{}, 8), soon: make(chan struct{}, 4), warm: true, coming: map[string]*comingPoster{}}
}

// get gives the file with the poster at this address, which the caller has
// checked (exploreHosts).
func (s *posterStore) get(ctx context.Context, addr string) (string, error) {
	return s.from(ctx, addr, s.slot)
}

func (s *posterStore) from(ctx context.Context, addr string, slot chan struct{}) (string, error) {
	name := hashToken("explore" + addr)
	file := filepath.Join(s.dir, name[:2], name)
	if fi, err := os.Stat(file); err == nil {
		if now := time.Now(); now.Sub(fi.ModTime()) > 24*time.Hour {
			os.Chtimes(file, now, now) // still looked at
		}
		return file, nil
	}
	// Wait for a turn first: one scrolled past before its turn is never begun.
	select {
	case slot <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	s.mu.Lock()
	p := s.coming[name]
	if p != nil {
		<-slot // someone else is fetching it
	} else {
		p = &comingPoster{done: make(chan struct{})}
		s.coming[name] = p
		go func() {
			p.err = s.fetch(addr, file)
			s.mu.Lock()
			delete(s.coming, name)
			s.mu.Unlock()
			close(p.done)
			<-slot
			s.clean()
		}()
	}
	s.mu.Unlock()
	select {
	case <-p.done:
		return file, p.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// ahead begins the posters of a page that was just asked for.
func (s *posterStore) ahead(addrs []string) {
	if s == nil || !s.warm || len(addrs) == 0 {
		return
	}
	go func() {
		ctx, stop := context.WithTimeout(context.Background(), time.Minute)
		defer stop()
		var all sync.WaitGroup
		for _, addr := range addrs {
			all.Add(1)
			go func() { defer all.Done(); s.from(ctx, addr, s.soon) }()
		}
		all.Wait()
	}()
}

func (s *posterStore) fetch(addr, file string) (err error) {
	if _, e := os.Stat(file); e == nil { // came while waiting for a turn
		return nil
	}
	for n := 0; n < posterTries; n++ {
		var b []byte
		if b, err = askPoster(addr); err == nil {
			return keepPoster(file, b)
		}
		if errors.Is(err, errNoPoster) {
			return err
		}
	}
	return err
}

func askPoster(addr string) ([]byte, error) {
	req, err := http.NewRequest("GET", addr, nil)
	if err != nil {
		return nil, errNoPoster
	}
	req.Header.Set("User-Agent", "Frontarr")
	resp, err := posterClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("the picture server answered HTTP %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); resp.StatusCode != 200 || !strings.HasPrefix(ct, "image/") || strings.Contains(ct, "svg") {
		return nil, errNoPoster
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, posterMost+1))
	if err != nil {
		return nil, err
	}
	// What it says it is isn't enough: it is served from this address, so
	// only something that really is a picture is kept.
	if len(b) > posterMost || !strings.HasPrefix(http.DetectContentType(b), "image/") {
		return nil, errNoPoster
	}
	return b, nil
}

func keepPoster(file string, b []byte) error {
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "new-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = io.Copy(f, bytes.NewReader(b))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), file)
}

// clean takes away posters nobody looked at for a long time, once a day.
func (s *posterStore) clean() {
	s.mu.Lock()
	due := time.Since(s.cleaned) > 24*time.Hour
	if due {
		s.cleaned = time.Now()
	}
	s.mu.Unlock()
	if !due {
		return
	}
	files, _ := filepath.Glob(filepath.Join(s.dir, "??", "*"))
	gone := 0
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil && fi.Mode().IsRegular() && time.Since(fi.ModTime()) > posterKeep && os.Remove(f) == nil {
			gone++
		}
	}
	if gone > 0 {
		log.Printf("explore: %d posters nobody looked at for a while were removed", gone)
	}
}
