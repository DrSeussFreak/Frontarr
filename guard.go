package main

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
