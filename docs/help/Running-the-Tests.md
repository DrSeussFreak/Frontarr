# Running the Tests

This page is about checking that the code works, and about the demo modes that show the app with made-up titles.

## In plain words

The server's tests use a pretend Plex server. They never touch your real one. The apps have a few smaller checks of their own.

## How to use it

### The server

```
go vet ./...
go test ./...
```

### See the app with made-up titles

```
FRONTARR_DEMO=127.0.0.1:8799 go test -run TestDemo -timeout 0
```

Open `http://127.0.0.1:8799`. You are signed in as the owner without a password. **Keep it on `127.0.0.1`**: anyone who can reach the address is let in. Stop it with Control-C.

| Add | Effect |
|---|---|
| `FRONTARR_LIVE=1` | A film "plays" in another Plex app, moving a minute further every ten seconds. |
| `FRONTARR_MANY=1` | Three thousand songs in two playlists. |
| `FRONTARR_PEOPLE=1` | A made-up Plex Home of three people. |
| `FRONTARR_BTK=1` | A made-up BackTrackarr with auto-delete: films have a rule, shows are not found, and one of the people offered is unknown to it. |
| `FRONTARR_NOEVENTS=1` | The live line is refused, as behind a proxy that holds it back, so only the apps' timer keeps pages current. |

### Try the player

```
FRONTARR_PLAYER_DEMO=127.0.0.1:8798 FRONTARR_DEMO_VIDEO=/path/to/a.mp4 go test -run TestPlayerDemo -timeout 0
```

A film and three songs really play, with subtitles and lyrics.

### Try watch together and remote control

```
FRONTARR_TG_DEMO=127.0.0.1:8801 FRONTARR_TG_VIDEO=/path/film.mp4 go test -run TestTogetherDemo -timeout 0
```

Open `http://127.0.0.1:8801` in one tab and `http://localhost:8801` in another. The browser treats them as two devices. `FRONTARR_TG_SECOND=8` signs the second one in as the guest. `FRONTARR_TG_BT` can give the address of a stand-in BackTrackarr.

The demo tests are skipped unless their address is set.

### The web app's small tests

Run from the project folder, with the JavaScript tool that comes with macOS:

```
/System/Library/Frameworks/JavaScriptCore.framework/Versions/Current/Helpers/jsc tests/keys_test.js
/System/Library/Frameworks/JavaScriptCore.framework/Versions/Current/Helpers/jsc tests/menu_test.js
/System/Library/Frameworks/JavaScriptCore.framework/Versions/Current/Helpers/jsc tests/player_test.js
/System/Library/Frameworks/JavaScriptCore.framework/Versions/Current/Helpers/jsc tests/shelf_test.js
```

The first checks keyboard and game controller keys. The second checks subtitle and lyrics reading and volume evening.

### The Mac checks

```
apps/mac/check-whatsnew.sh
apps/mac/check-kept.sh
apps/mac/check-downloads.sh
apps/mac/check-autodelete.sh
apps/mac/check-names.sh
apps/mac/check-menu.sh
apps/mac/check-home.sh
apps/mac/check-daytext.sh
apps/mac/check-choosing.sh
```

They open no window. `build.sh` runs both. To also check against a stand-in server (such as the demo above):

```
KEPT_SERVER=http://127.0.0.1:8799 apps/mac/check-kept.sh
```

It copies everything, marks a film watched, sends changes made "offline", and puts things back.

### The Android unit tests

The tests are in `apps/android/app/src/test/`. Some pictures the app needs are only added by `build.sh`, into its own working copy. So build first, then run the tests on that copy:

```
apps/android/build.sh debug
gradle -p "${TMPDIR:-/tmp}/frontarr-android" :app:testDebugUnitTest
```

The copy is made again on each build, so it holds your latest code only after a new build. Gradle needs the same Android SDK and Java settings the build uses.

