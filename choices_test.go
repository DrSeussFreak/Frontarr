package main

import (
	"net/url"
	"testing"
)

func TestChoiceSrc(t *testing.T) {
	src := func(p string) string { return "/img?k=choice&p=" + url.QueryEscape(p) }
	const small, orig = "https://image.tmdb.org/t/p/w342/a.jpg", "https://image.tmdb.org/t/p/original/a.jpg"
	resized := func(p string) string { return "https://images.plex.tv/photo?size=medium-240&url=" + url.QueryEscape(p) }
	for _, x := range []struct {
		name string
		from []string
		want string
	}{
		{"through Plex's resizer", []string{resized(orig)}, src(small)},
		{"an unknown preview falls back to the picture", []string{"https://elsewhere.example/a.jpg", orig}, src(small)},
		{"no preview", []string{"", "https://metadata-static.plex.tv/a/b.jpg"}, src("https://metadata-static.plex.tv/a/b.jpg")},
		{"Plex's own file", []string{"/library/metadata/5/file?url=upload%3A%2F%2Fposters%2Fabc"}, src("/library/metadata/5/file?url=upload%3A%2F%2Fposters%2Fabc")},
		{"the resizer can't reach other places", []string{resized("https://elsewhere.example/a.jpg"), resized("http://127.0.0.1/a"), resized("file:///etc/passwd")}, ""},
		{"the resizer inside itself", []string{resized(resized(orig))}, ""},
		{"other sites", []string{"https://elsewhere.example/a.jpg", "upload://posters/abc"}, ""},
	} {
		if got := choiceSrc(x.from...); got != x.want {
			t.Errorf("%s: got %q, want %q", x.name, got, x.want)
		}
	}
}
