package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// lockRig is a server with a pretend plex.tv and any number of devices.
type lockRig struct {
	t      *testing.T
	a      *app
	hs     http.Handler
	signin string // whose Plex sign-in plex.tv hands out next: "acct" is 7, "acct2" is 8, "new-kid" is 9
}

type lockDevice struct {
	*lockRig
	tok string
}

func newLockRig(t *testing.T) *lockRig {
	a, _, _, _ := setup(t)
	old, oldTV := lockRounds, plexTV
	lockRounds = 10
	r := &lockRig{t: t, a: a}
	who := map[string]m{"acct": {"id": 7, "username": "Owner", "title": "Owner"}, "acct2": {"id": 8, "username": "Guest", "title": "Guest"}, "new-kid": {"id": 9, "username": "Kid", "title": "Kid"}}
	res := func(owned bool) []m {
		return []m{{"name": "Test server", "provides": "server", "clientIdentifier": "abc", "owned": owned, "accessToken": "server-token", "connections": []m{}}}
	}
	tv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		tok := q.Header.Get("X-Plex-Token")
		switch p := q.URL.Path; {
		case p == "/api/v2/pins":
			json.NewEncoder(w).Encode(m{"id": 5, "code": "abcd"})
		case strings.HasPrefix(p, "/api/v2/pins/"):
			json.NewEncoder(w).Encode(m{"id": 5, "code": "abcd", "authToken": r.signin})
		case p == "/api/v2/user" && who[tok] != nil:
			json.NewEncoder(w).Encode(who[tok])
		case p == "/api/v2/home/users" && tok != "acct2":
			json.NewEncoder(w).Encode(m{"users": []m{{"id": 7, "uuid": "u-own", "title": "Owner", "admin": true}, {"id": 9, "uuid": "u-kid", "title": "Kid", "restricted": true}}})
		case strings.HasSuffix(p, "/u-kid/switch"):
			json.NewEncoder(w).Encode(m{"id": 9, "title": "Kid", "authToken": "new-kid"})
		case strings.HasSuffix(p, "/u-own/switch"): // the owner has no Plex PIN: anyone in the Home may
			json.NewEncoder(w).Encode(m{"id": 7, "title": "Owner", "authToken": "acct"})
		case p == "/api/v2/resources":
			json.NewEncoder(w).Encode(res(tok == "acct"))
		default:
			w.WriteHeader(404)
		}
	}))
	plexTV = tv.URL
	oldFind := plexDiscover
	t.Cleanup(func() { tv.Close(); lockRounds, plexTV, plexDiscover = old, oldTV, oldFind })
	r.hs = a.handler()
	return r
}

func (r *lockRig) device(uid int64) *lockDevice {
	tok, err := r.a.st.newSession(uid)
	if err != nil {
		r.t.Fatal(err)
	}
	r.a.st.device(tok)
	return &lockDevice{r, tok}
}

func (d *lockDevice) ask(method, path string, body any) (int, string) {
	b, _ := json.Marshal(body)
	path, alone := strings.CutSuffix(path, " alone")
	r := httptest.NewRequest(method, "https://frontarr.test"+path, bytes.NewReader(b))
	r.AddCookie(&http.Cookie{Name: "frontarr", Value: d.tok})
	if alone {
		r.Header.Set("X-Frontarr-Quiet", "1")
	}
	w := httptest.NewRecorder()
	d.hs.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		d.tok = c.Value
	}
	return w.Code, w.Body.String()
}

func (d *lockDevice) want(code int, method, path string, body any, has ...string) string {
	d.t.Helper()
	c, b := d.ask(method, path, body)
	if c != code {
		d.t.Fatalf("%s %s: %d %s, not %d", method, path, c, b, code)
	}
	for _, x := range has {
		if !strings.Contains(b, x) {
			d.t.Fatalf("%s %s: no %s in %s", method, path, x, b)
		}
	}
	return b
}

func (d *lockDevice) locked(want bool) {
	d.t.Helper()
	c, b := d.ask("GET", "/api/home", nil)
	if (c == 423) != want {
		d.t.Fatalf("locked should be %v: %d %.200s", want, c, b)
	}
}

func (d *lockDevice) back(sec int) { // as if so many seconds went by
	d.a.st.db.Exec(`UPDATE sessions SET seen=seen-?,proved=proved-? WHERE hash=?`, sec, sec, hashToken(d.tok))
}

