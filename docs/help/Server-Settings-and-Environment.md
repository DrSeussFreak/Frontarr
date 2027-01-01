# Server Settings and Environment

This page lists every environment variable and command-line word the server code reads. Everyday settings, such as themes and the time zone, are inside the app, not here.

## In plain words

You normally do not need to set anything. In Docker the image already has what it needs. These are for special cases, such as choosing where the data lives or which user the server runs as.

## How to use it

In Docker Compose or Portainer, add an `environment:` part to the service. For example:

```
    environment:
      PUID: "1000"
      PGID: "1000"
```

Without Docker, set the variable before the program, for example `LISTEN=:8788 go run .`

## Details

### Settings you might change

| Variable | What it does | Default | In the Docker image |
|---|---|---|---|
| `DATA_DIR` | The data folder. | This computer's own app folder, in a folder called `Frontarr` (on a Mac, `~/Library/Application Support/Frontarr`; on Linux, usually `~/.config/Frontarr`). | `/data` |
| `LISTEN` | The address and port to listen on. | `127.0.0.1:8788` (this computer only) | `:8788` |
| `SETUP_FROM` | `any` allows the first set-up from another computer. Any other value does not. | Not set: only the computer it runs on | `any` |
| `PUID` | The user to run as. Only matters when started as `root` with `DATA_DIR` set (Docker). `0` means stay `root`. | 65532 | not set |
| `PGID` | The group to run as. | 65532 | not set |
| `TZ` | Time zone, used only until the owner picks one in the app. Then the app's choice wins. With neither, a container uses UTC. | not set | not set |

A `PUID` or `PGID` that is not a number above zero is ignored, apart from `PUID=0`.

The time zone is set in the web app under **Settings**, then **Time zone**, or in the Mac app's settings. Only the owner can change it. It decides dates in smart-list rules, bedtimes and the times in the log.

### Making a big library quicker

The Docker files let Frontarr use one processor core (`cpus: "1.00"`). That works everywhere, but a search for a very common word and Your year do their work in parts side by side, and with one core they take turns.

If the machine has cores to spare, change the line to `cpus: "4.00"` and start the container again (in Portainer: the stack's **Editor**, then **Update the stack**). Do not go above the number of cores the machine has: Docker then refuses to start it. It is a limit, not a reservation.

Measured on a small home server with a large library:

| Page | 1 core | 4 cores |
|---|---|---|
| Search for "the" (14,000 results) | 0.20 s | 0.09 s |
| Search for "a" (34,000 results) | 0.45 s | 0.17 s |
| Your year, 12,000 plays | 0.17 s | 0.07 s |

### Very large libraries

Frontarr has been tried with made-up libraries of 250,000 and 1 million titles (films, episodes and songs together) on one core. Every page tried worked. Searches, long lists and the first Home after a start take longer as the library grows, so give a very large library more cores. At 1 million titles the database takes about 1.1 GB and the server used up to about 450 MB of memory with one person looking around, so there change `memory: 512M` in the Docker file to `1G`. Copying a library of that size from Plex for the first time has not been timed.

Frontarr reads the memory limit of its container and tidies up sooner when it gets near it. To set that point yourself, use `GOMEMLIMIT` (for example `GOMEMLIMIT=800MiB`).

### Set by the Mac app itself

| Variable | What it does |
|---|---|
| `EXIT_WITH_PARENT` | The Mac app sets this for the server inside it. The server stops when the app is gone. It also tells the server it is running inside an app. Do not set it by hand. |

The Mac app also gives that server `LISTEN=:8788`.

### For testing and development only

These do nothing on a normal server. They are read by test files, scripts or the apps' build tools. See [Running the tests](Running-the-Tests.md) and [Building from source](Building-from-Source.md).

| Variable | Read by | What it does |
|---|---|---|
| `FRONTARR_DEMO` | tests | Address to serve the app with made-up titles. |
| `FRONTARR_LIVE` | tests (with the demo) | A made-up film "plays" in another Plex app. |
| `FRONTARR_MANY` | tests (with the demo) | Adds three thousand songs in two playlists. |
| `FRONTARR_PEOPLE` | tests (with the demo) | Adds a made-up Plex Home. |
| `FRONTARR_BTK` | tests (with the demo) | Adds a made-up BackTrackarr with auto-delete. |
| `FRONTARR_NOEVENTS` | tests (with the demo) | Refuses the live line, to try the apps' timer. |
| `FRONTARR_PLAYER_DEMO` | tests | Address for a demo where a film and songs really play. |
| `FRONTARR_DEMO_VIDEO` | tests | The video file that demo plays. |
| `FRONTARR_TG_DEMO` | tests | Address for the watch-together demo. |
| `FRONTARR_TG_VIDEO` | tests | The video file for it. |
| `FRONTARR_TG_SECOND` | tests | `8` signs the second browser in as the guest. |
| `FRONTARR_TG_BT` | tests | Address of a stand-in BackTrackarr. |
| `FRONTARR_ADDRESS` | Mac app | When set, the app does not start its own server. |
| `KEPT_SERVER` | `apps/mac/check-kept.sh` | A stand-in server to check the Mac's own copy against. |
| `OUT` | `apps/mac/build.sh` | Where to put the built Mac app. |
| `KEYS` | `apps/android/build.sh` | Folder of the Android signing key. |
| `ANDROID_HOME` | `apps/android/build.sh` | Where the Android SDK is. |
| `GRADLE` | `apps/android/build.sh` | Which Gradle to use. |

### Command-line words

With no word, the program starts the server. Each word below does one job and then stops. They use the same data folder as the server, so set `DATA_DIR` the same way. In Docker, run them inside the container, for example `docker exec frontarr /frontarr check`.

| Word | What it does |
|---|---|
| `check` | Plays a little of a converted film, a music track and a live channel from your real Plex server, then stops them. See [Checkup](Checkup.md). |
| `filters` | Lists every filter and sort Plex offers for each library, next to what Frontarr has. |
| `rules` | Tries Frontarr's smart-list rules against your real Plex server, without changing anything on Plex. |
| `probe /path` | Shows a trimmed Plex answer for one or more addresses, for development. It only reads. |
| `export` | Prints the owner's setup as text. The Mac app uses it to move your setup to another server. **The output can include keys for your download apps. Do not share it.** |

All of these need somebody to have signed in already. `probe` needs at least one path. Without a path, or with a word not in this list, the program starts the server as usual.

## Limits

- There is no settings file for the server.
- There is no variable for the port alone. Use `LISTEN`.

## Where it is in the code

- `main.go` (`DATA_DIR`, `LISTEN`, `EXIT_WITH_PARENT`, the command-line words)
- `privileges_linux.go` (`PUID`, `PGID`)
- `web.go` (`SETUP_FROM`), `timezone.go` (`TZ`), `ownwork.go`
- `check.go`, `filters.go`, `probe.go`, `move.go`
- `app_test.go`, `player_test.go`, `together_test.go`

## See also

- [Installing the server](Installing-the-Server.md)
- [Data folder and database](Data-Folder-and-Database.md)
- [Settings](Settings.md)

---

[All help pages](README.md)
