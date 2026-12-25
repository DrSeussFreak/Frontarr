package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Mylar3 kept in BackTrackarr: its address there has no path after the app's
// name, which BackTrackarr redirects unless it ends in a slash; and Mylar3
// lists wanted issues under "issues".
func TestMylarThroughBackTrackarr(t *testing.T) {
	_, _, _, ask := setup(t)
	arrShare.forget()
	defer arrShare.forget()
	mux := http.NewServeMux() // the same kind of route as BackTrackarr's
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(m{"version": "9.9"}) })
	mux.HandleFunc("GET /api/arr/shared", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(m{"proxy": true, "apps": []m{{"kind": "mylar", "name": "mylar", "url": "http://192.168.1.20:8090", "slot": "MYLAR"}}})
	})
	refused := false
	mux.HandleFunc("GET /api/frontarr/arr/{slot}/{path...}", func(w http.ResponseWriter, r *http.Request) {
		if refused { // a wrong key: Mylar3 still answers 200
			w.Write([]byte(`{"success": false, "error": {"code": 460, "message": "Incorrect API key"}}`))
			return
		}
		switch r.URL.Query().Get("cmd") {
		case "getIndex":
			w.Write([]byte(`{"success": true, "data": [{"ComicName": "Saga", "Status": "Active"}]}`))
		case "getWanted":
			w.Write([]byte(`{"issues": [{"ComicName": "Saga", "Issue_Number": "67"}, {"ComicName": "Saga", "Issue_Number": "68"}], "annuals": [{"ComicName": "Saga Annual"}]}`))
		default:
			w.WriteHeader(403)
		}
	})
	bt := httptest.NewServer(mux)
	defer bt.Close()
	if c, b := ask("POST", "/api/backtrackarr", m{"url": bt.URL, "key": "good"}); c != 200 {
		t.Fatal(c, b)
	}
	row := func() arrStatus {
		c, b := ask("GET", "/api/arr", nil)
		var rows []arrStatus
		json.Unmarshal([]byte(b), &rows)
		for _, r := range rows {
			if r.Name == "mylar" {
				return r
			}
		}
		t.Fatal("no Mylar3 row:", c, b)
		return arrStatus{}
	}
	if r := row(); !r.Connected || r.Error != "" || r.Missing != 3 || !strings.Contains(strings.Join(r.Facts, ","), "1 comic series") {
		t.Errorf("Mylar3 through BackTrackarr: %+v", r)
	}
	refused = true
	if r := row(); !strings.Contains(r.Error, "refused the API key saved in BackTrackarr") || strings.Contains(strings.Join(r.Facts, ","), "comic series") {
		t.Errorf("a wrong key should say so: %+v", r)
	}
}
