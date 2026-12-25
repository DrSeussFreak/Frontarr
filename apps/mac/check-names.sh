#!/bin/bash
# Run by build.sh before anything is built, and safe to run by itself: it opens no window
# and asks no server. It tries what an Audiobookshelf library is called beside the Plex
# libraries (ShelfNames.swift): its own name, "Audiobookshelf", or "Audiobookshelf: <name>".
set -euo pipefail
cd "$(dirname "$0")"
W="$(mktemp -d)"; trap 'rm -rf -- "$W"' EXIT
cp ../apple/Frontarr/ShelfNames.swift "$W/"
cat > "$W/main.swift" <<'S'
import Foundation
var bad = 0
func check(_ ok: Bool, _ what: String) { if !ok { bad += 1; FileHandle.standardError.write(("Audiobookshelf names: " + what + "\n").data(using: .utf8)!) } }
let plex = ["Films", "Series", "Audiobooks"]
check(shelfTitles(plex: plex, names: ["Books", "Podcasts"]) == ["Books", "Podcasts"], "a free name is kept")
check(shelfTitles(plex: plex, names: ["Audiobooks"]) == ["Audiobookshelf"], "one clash is just Audiobookshelf")
check(shelfTitles(plex: plex, names: ["audiobooks", "Podcasts"]) == ["Audiobookshelf", "Podcasts"], "capitals don't matter")
check(shelfTitles(plex: plex, names: ["Audiobooks", "Series", "Podcasts"]) == ["Audiobookshelf: Audiobooks", "Audiobookshelf: Series", "Podcasts"], "several clashes say which")
check(shelfTitles(plex: plex, names: ["Audiobooks", "Audiobookshelf"]) == ["Audiobookshelf: Audiobooks", "Audiobookshelf"], "the bare name isn't given twice")
check(!shelfTitles(plex: plex, names: ["Audiobooks", "Films", "Books"]).contains { $0.contains("(") }, "nothing is ever in brackets")
exit(bad == 0 ? 0 : 1)
S
swiftc -o "$W/check" "$W/ShelfNames.swift" "$W/main.swift"
"$W/check"
echo "Audiobookshelf names: its own, Audiobookshelf, or Audiobookshelf: name"
