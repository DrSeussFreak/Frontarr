package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestReadAsk(t *testing.T) {
	for q, want := range map[string]string{
		"90s comedies under 2 hours":        "under 2 h|the 1990s|comedy",
		"unwatched horror films after 2015": "films|from 2015|not watched yet|horror",
		"best sci-fi movies from the 80s":   "films|the 1980s|best rated first|science fiction",
		"shows over 45 minutes":             "shows|over 45 min",
	} {
		p, unknown := readAsk(q)
		if got := strings.Join(p.said, "|"); got != want || len(unknown) > 0 {
			t.Errorf("%q: %q %v", q, got, unknown)
		}
	}
	if _, unknown := readAsk("zombie comedies"); strings.Join(unknown, ",") != "zombie" {
		t.Error(unknown)
	}
}

// The AI reading goes through BackTrackarr. Claude is used only after the
// owner's yes, and what comes back is only ever used as values in fixed SQL.
func TestAskAI(t *testing.T) {
	a, _, u, do := setup(t)
	sec := ""
	for _, s := range a.sections(u) {
		if s["type"] == "movie" && ownSection.MatchString(s["id"]) {
			sec = s["id"]
		}
	}
	if sec == "" {
		t.Skip("the stand-in Plex has no film library")
	}
	for _, r := range [][]any{{"ai1", "Big", 1988, 6240000}, {"ai2", "Heat", 1995, 10200000}, {"ai3", "Thief", 1981, 7380000}} {
		if _, err := a.st.db.Exec(`INSERT INTO items(key,section,type,title,sort_title,year,duration,thumb,art,show_key,show_title,season,episode,leaf_count,added_at) VALUES(?,?,'movie',?,?,?,?,'','','','',0,0,0,0)`, r[0], sec, r[1], r[1], r[2], r[3]); err != nil {
			t.Fatal(err)
		}
		a.st.db.Exec(`INSERT INTO state(user_id,key,views,offset,last_viewed,rating,viewed_leaves,run) VALUES(7,?,0,0,0,0,0,0)`, r[0])
	}
	a.st.db.Exec(`INSERT INTO tags VALUES('ai1','actor','Tom Hanks'),('ai1','genre','Comedy'),('ai2','genre','Crime')`)

	// Not connected: it says AI isn't there, and the no-AI reading still answers.
	if code, b := do("GET", "/api/ask?q=comedies&ai=1", nil); code != 200 || !strings.Contains(b, `"can_ai":false`) || !strings.Contains(b, "isn't connected") || !strings.Contains(b, `"ai1"`) {
		t.Fatal("not connected:", code, b)
	}

	var mu sync.Mutex
	var got []m
	reply := m{"filters": m{"kind": "movie", "people": []string{"Tom Hanks"}, "year_to": 1989}, "by": "Gemini"}
	bt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path != "/api/frontarr/ask" || r.Method != "POST" {
			w.WriteHeader(404)
			return
		}
		var in m
		json.NewDecoder(r.Body).Decode(&in)
		got = append(got, in)
		json.NewEncoder(w).Encode(reply)
	}))
	defer bt.Close()
	a.st.setKV("backtrackarr", `{"url":"`+bt.URL+`","key":"k"}`)

	// Without ai=1 nothing is sent anywhere.
	if code, b := do("GET", "/api/ask?q=tom+hanks+films", nil); code != 200 || len(got) != 0 || !strings.Contains(b, `"can_ai":true`) || !strings.Contains(b, `"unknown":["tom","hanks"]`) {
		t.Fatal("no AI asked for:", code, len(got), b)
	}
	code, b := do("GET", "/api/ask?q=tom+hanks+films+from+the+80s&ai=1", nil)
	if code != 200 || !strings.Contains(b, `"ai":"Gemini"`) || !strings.Contains(b, `"ai1"`) || strings.Contains(b, `"ai2"`) || !strings.Contains(b, "with Tom Hanks") {
		t.Fatal("AI reading:", code, b)
	}
	if len(got) != 1 || got[0]["allow_claude"] != false {
		t.Fatal("Claude was allowed without a yes:", got)
	}

	// Titles it names come back in its order, and only those in the library.
	reply = m{"filters": m{"titles": []string{"Thief", "Ronin", "Heat"}}, "by": "OpenAI"}
	if _, b = do("GET", "/api/ask?q=heist+films&ai=1", nil); !strings.Contains(b, `"ai":"OpenAI"`) || strings.Index(b, `"ai3"`) < 0 || strings.Index(b, `"ai3"`) > strings.Index(b, `"ai2"`) || strings.Contains(b, `"ai1"`) {
		t.Fatal("named titles:", b)
	}

	// A hostile reply can't reach the SQL: it is only a value.
	reply = m{"filters": m{"title": `x%' OR 1=1 --`, "genres": []string{`') OR 1=1 --`}}, "by": "Gemini"}
	if code, b = do("GET", "/api/ask?q=anything&ai=1", nil); code != 200 || !strings.Contains(b, `"results":[]`) {
		t.Fatal("hostile reply:", code, b)
	}

	// Only Claude is left: it is asked about, and only the yes sends allow_claude.
	reply = m{"needs_claude": true}
	if _, b = do("GET", "/api/ask?q=comedies&ai=1", nil); !strings.Contains(b, `"needs_claude":true`) || !strings.Contains(b, `"ai":""`) || !strings.Contains(b, `"ai1"`) {
		t.Fatal("needs Claude:", b)
	}
	if got[len(got)-1]["allow_claude"] != false {
		t.Fatal("allow_claude sent without a yes")
	}
	reply = m{"filters": m{"genres": []string{"Crime"}}, "by": "Claude"}
	if _, b = do("GET", "/api/ask?q=comedies&ai=1&claude=1", nil); got[len(got)-1]["allow_claude"] != true || !strings.Contains(b, `"ai":"Claude"`) || !strings.Contains(b, `"ai2"`) {
		t.Fatal("after the yes:", got[len(got)-1], b)
	}

	// Someone who isn't the owner can't say yes to Claude.
	tok, _ := a.st.newSession(8)
	r := httptest.NewRequest("GET", "/api/ask?q=comedies&ai=1&claude=1", nil)
	r.AddCookie(&http.Cookie{Name: "frontarr", Value: tok})
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	if got[len(got)-1]["allow_claude"] != false {
		t.Fatal("a guest's yes reached Claude:", w.Code, w.Body.String())
	}
}
