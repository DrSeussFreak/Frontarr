# API Extras

These addresses serve the extra features: Audiobookshelf books, Explore, remote control and watching together, casting, year in review, reports, notifications, bedtimes and plain-words search. They are for developers; the general rules are in [HTTP API](HTTP-API.md).

## Rules that apply to the whole page

- Bodies and answers are JSON unless said otherwise. An error is `{"error": "..."}`.
- **Signed in:** no session gives 401. A locked sign-in gets 423.
- A paired BackTrackarr may make GET requests with the key it was given, as the owner.
- A failure of another app that would be a 502, 503 or 504 is usually sent as **424**.
- Libraries that BackTrackarr hides from a person are left out of their answers.
- "BackTrackarr's errors" means: 409 not connected; 424 not answering or a bad answer; 400, 403, 404, 409 or 429 when BackTrackarr says no.

## Audiobookshelf

Frontarr reaches Audiobookshelf only through BackTrackarr. The owner's listening place is kept in Audiobookshelf; other people's places are kept in Frontarr. See [Audiobooks](Audiobooks.md).

A badly formed id gives 404.

### `GET /api/abs`
Says whether Audiobookshelf is there and lists its libraries.
- **Who:** signed in.
- **Query / body:** none.
- **Answer:** `connected`, `savesPlace`, `libraries` (`id`, `name`, `kind`), and `problem` if the list failed.
- **Errors:** none of its own.

### `GET /api/abs/continue`
What you are part-way through, newest first (at most 12).
- **Who:** signed in.
- **Query / body:** none.
- **Answer:** `items`, each a book card: `id`, `kind` (`book` or `podcast`), `title`, `subtitle`, `author`, `narrator`, `series`, `year`, `duration`, `episodes`, `episode`, `episodeTitle`, `at`, `progress`, `done`, `updated`, `plex` (the same book in Plex).
- **Errors:** none of its own.

### `GET /api/abs/library/{id}`
One page (60) of a library, or a search in it.
- **Who:** signed in.
- **Query / body:** `q` (search); `sort` (`title`, `author`, `added`, `year`, `length`); `page` (from 0); `show` (`started`, `finished`, `new`); `plex=1` (add books only in Plex, on the last page).
- **Answer:** `items` (book cards), `total`, `page`, `pages`; when searching also `series` (`id`, `name`, `count`, `cover`); `plexOnly` when asked for.
- **Errors:** 404 not there or not connected; BackTrackarr's errors.

### `GET /api/abs/library/{id}/series`
The series in a library, 60 to a page.
- **Who:** signed in.
- **Query / body:** `page`.
- **Answer:** `series` (`id`, `name`, `count`, `cover`), `total`, `page`, `pages`.
- **Errors:** 404; BackTrackarr's errors.

### `GET /api/abs/series/{lib}/{id}`
The books of one series, in order.
- **Who:** signed in.
- **Query / body:** none.
- **Answer:** `name`, `library`, `items`.
- **Errors:** 404; BackTrackarr's errors.

### `GET /api/abs/item/{id}`
One book or podcast's page.
- **Who:** signed in.
- **Query / body:** none.
- **Answer:** the book card fields, plus `library`, `description`, `publisher`, `genres`, `inSeries` (`id`, `name`, `sequence`), `chapters` (`start`, `end`, `title`), `tracks` (`ino`, `start`, `duration`), `parts` (episodes: `id`, `title`, `description`, `number`, `published`, `ino`, `duration`, `at`, `progress`, `done`), `bookmarks` (`title`, `time`), `savesPlace`, `bedtimeIn`.
- **Errors:** 404; BackTrackarr's errors.

### `GET /api/abs/cover/{id}`
A cover picture.
- **Who:** signed in.
- **Query / body:** `w` (width 40 to 1200; otherwise 400).
- **Answer:** the image, not JSON.
- **Errors:** 404; 409 not connected; 403 or 416 passed on; 424 other failures.

