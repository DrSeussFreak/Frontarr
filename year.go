package main

import (
	"net/http"
	"sort"
	"strconv"
	"time"
)

// A year in review for each person, from the play history Frontarr copies
// from Plex. Everyone sees their own year; the owner may look at anyone's.
// Plex calls the server's owner account 1 in its history.

type yearTop struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Plays int    `json:"plays"`
}

func (a *app) yearRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/year", a.api(true, a.yearReview))
}

func (a *app) yearReview(c *call) (any, error) {
	now := time.Now()
	year, _ := strconv.Atoi(c.r.FormValue("year"))
	if year < 1900 || year > now.Year() {
		year = now.Year()
	}
	who := c.u
	var people []map[string]any
	if c.u.Owner {
		us, err := a.st.users()
		if err != nil {
			return nil, err
		}
		for _, u := range us {
			people = append(people, map[string]any{"id": u.ID, "name": a.displayName(u.Name)})
			if id := c.r.FormValue("who"); id != "" && id == strconv.FormatInt(u.ID, 10) {
				who = u
			}
		}
	}
	accounts := []any{who.ID}
	if who.Owner {
		accounts = append(accounts, 1)
	}
	from := time.Date(year, 1, 1, 0, 0, 0, 0, time.Local)
	to := from.AddDate(1, 0, 0)
	if to.After(now) {
		to = now // Plex sometimes keeps plays with a date in the future
	}
	in := "?"
	if len(accounts) > 1 {
		in = "?,?"
	}
	// Someone looking at their own year sees only what Plex still gives them:
	// a title since taken from them by a limit isn't named or counted. What
	// has left the server altogether is theirs to remember.
	still := ""
	args := append(accounts, from.Unix(), to.Unix())
	if !c.u.Owner {
		still, args = ` AND (i.key IS NULL OR `+theirs("i.key")+`)`, append(args, c.u.ID)
	}
	rows, err := a.st.db.Query(`SELECT p.key, ifnull(p.type,''), ifnull(p.title,''), ifnull(p.show_title,''), p.viewed_at, ifnull(i.duration,0), ifnull(i.show_key,'')
		FROM plays p LEFT JOIN items i ON i.key=p.key WHERE p.account IN (`+in+`) AND p.viewed_at>=? AND p.viewed_at<?`+still+` ORDER BY p.viewed_at`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	months := make([]int, 12)
	weekdays := make([]int, 7)
	days := map[string]int{}
	movies, shows, artists := map[string]*yearTop{}, map[string]*yearTop{}, map[string]*yearTop{}
	count := map[string]int{}
	var seconds int64
	untimed := 0
	add := func(m map[string]*yearTop, k, key, title string) {
		if title == "" {
			return
		}
		t := m[k]
		if t == nil {
			t = &yearTop{Key: key, Title: title}
			m[k] = t
		}
		t.Plays++
	}
	for rows.Next() {
		var key, typ, title, show, showKey string
		var at, dur int64
		if err := rows.Scan(&key, &typ, &title, &show, &at, &dur, &showKey); err != nil {
			return nil, err
		}
		t := time.Unix(at, 0).In(time.Local)
		months[t.Month()-1]++
		weekdays[t.Weekday()]++
		days[t.Format("2006-01-02")]++
		count[typ]++
		if dur > 0 {
			seconds += dur / 1000
		} else {
			untimed++
		}
		switch typ {
		case "movie":
			if key == "" {
				add(movies, "t:"+title, "", title) // no longer on the server
			} else {
				add(movies, key, key, title)
			}
		case "episode":
			add(shows, show, showKey, show)
		case "track":
			add(artists, show, "", show)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	top := func(m map[string]*yearTop) []*yearTop {
		l := make([]*yearTop, 0, len(m))
		for _, t := range m {
			l = append(l, t)
		}
		sort.Slice(l, func(i, j int) bool {
			if l[i].Plays != l[j].Plays {
				return l[i].Plays > l[j].Plays
			}
			return l[i].Title < l[j].Title
		})
		if len(l) > 10 {
			l = l[:10]
		}
		return l
	}
	busiest, most := "", 0
	for d, n := range days {
		if n > most || n == most && d < busiest {
			busiest, most = d, n
		}
	}
	// The years there is history for, newest first.
	var lo int64
	a.st.db.QueryRow(`SELECT ifnull(min(viewed_at),0) FROM plays WHERE account IN (`+in+`) AND viewed_at>=?`, append(accounts, time.Date(2008, 1, 1, 0, 0, 0, 0, time.Local).Unix())...).Scan(&lo) // Plex began in 2008; earlier dates are mistakes
	years := []int{}
	first := now.Year()
	if lo > 0 {
		first = time.Unix(lo, 0).In(time.Local).Year()
	}
	for y := now.Year(); y >= first; y-- {
		years = append(years, y)
	}
	return map[string]any{
		"year": year, "who": who.ID, "name": a.displayName(who.Name), "people": people, "years": years,
		"plays": count["movie"] + count["episode"] + count["track"], "movies": count["movie"], "episodes": count["episode"], "tracks": count["track"],
		"hours": seconds / 3600, "untimed": untimed, "days": len(days), "busiest": busiest, "busiestPlays": most,
		"months": months, "weekdays": weekdays,
		"topMovies": top(movies), "topShows": top(shows), "topArtists": top(artists),
		"complete": a.st.kv("history_complete") != "",
	}, nil
}
