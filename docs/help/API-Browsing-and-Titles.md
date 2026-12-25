# API Browsing and Titles

These addresses give what you see while looking around: Home, libraries, search and title pages. They also mark things watched, rate them and fetch pictures.

The common rules are on [HTTP API](HTTP-API.md). For anyone but the owner, hidden libraries are left out of every answer and opening one gets 403.

## The card

Many answers hold "cards", one per title:

`key`, `type`, `title`, `year`, `thumb`, `show`, `showKey`, `showThumb`, `season`, `episode`, `duration` (milliseconds), `offset` (where you stopped, milliseconds), `watched`, `left` (unwatched episodes), `plain` (true when Plex has it but Frontarr's copy does not yet). Empty `show`, `showKey`, `showThumb` and `plain` are left out.

A `key` is Plex's number for a title. A title on an added Plex server starts with `s`, a number and `_`.

## Home

### `GET /api/home`
The rows of your Home, each with its first 30 cards.
- **Who:** signed in
- **Query / body:** none
- **Answer:** `rows`, each with `title`, `link`, `cards`, `total`
- **Errors:** an error only if Continue watching or Up next cannot be read; other rows that fail are left out

### `GET /api/home/row`
More of one row, as you scroll it.
- **Who:** signed in
- **Query / body:** `title` (the row's name), `offset`
- **Answer:** `cards` (up to 60), `total`
- **Errors:** 404 (no row of that name)

### `POST /api/home/row`
Sets one row's size, filters and sorting. Sending only the title puts the row back as it was.
- **Who:** signed in
- **Query / body:** `title`, `size` (`s`, `m`, `l`, `xl`), `sort` (`added`, `title`, `year`, `released`, `audienceRating`, `lastWatched`, `runtime`), `desc`, `unwatched`, `genre`, `decade`, `library` (a library id)
- **Answer:** `prefs`, and `row` if the row exists
- **Errors:** 400 (no title, or a choice that is not valid)

### `GET /api/home/genres`
The genres a Home row can be filtered by.
- **Who:** signed in
- **Query / body:** none
- **Answer:** a list of names
- **Errors:** none of its own

## Libraries and search

### Whole lists: `whole=1` and `GET /api/whole/{view}`
How an app shows a list at its full length without fetching all of it. Ask `/api/items`, `/api/search`, `/api/photos`, `/api/list/{id}` or `/api/ask` with `whole=1`. The answer then has `view` (a name for the list as it is now), `total` (its full length) and the first 100 `cards`. Later parts come from `GET /api/whole/{view}`.
- **Who:** signed in, and only the person who asked for the list
- **Query / body:** `offset`, `limit` (100 when left out, 500 at most)
- **Answer:** `total`, `cards`. In a playlist, a card also has `nth` when the same title came earlier in it (how many times).
- **Errors:** 410 when the server no longer has that list, after 30 minutes unused, a restart, or a change to which libraries are hidden from the person. Ask the page again.

### `GET /api/items`
One page of a library, from Frontarr's own copy.
- **Who:** signed in
- **Query / body:** `section` (library id), `type` (`movie`, `show`, `episode`, `artist`, `album`, `track`), `sort`, `desc=1`, `then`, `thenDesc=1`, `unwatched=1`, `genre`, `rules` (a rule group as JSON, as in [API: Lists](API-Lists.md)), `letter`, `offset`, `marks=1`, `letters=1`, `whole=1`
- **Answer:** `total`, `cards` (up to 100); with `marks=1` also `marks` (`label`, `count`, `at`) for the jump strip; with `letters=1` also `letters` (letter to count)
- **Errors:** 400 (type not allowed, filters unreadable). A hidden library gets 403.

### `GET /api/search`
Searches titles. For films and shows it also searches actors and directors, by the start of the name.
- **Who:** signed in
- **Query / body:** `q`, `whole=1`
- **Answer:** `cards` (up to 100, or a whole list with `whole=1`; empty when `q` is empty)
- **Errors:** none of its own

### `GET /api/library/{id}`
What Plex says about one of its libraries, for managing it.
- **Who:** owner only (checked inside the handler)
- **Query / body:** `brief=1` leaves out the settings
- **Answer:** `id`, `title`, `type`, `kind`, `folders`, `busy`, `doing`, `progress`, `scanned`, `settings` (`id`, `label`, `summary`, `kind`, `value`, `options`)
- **Errors:** 403, 400 (a library on someone else's server), 404 (no longer on Plex), 424

The changing routes (`POST` and `DELETE`) are on [API: Owner tools](API-Owner-Tools.md).

### `GET /api/folders`
Browses a library by its folders on disk, as Plex shows them.
- **Who:** signed in
- **Query / body:** `section`, `key` (a folder key from an earlier answer; empty for the top)
- **Answer:** `folders` (`title`, `key`), `items` (cards, up to 5000)
- **Errors:** 404 (not your library), 400 (folder not allowed), 424

### `GET /api/photos`
Opens a photo library or album. With `flat=1` it gives every photo and video at once.
- **Who:** signed in
- **Query / body:** `section` (library) or `key` (album); `flat=1`; with `flat`: `year`, `month`, `kind` (`photo` or `video`); `whole=1`
- **Answer:** a list of `key`, `title`, `album` (is it an album), `thumb`, `taken`, `video`. With `whole=1` they are in `cards`, with `view`, `total` and `years` (the years to choose from).
- **Errors:** 400 (bad year, month or kind), 404, 424

## Title pages

### `GET /api/title/{key}`
Everything for one title's page.
- **Who:** signed in
- **Query / body:** none
- **Answer:** `card`, `myRating`, `inContinue`. When the full record is stored also: `badges`, `links`, `edition`, `originalTitle`, `scores`, `summary`, `tagline`, `studio`, `contentRating`, `released`, `rating`, `audienceRating`, `art`, `genres`, `directors`, `writers`, `cast` (up to 20; `tag` is the name, `role`), `files` (`resolution`, `video`, `audio`, `container`, `bitrate`, `title`, `streams`, `size`, `frameRate`, `width`, `height`; no file paths). For a show: `seasons`, `episodes`, `next` (what Play starts). For an artist: `albums`. For an album: `tracks`, `resume` (the part heard last).
- **Errors:** 404

### `GET /api/more/{key}`
Trailers and extras, and titles like this one.
- **Who:** signed in
- **Query / body:** none
- **Answer:** `extras` (`key`, `title`, `thumb`, `duration`), `similar` (up to 20 cards, chosen by shared genres and people)
- **Errors:** 404

## Ratings, watched, Continue and Up next

### `POST /api/rate/{key}`
Sets your own rating on Plex at once, and tells your other open devices and a paired BackTrackarr. If Plex cannot be reached, it is kept and sent later.
- **Who:** signed in
- **Query / body:** `rating` (0 to 10, or -1 to clear)
- **Answer:** `ok`
- **Errors:** 404, 400, 424

### `POST /api/watched/{key}`
Marks a title watched or unwatched. If Plex cannot be reached, it is kept and sent later.
- **Who:** signed in
- **Query / body:** `watched`
- **Answer:** `ok`; `later` true when it was kept for later
- **Errors:** 404, 424

### `DELETE /api/continue/{key}`
Takes a title off your Continue rows, on Plex too where possible. It comes back when played again.
- **Who:** signed in
- **Query / body:** none
- **Answer:** `ok`, `plex` (did Plex take it off too)
- **Errors:** 404

### `GET /api/upnext`
What is due next for you, worked out from your own watching.
- **Who:** signed in
- **Query / body:** none
- **Answer:** `cards` (up to 40)
- **Errors:** none of its own

### `DELETE /api/upnext/{key}`
"Not now": takes an entry off Up next until something newer happens. For an episode, the whole series.
- **Who:** signed in
- **Query / body:** none
- **Answer:** `done`
- **Errors:** 404

## Pictures

### `GET /img`
A picture, fetched from Plex, shrunk and kept on the server's disk.
- **Who:** signed in
- **Query / body:** `p` (the picture's Plex path, or `abs:<id>` for an Audiobookshelf cover), `k` (the size: `poster`, `still`, `art`, `photo`; `guide` for TV guide pictures; `choice` for pictures to pick from when editing, owner only)
- **Answer:** the picture, with `Cache-Control: private, max-age=31536000, immutable`
- **Errors:** 404, "No picture."

## Where it is in the code

- `web.go`, `homerows.go`, `continue.go`, `upnext.go`, `media.go`, `folders.go`, `shared.go`, `manage.go`, `images.go`, `hide.go`

## See also

- [HTTP API](HTTP-API.md)
- [Home screen](Home-Screen.md)
- [Libraries](Libraries.md)
- [Title pages](Title-Pages.md)

---

[All help pages](README.md)
