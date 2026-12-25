package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPlayerText(t *testing.T) {
	pt := part{Stream: []stream{
		{ID: 1, Type: 2, Gain: -7.5, Peak: 0.98},
		{ID: 2, Type: 3, Codec: "srt", Key: "/library/streams/2"},
		{ID: 3, Type: 3, Codec: "pgs", Key: "/library/streams/3"},
		{ID: 4, Type: 3, Codec: "srt"}, // inside the file: Plex burns it in
		{ID: 5, Type: 4, Codec: "LRC", Key: "/library/streams/5"},
	}}
	if !textSub(pt.Stream[1]) || textSub(pt.Stream[2]) || textSub(pt.Stream[3]) {
		t.Fatal("only words in their own file are drawn by the player")
	}
	if l := soundInfo(pt); l == nil || l["gain"] != num(-7.5) {
		t.Fatalf("loudness: %v", l)
	}
	if l := lyricsOf(pt); l == nil || l["synced"] != true || l["codec"] != "lrc" {
		t.Fatalf("lyrics: %v", l)
	}
	if soundInfo(part{}) != nil || lyricsOf(part{}) != nil {
		t.Fatal("nothing measured, nothing said")
	}
	for q, want := range map[string]int{"": 0, "320": 320, "128": 128, "9999": 0, "x": 0} {
		if musicQuality(q) != want {
			t.Fatalf("quality %q", q)
		}
	}
	if !regexpDigits("123") || regexpDigits("") || regexpDigits("1a") || regexpDigits("../1") {
		t.Fatal("stream ids are digits only")
	}
}

func TestPlayerLyricsMixAndLoudness(t *testing.T) {
	_, f, _, do := setup(t)
	s := "0123456789abcdef0123456789abcdef"
	f.extra = func(w http.ResponseWriter, r *http.Request) bool {
		track := func(k, title string) m {
			return m{"ratingKey": k, "type": "track", "title": title, "librarySectionID": "3", "duration": 200000, "parentTitle": "Volume One", "grandparentTitle": "The Tin Larks", "grandparentRatingKey": "60", "parentThumb": "/t",
				"Media": []m{{"audioCodec": "flac", "container": "flac", "bitrate": 900, "Part": []m{{"id": 7, "key": "/library/parts/7/1/file.flac", "container": "flac",
					"Stream": []m{{"id": 40, "streamType": 2, "gain": -6.5, "albumGain": -5, "loudness": -11.5, "peak": 0.9}, {"id": 55, "streamType": 4, "codec": "lrc", "key": "/library/streams/55"}}}}}}}
		}
		switch r.URL.Path {
		case "/library/metadata/6011":
			json.NewEncoder(w).Encode(m{"MediaContainer": m{"Metadata": []m{track("6011", "Part 1")}}})
		case "/library/streams/55":
			w.Write([]byte("[00:01.00]Hello\n[00:03.50]there\n"))
		case "/library/metadata/6011/nearest":
			json.NewEncoder(w).Encode(m{"MediaContainer": m{"Metadata": []m{track("6012", "Part 2"), track("6011", "Part 1"), track("6013", "Part 3")}}})
		default:
			return false
		}
		return true
	}
	want := func(method, path string, body any, parts ...string) {
		t.Helper()
		code, b := do(method, path, body)
		for _, p := range parts {
			if code != 200 || !strings.Contains(b, p) {
				t.Errorf("%s: %d, no %s in %.400s", path, code, p, b)
			}
		}
	}
	// The original, with what Plex measured and where the lyrics are.
	want("POST", "/api/listen/6011", m{"session": s}, `/stream/library/parts/7/1/file.flac`, `"gain":-6.5`, `"albumGain":-5`, `"lyrics":{"codec":"lrc","id":55,"synced":true}`, `"converted":false`)
	// A smaller copy when asked for.
	want("POST", "/api/listen/6011", m{"session": s, "quality": "128"}, `maxAudioBitrate=128`, `"converted":true`)
	want("GET", "/api/text/6011/55", nil, `[00:01.00]Hello`, `"codec":"lrc"`)
	// Only this song's own streams are handed over.
	if code, _ := do("GET", "/api/text/6011/56", nil); code != 404 {
		t.Errorf("another stream: %d", code)
	}
	// Songs that sound alike, this one first and never twice.
	code, b := do("GET", "/api/mix/6011", nil)
	if code != 200 || !strings.Contains(b, `"sonic":true`) || strings.Count(b, `"key":"6011"`) != 1 || !strings.Contains(b, `"tracks":[{"key":"6011"`) || !strings.Contains(b, `"key":"6013"`) {
		t.Errorf("mix: %d %.500s", code, b)
	}
	if code, _ := do("GET", "/api/mix/1", nil); code != 400 {
		t.Errorf("a film is no seed for a mix: %d", code)
	}
}

