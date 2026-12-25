package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const aPNG = "\x89PNG\r\n\x1a\n and the rest of a picture"

// picturesFrom sends every request for a poster to h, with short waits.
func picturesFrom(t *testing.T, h http.HandlerFunc) *httptest.Server {
	srv := httptest.NewServer(h)
	was := posterClient
	posterClient = &http.Client{Timeout: 5 * time.Second, CheckRedirect: was.CheckRedirect, Transport: &http.Transport{
		DialTLSContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return net.Dial("tcp", srv.Listener.Addr().String())
		},
		ResponseHeaderTimeout: 200 * time.Millisecond}}
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close(); posterClient = was })
	return srv
}

func TestPostersAreKeptAndAskedForOnce(t *testing.T) {
	var asked atomic.Int32
	picturesFrom(t, func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		time.Sleep(50 * time.Millisecond)
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte(aPNG))
	})
	s := newPosters(t.TempDir())
	var all sync.WaitGroup
	for range 20 {
		all.Add(1)
		go func() {
			defer all.Done()
			f, err := s.get(context.Background(), "https://image.tmdb.org/t/p/w342/a.png")
			if b, _ := os.ReadFile(f); err != nil || string(b) != aPNG {
				t.Error("the poster:", err, len(b))
			}
		}()
	}
	all.Wait()
	if n := asked.Load(); n != 1 {
		t.Error("one poster was asked for", n, "times")
	}
}

// A page that stops waiting doesn't throw away what was begun.
func TestAPosterThatWasBegunIsFinished(t *testing.T) {
	var asked atomic.Int32
	picturesFrom(t, func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		time.Sleep(100 * time.Millisecond)
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte(aPNG))
	})
	s := newPosters(t.TempDir())
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer stop()
	if _, err := s.get(ctx, "https://image.tmdb.org/b.png"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("it should have stopped waiting:", err)
	}
	if _, err := s.get(context.Background(), "https://image.tmdb.org/b.png"); err != nil || asked.Load() != 1 {
		t.Fatal("asked again:", asked.Load(), err)
	}
}

func TestAStuckPictureServerIsAskedAgain(t *testing.T) {
	var asked atomic.Int32
	picturesFrom(t, func(w http.ResponseWriter, r *http.Request) {
		if asked.Add(1) < 3 { // no answer, twice
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte(aPNG))
	})
	if _, err := newPosters(t.TempDir()).get(context.Background(), "https://image.tmdb.org/c.png"); err != nil || asked.Load() != 3 {
		t.Fatal(asked.Load(), err)
	}
}

// Only what really is a picture is kept: it is served from this address.
func TestOnlyPicturesAreKept(t *testing.T) {
	a, _, _, owner := setup(t)
	picturesFrom(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("<html><script>alert(1)</script></html>"))
		case "/drawing.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Write([]byte("<svg/>"))
		case "/good.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte(aPNG))
		case "/away.png":
			http.Redirect(w, r, "https://image.tmdb.org/good.png", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	})
	for p, want := range map[string]int{"page.png": 404, "drawing.svg": 404, "away.png": 404, "none.png": 404, "good.png": 200} {
		code, b := owner("GET", "/api/explore/img?u="+url.QueryEscape("https://image.tmdb.org/"+p), nil)
		if code != want || code == 200 && b != aPNG {
			t.Errorf("%s: %d, want %d", p, code, want)
		}
	}
	if kept, _ := filepath.Glob(filepath.Join(a.posters.dir, "??", "*")); len(kept) != 1 {
		t.Error("kept:", kept)
	}
}

func TestPostersNobodyLooksAtGo(t *testing.T) {
	s := newPosters(t.TempDir())
	for name, age := range map[string]time.Duration{"old": posterKeep + time.Hour, "new": time.Hour} {
		f := filepath.Join(s.dir, "ab", name)
		if err := keepPoster(f, []byte(aPNG)); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(f, time.Now().Add(-age), time.Now().Add(-age))
	}
	s.clean()
	if kept, _ := filepath.Glob(filepath.Join(s.dir, "ab", "*")); len(kept) != 1 || !strings.HasSuffix(kept[0], "new") {
		t.Error("kept:", kept)
	}
}

func TestPostersOfAPageAreBegunAhead(t *testing.T) {
	picturesFrom(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte(aPNG))
	})
	s := newPosters(t.TempDir())
	s.ahead([]string{"https://image.tmdb.org/1.png", "https://image.tmdb.org/2.png", "https://image.tmdb.org/3.png"})
	for range 100 {
		if kept, _ := filepath.Glob(filepath.Join(s.dir, "??", "[0-9a-zA-Z]*")); len(kept) == 3 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the posters weren't fetched ahead")
}
