# Year in Review

**Your year** sums up what you watched and listened to in a year. It is built from the play history Frontarr copies from Plex.

## In plain words

Everyone sees their own year. The owner (the Plex account that owns the Plex server) can look at anyone's.

## How to use it

Choose **Your year** in the menu, on the web, Mac or Android. Pick a **Year**, and as the owner a **Person**.

It shows:

- plays, hours, films, episodes, songs, and days with something on
- your busiest day
- **By month** and **By day of the week**
- **Top films**, **Top shows** and **Top artists** (up to 10 each)

"Hours leave out …" means some plays are of titles no longer in your libraries, so their length is not known. "The play history is still being copied from Plex." means wait a while. "Nothing played in … yet." means there is nothing for that year.

**Year in BackTrackarr** is a different menu item (it was called **Year in review** before Android 0.2.56 and Mac 0.2.22). It is BackTrackarr’s own page, for the owner.

## Details

- Days and months follow the server's time zone.
- Years go back to the first play on record, no earlier than 2008.
- **Your year** is not shown when a device is using its own copy.
- Route: `GET /api/year`.

## Not yet checked on real devices

The year page in the Android app has not been looked at on a phone.

## Where it is in the code

`year.go`, `web/app.js`, `Year.swift`, `Year.kt`

## See also

[History, activity and reports](History-Activity-and-Reports.md), [BackTrackarr](BackTrackarr.md)

---

[All help pages](README.md)
