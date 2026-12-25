package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"time"
)

// hello lets an app that lost this server find it again at another address.
// The app names its sign-in by the first 16 letters of its hash and sends a
// random number; only a server that knows that sign-in can answer, and the
// sign-in itself is not sent until it has.
func (a *app) hello(w http.ResponseWriter, r *http.Request) {
	id, n := r.URL.Query().Get("id"), r.URL.Query().Get("n")
	if id == "" && n == "" { // asked with nothing: say what this is, so BackTrackarr can find it
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, `{"app":"frontarr"}`)
		return
	}
	b, err := hex.DecodeString(id + n)
	if err != nil || len(b) != 8+16 || len(id) != 16 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var h string
	if a.st.db.QueryRow(`SELECT hash FROM sessions WHERE hash>=? AND hash<? AND expires>?`, id, id+"g", time.Now().Unix()).Scan(&h) != nil {
		http.Error(w, "not here", http.StatusNotFound)
		return
	}
	io.WriteString(w, helloProof(h, n))
}

func helloProof(hash, n string) string {
	m := hmac.New(sha256.New, []byte(hash))
	io.WriteString(m, "frontarr-hello:"+n)
	return hex.EncodeToString(m.Sum(nil))
}
