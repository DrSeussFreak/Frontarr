package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver"
)

const schema = `
CREATE TABLE IF NOT EXISTS kv(k TEXT PRIMARY KEY, v TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS users(id INTEGER PRIMARY KEY, name TEXT, owner INT, account_token TEXT, server_token TEXT, copied_at INT DEFAULT 0);
CREATE TABLE IF NOT EXISTS sessions(hash TEXT PRIMARY KEY, user_id INT, expires INT);
CREATE TABLE IF NOT EXISTS sections(id TEXT PRIMARY KEY, title TEXT, type TEXT);
CREATE TABLE IF NOT EXISTS items(
 key TEXT PRIMARY KEY, section TEXT, type TEXT, guid TEXT, title TEXT, sort_title TEXT COLLATE NOCASE, year INT,
 summary TEXT, studio TEXT, content_rating TEXT, rating REAL, audience REAL, duration INT,
 added_at INT, updated_at INT, released TEXT, thumb TEXT, art TEXT,
 show_key TEXT, show_title TEXT, season INT, episode INT, leaf_count INT,
 resolution TEXT, vcodec TEXT, size INT, imdb TEXT, tmdb TEXT, tvdb TEXT, detail_at INT DEFAULT 0);
CREATE TABLE IF NOT EXISTS details(key TEXT PRIMARY KEY, json BLOB) WITHOUT ROWID; -- the full Plex record, gzipped
CREATE INDEX IF NOT EXISTS items_browse ON items(section,type,sort_title);
CREATE INDEX IF NOT EXISTS items_added ON items(type,added_at);
CREATE INDEX IF NOT EXISTS items_show ON items(show_key);
CREATE INDEX IF NOT EXISTS items_guid ON items(guid);
CREATE TABLE IF NOT EXISTS tags(key TEXT, kind TEXT, value TEXT COLLATE NOCASE, PRIMARY KEY(key,kind,value)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS tags_value ON tags(kind,value);
CREATE TABLE IF NOT EXISTS state(user_id INT, key TEXT, views INT, offset INT, last_viewed INT, rating REAL, viewed_leaves INT, run INT,
 PRIMARY KEY(user_id,key)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS state_key ON state(key);
CREATE INDEX IF NOT EXISTS state_half ON state(user_id,last_viewed) WHERE offset>0;
CREATE INDEX IF NOT EXISTS state_seen ON state(user_id,last_viewed) WHERE views>0;
CREATE TABLE IF NOT EXISTS plays(history_key TEXT PRIMARY KEY, account INT, key TEXT, type TEXT, title TEXT, show_title TEXT, season INT, episode INT, viewed_at INT);
CREATE INDEX IF NOT EXISTS plays_at ON plays(viewed_at);
CREATE INDEX IF NOT EXISTS plays_who ON plays(account,viewed_at,key,type,title,show_title);
CREATE TABLE IF NOT EXISTS lists(id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INT, name TEXT, kind TEXT, source TEXT, source_key TEXT, rules TEXT DEFAULT '', plex TEXT DEFAULT '', note TEXT DEFAULT '',
 edited INT DEFAULT 0, hidden INT DEFAULT 0, updated_at INT);
CREATE UNIQUE INDEX IF NOT EXISTS lists_source ON lists(user_id,source,source_key) WHERE source<>'own';
CREATE TABLE IF NOT EXISTS list_items(list_id INT, pos INT, key TEXT, guid TEXT, title TEXT, year INT, type TEXT, PRIMARY KEY(list_id,pos)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS bt_outbox(id INTEGER PRIMARY KEY, bt_list TEXT, body TEXT); -- list changes BackTrackarr hasn't taken yet
`

