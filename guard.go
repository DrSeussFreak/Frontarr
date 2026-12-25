package main

import "time"

// What a person may see.
//
// Plex decides it: which libraries are shared with them, and for a managed or
// child account the rating and label limits besides. Frontarr never works
// that out for itself. Each person's copy is read from Plex as that person,
// so Plex has already applied every limit, and each title it gave them leaves
// one row in state (user_id, key). A copy that read every library through
// removes the rows of what Plex no longer gives them.
//
// So a title is a person's when state has a row for them and it. The items
// table is everybody's titles together and must never be listed, counted,
// named or pictured for a person without that check. Everything that sends
// titles goes through one of the helpers here; guard_test.go asks every
// route as a restricted member and fails when anything else comes back.

// theirs is the SQL for "Plex gave this person the title in col". It takes
// one argument, the person's id, where it stands in the statement.
func theirs(col string) string {
	return `EXISTS(SELECT 1 FROM state g WHERE g.user_id=? AND g.key=` + col + `)`
}

// has says whether Plex gave this person the title.
func (s *store) has(userID int64, key string) bool {
	var n int
	s.db.QueryRow(`SELECT 1 FROM state WHERE user_id=? AND key=?`, userID, key).Scan(&n)
	return n == 1
}

// limitsFresh is how old a copy may be when its person comes in on a device
// without it being read again.
var limitsFresh = 10 * time.Minute

// limitsSoon reads a person's copy from Plex again when they are switched to
// or sign in on a device, so a limit set in Plex since the last copy holds
// here within minutes of them picking Frontarr up, not at the next six-hourly
// copy. The owner has no limits to bring. When another copy is running, the
// six-hourly one brings it.
func (a *app) limitsSoon(uid int64) {
	us, err := a.st.users()
	if err != nil {
		return
	}
	for _, u := range us {
		if u.ID == uid && !u.Owner && u.CopiedAt != 0 && time.Since(time.Unix(u.CopiedAt, 0)) > limitsFresh {
			a.copier.start(u, false)
		}
	}
}