### `GET /api/abs/audio/{id}/{ino}`
The sound of one file. Byte ranges are passed through.
- **Who:** signed in.
- **Query / body:** none; `Range` headers are honored.
- **Answer:** the audio, not JSON.
- **Errors:** 403 past bedtime, or passed on; 404; 409; 416; 424.

### `POST /api/abs/place`
Saves the listening place.
- **Who:** signed in.
- **Query / body:** `item`, `episode`, `session` (from the last answer), `state` (`playing`, `paused`, `stopped`, `finished`, `unfinished`), `time` and `duration` in seconds, `listened` (seconds since last report, at most 120), `device`.
- **Answer:** `{"session": "..."}`.
- **Errors:** 400 unreadable or negative numbers; 404 bad id; BackTrackarr's errors.

## Explore

See [Watchlist and Explore](Watchlist-and-Explore.md).

### `GET /api/explore/sources`
Which services Explore can show.
- **Who:** signed in.
- **Query / body:** none.
- **Answer:** BackTrackarr's answer, passed through.
- **Errors:** BackTrackarr's errors.

### `GET /api/explore`
Titles from a service, marked with what is already in your libraries.
- **Who:** signed in.
- **Query / body:** `kind` (`movie` or `show`, required), `source`, `list`, `q`, `page`.
- **Answer:** `items` (`source`, `kind`, `title`, `year`, `imdb`, `tmdb`, `tvdb`, `poster`, `overview`, `score`, `votes`, `note`, `link`, `on_watchlist`, `lib_key`, `lib_thumb`) and `more`.
- **Errors:** 400 no `kind`; BackTrackarr's errors.

### `GET /api/explore/scores`
Every score BackTrackarr knows for a title.
- **Who:** signed in.
- **Query / body:** `key` (a title in your library), or `kind`, `imdb`, `tmdb`.
- **Answer:** passed through; `{"scores": []}` when the library title has nothing to look up.
- **Errors:** 404 bad `key`; BackTrackarr's errors.

### `POST /api/explore/request`
Asks for a title through BackTrackarr.
- **Who:** signed in; BackTrackarr decides who may.
- **Query / body:** `kind`, `title`, `year`, `imdb`, `tmdb`, `tvdb`.
- **Answer:** passed through.
- **Errors:** 400 no title or kind; BackTrackarr's errors.

### `POST /api/explore/watchlist`
Adds to or takes off BackTrackarr's watchlist, then copies the watchlist here again.
- **Who:** signed in.
- **Query / body:** as for request, plus `op` (`add` or `remove`).
- **Answer:** passed through.
- **Errors:** 400 no title or `op`; BackTrackarr's errors.

