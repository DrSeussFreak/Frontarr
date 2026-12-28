package main

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The lock: a PIN or password someone may put on their account, on top of the
// Plex sign-in. Off unless they turn it on, and then nothing here runs for
// anyone else.
//
// Every request passes lockGate. A locked sign-in is refused (423) everywhere
// but at the few addresses in openWhenLocked, so a new page can't forget it.
// A sign-in starts locked each time someone comes in by signing in or
// switching, and locks again after some time without a request.
//
// The PIN or password is kept only as a slow salted hash. Touch ID, a
// fingerprint, a face or a passkey stay on the device: it holds a private key
// it uses only after recognising its owner, and signs a number made here.

const lockSchema = `
CREATE TABLE IF NOT EXISTS locks(user_id INTEGER PRIMARY KEY, kind TEXT, salt BLOB, hash BLOB, rounds INT, fails INT DEFAULT 0, wait INT DEFAULT 0, at INT);
CREATE TABLE IF NOT EXISTS lock_when(user_id INT, device TEXT, open INT, away INT, danger INT, PRIMARY KEY(user_id,device)) WITHOUT ROWID; -- device '': all without their own
CREATE TABLE IF NOT EXISTS lock_keys(id TEXT PRIMARY KEY, user_id INT, device TEXT, kind TEXT, rp TEXT, public BLOB, name TEXT, at INT) WITHOUT ROWID;`

const (
	closedAfter  = 30 * 60 // seconds without a request that count as Frontarr being closed
	provedFor    = 10 * 60 // seconds the PIN counts for settings and deleting
	challengeFor = 2 * time.Minute
)

var lockRounds = 600_000 // of PBKDF2 with SHA-256; tests use fewer

var openWhenLocked = map[string]bool{
	"/api/me": true, "/api/accounts": true, "/api/accounts/switch": true, "/api/logout": true,
	"/api/login/start": true, "/api/login/check": true,
	"/api/lock": true, "/api/lock/unlock": true, "/api/lock/now": true, "/api/lock/challenge": true, "/api/lock/sign": true,
}

// quiet addresses are asked by apps on their own, so they don't count as someone being here.
var quiet = map[string]bool{"/api/offline/sync": true, "/api/notifications": true, "/api/center": true, "/api/notices": true, "/api/lock": true, "/api/copy": true, "/api/events": true}

// risky says whether a request changes settings, deletes, or manages libraries,
// or reads what only the settings show (webhook addresses, backups).
func risky(r *http.Request) bool {
	p := r.URL.Path
	under := func(l ...string) bool {
		return slices.ContainsFunc(l, func(x string) bool { return p == x || strings.HasPrefix(p, x+"/") })
	}
	if under("/api/backup", "/api/move", "/api/hooks") {
		return true
	}
	if r.Method == "GET" || r.Method == "HEAD" {
		return false
	}
	// Some addresses do many things, and only what is asked of them says which.
	if p == "/api/arr/do" || strings.HasPrefix(p, "/api/list/") && strings.HasSuffix(p, "/edit") {
		var in struct {
			Op, Do string
			On     bool
		}
		peek(r, &in)
		return p == "/api/arr/do" && in.Do == "delete" || p != "/api/arr/do" && (in.Op == "delete" || in.Op == "mirror" && !in.On) // off: its copy on Plex is deleted
	}
	return under("/api/library", "/api/libraries", "/api/meta", "/api/arr/connect", "/api/addresses", "/api/timezone", "/api/servers", "/api/bedtime",
		"/api/backtrackarr/autodelete", "/api/backtrackarr/pair", "/api/backtrackarr/self", "/api/offline/remove",
		"/api/arr/queue/remove", "/api/arr/prefs", "/api/unrecord", "/api/dvr/people", "/api/refresh", "/api/lock/key/remove") ||
		p == "/api/backtrackarr" || p == "/api/watches" || r.Method == "DELETE" && under("/api/list")
}

// peek reads what a request asks for the way call.body does, and leaves it to be read again.
func peek(r *http.Request, out any) {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(b), r.Body))
	json.NewDecoder(bytes.NewReader(b)).Decode(out)
}

type lockWhen struct {
	Open   bool `json:"open"`   // when Frontarr opens
	Away   int  `json:"away"`   // after this many minutes away; 0: never
	Danger bool `json:"danger"` // before settings, deleting and managing libraries
}

