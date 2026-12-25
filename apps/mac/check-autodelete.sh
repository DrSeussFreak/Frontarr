#!/bin/bash
# Run by build.sh before anything is built, and safe to run by itself: it opens no window
# and asks no server. It tries auto-delete's reasoning (AutoDelete.swift): what counts as
# not saved yet, and what is said after a save, from what BackTrackarr holds.
set -euo pipefail
cd "$(dirname "$0")"
W="$(mktemp -d)"; trap 'rm -rf -- "$W"' EXIT
cp ../apple/Frontarr/AutoDelete.swift "$W/"
cat > "$W/main.swift" <<'S'
import Foundation
var bad = 0
func check(_ ok: Bool, _ what: String) { if !ok { bad += 1; FileHandle.standardError.write(("Auto-delete: " + what + "\n").data(using: .utf8)!) } }
func rule(_ on: Bool, _ users: [String], _ wait: Int = 60, whole: Bool? = nil, keep: Int? = nil) -> AutoDeleteRule {
    AutoDeleteRule(instance: "sonarr", arr_id: 7, enabled: on, users: users, wait_minutes: wait, tagged: nil, whole_series: whole, keep_last: keep)
}
check(!autoDeleteUnsaved(held: rule(false, ["a"]), shown: rule(false, ["a"])), "what BackTrackarr holds is saved")
check(autoDeleteUnsaved(held: rule(false, ["a"]), shown: rule(true, ["a"])), "a flipped switch isn't saved yet")
check(autoDeleteUnsaved(held: rule(true, ["a"]), shown: rule(true, ["a", "b"])), "a ticked name isn't saved yet")
check(!autoDeleteUnsaved(held: rule(true, ["a", "b"]), shown: rule(true, ["b", "a"])), "the order of names doesn't matter")
check(autoDeleteUnsaved(held: rule(true, ["a"], 60), shown: rule(true, ["a"], 0)), "another wait isn't saved yet")
check(autoDeleteUnsaved(held: rule(true, ["a"], whole: false), shown: rule(true, ["a"], whole: true)), "the whole show isn't saved yet")
check(autoDeleteUnsaved(held: rule(true, ["a"], keep: 2), shown: rule(true, ["a"], keep: 3)), "another number to keep isn't saved yet")
check(!autoDeleteUnsaved(held: rule(true, ["a"], whole: nil), shown: rule(true, ["a"], whole: nil)), "a film has no whole show to differ")

check(autoDeleteSaid(title: "X", sent: rule(true, ["a"]), held: rule(true, ["a"])) == "Auto-delete on for X", "on, as sent")
check(autoDeleteSaid(title: "X", sent: rule(false, ["a"]), held: rule(false, ["a"])) == "Auto-delete off for X", "off, as sent")
check(autoDeleteSaid(title: "X", sent: rule(true, ["a", "sam"]), held: rule(true, ["a"]), person: { $0.uppercased() }) == "Auto-delete on for X. BackTrackarr doesn’t know SAM, so that person was left out.", "someone BackTrackarr dropped is named")
check(autoDeleteSaid(title: "X", sent: rule(true, ["a", "b", "c"]), held: rule(true, ["a"])).hasSuffix("BackTrackarr doesn’t know b, c, so they were left out."), "several dropped are named")
check(autoDeleteSaid(title: "X", sent: rule(true, ["a"]), held: rule(false, ["a"])) == "Auto-delete off for X. BackTrackarr did not turn it on.", "what BackTrackarr holds is said, not what was sent")
check(autoDeleteSaid(title: "X", sent: rule(false, ["a"], whole: true), held: rule(false, ["a"], whole: true)) == "The whole show goes once X is finished", "the whole show")
check(autoDeleteSaid(title: "X", sent: rule(true, ["a"], 5), held: rule(true, ["a"], 60)).contains("another wait"), "another wait is said")
check(autoDeleteSaid(title: "X", sent: rule(true, ["a"], keep: 3), held: rule(true, ["a"], keep: 1)).contains("keeps 1 newest"), "another number kept is said")
check(autoDeleteSaid(title: "X", sent: rule(true, ["a"]), held: nil).hasPrefix("Saved for X, but BackTrackarr couldn’t be read back"), "no read back is said")
exit(bad == 0 ? 0 : 1)
S
swiftc -o "$W/check" "$W/AutoDelete.swift" "$W/main.swift"
"$W/check"
echo "Auto-delete: shows what BackTrackarr holds, and says what it left out"
