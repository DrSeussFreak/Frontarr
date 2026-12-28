# Project Layout

This page is a map of the code, for someone who wants to find where a thing is done.

## In plain words

| Folder | What is in it |
|---|---|
| Top folder | The server, written in Go. Every `.go` file is in the same program. |
| `web/` | The web app. Built into the server. |
| `apps/apple` and `apps/mac` | The Mac app, and its build scripts. |
| `apps/android` | The Android app. |
| `deploy/` | Files for Portainer and SWAG. |
| `tests/` | Small tests for two parts of the web app. |
| `.github/workflows/` | Builds the server image. |

There is no iPhone or iPad app. `apps/apple` is Mac only.

## Details

### Server: start, storage and sign-in

| File | What it does |
|---|---|
| `main.go` | Starts the program, the background jobs and the command-line words. |
| `web.go` | The web server: most routes, the pages, and the common handling of requests. |
| `store.go` | The database and sign-ins. |
| `privileges_linux.go`, `privileges_other.go` | In Docker, hands over the data folder and stops being root. |
| `accounts.go` | The accounts used on one device. |
| `people.go` | Switching between the people of a Plex Home. |
| `lock.go` | The PIN, password or passkey lock. |
| `guard.go` | What a person may see: the titles Plex gave them. The one check every list uses. |
| `hide.go` | The filter every request and answer passes through: keeps out titles Plex doesn't give that person, and libraries hidden by BackTrackarr. |
| `bedtime.go` | Children's bedtimes. |
| `timezone.go` | The server's time zone. |
| `hello.go` | Lets an app find the server again at another address. |
| `ownwork.go` | Records what the server does by itself and when. |

### Server: Plex

| File | What it does |
|---|---|
| `plex.go` | Talking to Plex. |
| `address.go` | Plex's home and away addresses. |
| `shared.go` | Shared servers from other people. |
| `copy.go` | Copies the library from Plex. |
| `tracking.go` | Watched state and progress, both ways. |
| `rated.go` | Ratings made in another app, shown at once when BackTrackarr says so. |
| `live.go` | Plex's live messages, so pages update at once. |
| `images.go` | Keeps pictures on disk. |
| `manage.go`, `browse.go` | Plex library jobs and settings, and Plex's folder browser. |
| `meta.go`, `metamore.go` | Editing titles and posters on Plex. |

### Server: features

| File | What it does |
|---|---|
| `continue.go`, `upnext.go`, `homerows.go` | Continue watching, Up next, Home rows. |
| `whole.go` | Long lists: keeps the order of a whole list and gives out the part on the screen. |
| `marks.go`, `folders.go` | The letter strip and folder browsing. |
| `ask.go` | Search in plain words. |
| `smart.go` | Smart lists made by rules. |
| `lists.go`, `listcache.go`, `playlists.go`, `mirror.go` | Playlists and collections, keeping the lists page quick, smart playlists, copies kept on Plex. |
| `media.go`, `player.go` | Music, audiobooks, photos, live TV; subtitles, lyrics and mixes. |
| `dvr.go` | Recording and the guide. |
| `cast.go` | Chromecast. |
| `together.go` | Watch together, remote control, share links, Discord status. |
| `activity.go` | The Activity page. |
| `reports.go`, `year.go` | Reports and Year in review. |
| `checkup.go`, `check.go`, `filters.go`, `probe.go` | Checkup page and command-line checks. |
| `backup.go`, `move.go` | Backup, restore and moving to another server. |
| `notify.go`, `hooks.go` | Notifications and webhooks. |
| `offline.go`, `sync.go`, `later.go` | Downloads reporting, the device's own copy, changes made with no server. |

### Server: the *arr apps and BackTrackarr

| File | What it does |
|---|---|
| `arr.go`, `arrfull.go`, `arrshare.go` | Connected apps, their full use, and sharing them with BackTrackarr. |
| `backtrackarr.go` | The BackTrackarr connection and pairing. |
| `btkcurrent.go`, `btklink.go` | Keeping its address current; how the link is doing. |
| `btlists.go`, `btcenter.go`, `btbackups.go` | Its watchlist and lists, notices and requests, backup status. |
| `explore.go` | Explore and where watches go. |
| `posters.go` | Fetches Explore's posters and keeps them on disk. |
| `abs.go`, `abs_twins.go` | Audiobookshelf through BackTrackarr, and the same book in both places. |

### Tests

Files ending `_test.go` are tests. See [Running the tests](Running-the-Tests.md).

### Web app (`web/`)

| File | What it does |
|---|---|
| `index.html`, `style.css` | The page and its look. |
| `app.js` | The main app: pages, sidebar, player, settings. |
| `player.js` | Subtitles, scrubbing pictures, sound, lyrics. |
| `keys.js` | Keyboard and game controller keys. |
| `whole.js` | Long lists: draws only what is near the screen and asks for the rest as it is reached. |
| `menu.js` | The menu’s groups: which entry is in which group, and what a saved order or a hidden entry does. |
| `lock.js` | The lock. |
| `theme.js`, `themes.json` | Themes. |
| `i18n.js`, `lang/es.json` | Translation; the Spanish dictionary. |
| `dvr.js` | Live TV guide and DVR. |
| `arr.js` | Connected apps. |
| `explore.js` | Explore. |
| `reports.js` | Reports. |
| `together.js` | Watch together, remote, sharing. |
| `abs.js` | Audiobookshelf books and podcasts. |
| `manifest.webmanifest`, icons | Installing to a home screen. |

