package main

import (
	"errors"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Switching between the people of a Plex Home, as Plex does: managed users
// and children have no sign-in of their own, so Plex hands out their token
// to a Home member who knows the PIN, if there is one.

type homePerson struct {
	ID         num    `json:"id"`
	UUID       string `json:"uuid"`
	Name       string `json:"title"`
	Thumb      string `json:"thumb"`
	Protected  bool   `json:"protected"`
	Restricted bool   `json:"restricted"`
	Admin      bool   `json:"admin"`
	Guest      bool   `json:"guest"`
}

type pinTries struct {
	sync.Mutex
	at map[int64][]time.Time
}

var tries = pinTries{at: map[int64][]time.Time{}}

// tooMany keeps someone from guessing a PIN: five wrong in five minutes.
func (t *pinTries) tooMany(uid int64, wrong bool) bool {
	t.Lock()
	defer t.Unlock()
	var keep []time.Time
	for _, x := range t.at[uid] {
		if time.Since(x) < 5*time.Minute {
			keep = append(keep, x)
		}
	}
	if wrong {
		keep = append(keep, time.Now())
	}
	t.at[uid] = keep
	return len(keep) >= 5
}

func (a *app) people(c *call) (any, error) {
	var out struct {
		Users []homePerson `json:"users"`
	}
	err := newPlex(plexTV, c.u.AccountToken, a.clientID).call(c.r.Context(), "GET", "/api/v2/home/users", nil, &out)
	if errors.Is(err, errNotFound) || errors.Is(err, errUnauthorized) {
		return map[string]any{"people": []homePerson{}, "me": c.u.ID}, nil // not in a Plex Home
	}
	if err != nil {
		return nil, err
	}
	var list []homePerson
	for _, p := range out.Users {
		if !p.Guest {
			list = append(list, p)
		}
	}
	return map[string]any{"people": list, "me": c.u.ID}, nil
}

func (a *app) switchPerson(c *call) (any, error) {
	var in struct{ UUID, PIN string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if in.UUID == "" {
		return nil, bad("Choose who is watching.")
	}
	if tries.tooMany(c.u.ID, false) {
		return nil, httpErr{429, "Too many wrong PINs. Wait five minutes."}
	}
	ctx := c.r.Context()
	// Plex lets the Home's owner into anyone without their PIN; Frontarr
	// asks for it whenever the person has one, whoever is switching.
	if in.PIN == "" {
		var home struct {
			Users []homePerson `json:"users"`
		}
		if err := newPlex(plexTV, c.u.AccountToken, a.clientID).call(ctx, "GET", "/api/v2/home/users", nil, &home); err != nil && !errors.Is(err, errNotFound) && !errors.Is(err, errUnauthorized) {
			return nil, err
		}
		for _, p := range home.Users {
			if p.UUID == in.UUID && p.Protected {
				return map[string]any{"pin": true}, nil
			}
		}
	}
	q := url.Values{}
	if in.PIN != "" {
		q.Set("pin", in.PIN)
	}
	var who struct {
		account
		Token string `json:"authToken"`
	}
	err := newPlex(plexTV, c.u.AccountToken, a.clientID).call(ctx, "POST", "/api/v2/home/users/"+url.PathEscape(in.UUID)+"/switch", q, &who)
	if errors.Is(err, errUnauthorized) {
		tries.tooMany(c.u.ID, true)
		if in.PIN == "" {
			return map[string]any{"pin": true}, nil
		}
		a.remember("signin", c.u.Name, "A wrong PIN was typed when switching user", false)
		return nil, httpErr{403, "That PIN isn't right."}
	}
	if err != nil {
		return nil, err
	}
	if who.Token == "" || who.ID == 0 {
		return nil, errors.New("Plex didn't hand over that person")
	}
	all, err := servers(ctx, a.clientID, who.Token)
	if err != nil {
		return nil, err
	}
	machine := a.st.kv("machine_id")
	var pick *server
	for i := range all {
		if all[i].MachineID == machine {
			pick = &all[i]
		}
	}
	if pick == nil {
		return nil, httpErr{403, a.shown(who.Name) + " can't open this Plex server. Share it with them in Plex first."}
	}
	if _, err := a.st.db.Exec(`INSERT INTO users(id,name,owner,account_token,server_token) VALUES(?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET name=excluded.name,owner=excluded.owner,account_token=excluded.account_token,server_token=excluded.server_token`,
		int64(who.ID), who.Name, pick.Owned, who.Token, pick.AccessToken); err != nil {
		return nil, err
	}
	if err := a.enter(c, int64(who.ID), true); err != nil {
		return nil, err
	}
	a.remember("signin", who.Name, "Switched in from "+a.shown(c.u.Name), true)
	if us, err := a.st.users(); err == nil {
		for _, u := range us {
			if u.ID == int64(who.ID) && u.CopiedAt == 0 {
				a.copier.start(u, false)
			}
		}
	}
	return map[string]any{"done": true, "name": who.Name}, nil
}

func (a *app) peopleRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/people", a.api(true, a.people))
	m.HandleFunc("POST /api/people/switch", a.api(true, a.switchPerson))
}
