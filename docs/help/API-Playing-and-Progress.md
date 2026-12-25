# API Playing and Progress

These addresses start a video or a song and tell Plex where you are in it. The video and sound then come through Frontarr, so the player never sees your Plex sign-in.

The common rules are on [HTTP API](HTTP-API.md). A `session` below is a name the player makes up for one playback: 16 to 64 characters of `a` to `f`, digits and `-`.

## Starting

### `POST /api/play/{key}`
Gets a film or episode ready and says how to play it: as the file is, or converted by Plex.
- **Who:** signed in
- **Query / body:**
  - `session`
  - `quality`: empty for original size, or `1080`, `720`, `480`
  - `offset`: where to start, in seconds
  - `version`: which file, when there are several (from 0)
  - `containers`, `video`, `audio`: what an app's own player can open; left empty by a browser
  - `subtitles`: the player can show the file's own subtitles
  - `text`: the player draws subtitles from their text
  - `from`: the list it is played from, for what comes next
  - `home`, `smaller`, `remux`: only matter for downloads
- **Answer:** `url`, `direct`, `title`, `show`, `season`, `episode`, `type`, `thumb`, `duration`, `offset`, `part`, `size`, `frameRate`, `audioCodec`, `channels`, `version`, `versions` (`id`, `title`), `chapters` (`title`, `start`), `markers` (`type`, `startTimeOffset`, `endTimeOffset`), `audio` and `subtitles` (`id`, `title`, `selected`). Sometimes: `text` (`id`, `codec`), `previews` (address for scrubbing pictures), `next` (a card), `bedtimeIn` (seconds)
- **Errors:** 404, 400 (bad session, no file, that version is gone), 403 (past bedtime), 424

### `POST /api/download/{key}`
The same, for keeping a copy on the device to watch with no network.
- **Who:** signed in, and allowed to download (BackTrackarr can turn that off for a person; the owner always may)
- **Query / body:** as `play`. `offset` is ignored. `quality` `original` asks for the file as it is; anything else asks for a phone-sized copy, though the original is still used when the device plays it and it is not too big for the way it travels. `home` says the download is over the home network, `smaller` forces a smaller copy, `remux` says the app can join MP4 pieces into one file.
- **Answer:** as `play`, plus `remux` or `converted` when they apply; for a converted single file `size` is an estimate
- **Errors:** as `play`, and 403, "Downloads are turned off for you."

### `POST /api/listen/{key}`
Gets one song or audiobook part ready.
- **Who:** signed in
- **Query / body:** `session`, `quality` (empty for the original, or `320`, `256`, `192`, `128`, `96` kbps)
- **Answer:** `url`, `title`, `album`, `albumKey`, `artist`, `thumb`, `duration`, `offset`, `audiobook`, `codec`, `bitrate`, `converted`; sometimes `loudness` (`gain`, `albumGain`, `peak`, `loudness`), `lyrics` (`id`, `codec`, `synced`), `bedtimeIn`
- **Errors:** 404, 400 (bad session, no sound file), 403 (bedtime), 424

### `GET /api/mix/{key}`
Instant mix: up to 60 songs like a song, album or artist.
- **Who:** signed in
- **Query / body:** none
- **Answer:** `title`, `sonic` (true when Plex's sound analysis chose them), `tracks` (cards)
- **Errors:** 404, 400 (audiobooks, no songs, or not music), 424

## Tracks, subtitles and lyrics

### `POST /api/tracks`
Picks the sound and subtitles for a file. Plex remembers it for you.
- **Who:** signed in
- **Query / body:** `key` (the title), `part` (from `play`), `audio` (stream id), `subtitles` (stream id). Leave out what should not change.
- **Answer:** `ok`
- **Errors:** 404, 424

### `GET /api/text/{key}/{id}`
The text of one subtitle or lyrics file of a title.
- **Who:** signed in
- **Query / body:** none (`id` is the stream id)
- **Answer:** `codec`, `text`
- **Errors:** 404, 424

### `GET /api/subtitles/{key}`
Asks Plex to search online for subtitles.
- **Who:** signed in
- **Query / body:** `lang` (two letters)
- **Answer:** a list of `key`, `title`, `file`, `provider`, `score`
- **Errors:** 400, "Choose a language.", 424

### `POST /api/subtitles/{key}`
Has Plex add one of the subtitles found.
- **Who:** signed in
- **Query / body:** `key` (from the search, starts with `/library/streams/`)
- **Answer:** `ok`
- **Errors:** 400, "Choose a subtitle.", 424

## Progress

### `POST /api/progress`
The player's report of where it is. Frontarr passes it to Plex.
- **Who:** signed in
- **Query / body:** `session`, `state` (`playing`, `paused`, `stopped`, `ended`), `key` (the title) or `live` (the Live TV session path), `time` and `duration` in milliseconds
- **Answer:** `ok`
- **Errors:** 400, "That progress report isn't valid.", 404, 424

What happens:

- `ended` is for a download that finished or was left. Plex stops making the copy; nothing about watching changes.
- `stopped` also stops Plex converting. `paused` keeps the conversion alive.
- If Plex cannot be reached when you pause or stop, your place is kept and sent later. From 90% on, it counts as watched.
- Your other open devices are told when your place changes.

## The stream

### `GET /stream/` and `HEAD /stream/`
Passes video and sound from Plex to the player. The addresses come from `play`, `listen` and Live TV; a player does not build them itself.
- **Who:** signed in
- **Query / body:** the path must be under `/stream/video/:/transcode/universal/`, `/stream/music/:/transcode/universal/` or `/stream/library/parts/` (with `s1_`-style server mark after `/stream/` for an added server). The query goes on to Plex, except any Plex token. `save=<name>` makes the answer download as a file of that name.
- **Answer:** Plex's answer, with its status. `Range` and `If-Range` are passed on. Sent with `Cache-Control: private, no-store`.
- **Errors:** 404 (any other path), 403 (past bedtime; this also stops what is already playing), 424, "Couldn't reach Plex."

## Where it is in the code

- `web.go` (`play`, `tracks`, `progress`, `stream`, subtitles), `media.go` (`listen`, `startHLS`), `player.go`, `offline.go`, `bedtime.go`

## See also

- [HTTP API](HTTP-API.md)
- [Playing and resume](Playing-and-Resume.md)
- [Downloads and offline play](Downloads-and-Offline-Play.md)

---

[All help pages](README.md)