// Without a lock nothing asks for one, and the answers say so.
func TestLockOffChangesNothing(t *testing.T) {
	r := newLockRig(t)
	d := r.device(7)
	d.want(200, "GET", "/api/home", nil)
	d.want(200, "GET", "/api/backup", nil)
	d.want(200, "GET", "/api/lock", nil, `"on":false`)
	d.want(200, "POST", "/api/lock/now", m{"opened": true}, `"locked":false`)
	d.want(200, "POST", "/api/lock/now", m{}, `"locked":false`)
	d.want(200, "POST", "/api/lock/unlock", m{"secret": "0000"})
	d.want(400, "POST", "/api/login/start", m{"reset": true})
	d.back(90 * 86400)
	d.locked(false)
	if b := d.want(200, "GET", "/api/me", nil); strings.Contains(b, "locked") {
		t.Error("me mentions a lock:", b)
	}
	(&lockDevice{r, ""}).want(401, "GET", "/api/lock", nil)
}

// Every address the server has refuses a locked sign-in, but for the listed few.
func TestLockedRefusesEverything(t *testing.T) {
	r := newLockRig(t)
	d := r.device(7)
	d.want(200, "POST", "/api/lock/set", m{"kind": "pin", "secret": "2468"})
	d.want(200, "POST", "/api/lock/now", m{})
	src := ""
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if !strings.HasSuffix(f, "_test.go") {
			b, _ := os.ReadFile(f)
			src += string(b)
		}
	}
	n := 0
	for _, x := range regexp.MustCompile(`HandleFunc\("([A-Z]+) (/[^"]*)", a\.api\(`).FindAllStringSubmatch(src, -1) {
		p := regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(x[2], "1")
		if openWhenLocked[p] {
			continue
		}
		n++
		if c, b := d.ask(x[1], p, m{}); c != 423 || x[1] != "HEAD" && !strings.Contains(b, `"locked":true`) {
			t.Errorf("%s %s answers while locked: %d %.100s", x[1], p, c, b)
		}
	}
	if n < 100 {
		t.Error("only", n, "addresses tried")
	}
	b := d.want(200, "GET", "/api/me", nil, `"locked":true`, `"name":"Owner"`, `"names":[]`, `"sections":[]`)
	for _, x := range []string{"Test server", `"title"`, `"owner":true`} {
		if strings.Contains(b, x) {
			t.Error("me tells too much while locked:", b)
		}
	}
	d.want(200, "GET", "/api/accounts", nil, `"lock":true`)
	d.want(200, "POST", "/api/lock/unlock", m{"secret": "2468"})
	d.locked(false)
	// What the lock keeps isn't the PIN, and nothing wrote it down.
	d.ask("POST", "/api/lock/unlock", m{"secret": "864213579"})
	var salt, hash []byte
	r.a.st.db.QueryRow(`SELECT salt,hash FROM locks`).Scan(&salt, &hash)
	if len(salt) != 16 || len(hash) != 32 {
		t.Error("not a salted hash:", len(salt), len(hash))
	}
	act, _ := json.Marshal(d.want(200, "GET", "/api/activity", nil))
	if strings.Contains(string(act), "2468") || strings.Contains(string(act), "864213579") {
		t.Error("a PIN is in the activity")
	}
}

func TestLockLogsNothing(t *testing.T) {
	r := newLockRig(t)
	var b bytes.Buffer
	log.SetOutput(&b)
	defer log.SetOutput(os.Stderr)
	d := r.device(7)
	d.ask("POST", "/api/lock/set", m{"kind": "password", "secret": "correct horse"})
	d.ask("POST", "/api/lock/unlock", m{"secret": "wrong horse"})
	r.a.st.db.Exec(`DROP TABLE lock_keys`) // even when something breaks
	d.ask("POST", "/api/lock/key", m{"current": "correct horse", "public": "AAAA"})
	d.ask("POST", "/api/lock/off", m{"current": "correct horse"})
	if strings.Contains(b.String(), "horse") {
		t.Error("the log has a password:", b.String())
	}
}

