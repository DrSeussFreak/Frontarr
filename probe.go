package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// probe shows the shape of a Plex answer, for development. It can only read,
// and it leaves out anything that looks like a sign-in or a file path.
//
//	frontarr probe /livetv/dvrs
func probe(a *app, paths []string) {
	us, err := a.st.users()
	if err != nil || len(us) == 0 {
		fmt.Println("nobody has signed in yet")
		return
	}
	for _, path := range paths {
		var v any
		err := a.plex(us[0]).call(context.Background(), "GET", path, nil, &v)
		b, _ := json.MarshalIndent(trim(v), "", " ")
		fmt.Printf("== %s %v\n%s\n", path, err, b)
	}
}

const keep = 6

func trim(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, y := range x {
			l := strings.ToLower(k)
			if strings.Contains(l, "token") || strings.Contains(l, "secret") || strings.Contains(l, "password") || l == "file" || strings.Contains(l, "auth") || l == "location" || l == "path" || l == "uri" || l == "summary" {
				delete(x, k)
				continue
			}
			x[k] = trim(y)
		}
	case []any:
		if len(x) > keep {
			return []any{trim(x[0]), fmt.Sprintf("… %d in all", len(x))}
		}
		for i := range x {
			x[i] = trim(x[i])
		}
	}
	return v
}
