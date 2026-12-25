#!/bin/bash
# Run by build.sh before anything is built, and safe to run by itself: it opens no window
# and never touches the installed app's files. It tries the Mac's own copy (Kept.swift):
# what the server sends is taken in, and the answers the pages need come back out of it.
#   ./check-kept.sh                          with made-up answers, in a temporary folder
#   KEPT_SERVER=http://127.0.0.1:8893 ./check-kept.sh
#       also against a stand-in server (the tests' demo, which signs everyone in):
#       everything is copied, then one film is marked watched and only that is caught up.
set -euo pipefail
cd "$(dirname "$0")"
W="$(mktemp -d)"; trap 'rm -rf -- "$W"' EXIT
cp ../apple/Frontarr/Kept.swift "$W/"
cat > "$W/main.swift" <<'S'
import Foundation
var bad = 0
func check(_ ok: Bool, _ what: String) { if !ok { bad += 1; FileHandle.standardError.write(("The Mac's own copy: " + what + "\n").data(using: .utf8)!) } }
func obj(_ d: Data?) -> [String: Any] { d.flatMap { try? JSONSerialization.jsonObject(with: $0) } as? [String: Any] ?? [:] }
func arr(_ d: Data?) -> [[String: Any]] { d.flatMap { try? JSONSerialization.jsonObject(with: $0) } as? [[String: Any]] ?? [] }
func cards(_ d: [String: Any], _ k: String = "cards") -> [[String: Any]] { d[k] as? [[String: Any]] ?? [] }
func keys(_ cs: [[String: Any]]) -> String { cs.map { $0["key"] as? String ?? "?" }.joined(separator: ",") }
func json(_ v: Any) -> Data { try! JSONSerialization.data(withJSONObject: v) }

check(keptSeen(type: "movie", views: 2, leaves: 0, seen: 0) == (true, 0), "a film played is watched")
check(keptSeen(type: "show", views: 0, leaves: 3, seen: 1) == (false, 2), "a series counts what is left")
check(keptSeen(type: "season", views: 0, leaves: 3, seen: 3) == (true, 0), "a season all seen is watched")
check(keptSeen(type: "show", views: 5, leaves: 0, seen: 0) == (false, 0), "an empty series isn't watched")
check(keptOrder("", desc: false).hasPrefix("sort,") && keptOrder("title", desc: true).hasPrefix("sort DESC,"), "by title")
check(keptOrder("added", desc: true).hasPrefix("addedAt DESC,sort,") && keptOrder("imdb", desc: true).hasPrefix("sort,"), "by date added; by title for what isn't kept")
check(keptLike("100% wool_y") == "100\\% wool\\_y", "what is typed is searched for as it is")

let dir = FileManager.default.temporaryDirectory.appendingPathComponent("frontarr-kept-check-" + UUID().uuidString)
try! FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
defer { try? FileManager.default.removeItem(at: dir) }
guard let k = KeptStore(path: dir.appendingPathComponent("kept.db").path) else { check(false, "the file can't be made"); exit(1) }

check(!k.has && k.answer("home") != nil && cards(obj(k.answer("home")), "rows").isEmpty, "an empty copy has nothing to show")
let me = json(["signedIn": true, "name": "Ana", "server": "Home", "owner": true, "live": true, "backtrackarr": true, "prefs": ["posters": 150],
               "sections": [["id": "1", "kind": "movie", "title": "Films", "type": "movie"], ["id": "4", "kind": "photo", "title": "Photos", "type": "photo"]]])
k.signedIn(who: "Ana\nHome", me: me, menu: json(["fields": [:], "names": [:], "ops": [:], "groups": [], "sorts": []]))
check(!k.has, "a copy that was never filled isn't shown")
func title(_ key: String, _ type: String, _ name: String, _ more: [String: Any] = [:]) -> [String: Any] { ["key": key, "section": "1", "type": type, "title": name].merging(more) { $1 } }
let first = json(["marker": "e-9", "reset": true, "more": true, "libraries": [["id": "1", "kind": "movie", "title": "Films", "type": "movie"]],
                  "titles": [title("1", "movie", "Harbour Lights", ["year": 1994, "thumb": "/t/1", "summary": "About the harbour.", "duration": 6000000, "added": 30]),
                             title("2", "movie", "Night Orchard", ["year": 1998, "views": 1, "myRating": 8, "added": 10]),
                             title("3", "movie", "The Paper Comet", ["sort": "Paper Comet", "year": 2011, "offset": 60000, "added": 20]),
                             title("20", "show", "Lanternfish", ["section": "2", "leaves": 3, "seen": 1, "thumb": "/t/20"]),
                             title("201", "season", "Season 1", ["section": "2", "showKey": "20", "parent": "20", "season": 1, "leaves": 3, "seen": 1])]])
