# Playing and Resume

Press play on a film or episode and it starts where you left it. This page covers the video player: how the video reaches you, what you can change while it plays, and what is remembered.

## In plain words

- Your device asks the server for the video. The server asks Plex for it and passes it on. Your device never sees the Plex sign-in.
- If your device can play the file as it is, it gets the file as it is. If not, Plex converts it while you watch.
- Frontarr tells Plex how far you got, so you carry on there later, also on another device.
- When an episode ends, the next one starts after a short countdown.

## How to use it

Start a title from its page (see [Title pages](Title-Pages.md)). The buttons differ a little between the apps.

| What | Web | Mac | Android |
|---|---|---|---|
| Skip back and forward | **−10 s**, **+30 s** | The Mac's own player controls | 10 s back, 30 s forward |
| Sound and subtitles | **Sound**, **Subtitles** | **Sound**, **Subtitles** | **Sound**, **Subtitles** |
| Quality and version | **Quality**, **Version** | **Playback** menu | **Quality**, **Version** |
| Speed | **Speed**, 0.5× to 3× | **Playback** menu, 0.5× to 2× | Not in the video player |
| Chapters | **Chapters** | **Chapters** | **Chapters** |
| Find a moment by picture | Pictures on the slider | **Find a moment** | Pictures while dragging |
| Picture size (fill or zoom) | **Picture size** | Not there | Not there |
| Small window | **Small window** | Picture in picture | Starts when you leave the app while playing |
| Sleep timer | **Sleep timer** | **Playback** menu | **Sleep** |
| Next episode | **Next** | **Next** | **Next** |

Also in the player: **Watch Together** ([Watch Together](Watch-Together.md)) and **Cast** ([Casting and remote](Casting-and-Remote.md)). Keys are on [Keyboard shortcuts](Keyboard-Shortcuts.md).

Pictures on the slider appear only if Plex has made preview pictures for that file.

### Skip intro and credits

While the title is inside a part Plex has marked as intro or credits, a button shows: **Skip intro**, **Skip credits**, or **Next episode** during the credits when there is one. You press it. Nothing is skipped by itself.

### The next episode

- From a playlist or collection, the next one is the next in that list.
- Otherwise, after an episode comes the next episode.
- A film on its own has no next.
- A box **Up next** counts down 8 seconds, with **Play now** and **Stop here**.
- After a few in a row with nobody touching anything, it asks **Still watching?** instead. You have 60 seconds to answer. Any click, key or touch starts the count again.

On the web, under Customize → Playing you can turn off **Play the next one by itself**, and set **Ask “Still watching?”** to never, or after 2, 3, 4 or 6 in a row (3 to start with).

### Quality

On the web the choices are **Best quality**, 1080p (8 Mbps), 720p (4 Mbps) and 480p (1.5 Mbps). The apps call the first one **Original**. **Video quality** under Customize → Playing sets your usual choice.

### Subtitles and sound

Your choice of sound track and subtitles is saved in Plex for you. The video then reloads at the same moment.

You can change how text subtitles look: size, colour, what is behind the words, and where they sit (web and Mac offer Bottom, A little higher and Top; Android has the lower places only). You can move subtitles earlier or later, up to 10 seconds, in steps of a quarter second.

- Web: **Options** → **Subtitles and sound**. Also **Even loudness** (quiet speech up, loud moments down), and sound can be moved later by up to 2 seconds.
- Android: **Subtitle timing**, **Sound timing** (up to half a second either way, kept on that device), and **Options**, with **Match the screen to the film** and **Dolby and DTS untouched to a receiver**.
- Mac: **Subtitle style and timing**.

Picture subtitles, and subtitles built into the file that your player cannot show, are burnt into the picture by Plex.

**Finding new subtitles** (web only): on a film or episode, open the window with the file details and use **Find subtitles**. Pick a language, **Search**, then **Add**. Plex searches online and adds the one you choose to that title.

### Sleep timer and bedtime

The sleep timer stops after 15, 30, 45, 60 or 90 minutes, or at the end of what is playing. The sound fades over 10 seconds (web and Mac).

**Bedtime** is set by the owner for children in the Plex Home, on the web (Customize → Bedtime) or in the Mac app's server settings. Between those times a child cannot start anything. A warning comes 5 minutes before, then the player stops. The times follow the server's time zone and may run past midnight. The owner never has a bedtime. Downloads are also refused during bedtime.

## Details

### Direct play or converting

- **Web browser:** the file is sent as it is only when it is MP4 with H.264 video and AAC or MP3 sound, one part, the first sound track, no subtitle on, and quality at Best.
- **Mac and Android:** the app tells the server which kinds of file, video and sound the device can play. A file that fits is sent as it is, at Original quality.
- **Otherwise** Plex converts it to a stream (HLS): H.264, or HEVC when the device can play it. By default up to 1080p at 20 Mbps; a device with HEVC at Original quality may get up to 4K.
- If direct play fails on Android at Original quality, the app tries again as 1080p.
- Version picks between several copies of a title in Plex.

### Keeping your place

- While playing, the web and Android report every 10 seconds, the Mac about as often. They also report on pause and on close.
- Plex decides when something counts as watched.
- If Plex cannot be reached and you stop or pause, the server keeps your place and sends it later. In that case only, the server marks it watched at 90 percent.
- **Mark as watched** and **Mark as unwatched** work the same way and wait if Plex is away. **Remove from Continue** takes a title off Home's Continue row.
- What the apps do with no server at all is on [Changes made offline](Changes-Made-Offline.md).

### When the way to the server changes

If you leave home, come back, or the server restarts while something plays, the Mac and Android apps open the same video again at the address that works now, from the same second. They only ever switch between your own server's two addresses. They keep trying for about two minutes before giving up. See [Which way in](Which-Way-In.md).

### Server routes

`POST /api/play/{key}`, `POST /api/tracks`, `POST /api/progress`, `POST /api/watched/{key}`, `GET /stream/…`, `GET` and `POST /api/subtitles/{key}`, `GET /api/text/{key}/{id}` (text subtitles, up to 4 MB). See [API: playing and progress](API-Playing-and-Progress.md).

## Limits

- A browser cannot match the screen's refresh rate or pass Dolby or DTS untouched.
- Some browsers cannot play Plex's converted video. Use Safari, or an up-to-date Chrome or Edge.

## Where it is in the code

`media.go`, `web.go` (play, progress, watched, subtitle search), `player.go`, `bedtime.go`, `web/app.js`, `web/player.js`, `Players.swift`, `PlayerMore.swift`, `PlayOn.swift`, `Players.kt`, `PlayerMore.kt`, `PlayOn.kt`.

## See also

[Title pages](Title-Pages.md), [Music](Music.md), [Downloads and offline play](Downloads-and-Offline-Play.md), [Casting and remote](Casting-and-Remote.md), [Watch Together](Watch-Together.md), [Keyboard shortcuts](Keyboard-Shortcuts.md), [App differences](App-Differences.md)

---

[All help pages](README.md)