### Mac app (`apps/apple/Frontarr/`)

| Files | What they do |
|---|---|
| `App.swift`, `API.swift` | The app, the server inside it, talking to the server. |
| `Whole.swift` | Long lists, loaded near the screen only. |
| `Choosing.swift`, `Select.swift` | Selecting several titles: the rules, and the ticks, bar and editing window. |
| `Browse.swift`, `Folders.swift`, `Strip.swift`, `HomeRows.swift`, `Lists.swift` | Browsing, folders, letter strip, Home rows, lists and settings. |
| `Players.swift`, `PlayerMore.swift`, `PlayOn.swift`, `Cast.swift`, `Together.swift` | Playing, casting, watch together. |
| `Live.swift`, `Way.swift`, `Connection.swift`, `PlexAddresses.swift`, `Kept.swift` | Live updates, which way in, addresses, the Mac's own copy. |
| `DVR.swift`, `Downloads.swift`, `DownloadsWho.swift`, `Tracked.swift`, `WhoHas.swift` | Recording and downloads. |
| `Edit.swift`, `Libraries.swift`, `Refresh.swift`, `Activity.swift`, `Checkup.swift` | Owner tools. |
| `Arrs.swift`, `BackTrackarr.swift`, `ForYou.swift`, `Shelf.swift`, `Reports.swift`, `Year.swift` | Connections, BackTrackarr, suggestions, books, reports. |
| `Lock.swift`, `ServerSettings.swift`, `Webhooks.swift`, `Notify.swift` | Lock, server settings, webhooks and backup, notifications. |
| `Keyboard.swift`, `KeyTable.swift`, `Shortcuts.swift`, `AtLogin.swift` | Keys, Siri and Shortcuts, open at login. |
| `Language.swift`, `OwnThemes.swift`, `Pictures.swift`, `WhatsNew.swift`, `WhatsNewCard.swift` | Language, themes, pictures, the What's new card. |

`apps/apple/Frontarr.xcodeproj` and `Info.plist` are also there. The build script writes its own `Info.plist` and does not use the project.

### Android app (`apps/android/`)

Kotlin files are in `app/src/main/java/com/drseussfreak/frontarr/`.

| Files | What they do |
|---|---|
| `MainActivity.kt`, `Api.kt`, `Pages.kt` | The app, talking to the server, many pages. |
| `Tv.kt`, `Widget.kt`, `Voice.kt`, `Keys.kt` | TV layout, widget, voice and shortcuts, keys. |
| `Players.kt`, `PlayerMore.kt`, `PlayOn.kt`, `Cast.kt`, `Together.kt` | Playing and casting. |
| `Live.kt`, `Way.kt`, `Connection.kt`, `PlexAddresses.kt`, `Kept.kt` | Live updates, addresses, the device's own copy. |
| `Guide.kt`, `Dvr.kt`, `Downloads.kt`, `Tracked.kt`, `WhoHas.kt`, `Checkin.kt`, `News.kt` | Guide, recording, downloads, background jobs, notifications. |
| `Whole.kt` | Long lists, loaded near the screen only. |
| `Choosing.kt`, `Select.kt` | Selecting several titles: the rules, and the ticks, bar and editing window. |
| `HomeRows.kt`, `Lists.kt`, `Folders.kt`, `Strip.kt`, `People.kt`, `Lock.kt` | Home, lists, people, lock. |
| `Edit.kt`, `Libraries.kt`, `Manage.kt`, `Refresh.kt`, `Activity.kt`, `Checkup.kt`, `Hooks.kt` | Owner tools. |
| `Arrs.kt`, `BackTrackarr.kt`, `Center.kt`, `ForYou.kt`, `Shelf.kt`, `Reports.kt`, `Year.kt` | Connections and BackTrackarr, books, reports. |
| `Tr.kt`, `OwnThemes.kt`, `WhatsNew.kt` | Language, themes, the What's new card. |

Unit tests are in `app/src/test/`.

### Other

| Path | What it is |
|---|---|
| `apps/logo.png`, `apps/banner.png` | Icon and TV banner used by the builds. |
| `apps/mac/` | `build.sh`, `check-kept.sh`, `check-downloads.sh`, `check-autodelete.sh`, `check-names.sh`, `check-menu.sh`, `check-home.sh`, `check-daytext.sh`, `check-choosing.sh`, `check-whatsnew.sh`, `lang.py`. |
| `deploy/portainer/stack.yml` | Portainer stack. |
| `deploy/swag/frontarr.subdomain.conf.sample` | SWAG proxy setting. |
| `tests/keys_test.js`, `tests/player_test.js`, `tests/menu_test.js`, `tests/shelf_test.js` | Web tests. |
| `Dockerfile`, `docker-compose.yml`, `docker-compose.build.yml` | The server image and how to run it. |

## See also

- [Building from source](Building-from-Source.md)
- [Running the tests](Running-the-Tests.md)
- [HTTP API](HTTP-API.md)

---

[All help pages](README.md)