type lockState struct {
	Kind   string
	Locked bool
	Proved bool // the PIN was given just now
	When   lockWhen
	hash   string
	seen   int64
}

// lockOf is nil for a sign-in whose account has no lock.
func (s *store) lockOf(ticket string) (*lockState, error) {
	l := lockState{hash: hashToken(ticket)}
	var unlocked bool
	var proved int64
	err := s.db.QueryRow(`SELECT l.kind,s.unlocked,s.seen,s.proved,coalesce(d.open,e.open,1),coalesce(d.away,e.away,15),coalesce(d.danger,e.danger,1)
 FROM sessions s JOIN locks l ON l.user_id=s.user_id
 LEFT JOIN lock_when d ON d.user_id=s.user_id AND d.device=s.device AND s.device<>''
 LEFT JOIN lock_when e ON e.user_id=s.user_id AND e.device='' WHERE s.hash=?`, l.hash).
		Scan(&l.Kind, &unlocked, &l.seen, &proved, &l.When.Open, &l.When.Away, &l.When.Danger)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	most := int64(l.When.Away) * 60
	if l.When.Open && (most == 0 || most > closedAfter) {
		most = closedAfter
	}
	if unlocked && most > 0 && now-l.seen > most {
		if err := s.lockSession(l.hash); err != nil {
			return nil, err
		}
		unlocked = false
	}
	l.Locked = !unlocked
	l.Proved = unlocked && now-proved < provedFor
	return &l, nil
}

func (s *store) lockSession(hash string) error {
	_, err := s.db.Exec(`UPDATE sessions SET unlocked=0,proved=0 WHERE hash=?`, hash)
	return err
}

func (s *store) unlockSession(hash string) error {
	now := time.Now().Unix()
	_, err := s.db.Exec(`UPDATE sessions SET unlocked=1,seen=?,proved=? WHERE hash=?`, now, now, hash)
	return err
}

// touch notes that a sign-in is in use, at most every 20 seconds.
func (s *store) touch(l *lockState) {
	if now := time.Now().Unix(); now-l.seen > 20 {
		s.db.Exec(`UPDATE sessions SET seen=? WHERE hash=? AND unlocked=1`, now, l.hash)
		l.seen = now
	}
}

// lockGate answers a refused request itself and says false.
func (a *app) lockGate(c *call, ticket string) bool {
	l, err := a.st.lockOf(ticket)
	if err != nil {
		writeJSON(c.w, 500, map[string]string{"error": "Something went wrong."})
		return false
	}
	c.lock = l
	if l == nil {
		return true
	}
	if l.Locked {
		if openWhenLocked[c.r.URL.Path] {
			return true
		}
		writeJSON(c.w, 423, map[string]any{"error": "Frontarr is locked. Type your " + l.name() + " first; an older Frontarr app has to be updated for that.", "locked": true})
		return false
	}
	if l.When.Danger && risky(c.r) {
		if !l.Proved {
			writeJSON(c.w, 423, map[string]any{"error": "Type your " + l.name() + " to go on.", "confirm": true})
			return false
		}
		a.st.db.Exec(`UPDATE sessions SET proved=? WHERE hash=?`, time.Now().Unix(), l.hash)
	}
	if quiet[c.r.URL.Path] || c.r.Header.Get("X-Frontarr-Quiet") != "" {
		l.seen = time.Now().Unix() // so api doesn't note it either
	} else {
		a.st.touch(l)
	}
	return true
}

func (l *lockState) name() string { return lockName(l.Kind) }

func lockName(kind string) string {
	if kind == "pin" {
		return "PIN"
	}
	return "password"
}

func waitText(sec int64) string {
	if sec <= 1 {
		return "1 second"
	}
	if sec < 90 {
		return fmt.Sprintf("%d seconds", sec)
	}
	return fmt.Sprintf("%d minutes", (sec+59)/60)
}

func lockHash(secret string, salt []byte, rounds int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, secret, salt, rounds, 32)
}

// lockPause is how long to wait after so many wrong tries in a row.
func lockPause(fails int) int64 {
	if fails < 5 {
		return 0
	}
	return min(int64(30)<<min(fails-5, 10), 3600)
}

