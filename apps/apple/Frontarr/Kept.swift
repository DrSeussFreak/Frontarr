import Foundation
import SQLite3

// The Mac's own copy, for reading. While the server answers, the app keeps
// what this person sees there (libraries, titles with their progress, lists
// and Home) in a small database on this Mac, and asks the server only for what
// changed since last time (GET /api/changes, see sync.go on the server). When
// no server answers, the pages are drawn from this copy: it gives the same
// answers the server would, as far as it can. Nothing is ever sent to the
// server from here, and no Plex sign-in is kept: only what is shown.
//
// Posters are the pictures the app already keeps on disk (Pictures.swift,
// with its own limit in Settings). This file knows nothing of the app's
// windows, so apps/mac/check-kept.sh can try it without opening any.

/// Whether a card counts as watched, and how many episodes under it are left: as the server works it out.
func keptSeen(type: String, views: Int, leaves: Int, seen: Int) -> (watched: Bool, left: Int) {
    guard type == "show" || type == "season" else { return (views > 0, 0) }
    let left = max(leaves - seen, 0)
    return (leaves > 0 && left == 0, left)
}

/// The columns a library is ordered by here; anything the copy can't order by goes by title.
func keptOrder(_ sort: String, desc: Bool) -> String {
    let by = ["added": "addedAt", "year": "year", "released": "released", "rating": "rating", "runtime": "duration", "lastWatched": "lastAt", "plays": "views", "myRating": "myRating", "random": "random()"][sort] ?? ""
    let first = by.isEmpty ? "" : by + (desc && by != "random()" ? " DESC" : "") + ","
    return first + "sort" + (desc && (sort.isEmpty || sort == "title") ? " DESC" : "") + ",showTitle COLLATE NOCASE,season,episode,key"
}

/// For LIKE: the person's words, with nothing in them meaning anything special.
func keptLike(_ q: String) -> String {
    q.replacingOccurrences(of: "\\", with: "\\\\").replacingOccurrences(of: "%", with: "\\%").replacingOccurrences(of: "_", with: "\\_")
}

/// The saved answer to "who am I", as it is used with no server: only what can be read here is offered.
func keptMe(_ me: Data) -> Data? {
    guard var m = (try? JSONSerialization.jsonObject(with: me)) as? [String: Any], m["signedIn"] as? Bool == true else { return nil }
    m["kept"] = true; m["live"] = false; m["backtrackarr"] = false; m["owner"] = false; m["locked"] = false
    m["sections"] = ((m["sections"] as? [[String: Any]]) ?? []).filter { $0["kind"] as? String != "photo" && $0["type"] as? String != "photo" }
    return try? JSONSerialization.data(withJSONObject: m)
}

/// Which changes may wait for the server when none answers: the same few it takes later (later.go on the server).
func laterWaits(_ method: String, _ path: String, _ body: [String: Any]) -> Bool {
    guard method == "POST" else { return false }
    let parts = path.split(separator: "/", omittingEmptySubsequences: false).map(String.init)
    func number(_ s: String) -> Bool { !s.isEmpty && s.allSatisfy { $0.isASCII && $0.isNumber } }
    switch parts.first ?? "" {
    case "progress" where parts.count == 1:
        return (body["live"] as? String ?? "").isEmpty && !(body["key"] as? String ?? "").isEmpty && ["stopped", "paused"].contains(body["state"] as? String ?? "")
    case "watched" where parts.count == 2, "rate" where parts.count == 2: return number(parts[1])
    case "prefs" where parts.count == 1: return true
    case "list" where parts.count == 3 && parts[2] == "edit" && number(parts[1]):
        switch body["op"] as? String ?? "" {
        case "add": return !((body["keys"] as? [String]) ?? []).isEmpty
        case "remove": return !(((body["item"] as? [String: Any])?["key"] as? String) ?? "").isEmpty
        default: return false
        }
    default: return false
    }
}