func TestPlayerDrawsTextSubtitles(t *testing.T) {
	_, f, _, do := setup(t)
	s := "0123456789abcdef0123456789abcdef"
	kind := "mp4"
	f.extra = func(w http.ResponseWriter, r *http.Request) bool {
		switch r.URL.Path {
		case "/library/metadata/1":
			json.NewEncoder(w).Encode(m{"MediaContainer": m{"Metadata": []m{{"ratingKey": "1", "type": "movie", "title": "Harbour Lights", "duration": 6000000, "librarySectionID": "1",
				"Media": []m{{"videoCodec": "h264", "audioCodec": "aac", "container": kind, "videoFrameRate": "24p", "Part": []m{{"id": 900, "key": "/library/parts/1/1/file." + kind, "container": kind, "indexes": "sd",
					"Stream": []m{{"id": 1, "streamType": 2, "selected": true}, {"id": 9, "streamType": 3, "codec": "srt", "key": "/library/streams/9", "selected": true}}}}}}}}}})
		case "/library/streams/9":
			w.Write([]byte("1\n00:00:01,000 --> 00:00:02,000\nHello\n"))
		default:
			return false
		}
		return true
	}
	// The player draws the words, so the file still plays as it is.
	code, b := do("POST", "/api/play/1", m{"session": s, "text": true})
	if code != 200 || !strings.Contains(b, `"text":{"codec":"srt","id":9}`) || !strings.Contains(b, `"direct":true`) || !strings.Contains(b, `"previews":"/stream/library/parts/900/indexes/sd/"`) || !strings.Contains(b, `"frameRate":"24p"`) {
		t.Errorf("text subtitles: %d %.600s", code, b)
	}
	// A player that can't: Plex burns them in, as before.
	code, b = do("POST", "/api/play/1", m{"session": s})
	if code != 200 || strings.Contains(b, `"text"`) || !strings.Contains(b, "subtitles=burn") {
		t.Errorf("burnt in: %d %.600s", code, b)
	}
	// Converted video with drawn subtitles: Plex leaves them off the picture.
	kind = "mkv"
	code, b = do("POST", "/api/play/1", m{"session": s, "text": true})
	if code != 200 || !strings.Contains(b, "subtitles=none") || !strings.Contains(b, `"text"`) {
		t.Errorf("converted: %d %.600s", code, b)
	}
	if code, b := do("GET", "/api/text/1/9", nil); code != 200 || !strings.Contains(b, "Hello") {
		t.Errorf("the words: %d %s", code, b)
	}
}