// quickIndexes hold everything Search, Up next, New TV and Your year look through. The titles
// themselves, with their descriptions, are more than the database keeps in
// memory at once, so looking through those reads the disk again every time:
// tens of milliseconds on a fast computer, hundreds on a small server.
const quickIndexes = `CREATE INDEX IF NOT EXISTS items_find ON items(type,title,sort_title,key);
CREATE INDEX IF NOT EXISTS items_find_main ON items(sort_title,key,type,title) WHERE type IN('movie','show','artist','album');
CREATE INDEX IF NOT EXISTS items_find_parts ON items(sort_title,key,type,title) WHERE type IN('episode','track');
CREATE INDEX IF NOT EXISTS items_played ON items(key,duration,show_key);
CREATE INDEX IF NOT EXISTS items_next ON items(show_key,type,added_at,season,episode,key,year);
CREATE INDEX IF NOT EXISTS items_brief ON items(key,type,show_key,season,episode,year,added_at);
CREATE INDEX IF NOT EXISTS state_unseen ON state(user_id,key) WHERE views=0;
CREATE INDEX IF NOT EXISTS items_full ON items(key,detail_at) WHERE detail_at>0;`

type store struct{ db *sql.DB }

func openStore(dir string) (*store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	p := filepath.Join(dir, "frontarr.db")
	// The file holds Plex tokens: create it readable by this user only.
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()
	db, err := sql.Open("sqlite3", "file:"+p+"?_pragma=busy_timeout(15000)&_pragma=journal_mode(wal)&_pragma=synchronous(normal)&_pragma=cache_size(-32768)&_pragma=temp_store(memory)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(6)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	// Added after the first version; the error only says it's already there.
	db.Exec(`ALTER TABLE items ADD COLUMN parent_key TEXT DEFAULT ''`)
	for _, col := range []string{"acodec TEXT", "container TEXT", "channels INT", "bitrate INT", "height INT", "original TEXT", "edition TEXT", "versions INT", "age INT", "popularity INT", "trashed INT", "file TEXT",
		"r_imdb REAL", "r_tmdb REAL", "r_critics REAL", "r_audience REAL"} {
		db.Exec(`ALTER TABLE items ADD COLUMN ` + col)
	}
	db.Exec(`ALTER TABLE state ADD COLUMN skips INT DEFAULT 0`)
	db.Exec(`ALTER TABLE state ADD COLUMN last_rated INT DEFAULT 0`)
	db.Exec(`ALTER TABLE sessions ADD COLUMN device TEXT DEFAULT ''`)
	for _, col := range []string{"unlocked", "seen", "proved"} { // see lock.go
		db.Exec(`ALTER TABLE sessions ADD COLUMN ` + col + ` INT DEFAULT 0`)
	}
	db.Exec(`ALTER TABLE users ADD COLUMN thumb TEXT DEFAULT ''`)
	db.Exec(`ALTER TABLE users ADD COLUMN protected INT DEFAULT -1`) // has a Plex Home PIN; -1: not asked yet
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS device_users(device TEXT, user_id INT, until INT, used INT, PRIMARY KEY(device,user_id));
CREATE INDEX IF NOT EXISTS items_parent ON items(parent_key);
CREATE INDEX IF NOT EXISTS items_seasons ON items(show_key,type,season);
` + quickIndexes + `
CREATE TABLE IF NOT EXISTS outbox(user_id INT, key TEXT, kind TEXT, value REAL, at INT, PRIMARY KEY(user_id,key,kind)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS servers(id INTEGER PRIMARY KEY, machine_id TEXT UNIQUE, name TEXT, url TEXT);
CREATE TABLE IF NOT EXISTS user_servers(user_id INT, server_id INT, token TEXT, PRIMARY KEY(user_id,server_id)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS listening(user_id INT, key TEXT, offset INT, at INT, PRIMARY KEY(user_id,key)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS continue_hidden(user_id INT, key TEXT, at INT, plex INT, PRIMARY KEY(user_id,key)) WITHOUT ROWID;` + placeTables + mirrorTable + listGenTable + watchGenTable + haveGenTable + syncTable + laterTable); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(lockSchema); err != nil {
		db.Close()
		return nil, err
	}
	st := &store{db}
	if err := st.newListNumbers(); err != nil {
		db.Close()
		return nil, err
	}
	return st, nil
}

// newListNumbers changes a database from before December 2026 over, once, to
// never giving a new list the number of a deleted one. Much is kept by that
// number (a list's order, what was left out, its Plex copy, changes a phone
// has still to send), and a new list took it over. SQLite can only promise
// this for a table made that way, so the table is made again.
func (s *store) newListNumbers() error {
	var made string
	if err := s.db.QueryRow(`SELECT sql FROM sqlite_master WHERE type='table' AND name='lists'`).Scan(&made); err != nil {
		return err
	}
	if strings.Contains(made, "AUTOINCREMENT") {
		return nil
	}
	const cols = `id,user_id,name,kind,source,source_key,rules,plex,note,edited,hidden,updated_at`
	return s.tx(func(tx *sql.Tx) error {
		for _, q := range []string{
			`CREATE TABLE lists_new(id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INT, name TEXT, kind TEXT, source TEXT, source_key TEXT, rules TEXT DEFAULT '', plex TEXT DEFAULT '', note TEXT DEFAULT '',
 edited INT DEFAULT 0, hidden INT DEFAULT 0, updated_at INT)`,
			`INSERT INTO lists_new(` + cols + `) SELECT ` + cols + ` FROM lists`,
			`DROP TABLE lists`,
			`ALTER TABLE lists_new RENAME TO lists`,
			`CREATE UNIQUE INDEX lists_source ON lists(user_id,source,source_key) WHERE source<>'own'`,
			listGenTable, // its triggers went with the old table
			// Go on above what deleted lists left behind too.
			`DELETE FROM sqlite_sequence WHERE name='lists'`,
			`INSERT INTO sqlite_sequence(name,seq) SELECT 'lists', ifnull(max(id),0) FROM (SELECT id FROM lists
 UNION ALL SELECT list_id FROM list_items UNION ALL SELECT list_id FROM list_order UNION ALL SELECT list_id FROM list_out
 UNION ALL SELECT list_id FROM list_place UNION ALL SELECT list_id FROM list_mirror)`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *store) kv(k string) string {
	var v string
	s.db.QueryRow(`SELECT v FROM kv WHERE k=?`, k).Scan(&v)
	return v
}

func (s *store) setKV(k, v string) error {
	_, err := s.db.Exec(`INSERT INTO kv VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, k, v)
	return err
}

func (s *store) clientID() (string, error) {
	if v := s.kv("client_id"); v != "" {
		return v, nil
	}
	v := "frontarr-" + randomHex(12)
	return v, s.setKV("client_id", v)
}

func (s *store) tx(fn func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type user struct {
	ID                        int64
	Name                      string
	Owner                     bool
	AccountToken, ServerToken string
	CopiedAt                  int64
}

const userCols = `id,name,owner,account_token,server_token,copied_at`

func scanUser(r interface{ Scan(...any) error }) (*user, error) {
	var u user
	err := r.Scan(&u.ID, &u.Name, &u.Owner, &u.AccountToken, &u.ServerToken, &u.CopiedAt)
	return &u, err
}

func (s *store) users() ([]*user, error) {
	rows, err := s.db.Query(`SELECT ` + userCols + ` FROM users ORDER BY owner DESC,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*user
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

const sessionDays = 90

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func (s *store) newSession(userID int64) (string, error) {
	t := randomHex(32)
	_, err := s.db.Exec(`INSERT INTO sessions(hash,user_id,expires) VALUES(?,?,?)`, hashToken(t), userID, time.Now().AddDate(0, 0, sessionDays).Unix())
	return t, err
}

func (s *store) sessionUser(t string) (*user, error) {
	return scanUser(s.db.QueryRow(`SELECT `+userCols+` FROM users WHERE id=(SELECT s.user_id FROM sessions s LEFT JOIN device_users d ON d.device=s.device AND d.user_id=s.user_id
 WHERE s.hash=? AND s.expires>? AND (s.device='' OR d.until>?))`, hashToken(t), time.Now().Unix(), time.Now().Unix()))
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}