var t = k.take(first)
check(t.ok && t.changed && t.more && k.marker == "e-9", "the first part is taken in, and more is asked for")
t = k.take(json(["marker": "e-12", "titles": [title("2011", "episode", "Chapter 1", ["section": "2", "show": "Lanternfish", "showKey": "20", "parent": "201", "season": 1, "episode": 1, "views": 1]),
                                             title("2012", "episode", "Chapter 2", ["section": "2", "show": "Lanternfish", "showKey": "20", "parent": "201", "season": 1, "episode": 2])],
                 "lists": [["id": 5, "name": "Road trip", "kind": "fixed", "source": "plex", "group": "Movies", "count": 2, "keys": ["3", "1", "99"]]],
                 "home": [["title": "Continue watching", "keys": ["2012", "77"], "total": 2], ["title": "Nothing kept", "keys": ["77"], "total": 1]]]))
check(t.ok && !t.more && k.marker == "e-12" && k.count == 7 && k.has && k.asOf != nil, "the rest is taken in")

let kept = obj(k.answer("me"))
check(kept["signedIn"] as? Bool == true && kept["owner"] as? Bool == false && kept["live"] as? Bool == false && kept["backtrackarr"] as? Bool == false, "with no server only reading is offered")
check((kept["sections"] as? [[String: Any]])?.count == 1 && (kept["prefs"] as? [String: Any])?["posters"] as? Int == 150, "libraries that can be read, and the settings")
let home = cards(obj(k.answer("home")), "rows")
check(home.count == 1 && keys(cards(home[0])) == "2012" && cards(home[0])[0]["showThumb"] as? String == "/t/20", "Home, with what the copy has, and an episode's poster from its series")
let films = obj(k.answer("items", ["section": "1", "type": "movie", "sort": "title"]))
check(films["total"] as? Int == 3 && keys(cards(films)) == "1,2,3", "a library by title, by the name it is sorted under")
check(keys(cards(obj(k.answer("items", ["section": "1", "type": "movie", "sort": "added", "desc": "1"])))) == "1,3,2", "a library by date added")
check(keys(cards(obj(k.answer("items", ["section": "1", "type": "movie", "letter": "P"])))) == "3", "jumping to a letter")
let c2 = cards(films)[1], c3 = cards(films)[2]
check(c2["watched"] as? Bool == true && c3["watched"] as? Bool == false && c3["offset"] as? Int == 60000, "watched and where it was left")
check(keys(cards(obj(k.answer("search", ["q": "chap"])))) == "2011,2012" && keys(cards(obj(k.answer("search", ["q": "paper"])))) == "3", "search by part of a title")
check(cards(obj(k.answer("search", ["q": "%"]))).isEmpty, "a percent sign is only a percent sign")
let show = obj(k.answer("title/20"))
check(keys(cards(show, "seasons")) == "201" && keys(cards(show, "episodes")) == "2011,2012" && (show["card"] as? [String: Any])?["left"] as? Int == 2, "a series with its seasons and episodes")
let film = obj(k.answer("title/1"))
check(film["summary"] as? String == "About the harbour." && k.answer("title/999") == nil, "a film's page; nothing for a title the copy hasn't got")
check((obj(k.answer("title/2"))["myRating"] as? NSNumber)?.doubleValue == 8, "the person's own rating")
let lists = arr(k.answer("lists"))
check(lists.count == 1 && lists[0]["name"] as? String == "Road trip" && keys(cards(lists[0])) == "3,1" && lists[0]["count"] as? Int == 2, "the lists page")
check(keys(cards(obj(k.answer("list/5")))) == "3,1" && k.answer("list/6") == nil && k.answer("activity") == nil, "a list in its order; nothing for what isn't kept")