// prove checks a PIN or password. Each try is counted before it's looked at,
// so many at once don't get around the waits.
func (a *app) prove(u *user, secret string) error {
	now := time.Now().Unix()
	var kind string
	var salt, hash []byte
	var rounds, fails int
	var wait int64
	err := a.st.tx(func(tx *sql.Tx) error {
		if err := tx.QueryRow(`SELECT kind,salt,hash,rounds,fails,wait FROM locks WHERE user_id=?`, u.ID).Scan(&kind, &salt, &hash, &rounds, &fails, &wait); err != nil {
			return err
		}
		if wait > now {
			return httpErr{429, "Too many wrong tries. Wait " + waitText(wait-now) + ", or choose “Forgot it?”."}
		}
		if secret == "" {
			return httpErr{400, "Type your " + lockName(kind) + "."}
		}
		fails++
		_, err := tx.Exec(`UPDATE locks SET fails=?,wait=? WHERE user_id=?`, fails, now+lockPause(fails), u.ID)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return bad("There is no lock on this account.")
	}
	if err != nil {
		return err
	}
	got, err := lockHash(secret, salt, rounds)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(got, hash) != 1 {
		a.remember("signin", u.Name, "A wrong "+lockName(kind)+" was typed at Frontarr's lock", false)
		msg := "That " + lockName(kind) + " isn't right."
		if p := lockPause(fails); p > 0 {
			msg += " Wait " + waitText(p) + " before the next try."
		}
		return httpErr{403, msg}
	}
	_, err = a.st.db.Exec(`UPDATE locks SET fails=0,wait=0 WHERE user_id=?`, u.ID)
	return err
}

// ---- what the apps ask ----

type lockKey struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // passkey, or device: Touch ID, a fingerprint or a face
	Name string `json:"name"`
	At   int64  `json:"at"`
	Here bool   `json:"here"` // can be used from where this is asked
}