| Test | Covers |
|---|---|
| `KeptTest` | The phone's own copy and changes made offline. |
| `ChoosingTest` | Selecting several titles: ticks, what can be edited together, and what is said after adding. |
| `DownloadsTest` | Downloads belong to the person who made them. |
| `KeysTest` | Remote, controller and keyboard keys. |
| `LiveTest` | Reading live update messages. |
| `TvRowsTest` | The rows on the TV's home screen. |
| `WayTest` | Which way in: home, away or no server. |
| `WhatsNewTest` | The What's new card matches the release. |

## Details

### Notable server tests

| File | Covers |
|---|---|
| `app_test.go` | The stand-in Plex server, copying, smart lists, playback access, tracking, hooks, addresses, people, BackTrackarr, the demo. |
| `lock_test.go` | The lock: every address refuses a locked sign-in except a short list. |
| `hide_test.go` | A hidden library never appears in any answer. |
| `guard_test.go` | Plex's limits hold everywhere: a stand-in Plex with an owner and a restricted member (two of five libraries, a rating limit, a label limit), then every route in the source asked as the member. Fails if any answer names, pictures or counts a title Plex doesn't give them, or if a route meant for the owner answers them. Run twice: with the filter every answer passes through, and with it off. |
| `sync_test.go`, `later_test.go` | The device's own copy, and changes made with no server. |
| `live_test.go` | Plex's live messages. |
| `together_test.go` | Remote control, watching together, share links. |
| `backup_test.go` | Backup, restore and undo. |
| `bio_test.go` | Texts about artists and albums lose the stray backslashes Plex's source puts in ("R\\&B"), on the page and in a device's copy; other titles keep theirs. |
| `gridkept_test.go` | The TV guide keeps Plex's listings a few minutes, renews older ones behind the scenes, and never uses very old ones. |
| `guidedays_test.go` | The TV guide opens at once while Plex is slow to say how many days it has. |
| `searchparts_test.go` | Search, done in parts side by side, finds the same titles in the same order as one plain query, each person only their own; Your year, read by quarters, counts each play once. |
| `whole_test.go` | Long lists: 50,000 made-up titles, any part quickly, and hidden libraries never in a length. |
| `lists_speed_test.go`, `upnext_speed_test.go` | A large library stays quick. |
| `copyfinish_test.go` | A copy counts once the libraries are in, says what failed, is finished after a restart, and its page doesn't go through the full records. The watchlist is read in small pages. |
| `listcache_test.go` | A change to one list works out only that list again on the lists page, and the page is kept over a restart. |
| `nowait_test.go` | No page waits for Plex or BackTrackarr once they have answered, nothing old shows after you mark something, and Search, Up next and New TV use their indexes. |
| `lang_test.go` | Every dictionary in `web/lang` is sound. |
| `dvr_test.go`, `cast_test.go`, `reports_test.go`, `abs_test.go` | Recording, Chromecast, reports, Audiobookshelf. |

Other `_test.go` files are named after the part they test.

### What GitHub runs

When the server changes, GitHub runs `go vet`, `go test ./...`, and then starts the container and checks it. See [Updating the server](Updating-the-Server.md). GitHub does not run the web JavaScript tests, the Android tests or the Mac checks. Run those yourself.

## Limits

- A stand-in Plex is not the real one. For a real check, use `frontarr check`. See [Checkup](Checkup.md).

## Where it is in the code

- `*_test.go`
- `tests/`
- `apps/mac/check-kept.sh`, `check-downloads.sh`, `check-autodelete.sh`, `check-names.sh`, `check-menu.sh`, `check-home.sh`, `check-daytext.sh`, `check-choosing.sh`, `check-whatsnew.sh`
- `apps/android/app/src/test/`
- `.github/workflows/image.yml`

## See also

- [Building from source](Building-from-Source.md)
- [Project layout](Project-Layout.md)

---

[All help pages](README.md)
