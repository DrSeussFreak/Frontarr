package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// filters lists every filter and sort Plex offers for each library, next to
// what Frontarr has for it: frontarr filters
func filters(a *app) {
	us, err := a.st.users()
	if err != nil || len(us) == 0 {
		fmt.Println("nobody has signed in yet")
		return
	}
	ctx, p := context.Background(), a.plex(us[0])
	mc, err := p.get(ctx, "/library/sections", nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, s := range mc.Directory {
		var r struct {
			MediaContainer struct {
				Meta struct {
					Type []struct {
						Type  string
						Title string
						Field []struct{ Key, Title, Type string }
						Sort  []struct{ Key, Title string }
					}
				}
			}
		}
		q := url.Values{"includeMeta": {"1"}, "X-Plex-Container-Start": {"0"}, "X-Plex-Container-Size": {"0"}}
		if err := p.call(ctx, "GET", "/library/sections/"+s.Key+"/all", q, &r); err != nil {
			fmt.Println(s.Title, err)
			continue
		}
		for _, t := range r.MediaContainer.Meta.Type {
			var have, lack, sorts, noSorts []string
			for _, f := range t.Field {
				name := f.Key[strings.LastIndex(f.Key, ".")+1:]
				if _, ok := plexRules[name]; ok || name == "decade" {
					have = append(have, f.Key)
				} else {
					lack = append(lack, f.Key+" ("+f.Title+", "+f.Type+")")
				}
			}
			for _, f := range t.Sort {
				name := f.Key[strings.LastIndex(f.Key, ".")+1:]
				if _, ok := plexSorts[name]; ok {
					sorts = append(sorts, f.Key)
				} else {
					noSorts = append(noSorts, f.Key+" ("+f.Title+")")
				}
			}
			fmt.Printf("== %s / %s\n has: %s\n lacks: %s\n sorts: %s\n lacks sorts: %s\n", s.Title, t.Type, strings.Join(have, " "), strings.Join(lack, ", "), strings.Join(sorts, " "), strings.Join(noSorts, ", "))
		}
	}
}

// tryRules proves the translation to Plex on the real server without changing
// anything: every smart list that has rules, then one trial rule for each
// filter and sort: frontarr rules
func tryRules(a *app) {
	us, err := a.st.users()
	if err != nil || len(us) == 0 {
		fmt.Println("nobody has signed in yet")
		return
	}
	if err := a.st.refreshFacts(); err != nil {
		fmt.Println(err)
		return
	}
	ctx, u := context.Background(), us[0]
	ls, _ := a.st.userLists(u.ID, "rules<>''")
	for _, l := range ls {
		var sm smart
		json.Unmarshal(l.Rules, &sm)
		_, _, f, items, err := a.toPlex(ctx, u, l.Kind, &sm)
		fmt.Println("list", l.Name, len(items), err, f)
	}
	for _, t := range []string{"movie", "show", "episode", "album", "track"} {
		lib := map[string]string{"movie": "movie", "show": "show", "episode": "show", "album": "artist", "track": "artist"}[t]
		var library string
		a.st.db.QueryRow(`SELECT title FROM sections WHERE type=? AND title NOT LIKE '%book%' LIMIT 1`, lib).Scan(&library)
		base := rule{Field: "library", Op: "is", Value: library}
		for field, f := range smartFields {
			if plexNames[field] == "" {
				continue
			}
			for _, op := range smartOps[f.kind] {
				v := map[string]string{"text": "the", "number": "7", "date": "2020-06-01", "yesno": "yes"}[f.kind]
				if strings.HasSuffix(op, "in the last") {
					v = "400 days"
				}
				if field == "year" {
					v = "2005"
				}
				if f.kind == "tag" || f.kind == "choice" {
					q := `SELECT value FROM tags JOIN items i USING(key) WHERE kind='` + f.sql + `' AND i.type='` + t + `' GROUP BY 1 ORDER BY count(*) DESC LIMIT 1`
					if f.kind == "choice" {
						q = `SELECT ` + strings.ReplaceAll(f.sql, "{i}", "i") + ` FROM items i WHERE i.type='` + t + `' GROUP BY 1 ORDER BY count(*) DESC LIMIT 1`
					}
					v = ""
					a.st.db.QueryRow(q).Scan(&v)
					if v == "" {
						continue
					}
				}
				sm := &smart{Type: t, Match: "all", Sort: "title", Rules: []rule{base, {Field: field, Op: op, Value: v}}}
				_, _, _, items, err := a.toPlex(ctx, u, "collection", sm)
				if err != nil {
					fmt.Println("NO ", t, field, op, v, "->", err)
				} else if len(items) > 0 {
					fmt.Println("yes", t, field, op, v, len(items))
				}
			}
		}
	}
}