/// Settings saved all at once, as the single ones that differ: each goes to the server by itself, so another device's other setting stays.
func laterPrefs(_ was: [String: Any], _ now: [String: Any]) -> [(key: String, value: Any?)] {
    func text(_ v: Any) -> Data { (try? JSONSerialization.data(withJSONObject: [v], options: [.sortedKeys])) ?? Data() }
    var out: [(key: String, value: Any?)] = now.filter { was[$0.key] == nil || text(was[$0.key]!) != text($0.value) }.map { ($0.key, $0.value) }
    out += was.keys.filter { now[$0] == nil }.map { ($0, nil) }
    return out.sorted { $0.key < $1.key }
}

/// A list's titles after one edit made here: added at the end, or one taken out (the nth of that title, counted from 0).
func laterList(_ keys: [String], _ edit: [String: Any]) -> [String] {
    switch edit["op"] as? String ?? "" {
    case "add":
        let once = edit["once"] as? Bool == true
        return keys + ((edit["keys"] as? [String]) ?? []).filter { !once || !keys.contains($0) }
    case "remove":
        let item = edit["item"] as? [String: Any], k = item?["key"] as? String ?? "", nth = (item?["nth"] as? NSNumber)?.intValue ?? 0
        var seen = 0
        return keys.filter { if $0 != k { return true }; seen += 1; return seen - 1 != nth }
    default: return keys
    }
}

final class KeptStore: @unchecked Sendable {
    private var db: OpaquePointer?
    private let lock = NSLock()
    private static let gone = unsafeBitCast(-1, to: sqlite3_destructor_type.self) // SQLite copies the text

    private static let schema = [
        "CREATE TABLE IF NOT EXISTS titles(key TEXT PRIMARY KEY, section TEXT, type TEXT, title TEXT, sort TEXT COLLATE NOCASE, year INT, thumb TEXT, art TEXT, showTitle TEXT, showKey TEXT, parent TEXT, season INT, episode INT, duration INT, addedAt INT, summary TEXT, studio TEXT, contentRating TEXT, released TEXT, rating REAL, leaves INT, place INT, views INT, seen INT, lastAt INT, myRating REAL)",
        "CREATE INDEX IF NOT EXISTS titles_browse ON titles(section,type,sort)",
        "CREATE INDEX IF NOT EXISTS titles_show ON titles(showKey,type)",
        "CREATE INDEX IF NOT EXISTS titles_parent ON titles(parent)",
        "CREATE TABLE IF NOT EXISTS lists(id INTEGER PRIMARY KEY, json TEXT)",
        "CREATE TABLE IF NOT EXISTS kv(k TEXT PRIMARY KEY, v TEXT)",
        // Changes made with no server, until the server has them: each with an id of its own and the time it was made.
        "CREATE TABLE IF NOT EXISTS later(n INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT, at INT, path TEXT, body TEXT, target TEXT, tries INT DEFAULT 0)",
    ]

    /// Opens the copy at this file, making it when it isn't there. Nil when that can't be done: the app then goes on without one.
    init?(path: String) {
        guard sqlite3_open_v2(path, &db, SQLITE_OPEN_READWRITE | SQLITE_OPEN_CREATE | SQLITE_OPEN_FULLMUTEX, nil) == SQLITE_OK else { sqlite3_close(db); return nil }
        for s in Self.schema { guard run(s) else { sqlite3_close(db); return nil } }
    }
    deinit { sqlite3_close(db) }

    // ---- SQLite, plainly ----

