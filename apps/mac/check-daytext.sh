#!/bin/bash
# Run by build.sh before anything is built, and safe to run by itself: it opens no window
# and asks no server. It tries the day shown in the calendar and Missing lists (DayText.swift):
# short this year, with its year when it is last year or next year.
set -euo pipefail
cd "$(dirname "$0")"
W="$(mktemp -d)"; trap 'rm -rf -- "$W"' EXIT
cp ../apple/Frontarr/DayText.swift "$W/"
cat > "$W/main.swift" <<'M'
import Foundation
var bad = 0
func check(_ got: String, _ want: String, _ what: String) { if got != want { bad += 1; FileHandle.standardError.write(("Day text: " + what + ": \"" + got + "\", want \"" + want + "\"\n").data(using: .utf8)!) } }
var cal = Calendar(identifier: .gregorian); cal.timeZone = TimeZone(identifier: "UTC")!
let us = Locale(identifier: "en_US")
func at(_ y: Int, _ m: Int, _ d: Int) -> Date { cal.date(from: DateComponents(year: y, month: m, day: d, hour: 12))! }
let today = at(2026, 12, 25)
check(dayText(at(2026, 3, 6), today: today, calendar: cal, locale: us), "Fri, Mar 6", "this year has no year")
check(dayText(at(2025, 3, 6), today: today, calendar: cal, locale: us), "Thu, Mar 6, 2025", "last year shows its year")
check(dayText(at(2027, 1, 8), today: today, calendar: cal, locale: us), "Fri, Jan 8, 2027", "next year shows its year")
check(dayText(at(2026, 12, 31), today: today, calendar: cal, locale: us), "Thu, Dec 31", "the last day of this year has no year")
exit(bad == 0 ? 0 : 1)
M
swiftc -o "$W/check" "$W/DayText.swift" "$W/main.swift"
"$W/check"
echo "Day text: short this year, with the year for any other"
