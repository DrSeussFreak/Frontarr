#!/bin/bash
# Run by build.sh before anything is built, and safe to run by itself: it opens no window
# and asks no server. It tries the menu's groups (MenuGroups.swift): every entry lands in
# exactly one group, an older saved order still shows every entry, and owner-only entries
# never show for anyone else.
set -euo pipefail
cd "$(dirname "$0")"
W="$(mktemp -d)"; trap 'rm -rf -- "$W"' EXIT
cp ../apple/Frontarr/MenuGroups.swift "$W/"
cat > "$W/main.swift" <<'S'
import Foundation
var bad = 0
func check(_ ok: Bool, _ what: String) { if !ok { bad += 1; FileHandle.standardError.write(("Menu groups: " + what + "\n").data(using: .utf8)!) } }
typealias M = MenuGroups
// What the app builds for an owner with everything connected, in its old flat order.
let flat = ["home", "search", "lib1", "lib2", "lib3", "abs9", "live", "dvr", "foryou", "watchlist", "smart", "fixed", "collection", "bt/history", "bt/calendar", "bt/year", "arr", "apps", "checkup", "reports", "together", "remote", "activity", "libraries", "hooks", "year", "downloads", "settings"]
let media = ["lib1": "movie", "lib2": "show", "lib3": "movie"]
let items = flat.map { M.Entry(id: $0, media: media[$0] ?? "") }
func groups(_ l: M.Layout) -> [String: [String]] { Dictionary(uniqueKeysWithValues: l.groups.map { ($0.id, $0.items) }) }
func placed(_ l: M.Layout) -> [String] { l.top + l.groups.flatMap(\.items) + l.bottom }

var l = M.layout(items, order: [], hidden: [], owner: true)
check(placed(l).sorted() == flat.sorted() && Set(placed(l)).count == flat.count, "every entry lands in exactly one place")
check(l.top == ["home", "search"] && l.bottom == ["settings"], "Home and Search on top, Settings at the bottom")
check(l.groups.map(\.title) == ["Movies", "TV", "Live TV", "Books", "Playlists", "Discover", "Yours", "Manage"], "the headings in order")
check(["movie", "show", "artist", "audiobook", "photo", "clip", ""].map { M.groupOf(M.Entry(id: "lib9", media: $0)) } == ["movies", "tv", "music", "books", "photos", "other", "other"], "libraries go by their kind")
check(l.groups.filter(\.single).map(\.id) == ["tv", "books", "discover"] && M.layout(items, order: [], hidden: [], owner: true, shut: ["tv", "movies"]).groups.filter(\.shut).map(\.id) == ["movies"], "a group with one entry has no heading and is never folded")
check(groups(l) == ["movies": ["lib1", "lib3"], "tv": ["lib2"], "live": ["live", "dvr"], "books": ["abs9"], "lists": ["watchlist", "fixed", "smart", "collection"], "discover": ["foryou"],
    "yours": ["bt/history", "bt/calendar", "year", "bt/year", "reports", "downloads", "together", "remote"], "manage": ["activity", "arr", "apps", "checkup", "libraries", "hooks"]], "the groups as they come")
for (g, ids) in M.inGroup { for id in ids { check(M.groupOf(M.Entry(id: id)) == g, "table: " + id) } }
check(["bthistory", "btyear", "libraries", "lib7", "something-new"].map { M.groupOf(M.Entry(id: $0)) } == ["yours", "yours", "manage", "other", "yours"] && M.groupOf(M.Entry(id: "pin:list:4", pin: true)) == "lists", "by kind")

// Owner-only entries never show for anyone else, even when their saved order names them.
l = M.layout(items + [M.Entry(id: "add"), M.Entry(id: "copy")], order: ["activity", "add", "copy", "home"], hidden: [], owner: false)
check(!l.all.contains { M.ownerOnly.contains($0.id) }, "owner-only entries are left out for others")
check(l.groups.map(\.id) == ["movies", "tv", "live", "books", "lists", "discover", "yours"], "no Manage for others")
check(M.layout(["home", "watchlist", "settings"].map { M.Entry(id: $0) }, order: [], hidden: [], owner: false).groups.map(\.id) == ["lists"], "a group with nothing in it isn't shown")

