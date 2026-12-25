package main

import (
	"strings"
	"testing"
)

func TestNotifications(t *testing.T) {
	a, _, owner, do := setup(t)
	a.st.db.Exec(`INSERT INTO users(id,name,owner,account_token,server_token) VALUES(9,'Kid',0,'k','s')`)
	kid, _ := a.st.sessionUser(func() string { s, _ := a.st.newSession(9); return s }())
	a.st.db.Exec(`INSERT INTO items(key,type,title,show_key,show_title,guid) VALUES('e9','episode','Pilot','s9','Show','g-e'),('m9','movie','Film','','','g-m')`)
	a.st.db.Exec(`INSERT INTO state(user_id,key,views,viewed_leaves) VALUES(9,'s9',0,3),(9,'e9',0,0)`) // Plex gave them the show and its new episode, not the film
	_, b := do("GET", "/api/notifications", nil)
	if !strings.Contains(b, `"last":0`) {
		t.Fatal(b)
	}
	a.tell(event{Event: "added", Text: "Added Show"}, owner, "e9")
	a.tell(event{Event: "added", Text: "Added Film"}, owner, "m9")
	a.tell(event{Event: "recorded", Text: "Recorded News"}, nil, "")
	a.tell(event{Event: "started"}, owner, "m9") // not news for the apps
	_, b = do("GET", "/api/notifications?since=0", nil)
	if !strings.Contains(b, `"last":3`) || !strings.Contains(b, `"items":[]`) {
		t.Fatal("a new device got old news:", b)
	}
	f := a.feed()
	one := func(u *user) (n []string) {
		for _, x := range f {
			if g, ok := a.feedFor(u, x); ok {
				n = append(n, g.Title+": "+g.Text)
			}
		}
		return
	}
	if got := strings.Join(one(owner), "|"); got != "New episode: Added Show|New on Plex: Added Film|Recording finished: Recorded News" {
		t.Fatal(got)
	}
	if got := strings.Join(one(kid), "|"); got != "New episode: Added Show" {
		t.Fatal(got)
	}
	a.st.db.Exec(`INSERT INTO lists(id,user_id,name,kind,source,source_key) VALUES(70,9,'Watchlist','watchlist','plex','w')`)
	a.st.db.Exec(`INSERT INTO list_items VALUES(70,0,'','g-m','Film',0,'movie')`)
	// On their watchlist, but Plex doesn't give them the film (a rating limit, say): not a word.
	if got := strings.Join(one(kid), "|"); got != "New episode: Added Show" {
		t.Fatal("told of a film Plex doesn't give them:", got)
	}
	a.st.db.Exec(`INSERT INTO state(user_id,key,views) VALUES(9,'m9',0)`)
	if got := strings.Join(one(kid), "|"); got != "New episode: Added Show|From your watchlist: Film is ready to watch." {
		t.Fatal(got)
	}
	_, b = do("GET", "/api/notifications?since=1", nil)
	if !strings.Contains(b, "Added Film") || strings.Contains(b, "Added Show") {
		t.Fatal(b)
	}
}
