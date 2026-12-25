#!/bin/bash
# Run by build.sh before anything is built, and safe to run by itself: it opens no window.
# Stops the build when the "What's new" card is for another version than the app,
# and checks when the card shows (once after an update, never on a fresh install).
# Each release: raise the version in build.sh, set WhatsNew.version to the same,
# and rewrite WhatsNew.items (apps/apple/Frontarr/WhatsNew.swift).
set -euo pipefail
cd "$(dirname "$0")"
CARD="$(sed -n 's/.*static let version = "\([^"]*\)".*/\1/p' ../apple/Frontarr/WhatsNew.swift)"
APP="$(sed -n 's/.*<key>CFBundleShortVersionString<\/key><string>\([^<]*\)<\/string>.*/\1/p' build.sh)"
if [ -z "$CARD" ] || [ "$CARD" != "$APP" ]; then
  echo "The What's new card is for \"$CARD\" but the app is \"$APP\": set WhatsNew.version and rewrite its items for this release." >&2; exit 1
fi
W="$(mktemp -d)"; trap 'rm -rf -- "$W"' EXIT
cp ../apple/Frontarr/WhatsNew.swift "$W/"
cat > "$W/main.swift" <<'S'
import Foundation
var bad = 0
func check(_ ok: Bool, _ what: String) { if !ok { bad += 1; FileHandle.standardError.write(("What's new: " + what + "\n").data(using: .utf8)!) } }
check(WhatsNew.after(seen: nil, usedBefore: false) == .fresh, "a fresh install must be told nothing")
check(WhatsNew.after(seen: nil, usedBefore: true) == .show, "an update from before the card must show it")
check(WhatsNew.after(seen: "0.2.16", usedBefore: true, version: "0.2.17") == .show, "an update must show it")
check(WhatsNew.after(seen: "0.2.17", usedBefore: true, version: "0.2.17") == .quiet, "once closed it must stay closed")
check(WhatsNew.after(seen: WhatsNew.version, usedBefore: false) == .quiet, "once closed it must stay closed on any install")
check(WhatsNew.after(seen: "0.2.17", usedBefore: true, version: "0.2.18") == .show, "the next release must show it again")
check((1...6).contains(WhatsNew.items.count), "one to six lines")
check(WhatsNew.items.allSatisfy { !$0.trimmingCharacters(in: .whitespaces).isEmpty && $0.hasSuffix(".") }, "every line is a sentence")
exit(bad == 0 ? 0 : 1)
S
swiftc -o "$W/check" "$W/WhatsNew.swift" "$W/main.swift"
"$W/check"
echo "What's new card: for $APP, shows once after an update"
