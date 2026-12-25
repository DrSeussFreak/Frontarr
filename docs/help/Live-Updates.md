# Live Updates

Frontarr hears from Plex as things happen, and tells your open pages. Something you play on one device shows up on the others within seconds, without pressing reload.

## In plain words

Plex can send a running commentary: something started playing, something was paused, a new title finished processing, a library scan ended. The Frontarr server listens to it and reads what changed. It then tells the apps and browser tabs that are open, and they redraw.

Frontarr also still checks Plex every two minutes. If the live commentary stops for any reason, that check keeps things up to date, only more slowly.

## How to use it

There is nothing to switch on.

- **Web:** a page updates while the tab is visible. A hidden tab stops listening and catches up when you return.
- **Mac:** the app listens only while it is the app in front.
- **Android:** the app listens only while it is on screen. Every page follows along: Home, libraries, title and season pages, lists, playlists, collections, folders, search results and recordings.

On Android (from 0.2.54) three more things keep a page current, so the app never has to be closed and opened:

- **Coming back to the app** asks for the page again straight away, and looks for the server at once.
- **A timer.** While the line to the server is working, everything is asked again every five minutes. If the line is not working, it is every minute. Nothing is asked while something is playing.
- **Pull down** from the top of any page, or choose **↻ Refresh** in the menu. This asks the server afresh, past the phone's own copy and past the answers the server keeps ready. With TalkBack, the page heading has a **Refresh** action. If the server does not answer, a quiet line says "Can't refresh now: Frontarr isn't answering. It is tried again by itself."

In the browser, only the home page, title pages and library pages redraw by themselves. Other web pages update when you next open them.

A redraw waits if you are busy: typing, picking items, with a dialog or the player open, or with unsaved changes. A library page in the browser, and on Android, also waits if you have scrolled far down, so the list does not jump.

## Details

### Server and Plex

- The server connects to Plex's live events using the owner's sign-in. The sign-in is sent in a header, never in the address, and is removed from error messages.
- It starts once someone has signed in and the first copy of the library is done.
- If the connection drops, it tries again after 1 second, doubling each time up to 5 minutes. It pings every 30 seconds and reconnects if the Plex address changes. After reconnecting it looks over everything once.
- The log gets a line only when the state changes: listening, or not connected with the reason and "The two-minute check carries on."

What it acts on:

| Plex says | Frontarr does |
|---|---|
| Something started, paused or stopped (also once a minute while playing) | Reads that title again, for each person who has it. Buffering is ignored. |
| A new title finished processing | Takes it in. Playlists and collections are skipped. |
| A library scan or update finished | Looks at the newest items of that library. |

A stop also plans one full look at what changed, which is what webhooks need.

Changes made through Frontarr itself (progress, watched or not, ratings) are told to your other devices directly.

Plex's live events don't mention ratings. A paired BackTrackarr passes on the owner's as they happen; any other is seen at the two-minute check.

### The two-minute check

Every two minutes the server reads what was recently watched and rated in Plex. Anything that changed is passed to open pages the same way. See [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md).

### The line to the apps

The apps hold one long connection open at `/api/events`. It needs a sign-in.

| Event kind | Meaning |
|---|---|
| hello | Sent first on every connect |
| state | Watched state or progress changed |
| title | A title changed |
| library | A library changed |
| all | Too much happened to list, so look at everything |

- A keep-alive line is sent every 25 seconds. At that moment the server checks you are still signed in and not locked. If not, the line is closed.
- At most 12 lines per person and 300 in total. Beyond that: "Too many pages are listening at once. Close one and try again."
- Listening does not count as activity for [the lock](The-Lock.md).
- A request that carries `X-Frontarr-Fresh: 1` (see [HTTP API](HTTP-API.md)) is worked out again instead of being answered from what the server keeps ready. The Android app sends it for a few seconds after a pull-down or **Refresh**.
- After a refusal the browser tries again after 30 seconds. The native apps treat 60 seconds of silence as a dead line and reconnect, waiting longer each time up to a minute.

## Limits

- Updates reach only pages that are open and in front.
- The Mac app and the browser have no timer and no Refresh action of this kind; they rely on the line and on reopening a page.
- If something between you and the server holds data back before passing it on (some proxies do), updates can arrive late. The server asks proxies not to.

## Not yet checked on real devices

- The exact messages a real Plex server sends were not confirmed against a live one.
- It is not known whether marking something watched by hand, or rating it, in another Plex app sends any live message. The two-minute check covers it either way.
- It is not confirmed that a tunnel or proxy passes the line through without holding it back.
- The Mac app's redrawing has not been watched on screen.
- Android's refreshing (the line, the timer, coming back, pull-down) was watched on an emulator, not on a real phone, a foldable or with TalkBack speaking.

## Where it is in the code

`live.go`, `live_test.go`, `hooks.go` (`lookSoon`, `newestIn`), `tracking.go` (`readBack`), `web/app.js` (the "live" part), `Live.swift`, `Live.kt`, `Api.kt` (`refresh`), `MainActivity.kt` (the pull-down), `listcache.go` (`wantsFresh`), `fresh_test.go`.

## See also

[How Frontarr copies Plex](How-Frontarr-Copies-Plex.md), [Playing and resume](Playing-and-Resume.md), [API events, changes and offline](API-Events-Changes-and-Offline.md), [Webhooks](Webhooks.md)

---

[All help pages](README.md)