// An older saved order (one flat list, with ids that no longer exist) still shows everything.
let old = ["settings", "dvr", "collection", "gone-long-ago", "g:abc", "home", "lib3", "watchlist", "lib1", "search", "checkup", "live"]
l = M.layout(items + [M.Entry(id: "g:abc", kind: "group"), M.Entry(id: "d:x", kind: "divider")], order: old, hidden: [], owner: true)
check(placed(l).sorted() == flat.sorted(), "an old order loses nothing")
check(l.top == ["home", "search"] && l.bottom == ["settings"], "an old order keeps Settings last")
check(groups(l)["movies"] == ["lib3", "lib1"] && groups(l)["live"] == ["dvr", "live"] && groups(l)["lists"] == ["collection", "watchlist", "fixed", "smart"] && groups(l)["manage"]?.first == "checkup", "an old order is used inside each group, new entries last")

// Hidden entries leave the menu but stay known; Settings can't be hidden.
l = M.layout(items + [M.Entry(id: "pin:list:4", pin: true)], order: [], hidden: ["dvr", "settings", "watchlist", "fixed", "smart", "collection", "pin:list:4"], owner: true)
check(l.hidden == ["dvr", "watchlist", "fixed", "smart", "collection", "pin:list:4"] && l.bottom == ["settings"] && !l.groups.contains { $0.id == "lists" }, "hidden entries")
check(groups(M.layout(items + [M.Entry(id: "pin:list:4", pin: true)], order: [], hidden: [], owner: true))["lists"]?.last == "pin:list:4", "a pinned list goes last in Lists")

// Moving: inside a group only.
check(M.moved(items, order: [], owner: true, id: "dvr", target: "watchlist", after: false) == nil, "not across groups")
check(M.moved(items, order: [], owner: true, id: "lib1", target: "lib2", after: false) == nil, "a film library not into TV")
var order = M.moved(items, order: [], owner: true, id: "lib3", target: "lib1", after: false)!
check(groups(M.layout(items, order: order, hidden: [], owner: true))["movies"] == ["lib3", "lib1"], "moved first")
order = M.moved(items, order: order, owner: true, id: "live", target: "dvr", after: true)!
check(groups(M.layout(items, order: order, hidden: [], owner: true))["live"] == ["dvr", "live"], "moved last")
order = M.reordered(items, order: order, owner: true, group: ["collection", "smart", "fixed", "watchlist"])
l = M.layout(items, order: order, hidden: [], owner: true)
check(groups(l)["lists"] == ["collection", "smart", "fixed", "watchlist"] && groups(l)["movies"] == ["lib3", "lib1"], "dragged inside Playlists, Movies untouched")
// With something hidden in the group, the shown ones swap and the hidden one keeps its place.
order = M.reordered(items, order: [], owner: true, group: ["collection", "fixed", "watchlist"])
check(groups(M.layout(items, order: order, hidden: [], owner: true))["lists"] == ["collection", "fixed", "smart", "watchlist"], "a hidden entry keeps its place")

// Folding: Manage starts folded.
check(M.shutOf(nil) == ["manage"] && M.shutOf([]) == [] && M.folded(M.shutOf(nil), "manage") == [] && M.folded(M.shutOf(nil), "lists") == ["manage", "lists"], "Manage starts folded, a change is kept")
check(M.carry(["lists"], serverHas: false) == ["lists"] && M.carry(["lists"], serverHas: true) == nil && M.carry(nil, serverHas: false) == nil, "what this Mac kept is carried up once, only while the server has none")
check(M.layout(items, order: [], hidden: [], owner: true, shut: ["manage"]).groups.last?.shut == true, "the layout says what is folded")
exit(bad == 0 ? 0 : 1)
S
swiftc -o "$W/check" "$W/MenuGroups.swift" "$W/main.swift"
"$W/check"
echo "Menu groups: every entry in one group, old orders keep everything, owner-only stays owner-only"
