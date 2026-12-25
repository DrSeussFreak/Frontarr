# Web App

The web app is Frontarr in a browser. The server itself serves it, so there is nothing to install.

## In plain words

Open your server's address in a browser and sign in. You get the whole library, playing, lists, Live TV and the owner's tools. You can also put it on a phone's or computer's home screen so it opens like an app.

## How to use it

1. Open the server's address, for example `https://frontarr.example.com`.
2. Sign in. See [Signing in and people](Signing-In-and-People.md).
3. To put it on a home screen, use your browser's own "add to home screen" or "install" choice. It then opens in its own window, named Frontarr.

Pages have addresses that start with `#/`, so Back, reload and bookmarks work.

| Page | Address | Who |
|---|---|---|
| Home | `#/` | everyone |
| A library, folders | `#/library/…`, `#/folders/…` | everyone |
| Search, **Find with plain words** | `#/search`, `#/ask` | everyone |
| A title | `#/title/…` | everyone |
| Watchlist, Smart lists, Playlists, Collections | `#/lists/…`, `#/list/…`, `#/new`, `#/smart` | everyone |
| Live TV, DVR | `#/live`, `#/dvr` | when available |
| For you, Explore | `#/foryou`, `#/explore/…` | see [Watchlist and Explore](Watchlist-and-Explore.md) |
| Reports, History, Calendar, Year in BackTrackarr | `#/reports`, `#/bt/…` | see [BackTrackarr](BackTrackarr.md) |
| Notices, Requests | `#/notices`, `#/notice/…`, `#/requests` | when available |
| Photos, audiobooks | `#/photos`, `#/shelf/…`, `#/book/…` | everyone |
| Watch together, Remote, Your year | `#/together`, `#/remote`, `#/year` | everyone |
| Downloads | `#/downloads` | everyone |
| Plex copy | `#/copy` | everyone; one button is for the owner |
| Settings | `#/settings` | everyone |
| Libraries, Checkup, Activity, Connections, Add titles, Queue and calendar, Webhooks | `#/libraries`, `#/checkup`, `#/activity`, `#/arr`, `#/add`, `#/apps`, `#/hooks` | owner |

In the player you also get speed, picture size, a sleep timer, picture in picture (**Small window**) and subtitle and sound options.

### Downloads in the browser

The browser saves the file to your computer. **Download quality**, in **Settings** under Downloads and offline copy, offers "Original, biggest and best (fastest)" or "Smaller copy, about 1 GB an hour (Plex converts it, slower)". Frontarr cannot delete files your browser saved. If the owner removes a download, you are asked to delete it yourself.

## Details

- The files are built into the server program.
- They are sent with "no-cache". The first page names each script and the style sheet with a fingerprint of its contents, so a proxy that caches scripts still fetches new ones after an update.
- API answers are not cached. Pictures are cached for a long time.
- There is no service worker, so the web app does not work without the server.
- The browser stores only small preferences for itself.
- The lock can use a PIN, a password or a passkey (Touch ID, fingerprint, face or Windows Hello). Passkeys work only at an `https` address. See [The lock](The-Lock.md).

## Limits

Compared with the Mac and Android apps, the web app has:

- No switching between home and away addresses ([Which way in](Which-Way-In.md)).
- No offline copy and no [changes made offline](Changes-Made-Offline.md).
- No playing of downloads inside the app.
- No notifications from the system.
- No home-screen widget, Siri, Shortcuts or voice assistant.
- No Cast or AirPlay button of its own.
- No [What's new card](Whats-New-Card.md).

See [App differences](App-Differences.md).

## Where it is in the code

`web/index.html`, `web/manifest.webmanifest`, `web/app.js` and the other files in `web/`, `web.go`.

## See also

[App differences](App-Differences.md), [Settings](Settings.md), [Keyboard shortcuts](Keyboard-Shortcuts.md), [Live updates](Live-Updates.md)

---

[All help pages](README.md)
