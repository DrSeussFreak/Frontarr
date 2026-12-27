# App Differences

Most of Frontarr is the same in the browser, on the Mac and on Android. This page shows where they differ.

## In plain words

The browser needs no install but needs the server. The Mac and Android apps add offline use, downloads you can play, and hooks into the device. Android TV is the Android app on a television.

## How to use it

"Yes" means the code has it. "Not found" means it was not found in the code.

### Shared by all

Home, libraries, folders, photos, search and plain-words search, title pages with trailers and extras, playlists, collections, smart playlists, watchlist, editing details and posters, Live TV and DVR, audiobooks from Audiobookshelf, connections to the *arr apps with queue and calendar, BackTrackarr's For you, History, Calendar, Year in review and Reports, Checkup, Activity, managing libraries, webhooks, Watch together, Remote, Your year, the lock, own themes, languages, keyboard shortcuts, sleep timer, bedtime, still watching and picture in picture. Some need the owner, or something set up on the server.

### Where they differ

| Feature | Web | Mac | Android | Android TV |
|---|---|---|---|---|
| Selecting several titles | Yes | Yes | Yes | No |
| Separate **Add titles** page | Yes | No; "Add to…" within connections | No; same | No; same |
| Explore page | Yes | Not found | Not found | Not found |
| Notices and Requests pages | Yes | Not found | Yes | Yes |
| Plex copy page | Yes | Not found | Not found | Not found |
| Time zone setting | Yes | Yes | Not found | Not found |
| Server backup | Yes | Yes | Not found | Not found |
| Downloads | Browser saves files | Yes, plays offline | Yes, plays offline | Yes, plays offline |
| Cast to Chromecast | Not found | Yes | Yes | Yes (same app) |
| AirPlay | Not found | Yes | Not found | Not found |
| Lock with face or finger | Passkey | Touch ID or Face ID | Fingerprint or face | If the device has it |
| Notifications | Not found | While open, every 2 minutes | Also when closed, about every 15 | Yes (same app) |
| Home and away addresses, with sign | No | Yes | Yes | Yes |
| [Offline copy](The-Devices-Own-Copy.md) | No | Yes | Yes | Yes |
| [Changes made offline](Changes-Made-Offline.md) | No | Yes | Yes | Yes |
| [What's new card](Whats-New-Card.md) | No | Yes | Yes | Yes |
| Server inside | No | Yes | No | No |
| Open at login | No | Yes | No | No |
| Siri and Shortcuts | No | Yes | No | No |
| Widget | No | Not found | Yes | Not checked |
| Rows on the TV's home screen | No | No | No | Google TV only |
| Voice and long-press shortcuts | No | No | Yes | Not checked |
| Game controller | Yes | Not found | Yes | Yes |
| Reading books or comics inside the app | Not found | Not found | Not found | Not found |

## Details

- When offline, the Mac and Android apps hide the pages that need the server.
- Keyboard letters are changed on the website and follow you to the other apps.
- There is no iPhone or iPad app.

## Limits

This table comes from reading the code, not from trying each feature on each device.

## Not yet checked on real devices

The Android TV column has not been tried on a real television for offline use and the newer features.

## Where it is in the code

`web/`, `apps/apple/`, `apps/android/`.

## See also

[Web app](Web-App.md), [Mac app](Mac-App.md), [Android app](Android-App.md), [Downloads and offline play](Downloads-and-Offline-Play.md)

---

[All help pages](README.md)
