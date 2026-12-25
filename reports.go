package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
)

// Reports and dashboards: plays and hours by person, library, title, device
// and time, the most and never watched, what was added, how streams were
// sent, and storage. BackTrackarr keeps the history and works the report
// out; Frontarr asks it as the person looking and draws the answer.
//
// So BackTrackarr decides who sees what: the owner sees everyone and may
// pick a person, anyone else gets their own plays, and nothing from a Plex
// library hidden from them. Rows carry their library ("section"), so the
// filter every answer passes through leaves hidden libraries out here too.

func (a *app) reportRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/reports", a.api(true, a.reports))
}

var reportDayRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func (a *app) reports(c *call) (any, error) {
	q := url.Values{}
	for _, k := range []string{"from", "to"} {
		if v := c.r.URL.Query().Get(k); reportDayRE.MatchString(v) {
			q.Set(k, v)
		}
	}
	// Whose plays: BackTrackarr turns any name into the asker's own unless
	// they may see everyone's.
	if who := c.r.URL.Query().Get("who"); who != "" && len(who) <= 200 {
		q.Set("user", who)
	}
	var out json.RawMessage
	if err := a.btkFor(c.u).call(c.r.Context(), "GET", "/api/reports", q, &out); err != nil {
		if e, ok := err.(httpErr); ok && e.code == 404 {
			return nil, httpErr{404, "This BackTrackarr is too old for reports. Update BackTrackarr, then look again."}
		}
		return nil, err
	}
	return out, nil
}