// TestPlayerDemo runs the app with a film and three songs that really play,
// for trying the player by hand:
//
//	FRONTARR_PLAYER_DEMO=127.0.0.1:8798 FRONTARR_DEMO_VIDEO=/path/to/a.mp4 go test -run TestPlayerDemo -timeout 0
func TestPlayerDemo(t *testing.T) {
	addr := os.Getenv("FRONTARR_PLAYER_DEMO")
	if addr == "" {
		t.Skip("only on request")
	}
	a, f, _, _ := setup(t)
	video, _ := os.ReadFile(os.Getenv("FRONTARR_DEMO_VIDEO"))
	tone := func(hz float64, secs int) []byte { // a WAV file of one note
		const rate = 22050
		n := rate * secs
		b := bytes.NewBuffer(nil)
		b.WriteString("RIFF")
		binary.Write(b, binary.LittleEndian, uint32(36+2*n))
		b.WriteString("WAVEfmt ")
		for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
			binary.Write(b, binary.LittleEndian, v)
		}
		b.WriteString("data")
		binary.Write(b, binary.LittleEndian, uint32(2*n))
		for i := range n {
			binary.Write(b, binary.LittleEndian, int16(9000*math.Sin(2*math.Pi*hz*float64(i)/rate)))
		}
		return b.Bytes()
	}
	songs := map[string][]byte{"6011": tone(330, 30), "6012": tone(440, 30), "6013": tone(550, 30)}
	track := func(k string) m {
		return m{"ratingKey": k, "type": "track", "title": "Part " + k[3:], "librarySectionID": "3", "duration": 30000, "parentTitle": "Volume One", "parentRatingKey": "601", "grandparentTitle": "The Tin Larks", "grandparentRatingKey": "60",
			"Media": []m{{"audioCodec": "flac", "container": "flac", "bitrate": 353, "Part": []m{{"id": 7, "key": "/library/parts/7/" + k + "/file.flac", "container": "flac",
				"Stream": []m{{"id": 40, "streamType": 2, "gain": -6.0 - float64(k[3]-'1')*3, "albumGain": -7, "loudness": -12}, {"id": 55, "streamType": 4, "codec": "lrc", "key": "/library/streams/55"}}}}}}}
	}
	f.extra = func(w http.ResponseWriter, r *http.Request) bool {
		p := r.URL.Path
		switch {
		case p == "/library/metadata/1":
			json.NewEncoder(w).Encode(m{"MediaContainer": m{"Metadata": []m{{"ratingKey": "1", "type": "movie", "title": "Harbour Lights", "duration": 40000, "librarySectionID": "1",
				"Media": []m{{"videoCodec": "h264", "audioCodec": "aac", "container": "mp4", "videoFrameRate": "24p", "Part": []m{{"id": 900, "key": "/library/parts/1/1/file.mp4", "container": "mp4", "indexes": "sd",
					"Stream": []m{{"id": 1, "streamType": 2, "selected": true, "displayTitle": "English (AAC Stereo)"}, {"id": 9, "streamType": 3, "codec": "srt", "key": "/library/streams/9", "selected": true, "displayTitle": "English (SRT External)"}}}}}}}}}})
		case p == "/library/streams/9":
			for i := range 20 {
				fmt.Fprintf(w, "%d\n00:00:%02d,000 --> 00:00:%02d,500\n<i>Line said at %d seconds</i>\n\n", i+1, i*2, i*2+1, i*2)
			}
		case p == "/library/parts/1/1/file.mp4":
			http.ServeContent(w, r, "file.mp4", time.Time{}, bytes.NewReader(video))
		case strings.HasPrefix(p, "/library/parts/900/indexes/sd/"):
			ms, _ := strconv.Atoi(path.Base(p))
			img := image.NewRGBA(image.Rect(0, 0, 160, 90))
			for i := range 160 * 90 {
				img.Set(i%160, i/160, color.RGBA{uint8(40 + ms/200), 60, uint8(200 - ms/250), 255})
			}
			png.Encode(w, img)
		case strings.HasPrefix(p, "/library/parts/7/") && songs[path.Base(path.Dir(p))] != nil:
			w.Header().Set("Content-Type", "audio/wav")
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(songs[path.Base(path.Dir(p))]))
		case songs[path.Base(p)] != nil && path.Dir(p) == "/library/metadata":
			json.NewEncoder(w).Encode(m{"MediaContainer": m{"Metadata": []m{track(path.Base(p))}}})
		case p == "/library/streams/55":
			for i := range 15 {
				fmt.Fprintf(w, "[00:%02d.00]Sung at %d seconds\n", i*2, i*2)
			}
		case strings.HasSuffix(p, "/nearest"):
			json.NewEncoder(w).Encode(m{"MediaContainer": m{"Metadata": []m{track("6012"), track("6013")}}})
		default:
			return false
		}
		return true
	}
	tok, _ := a.st.newSession(7)
	h := a.handler()
	t.Fatal(http.ListenAndServe(addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("Cookie")
		r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
		if r.URL.Path == "/api/me" {
			http.SetCookie(w, &http.Cookie{Name: "frontarr", Value: tok, Path: "/"})
		}
		h.ServeHTTP(w, r)
	})))
}
