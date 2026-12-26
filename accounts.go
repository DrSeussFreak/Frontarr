package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// The accounts used on one device. The device holds a single sign-in (its
// "frontarr" cookie); which accounts it may switch between is kept here, so no
// device ever stores more than that. An account stays for 90 days after its
// sign-in, or until it signs out when "Keep me signed in as me" is on. One
// with a Plex Home PIN asks for it when switching to it.

const forever = int64(1) << 40 // long after anyone's time

// cookieDays: browsers keep a cookie 400 days at most, so opening Frontarr renews it.
const cookieDays = 400

func (a *app) ticket(c *call) string {
	if ck, err := c.r.Cookie("frontarr"); err == nil {
		return ck.Value
	}
	return ""
}

// device says which device a sign-in belongs to. One from before devices gets its own now.
func (s *store) device(ticket string) string {
	if ticket == "" {
		return ""
	}
	h := hashToken(ticket)
	var dev string
	var uid, exp int64
	if s.db.QueryRow(`SELECT device,user_id,expires FROM sessions WHERE hash=? AND expires>?`, h, time.Now().Unix()).Scan(&dev, &uid, &exp) != nil {
		return ""
	}
	if dev != "" {
		return dev
	}
	dev = randomHex(16)
	err := s.tx(func(tx *sql.Tx) error {
		r, err := tx.Exec(`UPDATE sessions SET device=? WHERE hash=? AND device=''`, dev, h)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 { // another request was first
			return tx.QueryRow(`SELECT device FROM sessions WHERE hash=?`, h).Scan(&dev)
		}
		_, err = tx.Exec(`INSERT INTO device_users(device,user_id,until,used) VALUES(?,?,?,?)`, dev, uid, exp, time.Now().Unix())
		return err
	})
	if err != nil {
		return ""
	}
	return dev
}

// enter makes this person the one using the device. fresh: they just proved who
// they are, so their 90 days start again.
func (a *app) enter(c *call, uid int64, fresh bool) error {
	old := a.ticket(c)
	dev := a.st.device(old)
	if dev == "" {
		dev = randomHex(16)
	}
	t, now := randomHex(32), time.Now()
	var exp int64
	err := a.st.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO device_users(device,user_id,until,used) VALUES(?,?,?,?)
 ON CONFLICT(device,user_id) DO UPDATE SET used=excluded.used, until=CASE WHEN ? THEN max(until,excluded.until) ELSE until END`,
			dev, uid, now.AddDate(0, 0, sessionDays).Unix(), now.Unix(), fresh); err != nil {
			return err
		}
		if err := tx.QueryRow(`SELECT max(until) FROM device_users WHERE device=?`, dev).Scan(&exp); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM sessions WHERE hash=? OR expires<=?`, hashToken(old), now.Unix()); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO sessions(hash,user_id,expires,device) VALUES(?,?,?,?)`, hashToken(t), uid, exp, dev); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM device_users WHERE device NOT IN (SELECT device FROM sessions)`)
		return err
	})
	if err != nil {
		return err
	}
	a.cookie(c, t, cookieAge(exp))
	a.limitsSoon(uid)
	return nil
}

func cookieAge(expires int64) int {
	return int(min(expires-time.Now().Unix(), cookieDays*86400))
}

// settle makes the sign-in last as long as the account on it that lasts longest.
func (a *app) settle(c *call, dev string) error {
	var exp int64
	if err := a.st.db.QueryRow(`SELECT ifnull(max(until),0) FROM device_users WHERE device=?`, dev).Scan(&exp); err != nil {
		return err
	}
	if _, err := a.st.db.Exec(`UPDATE sessions SET expires=? WHERE device=?`, exp, dev); err != nil {
		return err
	}
	a.cookie(c, a.ticket(c), cookieAge(exp))
	return nil
}

type deviceAccount struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Thumb string `json:"thumb"`
	On    bool   `json:"on"`
	Keep  bool   `json:"keep"`
	PIN   bool   `json:"pin"`
	Lock  bool   `json:"lock"` // asks for its own PIN or password; see lock.go
}

