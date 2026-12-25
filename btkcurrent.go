package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ---- keeping BackTrackarr's address current by itself ----
//
// Every 15 minutes this server checks that BackTrackarr's home address still
// answers as the same BackTrackarr (it takes the key it gave). When it
// doesn't, it asks BackTrackarr for its addresses over the away address, or
// looks on the network for the BackTrackarr that takes the key, and keeps the
// new address quietly. The change is logged and shown under Connections.
// Each turn also gives BackTrackarr this server's own addresses.

var btkTried struct {
	sync.Mutex
	at time.Time
}

func (a *app) btkKeepOften() {
	time.Sleep(90 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		a.btkRefind(ctx, false)
		ran("btk", a.btkWatch(ctx))
		if a.btk().URL != "" {
			if err := a.btkTellSelf(ctx); err != nil {
				log.Printf("giving BackTrackarr this server's addresses: %v", err)
			}
		}
		cancel()
		time.Sleep(15 * time.Minute)
	}
}

// btkIsOurs says whether the BackTrackarr at base takes the key it gave.
func btkIsOurs(ctx context.Context, base, key string) bool {
	if base == "" || key == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(base, "/")+"/api/me", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	resp, err := btkClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var me map[string]any
	return resp.StatusCode == 200 && json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&me) == nil
}

// btkRefind checks the home address and, when it's wrong, finds BackTrackarr
// again. It says what it changed ("" when nothing). Unless forced, a search
// runs at most every 10 minutes.
func (a *app) btkRefind(ctx context.Context, force bool) string {
	b := a.btk()
	if b.Key == "" || b.URL == "" || btkIsOurs(ctx, b.URL, b.Key) {
		return ""
	}
	btkTried.Lock()
	if !force && time.Since(btkTried.at) < 10*time.Minute {
		btkTried.Unlock()
		return ""
	}
	btkTried.at = time.Now()
	btkTried.Unlock()

	to, away := "", b.Away
	// BackTrackarr's own word, over the away address.
	if b.Away != "" {
		var said struct{ Home, Away string }
		if (btkConn{URL: b.Away, Key: b.Key}).call(ctx, "GET", "/api/frontarr/addresses", nil, &said) == nil {
			if h, err := cleanWeb(said.Home); err == nil && h != "" && h != b.URL && btkIsOurs(ctx, h, b.Key) {
				to = h
			}
			if w, err := cleanWeb(said.Away); err == nil && w != "" {
				away = w
			}
		}
	}
	// Or the network.
	if to == "" {
		hosts, ports := []string{}, []string{"8787"}
		if u, err := url.Parse(b.URL); err == nil {
			hosts = append(hosts, u.Hostname())
			if p := u.Port(); p != "" && p != "8787" {
				ports = append(ports, p)
			}
		}
		found := btkSearch(ctx, hosts, ports, func(ctx context.Context, u string) bool {
			return u != b.URL && btkLooks(ctx, u, 800*time.Millisecond) && btkIsOurs(ctx, u, b.Key)
		})
		if len(found) > 0 {
			to = found[0]
		}
	}
	if to == "" {
		if away != b.Away {
			b.Away = away
			j, _ := json.Marshal(b)
			a.st.setKV("backtrackarr", string(j))
		}
		log.Printf("BackTrackarr's home address %s doesn't answer as BackTrackarr, and it wasn't found on the network", b.URL)
		return ""
	}
	msg := fmt.Sprintf("BackTrackarr moved from %s to %s; the new address is kept", b.URL, to)
	b.URL, b.Away = to, away
	j, _ := json.Marshal(b)
	if err := a.st.setKV("backtrackarr", string(j)); err != nil {
		log.Printf("keeping BackTrackarr's new address: %v", err)
		return ""
	}
	log.Print(msg)
	a.st.setKV("backtrackarr_moved", time.Now().Format("Jan 2, 15:04")+": "+msg)
	return msg
}

// btkRefindNow is the "Find again now" button under Connections.
func (a *app) btkRefindNow(c *call) (any, error) {
	if a.btk().URL == "" {
		return nil, httpErr{409, "BackTrackarr isn't connected."}
	}
	msg := a.btkRefind(c.r.Context(), true)
	if msg == "" {
		msg = "BackTrackarr's home address is right, or no BackTrackarr that takes the key was found."
	}
	return map[string]any{"message": msg}, nil
}