    private func prepare(_ sql: String, _ args: [Any]) -> OpaquePointer? {
        var st: OpaquePointer?
        guard sqlite3_prepare_v2(db, sql, -1, &st, nil) == SQLITE_OK else { return nil }
        bind(st, args)
        return st
    }
    private func bind(_ st: OpaquePointer?, _ args: [Any]) {
        for (i, a) in args.enumerated() {
            let n = Int32(i + 1)
            switch a {
            case let v as String: sqlite3_bind_text(st, n, v, -1, Self.gone)
            case let v as Int: sqlite3_bind_int64(st, n, Int64(v))
            case let v as Int64: sqlite3_bind_int64(st, n, v)
            case let v as Double: sqlite3_bind_double(st, n, v)
            default: sqlite3_bind_null(st, n)
            }
        }
    }
    @discardableResult private func run(_ sql: String, _ args: [Any] = []) -> Bool {
        guard let st = prepare(sql, args) else { return false }
        defer { sqlite3_finalize(st) }
        return sqlite3_step(st) == SQLITE_DONE
    }
    /// Every row, each value as text, a whole number or a number with a point.
    private func rows(_ sql: String, _ args: [Any] = []) -> [[Any]] {
        guard let st = prepare(sql, args) else { return [] }
        defer { sqlite3_finalize(st) }
        var out: [[Any]] = []
        while sqlite3_step(st) == SQLITE_ROW {
            var r: [Any] = []
            for i in 0..<sqlite3_column_count(st) {
                switch sqlite3_column_type(st, i) {
                case SQLITE_INTEGER: r.append(Int(sqlite3_column_int64(st, i)))
                case SQLITE_FLOAT: r.append(sqlite3_column_double(st, i))
                case SQLITE_NULL: r.append("")
                default: r.append(sqlite3_column_text(st, i).map { String(cString: $0) } ?? "")
                }
            }
            out.append(r)
        }
        return out
    }
    private func kvRaw(_ k: String) -> String { rows("SELECT v FROM kv WHERE k=?", [k]).first?.first as? String ?? "" }
    private func setKV(_ k: String, _ v: String) { run("INSERT OR REPLACE INTO kv(k,v) VALUES(?,?)", [k, v]) }
    private func locked<T>(_ f: () -> T) -> T { lock.lock(); defer { lock.unlock() }; return f() }

    // ---- what the app asks of it ----

    /// What to give the server next time.
    var marker: String { locked { kvRaw("marker") } }
    /// Titles in the copy.
    var count: Int { locked { rows("SELECT count(*) FROM titles").first?.first as? Int ?? 0 } }
    /// When it last caught up with the server.
    var asOf: Date? { locked { Double(kvRaw("at")).map { Date(timeIntervalSince1970: $0) } } }
    /// Whose copy it is: a name and a server.
    var who: String { locked { kvRaw("who") } }
    /// There is something to show without a server.
    var has: Bool { locked { !kvRaw("marker").isEmpty && keptMe(Data(kvRaw("me").utf8)) != nil } }

    /// Forgets everything: signed out, or someone else signed in.
    func wipe() { locked { for t in ["titles", "lists", "kv", "later"] { run("DELETE FROM " + t) } } }

    // ---- changes made with no server: kept here first, sent when the server answers ----

    /// Changes made here that the server doesn't have yet.
    var waiting: Int { locked { rows("SELECT count(*) FROM later").first?.first as? Int ?? 0 } }

