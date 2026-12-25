# Casting and Remote

You can send a film or episode to a Chromecast, start something on another of your devices, or control one device from another.

## In plain words

- **Cast:** your phone or Mac tells a Chromecast what to play.
- **Play on another device:** something starts on your TV, computer or phone where Frontarr is open.
- **Remote:** see what your other devices are playing, and pause, jump or stop them.

## How to use it

| What | Web | Mac | Android |
|---|---|---|---|
| Chromecast | No | **Cast** | **Cast** |
| AirPlay | No Frontarr button | Offered by the Mac's video player | No |
| Play on another device | Yes | Yes | Yes |
| Remote page | Yes | Yes | Yes |

### Chromecast

1. Press **Cast**, at the top of the app or over a playing video.
2. Pick a Chromecast on the same Wi-Fi.
3. Films and episodes you start now play there. A bar in the app lets you pause, move, skip intro, change sound, subtitles, version, quality and volume.
4. Press **Stop casting** to end.

If you cast while something is playing, the Chromecast carries on from that moment. Casting is for films and episodes. It is not offered for live TV. The next episode, the **Still watching?** question, the sleep timer and bedtime work here too.

If the app loses the Chromecast, it may keep playing there.

### Play on another device

Open a title and choose **Play on another device**, then pick a device. The device must have Frontarr open, signed in as you.

### Remote

The **Remote** page lists your devices that have Frontarr open and what each plays. You can play, pause, move, jump back 10 seconds or forward 30, go to the next one, or stop. You only see and control devices signed in as you.

## Details

### How the Chromecast gets the video

A Chromecast cannot sign in. So the server makes an address with a **ticket** in it. The ticket:

- opens one title, for the person who asked, and nothing else;
- ends when that person signs out, when a new one is made for the same player, or after a day;
- is kept in memory only.

Anyone who had that address could play that one title until it ends. The Chromecast fetches from the server itself, so it must be able to reach it. MP4 files with H.264 video and AAC or MP3 sound are sent as they are. Everything else is converted, with subtitles drawn into the picture.

The Android app uses Google's Cast library. Google has none for the Mac, so the Mac app speaks to the Chromecast itself.

### How remote control works

Each sign-in (a browser, an app) counts as one device. A device that is open keeps asking the server whether it has been told to do something, so commands arrive at once. A device not heard from for 45 seconds is treated as closed. Nothing is stored on disk.

Server routes: `POST /api/cast/{key}`, `/cast/{ticket}/…`, `GET /api/remote`, `GET /api/remote/wait`, `POST /api/remote/{id}`.

## Limits

- The web app cannot cast to a Chromecast.
- Chromecasts with no screen (speakers) are not listed by the Mac app.
- The Remote page is not shown while an app is working from its own offline copy.

## Where it is in the code

`cast.go`, `cast_test.go`, `together.go` (remote control), `web/together.js`, `Cast.swift`, `Cast.kt`, `Together.swift`, `Together.kt`.

## See also

[Watch Together](Watch-Together.md), [Playing and resume](Playing-and-Resume.md), [Which way in](Which-Way-In.md), [Privacy and security](Privacy-and-Security.md)

---

[All help pages](README.md)