### `GET /api/explore/img`
Gives a poster from a service's picture server. Only a fixed list of picture servers is allowed. The server keeps each poster, so it comes at once the next time, and a poster nobody looked at for 60 days is removed. A picture server that does not answer within a few seconds is asked again, up to three times.
- **Who:** signed in (it checks the sign-in cookie itself).
- **Query / body:** `u` (the picture's address).
- **Answer:** the image.
- **Errors:** 401; 404 not an allowed address or not a picture; 502 the picture did not come (this one stays 502).

## Remote control

A device is one sign-in: a browser or an app. The list lives in memory. You can only control your own devices. See [Casting and remote](Casting-and-Remote.md).

### `GET /api/remote`
Your devices and what each is playing.
- **Who:** signed in.
- **Query / body:** `name` (this device's name; or header `X-Frontarr-Device`).
- **Answer:** `devices` (`id`, `name`, `me`, `listening`, `playing` with `key`, `title`, `state`, `pos`, `duration`, `at`, `live`) and `now`.
- **Errors:** none of its own.

### `GET /api/remote/wait`
A device asks what it has been told to do. The request is held for up to 25 seconds.
- **Who:** signed in, with the sign-in cookie.
- **Query / body:** `after` (the last number received, or `new` when just opened, which drops older commands); `name`.
- **Answer:** `device`, `cmds` (`n`, `do`, `key`, `pos`), `after`.
- **Errors:** 400 no sign-in cookie.

### `POST /api/remote/{id}`
Tells another of your devices what to do.
- **Who:** signed in.
- **Query / body:** `do` (`play`, `pause`, `stop`, `seek`, `jump`, `open`, `next`), `key` (for `open`), `pos` (milliseconds).
- **Answer:** `{"ok": true}`.
- **Errors:** 400 not a possible command; 403 hidden title; 404 not your device; 409 the device is not listening.

## Watch together

Rooms live in memory and are lost when the server restarts. See [Watch together](Watch-Together.md).

A room is answered as: `id`, `host`, `key`, `title`, `state`, `pos`, `at`, `now`, `duration`, `by`, `byMe`, `what`, `v` (version), `members` (`name`, `device`, `me`), `link`. Times are milliseconds.

The body for starting or changing a room is `key`, `state` (`playing` or `paused`), `pos`, `duration`, `what` (`paused`, `played`, `jumped`, `chose`).

### `POST /api/together`
Opens a room and puts you in it.
- **Who:** signed in, with the sign-in cookie.
- **Query / body:** the room body; `key` is required.
- **Answer:** the room, with `link`.
- **Errors:** 400 nothing chosen or no cookie; 403 hidden title; 404 unknown title; 409 too many rooms.

### `GET /api/together/{id}`
Joins or stays in a room. Held for up to 25 seconds until something changes.
- **Who:** signed in.
- **Query / body:** `v` (the version you have).
- **Answer:** the room (with `link` when it has changed).
- **Errors:** 400 no cookie; 403 hidden title; 404 room not open; 409 you left.

### `POST /api/together/{id}`
Pauses, plays, jumps or chooses for everyone.
- **Who:** signed in.
- **Query / body:** the room body.
- **Answer:** the room.
- **Errors:** 400 bad key or no cookie; 403; 404.

### `DELETE /api/together/{id}`
Leaves a room.
- **Who:** signed in.
- **Query / body:** none.
- **Answer:** `{"ok": true}`.
- **Errors:** none of its own.

## Sharing and Discord status

### `GET /api/share/{key}`
Makes a link to a title.
- **Who:** signed in.
- **Query / body:** `t` (seconds into it).
- **Answer:** `url`, `title`, and `note` when the link only works on the server's own computer.
- **Errors:** 403 hidden title; 404 unknown title.

### `GET /api/status`
How Discord status is set for you.
- **Who:** signed in.
- **Query / body:** none.
- **Answer:** `paired`, `channel`, `channelName`, `on`, `owner`, `problem`.
- **Errors:** none of its own.

### `POST /api/status`
Turns your status on or off; the owner also chooses the channel.
- **Who:** signed in; choosing the channel is owner only (checked inside).
- **Query / body:** `on`; `channel` and `channelName` (owner).
- **Answer:** as `GET /api/status`.
- **Errors:** 400 unreadable body; 403 not the owner; 409 BackTrackarr not connected.

## Chromecast

### `POST /api/cast/{key}`
Starts a title for a Chromecast, which cannot sign in, so it gets an address holding a ticket.
- **Who:** signed in, with the sign-in cookie.
- **Query / body:** `quality`, `offset`, `version`, `session`, `from`, with the same meaning as in [Playing and progress](API-Playing-and-Progress.md).
- **Answer:** the play answer, with `url` changed to `/cast/...`, plus `picture` (when there is one) and `mime`.
- **Errors:** as for playing: 400 bad session, 403 past bedtime, 404 unknown title, 424 Plex failed.

### `GET /cast/{ticket}/`
What the Chromecast itself fetches: the video and its picture. `HEAD` works too.
- **Who:** anyone holding the ticket. No cookie. A ticket opens one title only, lasts a day, ends at sign-out, and is replaced by the next one for the same player.
- **Query / body:** the address given by `POST /api/cast/{key}`.
- **Answer:** video, stream pieces or picture, with open cross-origin headers.
- **Errors:** 404 bad or ended ticket or an address outside it; 502 the stream failed.

### `OPTIONS /cast/{ticket}/`
The browser-style pre-check from the Chromecast's player.
- **Who:** anyone.
- **Query / body:** none.
- **Answer:** 204 with cross-origin headers.
- **Errors:** none.

## Year, reports, notifications

### `GET /api/year`
A year in review from the play history.
- **Who:** signed in. Everyone gets their own; the owner may pick another person.
- **Query / body:** `year` (default this year), `who` (a person's id, owner only; otherwise ignored).
- **Answer:** `year`, `who`, `name`, `people` (owner), `years`, `plays`, `movies`, `episodes`, `tracks`, `hours`, `untimed`, `days`, `busiest`, `busiestPlays`, `months`, `weekdays`, `topMovies`, `topShows`, `topArtists` (`key`, `title`, `plays`), `complete`.
- **Errors:** 500 if the database fails.

See [Year in review](Year-in-Review.md).

### `GET /api/reports`
Reports worked out by BackTrackarr for the signed-in person.
- **Who:** signed in; BackTrackarr decides what each person sees.
- **Query / body:** `from`, `to` (as `2000-01-31`), `who`.
- **Answer:** BackTrackarr's report, passed through.
- **Errors:** 404 BackTrackarr is too old; BackTrackarr's errors.

See [History, activity and reports](History-Activity-and-Reports.md).

### `GET /api/notifications`
What is new since a given number. The owner gets everything; others get new episodes of shows they have watched and watchlist films that have arrived.
- **Who:** signed in.
- **Query / body:** `since`. With none, only the newest number is returned.
- **Answer:** `last` and `items` (`id`, `event`, `title`, `text`, `at`, `key`, `type`).
- **Errors:** none of its own.

### `GET /api/notifications/quiet`
Whether Frontarr leaves notifying to BackTrackarr.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `on` (the setting), `paired`, `now` (Frontarr is quiet for you now).
- **Errors:** none of its own.

### `POST /api/notifications/quiet`
Switches that on or off.
- **Who:** owner only.
- **Query / body:** `on`.
- **Answer:** as above.
- **Errors:** 400 no `on`.

See [Notices, requests and notifications](Notices-Requests-and-Notifications.md).

## Bedtimes

### `GET /api/bedtime`
Reads bedtimes.
- **Who:** signed in; the answer differs for the owner.
- **Query / body:** none.
- **Answer:** owner: `bedtimes` (person id to `from`, `to`) and `zone`. Others: `mine` (`from`, `to`, `in` seconds) or null.
- **Errors:** none of its own.

### `POST /api/bedtime`
Sets or removes one person's bedtime.
- **Who:** owner only (checked inside the handler). The lock may ask for the PIN.
- **Query / body:** `id`, `from`, `to` (such as `20:00`); both empty removes it.
- **Answer:** `{"bedtimes": ...}`.
- **Errors:** 400 bad times, or the person is not a managed member of the Plex Home; 403.

See [Playing and resume](Playing-and-Resume.md).

## Plain-words search

### `GET /api/ask`
Turns a sentence into a search of your own film and show libraries (up to 60 results, or all of them with `whole=1`). Without `ai`, it costs nothing and uses no AI service.
- **Who:** signed in.
- **Query / body:** `q`; `whole=1` (then `cards`, `view` and `total` come instead of `results`); `ai=1` to have an AI read the words through BackTrackarr (Gemini first, then OpenAI); `claude=1` is a yes to using Claude for this one question, and counts only from the owner.
- **Answer:** `can_ai`, `ai` (which service read it), `needs_claude` (the owner must say yes to Claude), `ai_problem`, `understood`, `unknown`, `results` (title cards).
- **Errors:** 400 no words. AI failures are put in `ai_problem`, and the answer then comes from the no-AI reading.

See [Search](Search.md).

## See also

[HTTP API](HTTP-API.md), [Connections and BackTrackarr API](API-Connections-and-BackTrackarr.md), [Owner tools API](API-Owner-Tools.md)

---

[All help pages](README.md)
