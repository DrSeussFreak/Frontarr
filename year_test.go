package main

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestYearInReview(t *testing.T) {
	a, _, u, do := setup(t)
	a.st.db.Exec(`INSERT INTO users(id,name,owner,account_token,server_token) VALUES(9,'Kid',0,'k','s')`)
	// Last year, asked for by number: in the first days of January this
	// year has no January 2 in the past yet.
	year := time.Now().Year() - 1
	q := "/api/year?year=" + strconv.Itoa(year)
	at := time.Date(year, 1, 2, 20, 0, 0, 0, time.Local).Unix()
	a.st.db.Exec(`INSERT INTO plays VALUES('h5',1,'m3','movie','Older','',0,0,?)`, time.Date(year-1, 12, 30, 20, 0, 0, 0, time.Local).Unix())
	a.st.db.Exec(`INSERT INTO plays VALUES('h1',1,'m1','movie','Film A','',0,0,?)`, at)
	a.st.db.Exec(`INSERT INTO plays VALUES('h2',1,'m1','movie','Film A','',0,0,?)`, at+60)
	a.st.db.Exec(`INSERT INTO plays VALUES('h3',9,'e1','episode','Ep','Show B',1,1,?)`, at)
	a.st.db.Exec(`INSERT INTO plays VALUES('h4',1,'m2','movie','Future','',0,0,?)`, time.Now().Add(1000*time.Hour).Unix())
	_, b := do("GET", q, nil)
	if !strings.Contains(b, `"movies":2`) || !strings.Contains(b, `"title":"Film A","plays":2`) || strings.Contains(b, "Show B") || strings.Contains(b, "Future") || strings.Contains(b, "Older") {
		t.Fatal(b)
	}
	_, b = do("GET", q+"&who=9", nil)
	if !strings.Contains(b, `"episodes":1`) || !strings.Contains(b, "Show B") || strings.Contains(b, "Film A") {
		t.Fatal(b)
	}
	_ = u
}