t = k.take(json(["marker": "e-15", "titles": [title("3", "movie", "The Paper Comet", ["sort": "Paper Comet", "year": 2011, "views": 1])], "gone": ["titles": ["1"], "lists": ["5"]]]))
check(t.ok && t.changed && k.count == 6 && k.marker == "e-15", "catching up: one changed, one gone")
check(keys(cards(obj(k.answer("items", ["section": "1", "type": "movie"])))) == "2,3" && arr(k.answer("lists")).isEmpty, "what went away is gone here too")
check(cards(obj(k.answer("items", ["section": "1", "type": "movie"])))[1]["watched"] as? Bool == true, "what changed shows")
t = k.take(json(["marker": "e-15"]))
check(t.ok && !t.changed, "nothing changed: nothing changes")
check(!k.take(Data("not an answer".utf8)).ok && k.marker == "e-15", "an answer that can't be read leaves the copy as it was")
t = k.take(json(["marker": "f-2", "reset": true, "titles": [title("7", "movie", "Only One")]]))
check(k.count == 1 && cards(obj(k.answer("home")), "rows").isEmpty, "told to start over, it starts over")
k.signedIn(who: "Ben\nHome", me: me, menu: nil)
check(k.count == 0 && !k.has && k.marker.isEmpty, "someone else signs in: the copy starts empty")
_ = k.take(first); k.wipe()
check(k.count == 0 && !k.has && k.answer("me") == nil, "signed out: all of it is forgotten")

// Changes made with no server: only a few kinds may wait, each is kept once and shown in the copy.
check(laterWaits("POST", "watched/12", ["watched": true]) && laterWaits("POST", "rate/12", ["rating": 8]) && laterWaits("POST", "prefs", [:]), "watched, a rating and settings may wait")
check(laterWaits("POST", "progress", ["key": "12", "state": "stopped"]) && !laterWaits("POST", "progress", ["key": "12", "state": "playing"]) && !laterWaits("POST", "progress", ["live": "/livetv/1", "state": "stopped"]), "where something was left may wait; what is playing may not")
check(laterWaits("POST", "list/5/edit", ["op": "add", "keys": ["3"]]) && laterWaits("POST", "list/5/edit", ["op": "remove", "item": ["key": "3", "nth": 0]]) && !laterWaits("POST", "list/5/edit", ["op": "delete"]), "adding to a list and taking from it may wait; deleting it may not")
check(!laterWaits("POST", "logout", [:]) && !laterWaits("POST", "watched/", [:]) && !laterWaits("DELETE", "list/5", [:]) && !laterWaits("GET", "home", [:]), "nothing else waits")
let diff = laterPrefs(["theme": "plum", "posters": 150, "old": true, "home": ["rows": [:]]], ["theme": "forest", "posters": 150, "home": ["rows": [:]], "new": 1])
check(diff.map(\.key) == ["new", "old", "theme"] && diff[1].value == nil && diff[2].value as? String == "forest", "settings go one by one, only those that differ")
check(laterList(["1", "2"], ["op": "add", "keys": ["2", "3"], "once": true]) == ["1", "2", "3"] && laterList(["1", "2", "2", "1"], ["op": "remove", "item": ["key": "2", "nth": 1]]) == ["1", "2", "1"], "a list edited here")
k.signedIn(who: "Ben\nHome", me: me, menu: nil)
_ = k.take(first)
_ = k.take(json(["marker": "e-12", "titles": [title("2011", "episode", "Chapter 1", ["section": "2", "show": "Lanternfish", "showKey": "20", "parent": "201", "season": 1, "episode": 1, "views": 1]),
                                             title("2012", "episode", "Chapter 2", ["section": "2", "show": "Lanternfish", "showKey": "20", "parent": "201", "season": 1, "episode": 2])],
                 "lists": [["id": 5, "name": "Road trip", "kind": "fixed", "source": "plex", "group": "Movies", "count": 1, "keys": ["3"]], ["id": 6, "name": "Unseen", "kind": "smart", "smart": true, "source": "own", "group": "Movies", "count": 0, "keys": [String]()]]]))
