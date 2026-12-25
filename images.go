package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// imageCache keeps pictures from Plex on disk. A Plex picture's path changes
// when the picture does, so a kept file never goes stale.
type imageCache struct {
	dir  string
	slot chan struct{}
	pick chan struct{} // pictures to choose from: other sites can be slow, and mustn't hold up the rest
}

var imageSizes = map[string][2]string{"poster": {"400", "600"}, "still": {"480", "270"}, "art": {"1280", "720"}, "photo": {"1920", "1440"}, "choice": {"320", "320"}}

var imagePath = regexp.MustCompile(`^/library/(metadata|collections)/\d+/(thumb|art|composite)/\d+$`)

var onlineImage = regexp.MustCompile(`^https://(metadata|provider)-static\.plex\.tv/[A-Za-z0-9/_.-]+\.(jpg|jpeg|png)$`)

var noRedirects = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func newImages(dir string) (*imageCache, error) {
	return &imageCache{dir, make(chan struct{}, 4), make(chan struct{}, 6)}, os.MkdirAll(dir, 0o700)
}

func (c *imageCache) get(ctx context.Context, p *plexClient, path, kind string) (string, error) {
	size, ok := imageSizes[kind]
	name := hashToken(kind + path)
	path = p.strip(path)
	// The TV guide's pictures are on Plex's own picture sites.
	online := kind == "guide" && onlineImage.MatchString(path)
	// Pictures to choose from when editing a title: Plex fetches and shrinks them.
	choice := kind == "choice" && p.mark == "" && choiceImage(path)
	if !online && !choice && (!ok || !imagePath.MatchString(path)) {
		return "", errors.New("not a picture")
	}
	dir := filepath.Join(c.dir, name[:2])
	file := filepath.Join(dir, name)
	if _, err := os.Stat(file); err == nil {
		return file, nil
	}
	slot := c.slot
	if choice {
		slot = c.pick
	}
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	q := url.Values{"url": {path}, "width": {size[0]}, "height": {size[1]}, "minSize": {"1"}, "upscale": {"0"}}
	req, err := http.NewRequestWithContext(ctx, "GET", p.base+"/photo/:/transcode?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	client := p.http
	if online {
		if req, err = http.NewRequestWithContext(ctx, "GET", path, nil); err != nil {
			return "", err
		}
		client = noRedirects
	} else {
		p.headers(req.Header)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New("couldn't reach Plex")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("Plex answered HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "new-")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	n, err := io.Copy(f, io.LimitReader(resp.Body, 20<<20))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", errors.New("empty picture")
	}
	return file, os.Rename(f.Name(), file)
}
