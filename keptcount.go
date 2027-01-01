package main

import (
	"fmt"
	"math"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
)

// haveGenTable counts every change to which titles there are and who may see
// them, whoever makes it. Something watched, a new poster or a new place in
// Plex doesn't count. While the number stands still, so do the counts below.
const haveGenTable = `
CREATE TABLE IF NOT EXISTS have_gen(n INT);
INSERT INTO have_gen SELECT 0 WHERE NOT EXISTS(SELECT 1 FROM have_gen);
CREATE TRIGGER IF NOT EXISTS have_items_i AFTER INSERT ON items BEGIN UPDATE have_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS have_items_u AFTER UPDATE ON items WHEN old.key IS NOT new.key OR old.type IS NOT new.type OR old.section IS NOT new.section
 OR old.show_key IS NOT new.show_key OR (old.added_at IS NULL) IS NOT (new.added_at IS NULL) BEGIN UPDATE have_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS have_items_d AFTER DELETE ON items BEGIN UPDATE have_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS have_state_i AFTER INSERT ON state BEGIN UPDATE have_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS have_state_u AFTER UPDATE ON state WHEN old.key IS NOT new.key OR old.user_id IS NOT new.user_id BEGIN UPDATE have_gen SET n=n+1; END;
CREATE TRIGGER IF NOT EXISTS have_state_d AFTER DELETE ON state BEGIN UPDATE have_gen SET n=n+1; END;`

type keptCount struct {
	gen int64
	n   int
}

// count runs a query that counts titles one person may see, and keeps the
// answer until titles come or go: with a very large library, counting is most
// of the work of Home. Only for queries that ask nothing but which titles
// there are, their type, library and show, and who may see them.
func (a *app) count(query string, args ...any) (int, error) {
	// The number is read first: a change made meanwhile only means that this
	// is counted once more.
	var gen int64
	if err := a.st.db.QueryRow(`SELECT n FROM have_gen`).Scan(&gen); err != nil {
		return 0, err
	}
	key := fmt.Sprintf("%s|%q", query, args)
	if v, ok := a.counts.Load(key); ok && v.(keptCount).gen == gen {
		return v.(keptCount).n, nil
	}
	var n int
	if err := a.st.db.QueryRow(query, args...).Scan(&n); err != nil {
		return 0, err
	}
	a.counts.Store(key, keptCount{gen, n})
	return n, nil
}

// memoryLimit is how much memory the container may use (0: no limit known).
func memoryLimit(files ...string) int64 {
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		// "max", or a number near the largest there is, means no limit.
		if n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err == nil && n > 0 && n < math.MaxInt64/2 {
			return n
		}
	}
	return 0
}

// mindMemory has Go tidy up sooner when it nears the container's limit,
// instead of growing until Docker stops the server. GOMEMLIMIT, when set, wins.
func mindMemory() {
	if os.Getenv("GOMEMLIMIT") != "" {
		return
	}
	if n := memoryLimit("/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory/memory.limit_in_bytes"); n > 0 {
		debug.SetMemoryLimit(n / 5 * 4)
	}
}