check(k.keep("logout", json([:])) == nil && k.keep("list/6/edit", json(["op": "add", "keys": ["1"]])) == nil && k.waiting == 0, "what may not wait isn't kept")
check(k.keep("watched/1", json(["watched": true])) != nil && k.keep("rate/1", json(["rating": 7])) != nil && k.keep("watched/2012", json(["watched": true])) != nil, "a change is kept")
check(k.keep("list/5/edit", json(["op": "add", "keys": ["1"]])) != nil && k.keep("prefs", json(["posters": 150, "theme": "forest"])) != nil, "a list edit and a setting are kept")
_ = k.keep("progress", json(["key": "3", "session": "abcdef0012345678", "state": "paused", "time": 1000, "duration": 6000000]))
_ = k.keep("progress", json(["key": "3", "session": "abcdef0012345678", "state": "stopped", "time": 90000, "duration": 6000000]))
check(k.waiting == 6, "six changes wait: where the film was left counts once (\(k.waiting))")
let after = cards(obj(k.answer("items", ["section": "1", "type": "movie", "sort": "title"])))
check(after.first { $0["key"] as? String == "1" }?["watched"] as? Bool == true && after.first { $0["key"] as? String == "3" }?["offset"] as? Int == 90000, "the copy shows them at once")
check((obj(k.answer("title/1"))["myRating"] as? NSNumber)?.doubleValue == 7 && (obj(k.answer("title/20"))["card"] as? [String: Any])?["left"] as? Int == 1, "a rating, and a series with one episode fewer left")
check(keys(cards(obj(k.answer("list/5")))) == "3,1" && (obj(k.answer("me"))["prefs"] as? [String: Any])?["theme"] as? String == "forest", "the list and the setting, too")
if let out = k.outgoing(device: "Mac"), let q = (try? JSONSerialization.jsonObject(with: out)) as? [String: Any], let cs = q["changes"] as? [[String: Any]] {
    check(cs.count == 6 && cs.map { $0["path"] as? String ?? "" } == ["watched/1", "rate/1", "watched/2012", "list/5/edit", "pref", "progress"] && Set(cs.compactMap { $0["id"] as? String }).count == 6, "sent oldest first, each with an id of its own")
    check((cs[4]["body"] as? [String: Any])?["key"] as? String == "theme" && ((cs[5]["body"] as? [String: Any])?["time"] as? NSNumber)?.intValue == 90000, "one setting, and only where the film was left last")
    let ids = cs.compactMap { $0["id"] as? String }
    let said = json(["results": [["id": ids[0], "outcome": "done"], ["id": ids[1], "outcome": "older"], ["id": ids[2], "outcome": "had"], ["id": ids[3], "outcome": "again"], ["id": ids[4], "outcome": "refused"]]])
    let r = k.sent(out, said)
    check(r.taken == 4 && r.out == 2 && r.left == 2 && k.waiting == 2, "what the server took is let go; what it couldn't do just now, or didn't mention, stays (\(r), \(k.waiting))")
} else { check(false, "nothing to send") }
k.wipe()
check(k.waiting == 0, "signed out: nothing waits any more")

