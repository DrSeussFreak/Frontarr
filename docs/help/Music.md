# Music

Frontarr plays the music libraries on your Plex server. It keeps playing while you look at other pages, and on Android with the screen off.

## In plain words

- Pick an artist, an album or a song and press play.
- A bar at the bottom shows what is playing.
- If your device can play the file, you get the original. You can also ask for a smaller copy to save data.
- **Instant mix** makes a queue of songs that go with the one you chose.

## How to use it

A music library has the views Artists, Albums, Tracks and Folders, and **Shuffle**. An album or artist page has **Play** (or **Carry on**), **Shuffle** and **Instant mix**, with **Start over** and the rest under **More**, and the track list. Lists have **Play all** and **Shuffle**.

| What | Web | Mac | Android |
|---|---|---|---|
| Small bar | **Now playing** bar with all controls | Small player; open it for **Now playing** | Small player; tap it for the queue |
| Play next, Add to queue | Not there | Right-click menu | Card menu |
| See and change the queue | Not there | Drag to reorder, delete to remove | **Up** and **Remove**, tap to jump |
| Lyrics | **Lyrics** | **Lyrics** | **Lyrics** |
| Instant mix | Yes | Yes | Yes |
| Quality and loudness | **Music options** | In Now playing | In the player sheet |
| Between songs (fade or gap) | Yes | No setting | No setting |
| Sleep timer | **Sleep** | **Sleep** | **Sleep** |
| Speed | Audiobooks only | Audiobooks only | Offered in the player |

On the web, **Back** starts the song again if more than 5 seconds have played, otherwise it goes to the song before. There are also buttons for back 15 seconds and forward 30 seconds.

The Mac app answers the keyboard's media keys and Control Center. The Android app has a notification with controls, and you can ask your phone's assistant or car to play music or a book by name on Frontarr. Open Frontarr first.

### Instant mix

Plex's sound analysis picks songs that sound alike. If Plex has not analysed the music, the mix is songs by the same artist plus random songs from the library, and Frontarr says so. A mix has at most 60 songs. There is no Instant mix for audiobooks.

### Lyrics

Lyrics come from Plex. If they have timing, the current line is marked, and on the web you can click a line to jump there. If there are none: Plex finds lyrics with a Plex Pass, or reads a `.lrc` or `.txt` file kept next to the song.

### Quality and loudness

- **Quality:** Original, or 320, 256 (server only), 192, 128 or 96 kbps. On Android a change applies from the next song.
- **Loudness:** as recorded, or evened out song by song or album by album. This uses Plex's loudness analysis and can only turn loud songs down.
- **Between songs** (web): no gap and no fade, a fade of 2, 4 or 8 seconds, or leave the gap. A browser can still make a very short click between MP3 files.

## Details

- The original file is sent when it is MP3, AAC or FLAC (in MP3, MP4, M4A, M4B, FLAC or AAC files) and no lower quality is chosen. Otherwise Plex converts to MP3, at 320 kbps unless you chose less.
- Plex does not keep your place in music, so Frontarr does, for each person. Past 97 percent it counts as finished and starts over next time.
- The next song is prepared shortly before the end so it follows straight on.
- Home's **Continue listening** row is for audiobooks, not music.
- Bedtime applies to music too. See [Playing and resume](Playing-and-Resume.md).
- Server routes: `POST /api/listen/{key}` and `GET /api/mix/{key}`.

## Limits

The web player has no queue view and no "play next".

## Where it is in the code

`media.go`, `player.go`, `web/app.js`, `web/player.js`, and the player files in the Mac and Android apps (`Players.swift`, `Players.kt`).

## See also

[Audiobooks](Audiobooks.md), [Libraries](Libraries.md), [Playlists and collections](Playlists-and-Collections.md), [Smart playlists](Smart-Playlists.md), [Keyboard shortcuts](Keyboard-Shortcuts.md)

---

[All help pages](README.md)
