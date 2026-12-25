# Downloads and Offline Play

You can save films and episodes to your device and watch them with no connection. How well this works depends on which app you use.

## In plain words

| | Web browser | Mac app | Android app |
|---|---|---|---|
| Where the file goes | Your browser's Downloads folder | Inside Frontarr | Inside Frontarr (other apps cannot read it) |
| Watch it with no connection | In any video player | In Frontarr | In Frontarr |
| Your place is sent back to Plex | No | Yes, when you reconnect | Yes, when you reconnect |
| A whole season at once | No | No | **Download season** button |

Only films and episodes can be downloaded here.

## How to use it

Open a film or an episode and press **Download**. The **Downloads** page lists what you have, with progress, speed and time left in the apps.

### Download quality

The choice is in **Settings**, under **Downloads and offline copy**. The Downloads page shows what is chosen.

| App | Choices |
|---|---|
| Web | **Original, biggest and best (fastest)** (usual), or **Smaller copy, about 1 GB an hour** |
| Mac | **Automatic (recommended)**, **Original, biggest and best**, **Smaller, about 1 GB an hour** |
| Android | **Automatic (recommended)**, **Original, biggest and best**, **Smaller, about 0.7 GB an hour** |

**Automatic** copies the original file when that is quickest: always at home, and from away unless the file is very big. Copying is much faster than converting. A smaller copy is slow, because Plex has to convert it, often not much faster than it would play.

### Background downloads

- **Mac:** two download at a time. They go on with the window closed, and the Mac does not sleep from being idle meanwhile. If you quit, they carry on where they stopped when you open Frontarr again.
- **Android:** two at a time, with a notification that shows progress and has **Cancel** (this cancels all unfinished ones). If you close the app, Android allows about six hours of this a day. After that it says **Downloads are paused**; open Frontarr to carry on.
- A broken connection is waited out and picked up again. A smaller copy made as one file (Android) starts over instead.

### Watching with no connection

If the server cannot be reached, the Mac and Android apps show your downloads, with **Play** or **Resume**. The next downloaded episode can follow. Where you stopped is kept on the device and marked "not sent to Plex yet" until it is sent. It is only sent as the person who watched it. See [Changes made offline](Changes-Made-Offline.md).

If your account has [the lock](The-Lock.md) on, you still have to unlock (with what the device remembers) before downloads open.

### Removing

Press **Delete**, **Remove** or **Cancel**. The title stays in Plex.

## Who has downloaded what

This needs [BackTrackarr](BackTrackarr.md). Without it, downloads still work but nothing is tracked.

- Each app tells the server what it has downloaded. Frontarr keeps none of this itself. It passes it to BackTrackarr.
- On the Downloads page, the second tab is **Everyone's, on every device** for the owner, or **On all my devices**. You can search and filter by person, device and status.
- You can remove one download, everything on a device, or everything of a person. The device deletes the files the next time it checks in. **Keep it after all** cancels that.
- Those allowed in BackTrackarr can **Stop them downloading**. The owner can always download. If BackTrackarr is not answering, downloads carry on.
- The Mac and Android apps check in when opened, after changes, and about every 15 minutes, even when closed (on the Mac, while Frontarr is running; it can be set to **Open at login, quietly**).
- A browser cannot delete the saved file for you. It asks you to delete it yourself, the next time you open Frontarr there.
- Titles in hidden libraries are not listed.

## Details

- The server keeps the original when the device can play it. If the device can play the picture and sound but not the kind of file (for example MKV on a Mac), Plex repackages it without converting.
- A converted smaller copy is 720p. Its size is only an estimate.
- Downloads use the home address whenever it answers.
- Bedtime applies to starting a download.
- Server routes: `POST /api/download/{key}`, `POST /api/offline/sync`, `GET /api/offline`, `POST /api/offline/{remove|keep|stop}`.

## Limits

- No downloads of music or audiobooks were found in the apps.
- The web app has no offline player of its own.
- Downloads are not encrypted in a special way and do not expire.

## Not yet checked on real devices

- Background downloads on Android were not checked on a real phone when they were added.
- Sending your place back after watching a download offline has not been watched happening on screen in the newest build.

## Where it is in the code

`offline.go`, `offline_test.go`, `web.go` and `media.go` (choosing original, repackaged or smaller), `web/app.js`, `Downloads.swift`, `Tracked.swift`, `Downloads.kt`, `Tracked.kt`.

## See also

[Changes made offline](Changes-Made-Offline.md), [The device's own copy](The-Devices-Own-Copy.md), [The lock](The-Lock.md), [Playing and resume](Playing-and-Resume.md), [BackTrackarr](BackTrackarr.md)

---

[All help pages](README.md)