func TestLockRules(t *testing.T) {
	r := newLockRig(t)
	d, other := r.device(7), r.device(7)
	for _, x := range []m{{"kind": "pin", "secret": "123"}, {"kind": "pin", "secret": "12a4"}, {"kind": "password", "secret": "12345"}, {"kind": "", "secret": "123456"}} {
		d.want(400, "POST", "/api/lock/set", x)
	}
	d.want(200, "POST", "/api/lock/set", m{"kind": "pin", "secret": "123456789"})
	d.locked(false)
	other.locked(true) // the rest of their devices ask from now on
	// Changing or removing it takes the current one.
	d.want(400, "POST", "/api/lock/off", m{})
	d.want(403, "POST", "/api/lock/off", m{"current": "1111"})
	d.want(403, "POST", "/api/lock/set", m{"kind": "pin", "secret": "9999", "current": "1111"})
	d.want(200, "POST", "/api/lock/set", m{"kind": "password", "secret": "open sesame", "current": "123456789"})
	other.want(403, "POST", "/api/lock/unlock", m{"secret": "123456789"})
	other.want(200, "POST", "/api/lock/unlock", m{"secret": "open sesame"})
	other.locked(false)

	// When it asks: after 15 minutes away to begin with.
	d.back(14 * 60)
	d.locked(false)
	d.back(14 * 60)
	d.want(200, "GET", "/api/notifications", nil)
	d.back(2 * 60)
	d.locked(true)
	d.want(200, "POST", "/api/lock/unlock", m{"secret": "open sesame"})
	d.want(200, "GET", "/api/notifications", nil) // an app asking by itself isn't someone being here
	d.want(200, "GET", "/api/lock", nil)
	d.back(14 * 60)
	d.want(200, "GET", "/api/home alone", nil) // nor is the widget on the home screen
	d.back(2 * 60)
	d.locked(true)
	other.locked(false)
	d.want(200, "POST", "/api/lock/unlock", m{"secret": "open sesame"})
	// Settings, deleting and libraries: again after ten minutes.
	d.want(200, "GET", "/api/backup", nil)
	d.back(11 * 60)
	d.locked(false)
	for _, x := range [][2]string{{"GET", "/api/backup"}, {"GET", "/api/hooks"}, {"DELETE", "/api/library/1"}, {"POST", "/api/meta/1/deletefile"}, {"POST", "/api/addresses"}, {"DELETE", "/api/list/1"}} {
		d.want(423, x[0], x[1], m{}, `"confirm":true`)
	}
	d.want(423, "POST", "/api/lock/when", m{"open": false})
	d.want(200, "POST", "/api/lock/unlock", m{"secret": "open sesame"})
	d.want(200, "GET", "/api/backup", nil)
	// Different on this device.
	d.want(200, "POST", "/api/lock/when", m{"open": false, "away": 0, "danger": false})
	d.back(20 * 86400)
	d.locked(false)
	d.want(200, "GET", "/api/backup", nil)
	d.want(200, "POST", "/api/lock/now", m{"opened": true}, `"locked":false`)
	other.want(200, "GET", "/api/lock", nil, `"away":15`)
	other.want(200, "POST", "/api/lock/now", m{"opened": true}, `"locked":true`)
	other.locked(true)
	// Only on opening: half an hour without a request is closed.
	d.want(200, "POST", "/api/lock/when", m{"open": true, "away": 0, "danger": false, "all": true, "current": "open sesame"})
	other.want(200, "POST", "/api/lock/unlock", m{"secret": "open sesame"})
	other.want(200, "GET", "/api/lock", nil, `"away":0`)
	other.back(31 * 60)
	other.locked(true)
	d.want(200, "POST", "/api/lock/off", m{"current": "open sesame"})
	other.locked(false)
}

func TestLockWaits(t *testing.T) {
	r := newLockRig(t)
	d := r.device(7)
	d.want(200, "POST", "/api/lock/set", m{"kind": "pin", "secret": "2468"})
	d.want(200, "POST", "/api/lock/now", m{})
	for range 5 {
		d.want(403, "POST", "/api/lock/unlock", m{"secret": "0000"})
	}
	d.want(429, "POST", "/api/lock/unlock", m{"secret": "2468"}) // the right one waits too
	r.device(7).want(429, "POST", "/api/lock/unlock", m{"secret": "2468"})
	last := int64(0)
	for range 9 {
		r.a.st.db.Exec(`UPDATE locks SET wait=0`)
		d.want(403, "POST", "/api/lock/unlock", m{"secret": "0000"})
		var w int64
		r.a.st.db.QueryRow(`SELECT wait-? FROM locks`, time.Now().Unix()).Scan(&w)
		if w < last-2 || w > 3600 {
			t.Error("waits don't grow:", last, w)
		}
		last = w
	}
	if last < 3500 {
		t.Error("an hour is never reached:", last)
	}
	r.a.st.db.Exec(`UPDATE locks SET wait=0`)
	d.want(200, "POST", "/api/lock/unlock", m{"secret": "2468"})
	// Many at once get no more tries than one after another.
	codes := make(chan int, 40)
	for range 40 {
		go func() {
			b, _ := json.Marshal(m{"secret": "0000"})
			q := httptest.NewRequest("POST", "/api/lock/unlock", bytes.NewReader(b))
			q.AddCookie(&http.Cookie{Name: "frontarr", Value: d.tok})
			w := httptest.NewRecorder()
			d.hs.ServeHTTP(w, q)
			codes <- w.Code
		}()
	}
	looked := 0
	for range 40 {
		if <-codes == 403 {
			looked++
		}
	}
	if looked != 5 {
		t.Error(looked, "tries at once were looked at, not 5")
	}
}