func (a *app) deviceAccounts(dev string, on int64) ([]deviceAccount, []*user, error) {
	out := []deviceAccount{}
	rows, err := a.st.db.Query(`SELECT u.id,u.name,u.thumb,u.protected,d.until,u.account_token,EXISTS(SELECT 1 FROM locks l WHERE l.user_id=u.id) FROM device_users d JOIN users u ON u.id=d.user_id WHERE d.device=? AND d.until>? ORDER BY d.rowid`, dev, time.Now().Unix())
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var unknown []*user
	for rows.Next() {
		var x deviceAccount
		var pin int
		var until int64
		var tok string
		if err := rows.Scan(&x.ID, &x.Name, &x.Thumb, &pin, &until, &tok, &x.Lock); err != nil {
			return nil, nil, err
		}
		x.On, x.Keep, x.PIN = x.ID == on, until == forever, pin == 1
		if pin < 0 {
			unknown = append(unknown, &user{ID: x.ID, AccountToken: tok})
		}
		out = append(out, x)
	}
	return out, unknown, rows.Err()
}

// accounts lists who can be switched to here. Also answers a device where
// everyone at hand has only stepped out, so it can show them to choose from.
func (a *app) accounts(c *call) (any, error) {
	t := a.ticket(c)
	dev := a.st.device(t)
	var on int64
	if c.u != nil {
		on = c.u.ID
	}
	l, unknown, err := a.deviceAccounts(dev, on)
	if err != nil {
		return nil, err
	}
	if len(unknown) > 0 { // pictures and PINs of accounts from before this
		ctx, cancel := context.WithTimeout(c.r.Context(), 4*time.Second)
		var wg sync.WaitGroup
		for _, u := range unknown {
			wg.Go(func() { a.plexSelf(ctx, u) })
		}
		wg.Wait()
		cancel()
		if l, _, err = a.deviceAccounts(dev, on); err != nil {
			return nil, err
		}
	}
	keep, kept := false, false
	for _, x := range l {
		keep = keep || x.On && x.Keep
		kept = kept || x.Keep
	}
	if kept {
		a.cookie(c, t, cookieDays*86400)
	}
	// pick: whether opening Frontarr here asks who is watching.
	return map[string]any{"accounts": l, "keep": keep, "pick": len(l) > 0 && c.u == nil || len(l) > 1 && !keep}, nil
}

type plexSelf struct {
	UUID      string `json:"uuid"`
	Thumb     string `json:"thumb"`
	Protected *bool  `json:"protected"`
}

// plexSelf asks Plex about this account: its picture and whether it has a PIN.
func (a *app) plexSelf(ctx context.Context, u *user) (*plexSelf, error) {
	p := newPlex(plexTV, u.AccountToken, a.clientID)
	var me plexSelf
	if err := p.call(ctx, "GET", "/api/v2/user", nil, &me); err != nil {
		return nil, err
	}
	// Once an account is known to have a PIN, only Plex's own list of the Home
	// (or its word that there is no Home) says it has none any more. A refusal,
	// or a list without them, is no answer: the PIN is still asked for.
	var stored int
	a.st.db.QueryRow(`SELECT protected FROM users WHERE id=?`, u.ID).Scan(&stored)
	known := stored == 1
	if me.Protected == nil || known && !*me.Protected {
		var home struct {
			Users []homePerson `json:"users"`
		}
		err := p.call(ctx, "GET", "/api/v2/home/users", nil, &home)
		if err != nil && !errors.Is(err, errNotFound) && !errors.Is(err, errUnauthorized) {
			return nil, err
		}
		pin := known && !errors.Is(err, errNotFound)
		for _, x := range home.Users {
			if int64(x.ID) == u.ID {
				pin, me.UUID = x.Protected, x.UUID
			}
		}
		me.Protected = &pin
	}
	_, err := a.st.db.Exec(`UPDATE users SET thumb=?,protected=? WHERE id=?`, me.Thumb, *me.Protected, u.ID)
	return &me, err
}