    /// Keeps a change that can't reach the server now, and makes it in the copy so the pages show it.
    /// Nil when it isn't one that may wait. The server takes each id once and the newest change wins.
    func keep(_ path: String, _ body: Data?, now: Date = .now) -> Data? {
        let b = (body.flatMap { try? JSONSerialization.jsonObject(with: $0) } as? [String: Any]) ?? [:]
        guard laterWaits("POST", path, b) else { return nil }
        let ms = Int(now.timeIntervalSince1970 * 1000), secs = ms / 1000
        func text(_ v: Any) -> String { String(decoding: (try? JSONSerialization.data(withJSONObject: v)) ?? Data("{}".utf8), as: UTF8.self) }
        func add(_ p: String, _ o: [String: Any], _ target: String, onlyLast: Bool) {
            if onlyLast { run("DELETE FROM later WHERE target=?", [target]) }
            run("INSERT INTO later(id,at,path,body,target) VALUES(?,?,?,?,?)", [UUID().uuidString.lowercased(), ms, p, text(o), target])
        }
        let seen = "UPDATE titles SET seen=(SELECT count(*) FROM titles e WHERE e.type='episode' AND e.views>0 AND (e.parent=titles.key OR e.showKey=titles.key)) WHERE type IN('show','season') AND "
        return locked {
            guard !kvRaw("marker").isEmpty else { return nil }
            let key = path.split(separator: "/").dropFirst().first.map(String.init) ?? ""
            run("BEGIN")
            var ok = true
            switch path.split(separator: "/").first.map(String.init) ?? "" {
            case "prefs":
                if var me = parsed(kvRaw("me")) as? [String: Any] {
                    for (k, v) in laterPrefs(me["prefs"] as? [String: Any] ?? [:], b) { add("pref", ["key": k, "value": v ?? NSNull()], "pref:" + k, onlyLast: true) }
                    me["prefs"] = b
                    setKV("me", text(me))
                } else { ok = false }
            case "progress":
                let k = b["key"] as? String ?? "", t = max((b["time"] as? NSNumber)?.intValue ?? 0, 0), dur = (b["duration"] as? NSNumber)?.intValue ?? 0
                add(path, b, "place:" + k, onlyLast: true) // only where it was left last
                if dur > 0, t >= dur * 9 / 10 { run("UPDATE titles SET views=max(views,1),place=0,lastAt=? WHERE key=?", [secs, k]) }
                else { run("UPDATE titles SET place=?,lastAt=? WHERE key=?", [t, secs, k]) }
                run(seen + "key IN(SELECT parent FROM titles WHERE key=?1 AND type='episode' UNION SELECT showKey FROM titles WHERE key=?1 AND type='episode')", [k])
            case "watched":
                add(path, b, "seen:" + key, onlyLast: false)
                // A series or a season: everything under it, too.
                run("UPDATE titles SET views=?1,place=0 WHERE key=?2 OR ((showKey=?2 OR parent=?2) AND type IN('episode','track'))", [b["watched"] as? Bool == true ? 1 : 0, key])
                run(seen + "(key=?1 OR showKey=?1 OR parent=?1 OR key IN(SELECT parent FROM titles WHERE key=?1 UNION SELECT showKey FROM titles WHERE key=?1))", [key])
            case "rate":
                add(path, b, "rate:" + key, onlyLast: false)
                run("UPDATE titles SET myRating=? WHERE key=?", [max((b["rating"] as? NSNumber)?.doubleValue ?? 0, 0), key])
            default: // a list edit
                // Only a plain list: one made by rules, or the watchlist, is worked out by the server.
                if var l = allLists().first(where: { ($0["id"] as? NSNumber)?.stringValue == key }), l["smart"] as? Bool != true, ["fixed", "collection"].contains(l["kind"] as? String ?? "") {
                    add(path, b, "list:" + key, onlyLast: false)
                    let keys = laterList(l["keys"] as? [String] ?? [], b)
                    l["keys"] = keys; l["count"] = keys.count
                    run("INSERT OR REPLACE INTO lists(id,json) VALUES(?,?)", [(l["id"] as? NSNumber)?.intValue ?? 0, text(l)])
                } else { ok = false }
            }
            run(ok ? "COMMIT" : "ROLLBACK")
            return ok ? Data(#"{"ok":true,"later":true}"#.utf8) : nil
        }
    }

    /// What to send the server now: up to 200 of what was kept, oldest first. Nil when nothing waits.
    func outgoing(device: String, now: Date = .now) -> Data? {
        locked {
            let rs = rows("SELECT id,at,path,body FROM later ORDER BY n LIMIT 200")
            guard !rs.isEmpty else { return nil }
            let changes: [[String: Any]] = rs.map { ["id": $0[0], "at": $0[1], "method": "POST", "path": $0[2], "body": parsed($0[3] as? String ?? "") ?? [String: Any]()] }
            return try? JSONSerialization.data(withJSONObject: ["now": Int(now.timeIntervalSince1970 * 1000), "device": device, "changes": changes])
        }
    }

    /// The server said what it did with each of those: only what it couldn't do just now stays, to be sent again.
    /// `out` is how many were left out because something newer was there, or because they couldn't be made.
    func sent(_ asked: Data, _ answer: Data) -> (taken: Int, out: Int, left: Int) {
        guard let a = (try? JSONSerialization.jsonObject(with: answer)) as? [String: Any], let results = a["results"] as? [[String: Any]],
              let q = (try? JSONSerialization.jsonObject(with: asked)) as? [String: Any], let changes = q["changes"] as? [[String: Any]] else { return (0, 0, 0) }
        var said: [String: String] = [:]
        for r in results { if let id = r["id"] as? String { said[id] = r["outcome"] as? String ?? "" } }
        return locked {
            var taken = 0, out = 0, left = 0
            run("BEGIN")
            for c in changes {
                guard let id = c["id"] as? String else { continue }
                switch said[id] ?? "again" {
                case "again": run("UPDATE later SET tries=tries+1 WHERE id=?", [id]); left += 1
                case let o: if o == "older" || o == "refused" { out += 1 }; run("DELETE FROM later WHERE id=?", [id]); taken += 1
                }
            }
            run("DELETE FROM later WHERE tries>=8") // it never worked: given up, so the rest isn't held back for ever
            run("COMMIT")
            return (taken, out, left)
        }
    }

    /// The server answered who is signed in: remembered for when it doesn't. Another person, or another server, starts the copy over.
    func signedIn(who: String, me: Data, menu: Data?) {
        locked {
            if kvRaw("who") != who { for t in ["titles", "lists", "kv", "later"] { run("DELETE FROM " + t) }; setKV("who", who) }
            setKV("me", String(decoding: me, as: UTF8.self))
            if let menu { setKV("smart", String(decoding: menu, as: UTF8.self)) }
        }
    }

    /// Takes one answer of GET /api/changes in, all of it or none.
    func take(_ answer: Data) -> (ok: Bool, changed: Bool, more: Bool) {
        guard let a = (try? JSONSerialization.jsonObject(with: answer)) as? [String: Any], let marker = a["marker"] as? String, !marker.isEmpty else { return (false, false, false) }
        func s(_ d: [String: Any], _ k: String) -> String { d[k] as? String ?? "" }
        func n(_ d: [String: Any], _ k: String) -> Int { (d[k] as? NSNumber)?.intValue ?? 0 }
        func f(_ d: [String: Any], _ k: String) -> Double { (d[k] as? NSNumber)?.doubleValue ?? 0 }
        func text(_ v: Any) -> String { (try? JSONSerialization.data(withJSONObject: v)).map { String(decoding: $0, as: UTF8.self) } ?? "" }
        return locked {
            var changed = false
            guard run("BEGIN IMMEDIATE") else { return (false, false, false) }
            if a["reset"] as? Bool == true { run("DELETE FROM titles"); run("DELETE FROM lists"); run("DELETE FROM kv WHERE k IN('home','libraries')"); changed = true }
            if let l = a["libraries"] as? [Any] { setKV("libraries", text(l)); changed = true }
            var put: OpaquePointer?
            sqlite3_prepare_v2(db, "INSERT OR REPLACE INTO titles VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", -1, &put, nil)
            for t in (a["titles"] as? [[String: Any]]) ?? [] {
                let sort = s(t, "sort")
                sqlite3_reset(put)
                bind(put, [s(t, "key"), s(t, "section"), s(t, "type"), s(t, "title"), sort.isEmpty ? s(t, "title") : sort, n(t, "year"), s(t, "thumb"), s(t, "art"), s(t, "show"), s(t, "showKey"), s(t, "parent"),
                           n(t, "season"), n(t, "episode"), n(t, "duration"), n(t, "added"), s(t, "summary"), s(t, "studio"), s(t, "contentRating"), s(t, "released"), f(t, "rating"),
                           n(t, "leaves"), n(t, "offset"), n(t, "views"), n(t, "seen"), n(t, "last"), f(t, "myRating")])
                sqlite3_step(put); changed = true
            }
            sqlite3_finalize(put)
            for l in (a["lists"] as? [[String: Any]]) ?? [] { run("INSERT OR REPLACE INTO lists(id,json) VALUES(?,?)", [n(l, "id"), text(l)]); changed = true }
            if let g = a["gone"] as? [String: Any] {
                for k in (g["titles"] as? [String]) ?? [] { run("DELETE FROM titles WHERE key=?", [k]); changed = true }
                for k in (g["lists"] as? [String]) ?? [] { run("DELETE FROM lists WHERE id=?", [Int(k) ?? -1]); changed = true }
            }
            if let h = a["home"] as? [Any] { setKV("home", text(h)); changed = true }
            setKV("marker", marker); setKV("at", String(Date().timeIntervalSince1970))
            guard run("COMMIT") else { run("ROLLBACK"); return (false, false, false) }
            return (true, changed, a["more"] as? Bool == true)
        }
    }

    // ---- the server's answers, from the copy ----

    private static let card = "SELECT t.key,t.type,t.title,t.year,t.thumb,t.showTitle,t.showKey," +
        "CASE t.type WHEN 'episode' THEN ifnull((SELECT x.thumb FROM titles x WHERE x.key=t.showKey),'') WHEN 'track' THEN ifnull((SELECT x.thumb FROM titles x WHERE x.key=t.parent),'') ELSE '' END," +
        "t.season,t.episode,t.duration,t.place,t.views,t.leaves,t.seen FROM titles t "
    private func cards(_ rest: String, _ args: [Any] = []) -> [[String: Any]] {
        rows(Self.card + rest, args).map { r in
            func s(_ i: Int) -> String { r[i] as? String ?? "" }
            func n(_ i: Int) -> Int { r[i] as? Int ?? Int(r[i] as? Double ?? 0) }
            let seen = keptSeen(type: s(1), views: n(12), leaves: n(13), seen: n(14))
            return ["key": s(0), "type": s(1), "title": s(2), "year": n(3), "thumb": s(4), "show": s(5), "showKey": s(6), "showThumb": s(7), "season": n(8), "episode": n(9), "duration": n(10), "offset": n(11), "watched": seen.watched, "left": seen.left]
        }
    }
    /// Cards for these keys, in their order; keys the copy doesn't have are left out.
    private func byKeys(_ keys: [String]) -> [[String: Any]] {
        var got: [String: [String: Any]] = [:]
        var rest = Array(Set(keys))
        while !rest.isEmpty {
            let part = Array(rest.prefix(400)); rest.removeFirst(part.count)
            for c in cards("WHERE t.key IN(" + part.map { _ in "?" }.joined(separator: ",") + ")", part) { got[c["key"] as? String ?? ""] = c }
        }
        return keys.compactMap { got[$0] }
    }
    private func parsed(_ text: String) -> Any? { try? JSONSerialization.jsonObject(with: Data(text.utf8)) }

    private func home() -> [String: Any] {
        let rows = ((parsed(kvRaw("home")) as? [[String: Any]]) ?? []).compactMap { r -> [String: Any]? in
            let cs = byKeys((r["keys"] as? [String]) ?? [])
            return cs.isEmpty ? nil : ["title": r["title"] as? String ?? "", "link": r["link"] as? String ?? "", "cards": cs, "total": cs.count]
        }
        return ["rows": rows]
    }
    private func items(_ q: [String: String]) -> [String: Any] {
        var wh = "WHERE t.section=? AND t.type=?"; var args: [Any] = [q["section"] ?? "", q["type"] ?? ""]
        if let l = q["letter"], !l.isEmpty {
            if l == "#" { wh += " AND NOT upper(substr(t.sort,1,1)) BETWEEN 'A' AND 'Z'" } else { wh += " AND upper(substr(t.sort,1,1))=?"; args.append(l.uppercased()) }
        }
        let total = rows("SELECT count(*) FROM titles t " + wh, args).first?.first as? Int ?? 0
        let at = max(0, Int(q["offset"] ?? "") ?? 0)
        return ["total": total, "marks": [Any](), "cards": cards(wh + " ORDER BY " + keptOrder(q["sort"] ?? "", desc: q["desc"] == "1") + " LIMIT 100 OFFSET \(at)", args)]
    }
    private func search(_ q: [String: String]) -> [String: Any] {
        let e = keptLike((q["q"] ?? "").trimmingCharacters(in: .whitespaces)), at = max(0, Int(q["offset"] ?? "") ?? 0)
        if e.isEmpty { return ["cards": [Any](), "total": 0] }
        let wh = "WHERE t.type IN('movie','show','episode','artist','album','track') AND t.title LIKE ? ESCAPE '\\'"
        return ["total": rows("SELECT count(*) FROM titles t " + wh, ["%" + e + "%"]).first?.first as? Int ?? 0,
                "cards": cards(wh + " ORDER BY t.title LIKE ? ESCAPE '\\' DESC, t.type IN('episode','track'), t.sort, t.key LIMIT 100 OFFSET \(at)", ["%" + e + "%", e + "%"])]
    }
    private func title(_ key: String) -> [String: Any]? {
        guard let c = byKeys([key]).first else { return nil }
        var out: [String: Any] = ["card": c, "inContinue": false, "genres": [Any](), "directors": [Any](), "cast": [Any](), "files": [Any](), "badges": [Any](), "scores": [Any](), "links": [String: Any](), "resume": ""]
        if let r = rows("SELECT summary,studio,contentRating,art,myRating FROM titles WHERE key=?", [key]).first {
            out["summary"] = r[0]; out["studio"] = r[1]; out["contentRating"] = r[2]; out["art"] = r[3]; out["myRating"] = r[4] as? Double ?? Double(r[4] as? Int ?? 0)
        }
        switch c["type"] as? String {
        case "show":
            out["seasons"] = cards("WHERE t.showKey=? AND t.type='season' ORDER BY t.season=0,t.season", [key])
            out["episodes"] = cards("WHERE t.showKey=? AND t.type='episode' ORDER BY t.season=0,t.season,t.episode", [key])
        case "season": out["episodes"] = cards("WHERE t.parent=? AND t.type='episode' ORDER BY t.episode", [key])
        case "artist": out["albums"] = cards("WHERE t.parent=? AND t.type='album' ORDER BY t.year DESC,t.sort", [key])
        case "album": out["tracks"] = cards("WHERE t.parent=? AND t.type='track' ORDER BY t.season,t.episode,t.sort", [key])
        default: break
        }
        return out
    }
    private func allLists() -> [[String: Any]] { rows("SELECT json FROM lists").compactMap { parsed($0.first as? String ?? "") as? [String: Any] } }
    /// A list as the lists page names it.
    private func named(_ l: [String: Any]) -> [String: Any] {
        ["id": (l["id"] as? NSNumber)?.intValue ?? 0, "name": l["name"] as? String ?? "", "kind": l["kind"] as? String ?? "", "source": l["source"] as? String ?? "", "note": l["note"] as? String ?? "", "edited": false, "group": l["group"] as? String ?? ""]
    }
    private static let groups = ["Music", "TV", "Movies", "Audiobooks", "Photos", "Mixed", "Empty"]
    private func lists() -> [[String: Any]] {
        func at(_ l: [String: Any]) -> (Int, Int, String) { (Self.groups.firstIndex(of: l["group"] as? String ?? "") ?? -1, l["source"] as? String == "own" ? 0 : 1, (l["name"] as? String ?? "").lowercased()) }
        return allLists().sorted { at($0) < at($1) }.map { l in
            var o = named(l); o["count"] = (l["count"] as? NSNumber)?.intValue ?? 0; o["cards"] = byKeys(Array(((l["keys"] as? [String]) ?? []).prefix(4))); return o
        }
    }
    private func list(_ id: String) -> [String: Any]? {
        guard let l = allLists().first(where: { "\(($0["id"] as? NSNumber)?.intValue ?? -1)" == id }) else { return nil }
        let cs = byKeys((l["keys"] as? [String]) ?? [])
        return ["list": named(l), "total": cs.count, "cards": cs, "home": false]
    }
    private func listsPlay(_ kind: String, _ group: String) -> [[String: Any]] {
        var seen = Set<String>()
        let keys = allLists().filter { $0["kind"] as? String == kind && $0["group"] as? String == group }.flatMap { ($0["keys"] as? [String]) ?? [] }.filter { seen.insert($0).inserted }
        return byKeys(Array(keys.prefix(5000)))
    }

    /// What the server would answer to this, from the copy; nil for anything the copy doesn't hold.
    func answer(_ path: String, _ q: [String: String] = [:]) -> Data? {
        locked {
            let v: Any?
            switch path {
            case "me": return keptMe(Data(kvRaw("me").utf8))
            case "smart": let s = kvRaw("smart"); return s.isEmpty ? nil : Data(s.utf8)
            case "home/genres": v = [Any]()
            case "home/row": v = ["cards": [Any](), "total": 0] as [String: Any]
            case "home": v = home()
            case "items": v = items(q)
            case "search": v = search(q)
            case "lists": v = lists()
            case "lists/play": v = listsPlay(q["kind"] ?? "", q["group"] ?? "")
            default:
                if path.hasPrefix("more/") { v = [String: Any]() }
                else if path.hasPrefix("title/") { v = title(String(path.dropFirst(6))) }
                else if path.hasPrefix("list/") { v = list(String(path.dropFirst(5))) }
                else { v = nil }
            }
            return v.flatMap { try? JSONSerialization.data(withJSONObject: $0) }
        }
    }
}
