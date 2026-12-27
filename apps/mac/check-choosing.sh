#!/bin/bash
# Run by build.sh before anything is built, and safe to run by itself: it opens no window
# and asks no server. It tries the ticking of titles (Choosing.swift): one, a range, all,
# which ones can be edited together, and what is said after they are added to a list.
set -euo pipefail
cd "$(dirname "$0")"
W="$(mktemp -d)"; trap 'rm -rf -- "$W"' EXIT
cp ../apple/Frontarr/Choosing.swift "$W/"
cat > "$W/main.swift" <<'S'
import Foundation
var bad = 0
func check(_ ok: Bool, _ what: String) { if !ok { bad += 1; FileHandle.standardError.write(("Selecting titles: " + what + "\n").data(using: .utf8)!) } }
func film(_ n: Int) -> Chosen { Chosen(key: String(n), type: "movie") }

var c = Choosing()
check(c.tap(film(3), at: 3, list: 1) == nil && c.has("3") && c.count == 1, "a tap ticks")
check(c.tap(film(3), at: 3, list: 1) == nil && !c.has("3") && c.count == 0, "a second tap takes the tick away")
check(c.tap(film(5), at: 5, list: 1, range: true) == 3..<6, "with Shift, from the last one to this one")
check(c.tap(film(2), at: 2, list: 1, range: true) == 2..<6, "also backwards")
check(c.tap(film(9), at: 9, list: 2, range: true) == nil && c.has("9"), "not across a list that has changed: only the one tapped")
check(c.tap(film(9), at: 9, list: 2, range: true) == nil, "the same one again is no range")
c.clear()
check(c.count == 0 && c.tap(film(4), at: 4, list: 2, range: true) == nil, "after Clear there is nothing to start a range from")

c = Choosing()
c.set([film(1), film(2), film(3)], true); c.set([film(2), film(4)], true)
check(c.all.map(\.key) == ["1", "2", "3", "4"], "each title once, in the order ticked")
c.set([film(1), film(3), film(8)], false)
check(c.all.map(\.key) == ["2", "4"], "a range can also be unticked")
check(Choosing.fit(0..<5000) == (0..<5000, false) && Choosing.fit(10..<9000) == (10..<5010, true), "at most 5,000 at once, and it says so")

let many = (1...1200).map(String.init)
check(Choosing.turns(many).map(\.count) == [500, 500, 200] && Choosing.turns(many).flatMap { $0 } == many && Choosing.turns([]).isEmpty, "1,200 go into a list in three turns, in their order")

c = Choosing()
check(c.editable == .mixed, "nothing ticked can't be edited")
c.set([film(1), film(2)], true)
check(c.editable == .yes([film(1), film(2)], left: 0), "films together")
c.set([Chosen(key: "other-7", type: "movie")], true)
check(c.editable == .yes([film(1), film(2)], left: 1), "somebody else's are left out and counted")
c.set([Chosen(key: "20", type: "show")], true)
check(c.editable == .mixed, "films and shows can't be edited together")
c = Choosing(); c.set([Chosen(key: "other-7", type: "movie")], true)
check(c.editable == .mixed, "only somebody else's can't be edited")
c = Choosing(); c.set((1...500).map(film), true)
check(c.editable == .yes((1...500).map(film), left: 0), "500 are fine")
c.set([film(501)], true)
check(c.editable == .tooMany, "501 are too many")

check(namesIn(" Drama, ,Crime ,") == ["Drama", "Crime"], "names between commas")
let e = TogetherEdit(keys: ["1"], values: ["year": " 1994 ", "studio": "  "], add: ["genre": "Drama, Crime", "label": ""], remove: ["label": " , "])
check(e.values == ["year": "1994"] && e.add == ["genre": ["Drama", "Crime"]] && e.remove.isEmpty && !e.isEmpty, "only what is filled in is sent")
check(TogetherEdit(keys: ["1"], values: ["year": ""], add: [:], remove: ["genre": ","]).isEmpty, "nothing filled in changes nothing")

check(addedSaid(3, already: 0, of: 3, to: "Rainy days") == "Added 3 to Rainy days.", "all added")
check(addedSaid(2, already: 1, of: 3, to: "Rainy days") == "Added 2 to Rainy days, 1 was already there.", "one skipped")
check(addedSaid(1, already: 2, of: 3, to: "Rainy days") == "Added 1 to Rainy days, 2 were already there.", "two skipped")
check(addedSaid(0, already: 3, of: 3, to: "Rainy days") == "All 3 were already in Rainy days.", "all skipped")
check(addedSaid(0, already: 1, of: 1, to: "Rainy days") == "It’s already in Rainy days.", "one, already there")
check(addedSaid(nil, already: 0, of: 3, to: "Rainy days") == "Added to Rainy days.", "with no server the count isn't known")
exit(bad == 0 ? 0 : 1)
S
swiftc -o "$W/check" "$W/Choosing.swift" "$W/main.swift"
"$W/check"
echo "Selecting titles: ticks, ranges, what can be edited together and what is said"
