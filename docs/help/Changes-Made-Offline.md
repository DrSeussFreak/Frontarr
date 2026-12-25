# Changes Made Offline

In the Mac and Android apps, some changes you make with no server are kept and sent later. If something newer happened in the meantime, the newer change stays.

## In plain words

You can mark things watched or rate them on a train. The app remembers, and passes it on when the server answers. Each change is counted once. If you, or another device, changed the same thing after you did, your old change is left out and you are told.

## How to use it

Nothing to switch on. While changes wait, the line under the top bar says how many. See [The device's own copy](The-Devices-Own-Copy.md).

Changes that can be kept:

| Change | Notes |
|---|---|
| Watched or not watched | |
| A rating | |
| Where you stopped or paused | Only the last one per title. At 90% or more it counts as watched. Not for live TV. |
| Adding to or removing from a playlist or collection | Plain ones only. Not smart playlists, not the watchlist. |
| A setting | Only the settings you actually changed, the last value of each |

Everything else needs the server.

A change is also kept if it was sent but got no answer. The web app keeps nothing.

If some were left out, the app says "One change made offline was left out: something newer was there already." (or how many). The owner can see it in [Activity](History-Activity-and-Reports.md).

## Details

- **Sending:** at the start of each catch-up, oldest first, 200 at a time, to `POST /api/later` (the server accepts at most 500 in one go). The device names itself "Mac" or by its Android model.
- **Once each:** every change has an ID. The server remembers IDs for 90 days.
- **Clocks:** if the device's clock differs from the server's by more than 5 seconds, times are corrected. A time in the future counts as now.
- **Newest wins:** the server records when each thing was last changed. Watched state and progress share one record per title.
- **Same checks as always:** each change goes through the normal route with your own sign-in.

| Outcome | Meaning | What the device does |
|---|---|---|
| done | Applied | Forgets it |
| had | Already received | Forgets it |
| older | Something newer is there, or it is over 90 days old | Forgets it and tells you |
| refused | Not valid or not allowed | Forgets it and tells you |
| again | Could not be done just now | Tries again, up to 8 times in all |

In Activity, an "older" change is recorded with the kind `clash`: the device, the date it was made and what it was (for example "a rating"). A refused one is recorded with the kind `later`. Neither has a filter of its own, so look under **Everything**. Activity only holds what happened since Frontarr last started.

Waiting changes are deleted when you sign out or another person signs in.

Watching a download has its own record of where you stopped, sent by the download part of the app.

## Limits

- The server can also take list renames and moves, but the apps do not keep those.
- A change still failing after 8 tries is given up.

## Not yet checked on real devices

- Checked by tests, and on an Android emulator for watched state and a rating, including one that was left out, with two devices.
- Not checked: the Mac app on screen, progress of a download played offline, list edits and settings on screen, the lock, a TV and a real phone.

## Where it is in the code

`later.go`, `later_test.go`, the `later` table in `Kept.swift` and `Kept.kt`, `API.swift`, `Api.kt`.

## See also

[The device's own copy](The-Devices-Own-Copy.md), [Downloads and offline play](Downloads-and-Offline-Play.md), [History, Activity and Reports](History-Activity-and-Reports.md), [API events, changes and offline](API-Events-Changes-and-Offline.md)

---

[All help pages](README.md)
