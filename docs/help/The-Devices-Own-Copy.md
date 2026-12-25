# The Devices Own Copy

The Mac and Android apps keep a copy of your library's details on the device. If the server cannot be reached, you can still look around.

## In plain words

The copy holds titles, posters you have seen, your lists and where you are in things. It does not hold the films themselves. When the server answers again, the app goes back to it by itself and catches up.

The web app has no such copy. It needs the server.

## How to use it

You do nothing. When the server does not answer, a line appears under the top bar:

- Mac: "Offline. This is what this Mac kept, as it was (date and time)."
- Android: "Offline. This is what the phone kept, as it was (time)." Earlier days show the date too.

If changes are waiting it adds "One change waits for the server." or the number of them. See [Changes made offline](Changes-Made-Offline.md).

### What you can do offline

| You can | You cannot |
|---|---|
| Browse Home, libraries, title pages and lists | Play anything you have not downloaded |
| Search by title (up to 100 results) | Use filters or the letter strip |
| Sort by added, year, release, rating, length, last watched, plays, your rating or random | Use pages that need the server |
| Play downloads | Sign out |

Other requests answer: "You're offline, so this can't be done now. Frontarr is tried again by itself."

The menu hides Watch together, Remote, Your year, Live TV, DVR, the owner's pages and BackTrackarr's pages. Photo libraries are left out.

## Details

- **What is kept:** titles (films, series, seasons, episodes, artists, albums, tracks) with title, year, show, numbers, length, date added, summary, studio, content rating, release date, rating, and your own progress, plays and rating. Also lists and the Home rows.
- **What is not kept:** cast, genres, directors, writers, file details, extras and photos.
- **No Plex sign-in** is in the copy.
- **Where:** a file called `kept.db`. On Android it is in the app's private storage, with system backup switched off. On the Mac it is in `~/Library/Application Support/Frontarr`.
- **When it is kept up:** after signing in loads, after [live updates](Live-Updates.md), and when the server returns. Only while signed in and not locked.
- **How:** the app asks `GET /api/changes` for what changed since last time. A new or restored database makes devices start over. The server compares after changes, and at least every two minutes.
- **Hidden libraries** (the ones BackTrackarr hides) are left out.
- **Posters:** they come from the app's picture store. It holds 1 GB and drops the least recently used first. The Mac lets you change the size under **Settings** → **Pictures**, or **Clear** it.
- **Android fetches ahead** the Home posters and the first 60 of each film, series, artist and album library, up to 600, and not on a metered network. The Mac keeps only what you have seen.

### Going onto the copy and back

The app uses the copy at start when the server does not answer, when a page fails to load, or when the regular check finds no server (see [Which way in](Which-Way-In.md)). The regular check also brings it back. It reloads and takes in what changed.

[The lock](The-Lock.md) still works offline, using the lock the device remembers.

### Whose copy it is

The copy belongs to one person on one server. It is wiped when another person or another server signs in, or when the server says you are signed out.

## Limits

- It is a copy of details, not of video. For films and episodes, see [Downloads and offline play](Downloads-and-Offline-Play.md).
- A title added since the last catch-up is not in it.

## Not yet checked on real devices

- Android was checked on an emulator against a stand-in server.
- The Mac version was compiled and checked by a test program, but not watched on screen.
- Not checked: the lock while on the copy, posters fetched ahead, a TV, a real phone, and a large real library.

## Where it is in the code

`sync.go`, `sync_test.go`, `Kept.swift`, `Kept.kt`, `KeptTest.kt`, `apps/mac/check-kept.sh` (run by the Mac build).

## See also

[Changes made offline](Changes-Made-Offline.md), [Which way in](Which-Way-In.md), [Downloads and offline play](Downloads-and-Offline-Play.md), [API events, changes and offline](API-Events-Changes-and-Offline.md)

---

[All help pages](README.md)