// Someone else on the device can't get into a locked account by switching.
func TestLockSwitching(t *testing.T) {
	r := newLockRig(t)
	own := r.device(7)
	own.want(200, "POST", "/api/lock/set", m{"kind": "pin", "secret": "2468"})
	kid := r.device(8)
	kid.want(200, "POST", "/api/people/switch", m{"uuid": "u-own"}, `"done":true`)
	kid.locked(true)
	kid.want(423, "GET", "/api/people", nil)
	kid.want(200, "GET", "/api/me", nil, `"locked":true`)
	kid.want(200, "POST", "/api/accounts/switch", m{"id": 8}) // and back
	kid.locked(false)
	kid.want(200, "POST", "/api/accounts/switch", m{"id": 7})
	kid.locked(true)
	kid.want(200, "POST", "/api/lock/unlock", m{"secret": "2468"})
	kid.locked(false)
	kid.want(200, "POST", "/api/accounts/switch", m{"id": 8})
	kid.want(200, "POST", "/api/accounts/switch", m{"id": 7})
	kid.locked(true) // each time
	// Signing in to Plex the usual way asks too: the lock is on top of it.
	r.signin = "acct"
	n := &lockDevice{r, ""}
	n.want(200, "POST", "/api/login/check", m{"id": n.start(m{})}, `"done":true`)
	n.locked(true)
	n.want(200, "POST", "/api/logout", m{}) // the way out for older apps
}

func (d *lockDevice) start(body m) string {
	d.t.Helper()
	var x struct{ ID string }
	json.Unmarshal([]byte(d.want(200, "POST", "/api/login/start", body)), &x)
	return x.ID
}

func TestLockForgotten(t *testing.T) {
	r := newLockRig(t)
	plexDiscover = plexTV // the pretend plex.tv says who owns the server
	r.a.st.db.Exec(`INSERT INTO users(id,name,owner,account_token,server_token) VALUES(9,'Kid',0,'kid','x')`)
	lock := func(uid int64) *lockDevice {
		d := r.device(uid)
		d.want(200, "POST", "/api/lock/set", m{"kind": "pin", "secret": "2468"})
		d.want(200, "POST", "/api/lock/now", m{})
		for range 5 {
			d.ask("POST", "/api/lock/unlock", m{"secret": "0000"})
		}
		d.want(429, "POST", "/api/lock/unlock", m{"secret": "2468"})
		return d
	}
	// Nobody else's Plex account will do, and they aren't let in either.
	d := lock(7)
	r.signin = ""
	id := d.start(m{"reset": true})
	d.want(200, "POST", "/api/login/check", m{"id": id}, `"waiting":true`)
	d.locked(true)
	r.signin = "acct2"
	d.want(403, "POST", "/api/login/check", m{"id": id})
	d.want(400, "POST", "/api/login/check", m{"id": id}) // spent
	d.locked(true)
	d.want(200, "GET", "/api/me", nil, `"name":"Owner"`)
	// Their own does, even during a wait.
	r.signin = "acct"
	d.want(200, "POST", "/api/login/check", m{"id": d.start(m{"reset": true})}, `"reset":true`)
	d.want(200, "GET", "/api/lock", nil, `"on":false`)
	d.want(200, "POST", "/api/lock/set", m{"kind": "pin", "secret": "1357"})
	d.want(200, "POST", "/api/lock/off", m{"current": "1357"})
	// A child without a Plex sign-in: the owner's, and the child stays who is using it.
	k := lock(9)
	k.want(200, "POST", "/api/login/check", m{"id": k.start(m{"reset": true})}, `"reset":true`)
	k.want(200, "GET", "/api/me", nil, `"name":"Kid"`)
	// A reset begun on one device is no use to another.
	k, g := lock(9), r.device(8)
	id = k.start(m{"reset": true})
	g.want(400, "POST", "/api/login/check", m{"id": id})
	k.locked(true)
}