// Against a stand-in server, when one is named: the whole copy, then only what changed.
if let base = ProcessInfo.processInfo.environment["KEPT_SERVER"], !base.isEmpty {
    func ask(_ method: String, _ path: String, _ body: Data? = nil) -> Data {
        var r = URLRequest(url: URL(string: base + path)!); r.httpMethod = method; r.httpBody = body
        if body != nil { r.setValue("application/json", forHTTPHeaderField: "Content-Type") }
        let wait = DispatchSemaphore(value: 0); var out = Data()
        URLSession.shared.dataTask(with: r) { d, _, _ in out = d ?? Data(); wait.signal() }.resume()
        wait.wait(); return out
    }
    func catchUp() -> (parts: Int, bytes: Int) {
        var parts = 0, bytes = 0
        while parts < 500 {
            let d = ask("GET", "/api/changes?limit=7&since=" + k.marker); parts += 1; bytes += d.count
            let t = k.take(d); if !t.ok || !t.more { break }
        }
        return (parts, bytes)
    }
    k.signedIn(who: "stand-in", me: ask("GET", "/api/me"), menu: ask("GET", "/api/smart"))
    let all = catchUp()
    let n = k.count
    check(n > 20 && all.parts > 3 && k.has, "the stand-in's library was copied (\(n) titles in \(all.parts) parts)")
    let server = cards(obj(ask("GET", "/api/items?section=1&type=movie&sort=title")))
    check(!server.isEmpty && keys(server) == keys(cards(obj(k.answer("items", ["section": "1", "type": "movie", "sort": "title"])))), "the copy lists a library as the server does")
    check(keys(cards(obj(ask("GET", "/api/search?q=chapter")))) == keys(cards(obj(k.answer("search", ["q": "chapter"])))), "the copy finds what the server finds")
    let rows = cards(obj(ask("GET", "/api/home")), "rows"), mine = cards(obj(k.answer("home")), "rows")
    check(!rows.isEmpty && rows.map { keys(cards($0)) } == mine.map { keys(cards($0)) }, "Home's rows are the server's")
    let film = server.first { $0["watched"] as? Bool == false }?["key"] as? String ?? "1"
    _ = ask("POST", "/api/watched/" + film, json(["watched": true]))
    let before = k.marker
    let some = catchUp()
    let now = cards(obj(k.answer("items", ["section": "1", "type": "movie", "sort": "title"]))).first { $0["key"] as? String == film }
    check(now?["watched"] as? Bool == true && k.marker != before && k.count == n, "one film watched on the server shows here after catching up")
    check(some.parts <= 2 && some.bytes < all.bytes / 3, "catching up took \(some.bytes) bytes, everything took \(all.bytes)")
    _ = ask("POST", "/api/watched/" + film, json(["watched": false])) // left as it was found
    // Changes made here with no server, sent when it answers: each arrives once, and the newest wins.
    func send() -> [String: String] {
        guard let asked = k.outgoing(device: "Mac check") else { return [:] }
        let d = ask("POST", "/api/later", asked)
        _ = k.sent(asked, d)
        var said: [String: String] = [:]
        for r in (obj(d)["results"] as? [[String: Any]]) ?? [] { said[r["id"] as? String ?? ""] = r["outcome"] as? String ?? "" }
        return said
    }
    let others = server.filter { $0["key"] as? String != film }.compactMap { $0["key"] as? String }
    if let rated = others.first {
        let old = (obj(ask("GET", "/api/title/" + rated))["myRating"] as? NSNumber)?.doubleValue ?? 0
        check(k.keep("rate/" + rated, json(["rating": 3]), now: Date.now.addingTimeInterval(-600)) != nil && k.keep("watched/" + film, json(["watched": true])) != nil, "two changes kept, one ten minutes ago and one now")
        _ = ask("POST", "/api/rate/" + rated, json(["rating": 8])) // someone rates it on another device meanwhile
        let asked = k.outgoing(device: "Mac check") ?? Data()
        let first = ask("POST", "/api/later", asked), again = ask("POST", "/api/later", asked) // the answer was lost, so it is sent again
        let o1 = ((obj(first)["results"] as? [[String: Any]]) ?? []).map { $0["outcome"] as? String ?? "" }, o2 = ((obj(again)["results"] as? [[String: Any]]) ?? []).map { $0["outcome"] as? String ?? "" }
        check(o1 == ["older", "done"] && o2 == ["had", "had"], "the older rating was left out, watched arrived, and sent again nothing happened twice (\(o1), \(o2))")
        _ = k.sent(asked, again)
        check(k.waiting == 0 && send().isEmpty, "nothing waits after that")
        _ = catchUp()
        let now2 = obj(ask("GET", "/api/title/" + rated)), mine2 = obj(k.answer("title/" + rated))
        check((now2["myRating"] as? NSNumber)?.doubleValue == 8 && (mine2["myRating"] as? NSNumber)?.doubleValue == 8, "the newer rating stays, there and here")
        check((obj(ask("GET", "/api/title/" + film))["card"] as? [String: Any])?["watched"] as? Bool == true, "the film is watched on the server")
        _ = ask("POST", "/api/watched/" + film, json(["watched": false])); _ = ask("POST", "/api/rate/" + rated, json(["rating": old > 0 ? old : -1])) // left as it was found
        print("Against \(base): two changes made with no server were sent twice and arrived once; the older one lost to a newer rating.")
    }
    print("Against \(base): \(n) titles copied in \(all.parts) parts (\(all.bytes) bytes); one change caught up in \(some.parts) part (\(some.bytes) bytes).")
}
exit(bad == 0 ? 0 : 1)
S
swiftc -o "$W/check" "$W/Kept.swift" "$W/main.swift"
"$W/check"

# The same answers, read as the app's pages read them: the types above the model in API.swift.
# If those no longer stand by themselves this part is passed over with a note, and the build goes on.
mkdir "$W/2"
sed -n '1,/^@MainActor @Observable final class Model/p' ../apple/Frontarr/API.swift | sed '$d' > "$W/2/Types.swift"
cat > "$W/2/main.swift" <<'S'
import Foundation
struct ListMark: Codable, Hashable { var label: String; var count, at: Int }
struct StreamText: Codable, Hashable { var id: Int; var codec: String? }
struct Loudness: Codable, Hashable { var gain, albumGain: Double? }
var bad = 0
func check(_ ok: Bool, _ what: String) { if !ok { bad += 1; FileHandle.standardError.write(("The Mac's own copy, as the pages read it: " + what + "\n").data(using: .utf8)!) } }
func read<T: Decodable>(_ d: Data?) -> T? { d.flatMap { try? JSONDecoder().decode(T.self, from: $0) } }
func json(_ v: Any) -> Data { try! JSONSerialization.data(withJSONObject: v) }
let dir = FileManager.default.temporaryDirectory.appendingPathComponent("frontarr-kept-check-" + UUID().uuidString)
try! FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
defer { try? FileManager.default.removeItem(at: dir) }
guard let k = KeptStore(path: dir.appendingPathComponent("kept.db").path) else { check(false, "the file can't be made"); exit(1) }
k.signedIn(who: "Ana\nHome", me: json(["signedIn": true, "name": "Ana", "server": "Home", "owner": true, "prefs": ["posters": 150], "names": [["name": "Ana", "display": "A"]],
                                         "sections": [["id": "1", "kind": "movie", "title": "Films", "type": "movie"], ["id": "2", "kind": "show", "title": "Series", "type": "show"]]]),
           menu: json(["fields": [:], "names": [:], "ops": [:], "groups": [], "sorts": []]))
