# Notices Requests and Notifications

Three related things. **Notices** are messages from BackTrackarr. **Requests** are how people ask for something and the owner answers. **Notifications** are the alerts your Mac or phone shows.

## In plain words

| | Needs BackTrackarr | Web | Mac | Android |
|---|---|---|---|---|
| Notices page | yes | yes | no | yes |
| Requests page | yes | yes | no | yes |
| Frontarr's own notifications (new things, recordings) | no | no | yes | yes |
| BackTrackarr notices as phone notifications | yes | no | no | yes, off by default |

## Notices (web and Android)

You see notices only if BackTrackarr knows you and allows it.

The page has the tabs **To do**, **Dismissed** and **All**. New ones are marked **New**. Press **Dismiss** to clear one. Open one (on Android, tap it) to:

- read its details, and **Open the page it's about**;
- **Dismiss** it, or **Bring it back**;
- under **Notices like this one**: **Pause for** 1 hour, 8 hours, 1 day, 1 week or until you turn it back on; **Post silently**; **Mute this kind**; or **Turn back on**.

On the web the sidebar shows how many are unread. It is reloaded every 2 minutes.

Auto-approve rules and Discord notices stay in BackTrackarr.

## Requests (web and Android)

### Asking

1. Open **Requests** and press **Ask for something**. You can also press **Ask for this** on For you or Explore.
2. Say what you would like: a film or show, a download, or more access. Add a note if you like.
3. Press **Send**.

It says either "Sent, and approved automatically." or "Sent. The answer shows under Requests." Your requests are under **Mine**, marked Waiting, Approved or Turned down. **Take back** withdraws one.

### Answering

People allowed to manage requests see **Everyone's**. Add **A note to them** if you like, then **Approve** or **Turn down**.

## Notifications

### What Frontarr tells you about

| Title | When | Who gets it |
|---|---|---|
| New on Plex | something was added to the owner's library | the owner |
| New episode | a new episode of a show | the owner; others if they have watched that show |
| From your watchlist | a film on your watchlist is ready | the owner; others for their own watchlist |
| Recording finished / Recording failed | a Plex recording ended | the owner |
| BackTrackarr isn't answering / is back | the link check | the owner |

### Frontarr is quiet while BackTrackarr notifies

If BackTrackarr's notifications are on, Frontarr sends none of its own, so the same news doesn't come twice. This is on to start. The owner can switch it off on the web: **Settings**, **Notifications**, **Let BackTrackarr do the notifying**. It works for every app at once.

- It goes by person. Someone BackTrackarr doesn't notify still gets Frontarr's.
- Recordings that finish or fail are handed to BackTrackarr, which announces them as its own kinds of notice.
- You still hear from Frontarr when BackTrackarr stops answering and when it is back. After about 10 minutes without an answer, Frontarr sends its own again.
- Webhooks you set up are not affected.
- It needs a BackTrackarr from January 2027 or later. With an older one, Frontarr keeps sending its own.

Episodes of one show are grouped. If more than 10 things arrive at once, the rest become "Added N more titles". The very first look at a library tells nothing.

### Mac

The app asks for permission after you sign in. It looks every 2 minutes while the app is running, even with no window open. It shows the last 5, then "And N more new things."

### Android

The app looks about every 15 minutes, when there is a network, also after a restart. On Android 13 and later it asks for permission once. Tap a notification to open the app.

- They are in the channel "New episodes and recordings".
- **BackTrackarr notices on your phone:** in **Settings**, under **Notices**, turn on **Show BackTrackarr's notices on this phone**. It is off to start. Only new ones show, at most 5 at a time. Muted, paused and dismissed ones are skipped. Silently posted ones arrive in a quiet channel. Tap one to open it.

### Web

The web app shows no system notifications.

### The home-screen widget (Android)

It shows up to three titles from your Continue row and the next recording. It refreshes with the same check, and at once when another person takes over (from Android 0.2.69). If Frontarr is locked it says so, and signed out it says **Nobody is signed in.**

### While locked

No notifications are fetched while Frontarr is locked. They arrive after you unlock.

## Details

- Frontarr keeps the last 300 notification entries on the server. Each device remembers the last one it saw, so a new device is not flooded with old ones.
- Asking for notifications does not count as using Frontarr, so it does not hold the lock open.
- Recordings are checked every 2 minutes when the owner has Live TV.
- Notices and requests are not kept in Frontarr. It asks BackTrackarr on your behalf.
- Server routes: `GET /api/notifications?since=`, `GET` and `POST /api/notifications/quiet`, `GET /api/center`, `GET /api/notices`, `GET` and `POST /api/notices/{id}`, `GET` and `POST /api/requests`, `POST /api/requests/{id}/approve`, `/deny`, `/cancel`.

## Limits

- The Mac app has no Notices or Requests page.
- The Android phone checks are not instant: allow about 15 minutes. Android may delay them further to save battery.

## Where it is in the code

`quiet.go`, `quiet_test.go`, `btcenter.go`, `btcenter_test.go`, `notify.go`, `notify_test.go`; `web/app.js`; `Notify.swift`; `Center.kt`, `News.kt`, `Checkin.kt`, `Widget.kt`.

## See also

- [BackTrackarr](BackTrackarr.md)
- [Webhooks](Webhooks.md)
- [Live TV and DVR](Live-TV-and-DVR.md)

---

[All help pages](README.md)
