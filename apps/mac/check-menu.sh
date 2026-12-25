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
var sv = M.placed(items, order: [], owner: true, id: "lib3", target: "lib1", after: false)!
check(groups(M.layout(items, order: sv.order, hidden: [], owner: true))["movies"] == ["lib3", "lib1"] && sv.into.isEmpty, "moved first")
sv = M.placed(items, order: sv.order, owner: true, id: "live", target: "dvr", after: true)!
var order = sv.order
check(groups(M.layout(items, order: order, hidden: [], owner: true))["live"] == ["dvr", "live"], "moved last")
// An entry goes into another group and stays there.
sv = M.placed(items, order: [], owner: true, id: "lib1", target: "lib2", after: true)!
var g = groups(M.layout(items, order: sv.order, hidden: [], owner: true, into: sv.into))
check(g["tv"] == ["lib2", "lib1"] && g["movies"] == ["lib3"] && sv.into == ["lib1": "tv"], "a film library under TV")
sv = M.sent(items, order: sv.order, into: sv.into, owner: true, id: "dvr", group: "photos")!
check(groups(M.layout(items, order: sv.order, hidden: [], owner: true, into: sv.into))["photos"] == ["dvr"], "sent to a group that was empty")
sv = M.placed(items, order: sv.order, into: sv.into, owner: true, id: "lib1", target: "lib3", after: false)!
check(sv.into == ["dvr": "photos"] && groups(M.layout(items, order: sv.order, hidden: [], owner: true, into: sv.into))["movies"] == ["lib1", "lib3"], "back home: nothing kept for it")
check(M.placed(items, order: [], owner: true, id: "home", target: "lib1", after: true) == nil && M.placed(items, order: [], owner: true, id: "lib1", target: "settings", after: false) == nil && M.sent(items, order: [], owner: true, id: "search", group: "tv") == nil && M.sent(items, order: [], owner: true, id: "lib1", group: "nowhere") == nil, "Home, Search and Settings stay; only real groups")
l = M.layout(items, order: [], hidden: [], owner: true, into: ["lib1": "tv", "dvr": "photos", "activity": "yours", "home": "tv", "lib2": "gone"])
check((l.top + l.groups.flatMap(\.items) + l.bottom).sorted() == items.map(\.id).sorted() && l.top == ["home", "search"], "moved about, every entry still once")
check(!M.layout(items, order: [], hidden: [], owner: false, into: ["activity": "yours"]).all.contains { $0.id == "activity" }, "an owner entry is still the owner's, wherever it sits")
// The groups themselves move.
func first3(_ gs: [String]) -> [String] { Array(M.layout(items, order: [], hidden: [], owner: true, groups: gs).groups.map(\.id).prefix(3)) }
var gs = M.groupMoved([], group: "tv", target: "movies", after: false)!
check(first3([]) == ["movies", "tv", "live"] && first3(gs) == ["tv", "movies", "live"] && gs.count == M.groups.count, "TV before Movies")
gs = M.groupMoved(gs, group: "manage", target: "tv", after: true)!
check(first3(gs) == ["tv", "manage", "movies"] && M.groupMoved([], group: "tv", target: "tv", after: true) == nil && M.groupMoved([], group: "tv", target: "top", after: true) == nil, "Manage second; only among the groups")
check(Array(M.groupOrder(["music", "music", "gone"]).prefix(3)) == ["music", "movies", "tv"], "an old or odd saved order still loads")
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

# The way out of Edit menu. Nobody can run the app here, so this reads the source: the Done
# button must sit outside the scrolling list (in a bar pinned over it), Escape must leave,
# and the sidebar's fixed foot must offer a second Done while the editor is open.
python3 - <<'P'
import re, sys
ed = open('../apple/Frontarr/HomeRows.swift', encoding='utf-8').read()
ed = ed[ed.index('struct SideEditor: View'):]
ed = ed[:ed.index('    private func keep(')]
depth = 0; end = None; start = ed.index('        List {')
for i in range(start, len(ed)):
    if ed[i] == '{': depth += 1
    elif ed[i] == '}':
        depth -= 1
        if depth == 0: end = i; break
inside, after = ed[start:end], ed[end:]
bad = []
if 'action: done' in inside or '"Done"' in inside: bad.append('Done is inside the scrolling list')
if '.safeAreaInset(edge: .top' not in after or 'Button("Done", action: done)' not in after: bad.append('no Done bar pinned over the list')
if '.onExitCommand(perform: done)' not in after: bad.append('Escape does not leave')
if '.keyboardShortcut(.defaultAction)' not in after: bad.append('Return does not leave')
app = open('../apple/Frontarr/App.swift', encoding='utf-8').read()
foot = app[app.index('.safeAreaInset(edge: .bottom)', app.index('SideEditor(done: { editingSide = false })')):]
foot = foot[:foot.index('WaySign(')]
if not re.search(r'if editingSide \{\s*Button \{ editingSide = false \}', foot): bad.append("no second Done in the sidebar's fixed foot")
if 'SideEditor(done: { editingSide = false })' not in app: bad.append('the editor cannot end editing')
for b in bad: print('FAIL menu editor: ' + b)
sys.exit(1 if bad else 0)
P
echo "Menu editor: Done is pinned outside the list, Escape and Return leave, and the sidebar's foot has a second Done"
