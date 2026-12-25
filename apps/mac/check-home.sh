#!/bin/bash
# Run by build.sh before anything is built, and safe to run by itself: it opens no window
# and asks no server. It tries the order of Home's rows (HomeOrder.swift): every row the
# server sends is listed and can be moved, with or without a saved order, a new row
# included; what is saved is right; and an order saved by another app is applied.
set -euo pipefail
cd "$(dirname "$0")"
W="$(mktemp -d)"; trap 'rm -rf -- "$W"' EXIT
cp ../apple/Frontarr/HomeOrder.swift "$W/"
cat > "$W/main.swift" <<'S'
import Foundation
var bad = 0
func check(_ ok: Bool, _ what: String) { if !ok { bad += 1; FileHandle.standardError.write(("Home rows: " + what + "\n").data(using: .utf8)!) } }
typealias H = HomeOrder
// What the server sends, as it builds them.
let six = ["Continue watching", "Up next", "New movies", "New TV", "New in Audiobooks", "New in Music"]

// Nothing saved yet: the rows come as built, and all of them are listed.
check(H.arranged(six, order: []) == six && H.shown(six, order: [], hidden: []) == six, "with nothing saved the rows come as built")
// The fourth above the third.
let up = H.moved(six, order: [], title: "New TV", by: -1)
let want = ["Continue watching", "Up next", "New TV", "New movies", "New in Audiobooks", "New in Music"]
check(up == want, "New TV moves above New movies with nothing saved")
check(H.shown(six, order: up ?? [], hidden: []) == want, "and Home shows it so")
// What is sent to the server: the order alone, beside what was kept there already.
var home: [String: Any] = ["rows": [String: Any]()]
for (k, v) in H.saved(order: up) { home[k] = v }
let sent = String(data: try! JSONSerialization.data(withJSONObject: home, options: [.sortedKeys]), encoding: .utf8)!
check(sent == #"{"order":["Continue watching","Up next","New TV","New movies","New in Audiobooks","New in Music"],"rows":{}}"#, "the saved settings: " + sent)
check(H.saved(hidden: ["Up next"]) == ["hidden": ["Up next"]] && H.saved().isEmpty, "only what changed is put into the settings")
// The edges, and a row that isn't there.
check(H.moved(six, order: [], title: "Continue watching", by: -1) == nil && H.moved(six, order: [], title: "New in Music", by: 1) == nil && H.moved(six, order: [], title: "Nope", by: 1) == nil, "nothing moves past the edge")
check(!H.canMove(six, order: [], title: "Continue watching", by: -1) && H.canMove(six, order: [], title: "Continue watching", by: 1), "the arrows know the edges")
// Every row reaches every place, one step at a time.
var o: [String] = []
for _ in 0..<5 { o = H.moved(six, order: o, title: "New in Music", by: -1) ?? o }
check(H.arranged(six, order: o) == ["New in Music"] + six.dropLast(), "the last row can be carried to the top")
for _ in 0..<5 { o = H.moved(six, order: o, title: "New in Music", by: 1) ?? o }
check(H.arranged(six, order: o) == six, "and back to the bottom")

// An order saved before a row existed: the new row is listed, after the others, and moves like any other.
let old = ["Up next", "Continue watching", "New movies"]
let seven = six + ["Friday films"]
check(H.arranged(seven, order: old) == ["Up next", "Continue watching", "New movies", "New TV", "New in Audiobooks", "New in Music", "Friday films"], "rows a saved order doesn't name are listed after it")
check(H.moved(seven, order: old, title: "New TV", by: -1) == ["Up next", "Continue watching", "New TV", "New movies", "New in Audiobooks", "New in Music", "Friday films"], "a new row moves in an older saved order")
check(H.moved(seven, order: old, title: "Friday films", by: -1) == ["Up next", "Continue watching", "New movies", "New TV", "New in Audiobooks", "Friday films", "New in Music"], "a list put on Home later moves too")

// The order another app saved is applied as it is.
let web = ["Continue watching", "Up next", "New TV", "New movies", "New in Audiobooks", "New in Music"]
check(H.arranged(six, order: web) == web && H.shown(six, order: web, hidden: ["Up next"]) == web.filter { $0 != "Up next" }, "an order saved on the web is applied")

// Hiding and showing.
check(H.hiding([], title: "Up next", hide: true) == ["Up next"] && H.hiding(["Up next", "New TV"], title: "Up next", hide: true) == ["New TV", "Up next"] && H.hiding(["Up next", "New TV"], title: "Up next", hide: false) == ["New TV"], "hide and show")
// On Home a hidden row is stepped over; in the editor, where it is listed, it isn't.
check(H.moved(six, order: [], past: ["New movies"], title: "New TV", by: -1) == ["Continue watching", "New TV", "Up next", "New movies", "New in Audiobooks", "New in Music"], "on Home a move steps over a hidden row")
check(!H.canMove(six, order: [], past: ["Continue watching"], title: "Up next", by: -1), "nothing shown above it: no way up")

// A row that isn't sent just now (nothing in it today) keeps its place in what is saved.
let five = six.filter { $0 != "Up next" }
let kept = H.moved(five, order: web, title: "New in Music", by: -1)
check(kept == ["Continue watching", "Up next", "New TV", "New movies", "New in Music", "New in Audiobooks"], "a row that is away keeps its place")
check(H.arranged(five, order: web) == web.filter { $0 != "Up next" }, "and isn't listed while it is away")

// Dragging, as a list reports it: the places taken, and the place dropped before.
check(H.dragged(six, order: [], from: IndexSet(integer: 3), to: 2) == want, "dragging New TV above New movies")
check(H.dragged(six, order: [], from: IndexSet(integer: 0), to: 6) == Array(six.dropFirst()) + ["Continue watching"], "dragging the first row to the end")
check(H.dragged(six, order: [], from: IndexSet(integer: 2), to: 4) == ["Continue watching", "Up next", "New TV", "New movies", "New in Audiobooks", "New in Music"], "dragging a row down one place")
check(H.dragged(six, order: [], from: IndexSet(integer: 2), to: 2) == six && H.dragged(six, order: [], from: IndexSet(integer: 2), to: 3) == six, "dropping a row where it was changes nothing")
check(H.dragged(five, order: web, from: IndexSet(integer: 4), to: 0) == ["New in Music", "Up next", "Continue watching", "New TV", "New movies", "New in Audiobooks"], "dragging while a row is away")
// Whatever is done, no row is lost or doubled.
for t in seven { for by in [-1, 1] { if let m = H.moved(seven, order: old, title: t, by: by) { check(m.sorted() == seven.sorted(), "nothing lost moving " + t) } } }
check(H.arranged(six + ["New TV"], order: ["New TV", "New TV"]).filter { $0 == "New TV" }.count == 1, "a row named twice is listed once")
exit(bad == 0 ? 0 : 1)
S
swiftc -o "$W/check" "$W/HomeOrder.swift" "$W/main.swift"
"$W/check"
echo "Home rows: every row is listed and moves, a new one too, and what is saved is right"
