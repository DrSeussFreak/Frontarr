# Frontarr

Your own front end for Plex. Plex stays the server; Frontarr keeps its own copy
of the library's data and gives you the screens.

**Help:** every part of Frontarr is explained in plain words in [docs/help](docs/help/README.md).

- **Server + web app** (Go, this folder). `go run .` opens on http://127.0.0.1:8788.
- **Mac app** (`apps/mac/build.sh`, code in `apps/apple`): native SwiftUI, with the server inside; installs to /Applications/DSF Tools.
  A new Mac asks for the server's address first; the server inside is offered under "No server yet?".
- **Android app** (`apps/android/build.sh`, or the APK on the [releases page](https://github.com/DrSeussFreak/Frontarr/releases/latest)): native Compose and Media3; one app for phones, tablets, Google TV and Fire TV.
  It connects to a running server, for example the Mac app at `<Mac's address>:8788`.
- **Docker**: the always-on server, so the Mac app can be closed. `docker-compose.yml`, or `deploy/portainer/stack.yml` for Portainer;
  `deploy/swag/frontarr.subdomain.conf.sample` puts it behind SWAG. GitHub builds the public image `ghcr.io/drseussfreak/frontarr` after every change to the server.
  Then choose **Frontarr addresses** > **Change** in each app's Settings.

## What is copied from Plex
Every library with each item's full record, watched state, ratings, collections,
playlists, the watchlist, play history and posters. Copies run every 6 hours and
only read from Plex.

Smart playlists and collections are copied as logic. Plex's filter is always
kept. It is translated to editable rules when the result matches Plex exactly;
otherwise Plex's own filter is run each time the list is opened.

## What is changed on Plex
Progress and watched state, your rating when you pick one, the sound and
subtitle track you choose, and tuning a channel. Nothing else.

Tracking goes both ways. What you do here is sent to Plex at once; if Plex is
off it is kept and sent later, unless you've watched the title somewhere else
since. What you do in other Plex apps is read every two minutes.

## The *arr apps
The owner can connect Sonarr, Radarr, Lidarr, Readarr, Bazarr and Prowlarr under
Connections, see queues and problems, and add titles. Keys stay on the server.
With BackTrackarr connected, Connections also says when BackTrackarr last backed
itself up, and warns when that backup failed or is overdue.

## Webhooks

Customize, Webhooks (owner only). Out: a Discord channel picked from BackTrackarr's list (BackTrackarr holds the Discord bot and webhooks, Frontarr holds neither), a pasted Discord webhook address, ntfy or plain JSON when something starts, pauses, stops, is watched, rated or added, or when Plex goes away. With a secret, messages carry `X-Frontarr-Signature: sha256=<HMAC of the body>`. In: one private address for Plex, Sonarr, Radarr and the others; a message only makes Frontarr look at Plex sooner.

## Settings (environment)
`DATA_DIR` (default: this computer's app folder), `LISTEN` (default 127.0.0.1:8788),
`SETUP_FROM=any` (allow first set-up from another computer; used in Docker).
`PUID`/`PGID` (Docker only; the user the server runs as, default 65532).
The time zone is set in Customize (owner only); `TZ` is used only until one is chosen there.

In Docker, Frontarr starts as root just long enough to make its data folder its own, then runs as
`PUID:PGID` for good. No helper container or `user:` line is needed; an old busybox helper in a stack still works.

The data folder holds Plex sign-ins. Keep it private and out of synced folders.
The Android signing key is in `~/.frontarr-signing`; back it up, or updates
can't be installed over the old app.

## Development
`go test ./...` uses a stand-in Plex server. `FRONTARR_DEMO=127.0.0.1:8799 go test -run TestDemo -timeout 0`
shows the app with made-up titles. `frontarr check` plays a little of a film, a
track and a live channel from the real server. `frontarr probe /path` shows a Plex answer.

Read-only checks against your own Plex: `frontarr check` (a film, a track and a channel play), `frontarr filters` (Plex's filters and sorts compared with Frontarr's), `frontarr rules` (rules find the same titles in both).

## Managing Plex libraries

The server's owner gets **Manage library** on every library page: scan for new
files, refresh all metadata, analyze, empty the trash, stop a running job,
rename it, and change Plex's own settings for it. When Plex is done, Frontarr
copies what changed by itself. Libraries shared by somebody else can't be
managed. Folders are still changed in Plex.

## Licence

Frontarr is free software under the GNU General Public License, version 3. See [LICENSE](LICENSE).
