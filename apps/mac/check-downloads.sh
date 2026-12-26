#!/bin/bash
# Run by build.sh before anything is built, and safe to run by itself: it opens no window
# and never touches the installed app's files. It tries whose a download is
# (DownloadsWho.swift): each person sees only their own, older downloads go to whoever
# is signed in once, and nobody signed in sees none.
set -euo pipefail
cd "$(dirname "$0")"
W="$(mktemp -d)"; trap 'rm -rf -- "$W"' EXIT
cp ../apple/Frontarr/DownloadsWho.swift "$W/"
cat > "$W/main.swift" <<'S'
import Foundation
var bad = 0
func check(_ ok: Bool, _ what: String) { if !ok { bad += 1; FileHandle.standardError.write(("Whose a download is: " + what + "\n").data(using: .utf8)!) } }

let dana = downloadsWho(name: "Dana", server: "Home"), sam = downloadsWho(name: "Sam", server: "Home")
check(downloadsMine(dana, dana) && !downloadsMine(sam, dana) && !downloadsMine(dana, sam), "each person sees only their own")
check(!downloadsMine(nil, dana) && !downloadsMine("", dana), "a download with no owner is nobody's until it is given")
check(!downloadsMine(dana, "") && !downloadsMine(nil, "") && !downloadsMine("", ""), "signed out sees nobody's")
check(!downloadsMine(dana, downloadsWho(name: "Dana", server: "Cabin")), "the same name on another server is someone else")

let first = downloadsClaimed([nil, "", sam], dana)
check(first.map { $0 ?? "" } == [dana, dana, sam], "older downloads go to whoever is signed in")
check(downloadsClaimed(first, sam).map { $0 ?? "" } == [dana, dana, sam], "and only once: the next person gets none of them")
check(downloadsClaimed([nil, sam], "").map { $0 ?? "" } == ["", sam], "nobody signed in: they wait")

check(downloadsPerson(now: "", signedIn: true, locked: false, name: "Dana", server: "Home") == dana, "who shows follows the server")
check(downloadsPerson(now: dana, signedIn: true, locked: false, name: "Sam", server: "Home") == sam, "someone else signed in")
check(downloadsPerson(now: dana, signedIn: false, locked: false, name: nil, server: nil) == "", "signed out")
check(downloadsPerson(now: dana, signedIn: true, locked: true, name: "Dana", server: "") == dana, "locked, the same person keeps theirs")
check(downloadsPerson(now: dana, signedIn: true, locked: true, name: "Sam", server: "") == "", "locked as someone else: nobody's until it is opened")

// A rename in Plex: the number stays, the name changes.
let n7 = downloadsId(id: 7, server: "Home"), n9 = downloadsId(id: 9, server: "Home"), dee = downloadsWho(name: "Dee", server: "Home")
func same(_ a: [(owner: String?, id: String?)], _ b: [(String?, String?)]) -> Bool { a.count == b.count && zip(a, b).allSatisfy { $0.owner == $1.0 && $0.id == $1.1 } }
check(downloadsId(id: nil, server: "Home") == "" && downloadsId(id: 7, server: "") == "" && n7 != n9, "a number only when the server gives one")
check(same(downloadsFollowed([(dana, nil), (sam, nil)], dana, n7), [(dana, n7), (sam, nil)]), "their downloads get their number")
check(same(downloadsFollowed([(dana, n7), (sam, n9)], dee, n7), [(dee, n7), (sam, n9)]), "renamed: their downloads follow the new name")
check(same(downloadsFollowed([(dana, n7)], dana, n9), [("\n" + n7, n7)]), "someone else now using that name gets none of them")
check(same(downloadsFollowed(downloadsFollowed([(dana, n7)], dana, n9), dee, n7), [(dee, n7)]), "and they are back when their maker is")
check(same(downloadsFollowed([(dana, nil)], dana, ""), [(dana, nil)]), "a server too old to give numbers changes nothing")

let t = downloadsTag(dana)
check(t.count == 16 && t.allSatisfy { "0123456789abcdef".contains($0) } && !t.contains("Dana") && t == downloadsTag(dana) && t != downloadsTag(sam), "a folder name that tells nothing, one for each person")
exit(bad == 0 ? 0 : 1)
S
swiftc -swift-version 5 -o "$W/check" "$W/DownloadsWho.swift" "$W/main.swift"
"$W/check"
echo "Downloads: each person sees only their own, and older ones go to whoever is signed in, once"