func title(_ key: String, _ type: String, _ name: String, _ more: [String: Any] = [:]) -> [String: Any] { ["key": key, "section": "1", "type": type, "title": name].merging(more) { $1 } }
_ = k.take(json(["marker": "e-9", "reset": true,
    "titles": [title("1", "movie", "Harbour Lights", ["year": 1994, "thumb": "/t/1", "art": "/a/1", "summary": "About the harbour.", "duration": 6000000, "rating": 7.5, "contentRating": "PG", "views": 1, "myRating": 8, "added": 30, "offset": 60000]),
               title("20", "show", "Lanternfish", ["section": "2", "leaves": 2, "seen": 1, "thumb": "/t/20"]),
               title("201", "season", "Season 1", ["section": "2", "showKey": "20", "parent": "20", "season": 1, "leaves": 2, "seen": 1]),
               title("2011", "episode", "Chapter 1", ["section": "2", "show": "Lanternfish", "showKey": "20", "parent": "201", "season": 1, "episode": 1, "views": 1]),
               title("2012", "episode", "Chapter 2", ["section": "2", "show": "Lanternfish", "showKey": "20", "parent": "201", "season": 1, "episode": 2])],
    "lists": [["id": 5, "name": "Road trip", "kind": "fixed", "source": "plex", "group": "Movies", "count": 1, "keys": ["1"]],
              ["id": 6, "name": "Unseen", "kind": "smart", "source": "frontarr", "group": "Movies", "count": 1, "keys": ["1"]]],
    "home": [["title": "Continue watching", "keys": ["2012", "1"], "total": 2]]]))
let me: Me? = read(k.answer("me"))
check(me?.signedIn == true && me?.name == "Ana" && me?.sections?.count == 2 && me?.owner == false, "who is signed in, and the libraries")
check((read(k.answer("smart")) as SmartMenu?) != nil, "the menu for lists made by rules")
let home: Home? = read(k.answer("home"))
check(home?.rows.first?.cards.map(\.key) == ["2012", "1"], "Home")
let films: Cards? = read(k.answer("items", ["section": "1", "type": "movie"]))
check(films?.total == 1 && films?.cards.first?.title == "Harbour Lights" && films?.cards.first?.watched == true, "a library")
check((read(k.answer("search", ["q": "chap"])) as Cards?)?.cards.count == 2, "search")
let film: Detail? = read(k.answer("title/1")), show: Detail? = read(k.answer("title/20")), season: Detail? = read(k.answer("title/201"))
check(film?.summary == "About the harbour." && show != nil && season != nil, "a film, a series and a season")
check((read(k.answer("more/1")) as More?) != nil, "what goes under a title")
let lists: [ListInfo]? = read(k.answer("lists"))
check(lists?.count == 2 && lists?.first?.name == "Road trip", "the lists")
check((read(k.answer("list/5")) as ListPage?) != nil && (read(k.answer("list/6")) as ListPage?) != nil, "one list, and one made by rules")
check((read(k.answer("lists/play", ["kind": "fixed", "group": "Movies"])) as [Card]?) != nil, "lists to play from")
check((read(k.answer("home/row", ["title": "x"])) as Cards?) != nil, "one row of Home")
exit(bad == 0 ? 0 : 1)
S
if swiftc -swift-version 5 -o "$W/2/check" "$W/2/Types.swift" "$W/Kept.swift" "$W/2/main.swift" 2> "$W/2/said"; then "$W/2/check"
else echo "check-kept.sh: the app's answer types no longer build by themselves, so the copy wasn't read through them (first part passed)." >&2; fi
