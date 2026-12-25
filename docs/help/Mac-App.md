# Mac App

The Mac app is a native app with the Frontarr server built in. It can use a server elsewhere, or run one itself.

## In plain words

Most people run the server in Docker on a computer that is always on, and point the Mac app at it. If you have no such computer, the app can run its own server. That one works only while the app is open.

There is no ready-made download. You build the app from the source code. There is no iPhone or iPad app.

## How to use it

### Installing

You need the Swift compiler and Go. In `apps/mac`, run `./build.sh`. It installs `Frontarr.app` into `/Applications/DSF Tools`. You can choose another place with `OUT=... ./build.sh`; the path must end in `Frontarr.app`. Avoid a folder that syncs to the cloud, because that can break the app's signature.

To update, build again. The app does not update itself. It needs macOS 15 or later and builds for both Apple and Intel Macs.

### First run

If this Mac already has a Frontarr database, the app uses it. Otherwise it asks for your server's **Home address** and **Away address** (see [Which way in](Which-Way-In.md)). Under **No server yet?** is **Use the server in this Mac app**.

If you use the built-in server:

- Closing the last window keeps the app running.
- Quitting asks "Quit Frontarr?" and warns that your phone, TV and browser use this Mac. Choose **Keep It Running** or **Quit**.
- **Settings** → **Connection** shows **Address for other devices**.
- The server stops when the app stops.

### Settings

Press Command and comma.

| Tab | What is there |
|---|---|
| General | Look, themes, poster size, language; playing (play the next one by itself, video quality, still watching, sleep timer); bedtime and time zone (owner); Discord status; **Open at login, quietly**; **What's new…**; Pictures; the menu |
| Home | What shows on Home |
| Connection | **Frontarr addresses**, Plex addresses (owner), Plex servers, **Bring my setup from this Mac…** (owner, when using another server) |
| Webhooks | Owner only |
| Account | Who is signed in, accounts, the lock, **Sign out**, **Frontarr servers**, keeping a copy, server backup (owner) |

If the app cannot connect, the page offers **Change addresses**.

**Open at login** starts the app with no window. It keeps checking, so downloads the owner removed are deleted. macOS may ask you to allow it in **System Settings** → **General** → **Login Items**.

### What it does

- **Lock:** PIN or password, with Touch ID or Face ID where the Mac supports it. See [The lock](The-Lock.md).
- **Downloads:** films and episodes, resumed after quitting. See [Downloads and offline play](Downloads-and-Offline-Play.md).
- **Casting:** to a Chromecast, or by AirPlay through the system video player, which also gives picture in picture. See [Casting and remote](Casting-and-Remote.md).
- **Media keys** control music.
- **Keyboard:** see [Keyboard shortcuts](Keyboard-Shortcuts.md). Command-R reloads.
- **Notifications:** every two minutes while the app is open, even with no window: a new episode of a show you watch, a watchlist film arriving, and for the owner, recordings finished or failed.

### Siri and Shortcuts

Actions: play a title, continue watching, open a title, search Frontarr, open a page, find with plain words (no AI), and pause or play. Examples to say: "Continue watching in Frontarr", "Search Frontarr", "Pause Frontarr". They work when you are signed in and unlocked. A request that cannot be done within two minutes is dropped.

## Details

- The built-in server listens on port 8788. It starts only when the app's address is this Mac and nothing is already answering there.
- The app is signed for your own Mac only (ad-hoc signing).
- The Shortcuts list needs a tool that comes with Xcode; without it the build warns you.
- The app asks for local network access, and for location only if you set a home Wi-Fi.
- It keeps a [copy of the library](The-Devices-Own-Copy.md) and [changes made offline](Changes-Made-Offline.md).

## Limits

- No Notices or Requests page. See [App differences](App-Differences.md).
- The built-in server is off when the app is closed.

## Not yet checked on real devices

The offline copy, offline changes, live redrawing, the home and away sign and the What's new card have been compiled, but not watched on screen.

## Where it is in the code

`apps/apple/`, `apps/mac/build.sh`, `main.go`.

## See also

[Installing the server](Installing-the-Server.md), [Android app](Android-App.md), [App differences](App-Differences.md), [Building from source](Building-from-Source.md)

---

[All help pages](README.md)
