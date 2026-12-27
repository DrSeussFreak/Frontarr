package main

import (
	"strings"
	"testing"
	"time"
)

// A year in review reads only that person's plays, however many the rest of
// the household has.
func TestYearReadsOnePersonsPlays(t *testing.T) {
	a, _, _, _ := setup(t)
	kid := asUser(t, a, 8)
	now := time.Now().Unix()
	if _, err := a.st.db.Exec(`WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<200000)
		INSERT INTO plays(history_key,account,key,type,title,show_title,viewed_at) SELECT 'h'||x, CASE WHEN x>199950 THEN 8 ELSE 7 END, 'gone'||x, 'episode', 'Episode '||x, 'Show '||(x%500), ?-(200000-x)*600 FROM n`, now-600); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	code, b := kid("GET", "/api/year", nil)
	t.Log("took", time.Since(began))
	if code != 200 {
		t.Fatal(code, b)
	}
	for _, q := range []string{`SELECT p.title FROM plays p WHERE p.account IN (?) AND p.viewed_at>=? AND p.viewed_at<? ORDER BY p.viewed_at`, `SELECT ifnull(min(viewed_at),0) FROM plays WHERE account IN (?) AND viewed_at>=? AND 0<=?`} {
		rows, err := a.st.db.Query("EXPLAIN QUERY PLAN "+q, 8, 1, now)
		if err != nil {
			t.Fatal(err)
		}
		plan := ""
		for rows.Next() {
			var x, y, z int
			var s string
			rows.Scan(&x, &y, &z, &s)
			plan += s + "; "
		}
		rows.Close()
		if !strings.Contains(plan, "COVERING INDEX plays_who (account=?") {
			t.Errorf("reads more than this person's plays: %s", plan)
		}
	}
}