func (a *app) lockKeys(c *call) ([]lockKey, error) {
	dev, rp := a.st.device(a.ticket(c)), rpID(c.r)
	rows, err := a.st.db.Query(`SELECT id,kind,name,at,kind='device' AND device=? OR kind='passkey' AND rp=? FROM lock_keys WHERE user_id=? ORDER BY at`, dev, rp, c.u.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []lockKey{}
	for rows.Next() {
		var k lockKey
		if err := rows.Scan(&k.ID, &k.Kind, &k.Name, &k.At, &k.Here); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (a *app) lockInfo(c *call) (any, error) {
	if c.lock == nil {
		return map[string]any{"on": false, "locked": false}, nil
	}
	keys, err := a.lockKeys(c)
	if err != nil {
		return nil, err
	}
	if c.lock.Locked { // no more than unlocking takes
		keys = slices.DeleteFunc(keys, func(k lockKey) bool { return !k.Here })
	}
	var wait, at int64
	a.st.db.QueryRow(`SELECT max(wait-?,0),at FROM locks WHERE user_id=?`, time.Now().Unix(), c.u.ID).Scan(&wait, &at)
	return map[string]any{"on": true, "kind": c.lock.Kind, "locked": c.lock.Locked, "proved": c.lock.Proved, "when": c.lock.When, "keys": keys, "wait": wait, "set": at, "name": c.u.Name}, nil
}

// lockSet turns the lock on, or changes the PIN or password.
func (a *app) lockSet(c *call) (any, error) {
	var in struct{ Kind, Secret, Current string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	n := utf8.RuneCountInString(in.Secret)
	switch in.Kind {
	case "pin":
		if n < 4 || n > 32 || strings.Trim(in.Secret, "0123456789") != "" {
			return nil, bad("A PIN has 4 digits or more, and only digits.")
		}
	case "password":
		if n < 6 || n > 200 {
			return nil, bad("A password has 6 characters or more.")
		}
	default:
		return nil, bad("Choose a PIN or a password.")
	}
	if c.lock != nil {
		if err := a.prove(c.u, in.Current); err != nil {
			return nil, err
		}
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	hash, err := lockHash(in.Secret, salt, lockRounds)
	if err != nil {
		return nil, err
	}
	now, here := time.Now().Unix(), hashToken(a.ticket(c))
	err = a.st.tx(func(tx *sql.Tx) error {
		if c.lock == nil { // two at once: only the first may do it without the current one
			r, err := tx.Exec(`INSERT OR IGNORE INTO locks(user_id,kind,salt,hash,rounds,at) VALUES(?,?,?,?,?,?)`, c.u.ID, in.Kind, salt, hash, lockRounds, now)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n == 0 {
				return httpErr{409, "A lock was just put on this account somewhere else."}
			}
		} else if _, err := tx.Exec(`UPDATE locks SET kind=?,salt=?,hash=?,rounds=?,fails=0,wait=0,at=? WHERE user_id=?`, in.Kind, salt, hash, lockRounds, now, c.u.ID); err != nil {
			return err
		}
		// Here it stays open; everywhere else it's asked for.
		_, err := tx.Exec(`UPDATE sessions SET unlocked=(hash=?),seen=?,proved=CASE WHEN hash=? THEN ? ELSE 0 END WHERE user_id=?`, here, now, here, now, c.u.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	what := "Turned Frontarr's lock on"
	if c.lock != nil {
		what = "Changed the PIN or password of Frontarr's lock"
	}
	a.remember("signin", c.u.Name, what, true)
	return map[string]bool{"ok": true}, nil
}

// clearLock takes a lock off, with its passkeys and the times it asks.
func (a *app) clearLock(uid int64) error {
	return a.st.tx(func(tx *sql.Tx) error {
		for _, t := range []string{"locks", "lock_keys", "lock_when"} {
			if _, err := tx.Exec(`DELETE FROM `+t+` WHERE user_id=?`, uid); err != nil {
				return err
			}
		}
		return nil
	})
}

func (a *app) lockOff(c *call) (any, error) {
	var in struct{ Current string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if c.lock != nil {
		if err := a.prove(c.u, in.Current); err != nil {
			return nil, err
		}
		if err := a.clearLock(c.u.ID); err != nil {
			return nil, err
		}
		a.remember("signin", c.u.Name, "Turned Frontarr's lock off", true)
	}
	return map[string]bool{"ok": true}, nil
}

var errNoLock = bad("Turn the lock on first.")

// lockWhenSave says when to ask, on this device or on all of them.
func (a *app) lockWhenSave(c *call) (any, error) {
	var in struct {
		lockWhen
		All     bool
		Current string
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if c.lock == nil {
		return nil, errNoLock
	}
	if in.Away < 0 || in.Away > 24*60 {
		return nil, bad("Choose a time of a day at most.")
	}
	if !c.lock.Proved || in.Current != "" {
		if in.Current == "" {
			return nil, httpErr{423, "Type your " + c.lock.name() + " to go on."}
		}
		if err := a.prove(c.u, in.Current); err != nil {
			return nil, err
		}
	}
	dev := ""
	if !in.All {
		if dev = a.st.device(a.ticket(c)); dev == "" {
			return nil, httpErr{401, "Sign in first."}
		}
	}
	return map[string]bool{"ok": true}, a.st.tx(func(tx *sql.Tx) error {
		if in.All {
			if _, err := tx.Exec(`DELETE FROM lock_when WHERE user_id=?`, c.u.ID); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`INSERT INTO lock_when(user_id,device,open,away,danger) VALUES(?,?,?,?,?) ON CONFLICT DO UPDATE SET open=excluded.open,away=excluded.away,danger=excluded.danger`, c.u.ID, dev, in.Open, in.Away, in.Danger)
		return err
	})
}

func (a *app) unlock(c *call) (any, error) {
	var in struct{ Secret string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if c.lock == nil {
		return map[string]bool{"ok": true}, nil
	}
	if err := a.prove(c.u, in.Secret); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, a.st.unlockSession(c.lock.hash)
}

// lockNow locks this sign-in. With opened, an app says it has just been
// opened, which locks only when the lock is to ask then.
func (a *app) lockNow(c *call) (any, error) {
	var in struct{ Opened bool }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if c.lock == nil {
		return map[string]bool{"locked": false}, nil
	}
	if in.Opened && !c.lock.When.Open {
		return map[string]bool{"locked": c.lock.Locked}, nil
	}
	return map[string]bool{"locked": true}, a.st.lockSession(c.lock.hash)
}

// ---- Touch ID, fingerprint, face and passkeys ----

type challenge struct {
	value string
	until time.Time
}

var challenges = struct {
	sync.Mutex
	of map[string]challenge // by sign-in
}{of: map[string]challenge{}}

func rpID(r *http.Request) string {
	if h, _, err := net.SplitHostPort(r.Host); err == nil {
		return h
	}
	return r.Host
}

// lockChallenge hands out a number to sign, good once and for two minutes.
func (a *app) lockChallenge(c *call) (any, error) {
	if c.lock == nil {
		return nil, errNoLock
	}
	keys, err := a.lockKeys(c)
	if err != nil {
		return nil, err
	}
	b := make([]byte, 32)
	rand.Read(b)
	v := base64.RawURLEncoding.EncodeToString(b)
	challenges.Lock()
	for k, x := range challenges.of {
		if time.Now().After(x.until) {
			delete(challenges.of, k)
		}
	}
	challenges.of[c.lock.hash] = challenge{v, time.Now().Add(challengeFor)}
	challenges.Unlock()
	return map[string]any{"challenge": v, "rp": rpID(c.r), "user": fmt.Sprint(c.u.ID), "name": c.u.Name, "keys": slices.DeleteFunc(keys, func(k lockKey) bool { return !k.Here })}, nil
}

func takeChallenge(hash string) string {
	challenges.Lock()
	defer challenges.Unlock()
	x := challenges.of[hash]
	delete(challenges.of, hash)
	if time.Now().After(x.until) {
		return ""
	}
	return x.value
}

var errKey = httpErr{403, "That couldn't be checked. Use your PIN or password."}

// passkeyData checks what a browser says around a passkey: the right site, the
// right number, and that it recognised the person and not just a touch.
func passkeyData(kind, want, rp string, client, auth []byte) bool {
	var d struct{ Type, Challenge, Origin string }
	if want == "" || json.Unmarshal(client, &d) != nil || d.Type != kind || d.Challenge != want {
		return false
	}
	o, err := url.Parse(d.Origin)
	if err != nil || o.Hostname() != rp || o.Scheme != "https" && rp != "localhost" {
		return false
	}
	h := sha256.Sum256([]byte(rp))
	const present, verified = 1, 4
	return len(auth) >= 37 && bytes.Equal(auth[:32], h[:]) && auth[32]&(present|verified) == present|verified
}

func parseKey(der []byte) (crypto.PublicKey, error) {
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, bad("That key couldn't be read.")
	}
	switch k := k.(type) {
	case *ecdsa.PublicKey:
		if k.Curve == elliptic.P256() {
			return k, nil
		}
	case *rsa.PublicKey: // Windows Hello
		if n := k.N.BitLen(); n >= 2048 && n <= 4096 {
			return k, nil
		}
	}
	return nil, bad("That kind of key can't be used here.")
}

func signed(k crypto.PublicKey, msg, sig []byte) bool {
	h := sha256.Sum256(msg)
	switch k := k.(type) {
	case *ecdsa.PublicKey:
		return ecdsa.VerifyASN1(k, h[:], sig)
	case *rsa.PublicKey:
		return rsa.VerifyPKCS1v15(k, crypto.SHA256, h[:], sig) == nil
	}
	return false
}

// lockKeyAdd takes the public half of a key a device or browser made. It needs
// the PIN or password: whoever adds a key can get in with it.
func (a *app) lockKeyAdd(c *call) (any, error) {
	var in struct {
		Current, Name, ID    string
		Public, Client, Auth []byte
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if c.lock == nil {
		return nil, errNoLock
	}
	if _, err := parseKey(in.Public); err != nil {
		return nil, err
	}
	kind, dev, rp := "device", a.st.device(a.ticket(c)), ""
	if in.ID != "" {
		kind, rp = "passkey", rpID(c.r)
		id, err := base64.RawURLEncoding.DecodeString(in.ID)
		want := takeChallenge(c.lock.hash)
		// The passkey's own id follows the first 55 bytes, its length just before.
		if err != nil || len(id) == 0 || len(id) > 1023 || !passkeyData("webauthn.create", want, rp, in.Client, in.Auth) ||
			len(in.Auth) < 55+len(id) || int(in.Auth[53])<<8|int(in.Auth[54]) != len(id) || !bytes.Equal(in.Auth[55:55+len(id)], id) {
			return nil, httpErr{403, "That passkey couldn't be checked. Try again."}
		}
	} else {
		in.ID = randomHex(16)
	}
	if err := a.prove(c.u, in.Current); err != nil {
		return nil, err
	}
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" || len(in.Name) > 80 {
		in.Name = "This device"
	}
	err := a.st.tx(func(tx *sql.Tx) error {
		if kind == "device" { // one per person on each device
			if _, err := tx.Exec(`DELETE FROM lock_keys WHERE user_id=? AND kind='device' AND device=?`, c.u.ID, dev); err != nil {
				return err
			}
		}
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM lock_keys WHERE user_id=?`, c.u.ID).Scan(&n); err != nil {
			return err
		}
		if n >= 50 {
			return bad("There are 50 of these already. Take one off first.")
		}
		_, err := tx.Exec(`INSERT INTO lock_keys(id,user_id,device,kind,rp,public,name,at) VALUES(?,?,?,?,?,?,?,?)`, in.ID, c.u.ID, dev, kind, rp, in.Public, in.Name, time.Now().Unix())
		return err
	})
	if err != nil {
		return nil, err
	}
	a.remember("signin", c.u.Name, "Added a way to unlock Frontarr: "+in.Name, true)
	return map[string]string{"id": in.ID}, nil
}

func (a *app) lockKeyRemove(c *call) (any, error) {
	var in struct{ ID string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	_, err := a.st.db.Exec(`DELETE FROM lock_keys WHERE id=? AND user_id=?`, in.ID, c.u.ID)
	return map[string]bool{"ok": true}, err
}

// lockSign unlocks with a signature by one of this person's keys.
func (a *app) lockSign(c *call) (any, error) {
	var in struct {
		ID                      string
		Signature, Client, Auth []byte
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if c.lock == nil {
		return map[string]bool{"ok": true}, nil
	}
	want := takeChallenge(c.lock.hash)
	var kind, dev, rp string
	var der []byte
	if want == "" || a.st.db.QueryRow(`SELECT kind,device,rp,public FROM lock_keys WHERE id=? AND user_id=?`, in.ID, c.u.ID).Scan(&kind, &dev, &rp, &der) != nil {
		return nil, errKey
	}
	k, err := parseKey(der)
	if err != nil {
		return nil, err
	}
	msg := []byte("frontarr-unlock:" + want)
	if kind == "passkey" {
		if !passkeyData("webauthn.get", want, rp, in.Client, in.Auth) {
			return nil, errKey
		}
		h := sha256.Sum256(in.Client)
		msg = append(slices.Clone(in.Auth), h[:]...)
	} else if dev == "" || dev != a.st.device(a.ticket(c)) {
		return nil, errKey
	}
	if !signed(k, msg, in.Signature) {
		return nil, errKey
	}
	return map[string]bool{"ok": true}, a.st.unlockSession(c.lock.hash)
}

// ---- forgotten ----

// lockReset takes the lock off for someone who has just signed in to Plex
// again. The owner of the server can do it for anyone: children and managed
// people of a Plex Home have no Plex sign-in of their own.
func (a *app) lockReset(c *call, pd *pending) (any, error) {
	if c.u == nil || c.u.ID != pd.reset {
		return nil, bad("That sign-in ran out. Start again.")
	}
	machine := a.st.kv("machine_id")
	owner := slices.ContainsFunc(pd.choices, func(s server) bool { return s.Owned && s.MachineID == machine })
	if int64(pd.acct.ID) != pd.reset && !owner {
		a.remember("signin", c.u.Name, "Someone else's Plex account tried to take the lock off", false)
		return nil, httpErr{403, "That was another Plex account. Sign in as " + a.shown(c.u.Name) + ", or as the owner of the server."}
	}
	if err := a.clearLock(pd.reset); err != nil {
		return nil, err
	}
	a.remember("signin", c.u.Name, "Frontarr's lock was taken off by signing in to Plex as "+a.shown(pd.acct.Name), true)
	return map[string]any{"done": true, "reset": true}, nil
}

func (a *app) lockRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/lock", a.api(true, a.lockInfo))
	m.HandleFunc("POST /api/lock/set", a.api(true, a.lockSet))
	m.HandleFunc("POST /api/lock/off", a.api(true, a.lockOff))
	m.HandleFunc("POST /api/lock/when", a.api(true, a.lockWhenSave))
	m.HandleFunc("POST /api/lock/unlock", a.api(true, a.unlock))
	m.HandleFunc("POST /api/lock/now", a.api(true, a.lockNow))
	m.HandleFunc("POST /api/lock/challenge", a.api(true, a.lockChallenge))
	m.HandleFunc("POST /api/lock/sign", a.api(true, a.lockSign))
	m.HandleFunc("POST /api/lock/key", a.api(true, a.lockKeyAdd))
	m.HandleFunc("POST /api/lock/key/remove", a.api(true, a.lockKeyRemove))
}
