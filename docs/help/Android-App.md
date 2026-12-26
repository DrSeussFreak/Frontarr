# Android App

One Android app serves phones, tablets, Google TV and Fire TV. It connects to a Frontarr server that is already running.

## In plain words

Unlike the Mac app, it has no server inside. You give it your server's address and sign in. There is no store listing: you download the app file (an APK) from the project's releases page, or build it, and install it yourself.

## How to use it

### Installing and updating

1. Download `Frontarr.apk` from the [latest release](https://github.com/DrSeussFreak/Frontarr/releases/latest). Or build it: in `apps/android`, run `./build.sh`. It needs the Android tools, Java and Gradle, and makes `build/Frontarr.apk`. (`./build.sh debug` makes a test build.)
2. Copy the file to the device and install it. You may need to allow installs from outside a store.

To update, download or build again and install over the old one. A downloaded app and one you built yourself are signed with different keys, so Android will not install one over the other: stay with one, or remove the app first (its downloads and settings on that device go with it). The first build makes a signing key in `~/.frontarr-signing`. **Back that folder up.** An update must be signed with the same key, or Android will not install it over the old app.

It needs Android 8 (API 26) or later.

### First run

Enter your server's address, for example `192.168.1.20:8788`. You can give a home and an away address. See [Which way in](Which-Way-In.md). Plain `http` is allowed at home.

### What it does

- **Stays current by itself.** Pages follow changes made elsewhere, catch up when you come back to the app, and can be refreshed by pulling down from the top or with **↻ Refresh** in the menu. That asks the server again for the page you are on; **⟳ Refresh Frontarr** in the menu goes deeper and has the server read Plex again (see [Managing libraries](Managing-Libraries.md#two-kinds-of-refresh)). See [Live updates](Live-Updates.md).
- **Downloads** for offline play, with a **Download quality** choice in **Settings**. See [Downloads and offline play](Downloads-and-Offline-Play.md).
- **Casting** to a Chromecast. The **Cast** button appears when one is near.
- **Picture in picture**, and sound that keeps playing in the background.
- **Lock** with PIN or password, plus fingerprint or face if the device has it.
- **Remotes, keyboards and game controllers:** A is OK, B is back, X plays or pauses, Y opens the menu, shoulder buttons skip, triggers go to previous or next. See [Keyboard shortcuts](Keyboard-Shortcuts.md).
- **Widget:** up to three titles to carry on with and the next planned recording. Tapping opens the app.
- **Long-press shortcuts** on the icon: Continue watching, Search, Live TV, Downloads.
- **Voice:** "Play … on Frontarr" and searches. A request waits until you are signed in and unlocked, and is dropped after two minutes. Google only connects the full Assistant features for apps in its Play Store; the shortcuts work everywhere.
- **Notifications:** about every 15 minutes, even when closed: new episodes, watchlist films, and recordings for the owner. **Show BackTrackarr's notices on this phone** is off until you turn it on.

### On a TV

The app adjusts for a remote and for screen edges. On Google TV it also adds to the TV's home screen: your unfinished and next episodes, and a Frontarr row. These are empty when locked or signed out, and change to the new person's at once when someone else takes over (from 0.2.69). Fire TV does not get those rows.

### Settings

Includes language, sleep timer, Discord status, notices, **✎ Edit menu**, Home rows, **Frontarr addresses**, Plex addresses (owner), servers, accounts, **What's new**, **Use another server** and sign out.

## Details

- Every 15 minutes (with a connection), and after a restart or update, the app reports its downloads and deletes ones the owner has removed.
- Downloads are kept in the app's private storage, and continue in the background.
- The app is excluded from Android's system backup.
- It keeps a [copy of the library](The-Devices-Own-Copy.md) and [changes made offline](Changes-Made-Offline.md).

### Permissions, in plain words

| Permission | Why |
|---|---|
| Internet, network state | Reach the server |
| Wi-Fi state and location | Only for the optional home Wi-Fi name; asked when used |
| Run in the background (media, data) | Sound and downloads |
| Notifications | Alerts and download progress |
| Biometric | Fingerprint or face unlock |
| Keep awake, start after restart | Finish work and keep checking |
| TV home rows | Google TV rows |

## Limits

- No store, so no automatic updates.
- No server inside.
- No server backup or time-zone setting; use the web or Mac app.

## Not yet checked on real devices

The offline copy, offline changes, the home and away switching, refreshing (by itself, on coming back, by pull-down), the auto-delete box and the What's new card were checked on an emulator, not on a real phone or TV.

## Where it is in the code

`apps/android/` (`Tv.kt`, `Widget.kt`, `Voice.kt`, `Checkin.kt`, `News.kt`, `Keys.kt`, `Cast.kt`, `build.gradle.kts`, the manifest and `build.sh`).

## See also

[Mac app](Mac-App.md), [App differences](App-Differences.md), [Building from source](Building-from-Source.md), [Casting and remote](Casting-and-Remote.md)

---

[All help pages](README.md)