func (a *app) switchAccount(c *call) (any, error) {
	var in struct {
		ID  int64
		PIN string
	}
	if err := c.body(&in); err != nil {
		return nil, err
	}
	dev := a.st.device(a.ticket(c))
	u, err := scanUser(a.st.db.QueryRow(`SELECT `+userCols+` FROM users WHERE id=(SELECT user_id FROM device_users WHERE device=? AND user_id=? AND until>?)`, dev, in.ID, time.Now().Unix()))
	if dev == "" || err != nil {
		return nil, httpErr{403, "That account has to sign in here again. Choose Add account."}
	}
	proved := false
	ctx, cancel := context.WithTimeout(c.r.Context(), 20*time.Second)
	defer cancel()
	me, err := a.plexSelf(ctx, u)
	switch {
	case errors.Is(err, errUnauthorized):
		return nil, httpErr{403, "Plex signed that account out. Choose Add account to sign in again."}
	case err != nil:
		// Plex can't be asked: only an account known to have no PIN may go on.
		var pin int
		if a.st.db.QueryRow(`SELECT protected FROM users WHERE id=?`, u.ID).Scan(&pin) != nil || pin != 0 {
			return nil, httpErr{502, "Plex couldn't be asked about that account's PIN. Try again in a moment."}
		}
	case *me.Protected:
		if tries.tooMany(-u.ID, false) {
			return nil, httpErr{429, "Too many wrong PINs. Wait five minutes."}
		}
		if in.PIN == "" {
			return map[string]any{"pin": true}, nil
		}
		var ok struct {
			ID num `json:"id"`
		}
		err := newPlex(plexTV, u.AccountToken, a.clientID).call(ctx, "POST", "/api/v2/home/users/"+url.PathEscape(me.UUID)+"/switch", url.Values{"pin": {in.PIN}}, &ok)
		if errors.Is(err, errUnauthorized) {
			tries.tooMany(-u.ID, true)
			a.remember("signin", u.Name, "A wrong PIN was typed when switching account", false)
			return nil, httpErr{403, "That PIN isn't right."}
		}
		if err != nil {
			return nil, err
		}
		if int64(ok.ID) != u.ID {
			return nil, errors.New("Plex answered for someone else")
		}
		proved = true
	}
	if err := a.enter(c, u.ID, proved); err != nil {
		return nil, err
	}
	a.remember("signin", u.Name, "Switched to on a device they use", true)
	return map[string]any{"done": true, "name": u.Name}, nil
}

// keepMe turns "Keep me signed in as me" on or off for whoever is using this device.
func (a *app) keepMe(c *call) (any, error) {
	var in struct{ On bool }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	dev := a.st.device(a.ticket(c))
	if dev == "" {
		return nil, httpErr{401, "Sign in first."}
	}
	until := forever
	if !in.On {
		until = time.Now().AddDate(0, 0, sessionDays).Unix()
	}
	if _, err := a.st.db.Exec(`UPDATE device_users SET until=? WHERE device=? AND user_id=?`, until, dev, c.u.ID); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, a.settle(c, dev)
}

// signOut takes one account off this device. The others stay, to choose from.
func (a *app) signOut(c *call, uid int64) error {
	t := a.ticket(c)
	dev := a.st.device(t)
	if dev == "" {
		a.cookie(c, "", -1)
		return nil
	}
	if _, err := a.st.db.Exec(`DELETE FROM device_users WHERE device=? AND (user_id=? OR until<=?)`, dev, uid, time.Now().Unix()); err != nil {
		return err
	}
	var left int
	if err := a.st.db.QueryRow(`SELECT count(*) FROM device_users WHERE device=?`, dev).Scan(&left); err != nil {
		return err
	}
	if left == 0 {
		if _, err := a.st.db.Exec(`DELETE FROM sessions WHERE device=?`, dev); err != nil {
			return err
		}
		a.cookie(c, "", -1)
		return nil
	}
	if _, err := a.st.db.Exec(`UPDATE sessions SET user_id=0 WHERE device=? AND user_id=?`, dev, uid); err != nil {
		return err
	}
	return a.settle(c, dev)
}

func (a *app) logout(c *call) (any, error) {
	return map[string]bool{"ok": true}, a.signOut(c, c.u.ID)
}

func (a *app) accountRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/accounts", a.api(false, a.accounts))
	m.HandleFunc("POST /api/accounts/switch", a.api(false, a.switchAccount))
	m.HandleFunc("POST /api/accounts/keep", a.api(true, a.keepMe))
}
