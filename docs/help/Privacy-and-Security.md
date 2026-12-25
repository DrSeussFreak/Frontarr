# Privacy and Security

Frontarr runs on your own computer and keeps your Plex sign-ins there. This page says what is stored, where it goes, and what to protect.

## In plain words

- The server's data folder holds your Plex sign-ins. Keep it private and out of synced folders.
- Your phone, TV and Mac apps do not get your Plex sign-in. They get a Frontarr cookie.
- Keys for Sonarr, Radarr and similar apps stay on the server (or in BackTrackarr).
- Don't put another sign-in page, such as Authelia, in front of Frontarr. The apps cannot get through it.

## How to use it

Things worth doing:

1. Keep the data folder private. Do not put it in a synced folder such as a cloud drive.
2. Use https for any address reached from outside your home.
3. Set up a Docker install right after starting it. See [Signing in and people](Signing-In-and-People.md).
4. Turn on [The lock](The-Lock.md) on shared devices.
5. Treat a copy made for moving to a new server as secret (see below).

## Details

### On the server

| What | How it is kept |
|---|---|
| Plex sign-ins | In the database `frontarr.db` in the data folder, as plain text. The folder and file are readable only by the account that runs Frontarr. |
| Session codes | Only a hash |
| Lock PIN or password | Only a salted hash |
| *arr app keys | On the server. Pages are told only that a key is saved. |
| Pictures | A picture cache in the `images` folder of the data folder. A kept picture is handed only to someone Plex gives that title to. |
| What each person may see | Decided by Plex, per person. See [Plex's limits apply here](Signing-In-and-People.md#plexs-limits-apply-here). |

Outside Docker the data folder is by default in the computer's own app folder, not next to the program. See [Data folder and database](Data-Folder-and-Database.md).

In Docker, Frontarr starts as root only to set the data folder's ownership, then runs as an ordinary user (65532, or your `PUID`/`PGID`). It stays root if you set `PUID=0` or the container lacks the rights to change user; it says so in the log. See [Installing the server](Installing-the-Server.md).

### On the apps

| What | Where |
|---|---|
| The `frontarr` cookie | Mac: the system's cookie store. Android: the app's private settings. |
| The app's own copy of titles and lists | Only what is shown. No Plex sign-in. Nothing is sent to the server from the copy itself; changes made offline are sent separately. |
| Lock hash | A salted hash of your PIN, for unlocking without the server |
| Downloads | The files you chose to keep |

The Android app does not let the system back up its data. The apps empty their copy when the server says nobody is signed in. They refuse a plain http away address. The Android app allows plain http for home network addresses. See [The device's own copy](The-Devices-Own-Copy.md).

### What is sent where

| To | What |
|---|---|
| plex.tv | Sign-in, the list of your servers, Plex Home people and switching |
| Your Plex server (and shared servers you add) | Reading your library, and the changes you make. Your sign-in goes in a header, never in the address, and is not passed on if Plex redirects elsewhere. |
| discover.provider.plex.tv | Reading your watchlist |
| Plex's picture hosts | TV guide pictures, fetched without your sign-in |
| Poster hosts of Trakt, Simkl, TMDB, AniList, MyAnimeList and Plex | Explore posters only, through your server, from that fixed list |
| *arr apps, BackTrackarr, Audiobookshelf | Only at addresses you set up |
| Webhooks | Only to addresses the owner enters |

Also:

- The web app loads Plex profile pictures from plex.tv directly.
- When Plex needs a new picture for a title, Frontarr may give it a web address for one.
- IMDb, TMDB and TVDB appear as ordinary links.
- No analytics or tracking addresses were found in the server code.
- The server code makes no direct calls to AI services. AI reading of requests is BackTrackarr's job. See [BackTrackarr](BackTrackarr.md).

### Web protections

- The page may only load its own scripts, and pictures from itself and Plex.
- It cannot be put inside another site's frame.
- Requests from other websites that try to change things are refused.
- The cookie cannot be read by scripts.
- Server answers are marked not to be cached.

### Webhooks

- Outgoing: if you set a secret, each message is signed in the `X-Frontarr-Signature` header (HMAC, SHA-256). Saved addresses and secrets are never sent back to the page.
- Incoming: the address contains a secret code. Anyone who has it can only make Frontarr look for changes.

See [Webhooks](Webhooks.md).

### Backups and moving

| File | What is in it |
|---|---|
| Settings backup | Settings, Home rows, bedtimes, time zone and your own lists. No Plex sign-ins, addresses or connection keys. |
| Move to a new server | The owner's settings, *arr connections **including their keys**, webhooks **including addresses and secrets**, and the Plex addresses. No Plex sign-ins. |

See [Backup and restore](Backup-and-Restore.md).

### Don't put another sign-in in front

The sample reverse-proxy file says so: the phone, Mac and TV apps can't get through Authelia or a similar page. Frontarr has its own sign-in through Plex.

### Signing key for the Android app

If you build the Android app yourself, its signing key lives in the `~/.frontarr-signing` folder and must be backed up. See [Building from source](Building-from-Source.md).

## Limits

- Anyone who can read the data folder can read the stored Plex sign-ins.
- Signing out ends the sign-in on that device. The server keeps the person's Plex sign-in, so their copy of the library stays up to date for next time. To remove it for good, remove the person in Plex.
- The lock does not cover everything: see [The lock](The-Lock.md).

## Where it is in the code

| Part | File |
|---|---|
| Stored data | `store.go` |
| Requests to Plex | `plex.go` |
| Protections for web requests | `web.go` |
| *arr connections | `arr.go` |
| Webhooks | `hooks.go` |
| Backup and move | `backup.go`, `move.go` |
| Docker user | `privileges_linux.go`, `Dockerfile` |
| Device copies | `apps/apple/Frontarr/Kept.swift`, `Kept.kt` |
| Proxy sample | `deploy/swag` |

## See also

- [The lock](The-Lock.md)
- [Signing in and people](Signing-In-and-People.md)
- [Data folder and database](Data-Folder-and-Database.md)
- [Installing the server](Installing-the-Server.md)

---

[All help pages](README.md)