func TestLockKeys(t *testing.T) {
	r := newLockRig(t)
	d, thief := r.device(7), r.device(7)
	d.want(200, "POST", "/api/lock/set", m{"kind": "pin", "secret": "2468"})
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pub, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	sign := func(msg []byte) []byte {
		h := sha256.Sum256(msg)
		s, _ := ecdsa.SignASN1(rand.Reader, key, h[:])
		return s
	}
	chal := func(d *lockDevice) string {
		var x struct{ Challenge string }
		json.Unmarshal([]byte(d.want(200, "POST", "/api/lock/challenge", m{})), &x)
		return x.Challenge
	}
	// Touch ID and the like: added with the PIN, used on that device only.
	d.want(400, "POST", "/api/lock/key", m{"public": pub})
	d.want(403, "POST", "/api/lock/key", m{"public": pub, "current": "0000"})
	var got struct{ ID string }
	json.Unmarshal([]byte(d.want(200, "POST", "/api/lock/key", m{"public": pub, "current": "2468", "name": "Touch ID"})), &got)
	d.want(200, "POST", "/api/lock/now", m{})
	d.want(200, "GET", "/api/lock", nil, `"name":"Touch ID"`)
	n := chal(d)
	d.want(403, "POST", "/api/lock/sign", m{"id": got.ID, "signature": sign([]byte(n))}) // not what is signed here
	good := m{"id": got.ID, "signature": sign([]byte("frontarr-unlock:" + n))}
	d.want(403, "POST", "/api/lock/sign", good) // that number is spent
	d.locked(true)
	good["signature"] = sign([]byte("frontarr-unlock:" + chal(d)))
	d.want(200, "POST", "/api/lock/sign", good)
	d.locked(false)
	d.want(200, "POST", "/api/lock/now", m{})
	d.want(403, "POST", "/api/lock/sign", good)
	thief.want(403, "POST", "/api/lock/sign", m{"id": got.ID, "signature": sign([]byte("frontarr-unlock:" + chal(thief)))})
	thief.want(423, "POST", "/api/lock/key", m{"public": pub, "current": "2468"}) // not while locked
	d.want(200, "POST", "/api/lock/unlock", m{"secret": "2468"})

	// A passkey, as a browser answers.
	rp := sha256.Sum256([]byte("frontarr.test"))
	data := func(flags byte, more ...byte) []byte {
		return append(append(append([]byte{}, rp[:]...), flags, 0, 0, 0, 0), more...)
	}
	client := func(typ, c, origin string) []byte {
		b, _ := json.Marshal(m{"type": typ, "challenge": c, "origin": origin})
		return b
	}
	cred := []byte("credential-1")
	id := base64.RawURLEncoding.EncodeToString(cred)
	made := append(make([]byte, 16), 0, byte(len(cred)))
	made = append(made, cred...)
	add := func(flags byte, origin string) m {
		return m{"current": "2468", "id": id, "name": "Passkey", "public": pub, "auth": data(flags, made...), "client": client("webauthn.create", chal(d), origin)}
	}
	d.want(403, "POST", "/api/lock/key", add(0x41, "https://frontarr.test")) // touched, not recognised
	d.want(403, "POST", "/api/lock/key", add(0x45, "https://evil.test"))
	d.want(200, "POST", "/api/lock/key", add(0x45, "https://frontarr.test"))
	thief.locked(true)
	use := func(flags byte, origin string) m {
		cl, au := client("webauthn.get", chal(thief), origin), data(flags)
		h := sha256.Sum256(cl)
		return m{"id": id, "client": cl, "auth": au, "signature": sign(append(append([]byte{}, au...), h[:]...))}
	}
	thief.want(403, "POST", "/api/lock/sign", use(1, "https://frontarr.test"))
	thief.want(403, "POST", "/api/lock/sign", use(5, "https://evil.test"))
	thief.want(403, "POST", "/api/lock/sign", use(5, "http://frontarr.test"))
	thief.locked(true)
	thief.want(200, "POST", "/api/lock/sign", use(5, "https://frontarr.test")) // a passkey goes along with its person
	thief.locked(false)
	d.want(200, "POST", "/api/lock/key/remove", m{"id": id})
	thief.want(200, "POST", "/api/lock/now", m{})
	thief.want(403, "POST", "/api/lock/sign", use(5, "https://frontarr.test"))
}
