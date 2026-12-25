# API Events Changes and Offline

These addresses keep open apps up to date, give each device its own copy for when no server answers, and take back changes made while offline. The last group reports what each device has downloaded.

The common rules are on [HTTP API](HTTP-API.md).

## Live notices

### `GET /api/events`
A line that stays open. The server writes to it when something changes, and the app then asks for the new data itself.
- **Who:** signed in
- **Query / body:** none
- **Answer:** server-sent events (`text/event-stream`). It starts with `retry: 5000`. Each event is one `data:` line of JSON. A line starting with `:` is sent every 25 seconds so proxies keep the line open.

| `what` | Other fields | Meaning |
|---|---|---|
| `hello` | none | Sent first, on every connect. After a gap, ask again for what is on screen. |
| `state` | `keys` (may be missing) | Your watched state or place moved. An episode's season and show are named too. No `keys`: many moved. |
| `title` | `keys` | A title's details changed on Plex. |
| `library` | `section` | New titles in that library, or its scan ended. |
| `all` | none | The app was too slow and missed some. Ask again for everything shown. |

- **Errors:** 429 (12 lines for one person, or 300 in all)

The line closes within about 25 seconds after you sign out, switch person or lock. It does not count as using Frontarr for the lock.

## The device's own copy

### `GET /api/changes`
What changed for you since last time, for the copy an app keeps. It is only for reading.
- **Who:** signed in
- **Query / body:** `since` (the `marker` from last time), `limit` (things per answer: default 2000, at most 5000)
- **Answer:** only `marker` is always there.

| Field | What it holds |
|---|---|
| `marker` | give it back next time |
| `reset` | true: throw away what you have, everything follows |
| `more` | true: ask again at once with the new marker |
| `libraries` | your libraries, whole (`id`, `title`, `type`, `kind`) |
| `titles` | new or changed titles, with your progress (below) |
| `lists` | new or changed lists: `id`, `name`, `kind`, `source`, `note`, `group`, `smart`, `count`, `keys` |
| `home` | Home's rows, whole: `title`, `link`, `keys`, `total` |
| `gone` | `titles` (keys) and `lists` (ids) that are no longer there |

A title has: `key`, `section`, `type`, `title`, `sort`, `year`, `thumb`, `art`, `show`, `showKey`, `parent`, `season`, `episode`, `duration`, `added`, `summary`, `studio`, `contentRating`, `released`, `rating`, `leaves`, and yours: `offset`, `views`, `seen`, `last`, `myRating`. Empty fields are left out. Types are films, shows, seasons, episodes, artists, albums and tracks, not photos. Cast, genres and file details are not included.

`reset` happens with no marker, a marker this server does not know (for example after the database was restored or made anew), or one that is too old.

The answer is gzipped when the request accepts it. Hidden libraries are left out.

- **Errors:** none of its own

## Changes made offline

### `POST /api/later`
An app sends the changes it kept while no server answered. Each runs through the ordinary route, with the same checks.
- **Who:** signed in
- **Query / body:** `now` (the device's clock, milliseconds), `device` (its name), `changes` (at most 500), each with `id` (8 to 64 letters, digits, `-`), `at` (when made, milliseconds), `method`, `path` (without `/api/`), `body`
- **Answer:** `results`, each `id` and `outcome`
- **Errors:** 400 (more than 500)

Allowed changes, all `POST`:

| `path` | Limits |
|---|---|
| `progress` | only `stopped` or `paused`, not Live TV |
| `watched/{key}` | |
| `rate/{key}` | |
| `pref` | |
| `list/{id}/edit` | only `add`, `remove`, `rename`, `move` |

| `outcome` | Meaning |
|---|---|
| `done` | made now |
| `had` | this `id` was taken before |
| `older` | something newer was there, or the change is over 90 days old; left out and written in Activity |
| `refused` | not allowed, or the route answered with a 4xx other than 401, 423 and 429 |
| `again` | could not be done just now; send it again |

Changes run in the order they were made. A device clock more than 5 seconds off is corrected using `now`. Each `id` is remembered for 90 days.

Because a failure of Plex is answered as 424, a change that hits one is marked `refused`, not `again`. Progress, watched and ratings are usually kept by the server and sent to Plex later, which counts as `done`. A change to a list that lives on Plex can be lost this way.

## Downloads on devices

BackTrackarr keeps the record of who has downloaded what. These routes pass it along.

### `POST /api/offline/sync`
An app says what it has downloaded and hears what to delete.
- **Who:** signed in
- **Query / body:** `device` (`id`, `name`, `app`), `full` (is this the whole list), `items` (up to 5000: `key`, `title`, `size`, `converted`, `status`, `started`)
- **Answer:** `remove` (keys), `allowed`, `tracked`; `message` from BackTrackarr when it answered. With BackTrackarr away or not connected: nothing to remove, `allowed` true, `tracked` false.
- **Errors:** 400 (no device id, too many, or a bad key)

### `GET /api/offline`
Who has downloaded what. BackTrackarr decides whether you see everyone's or only your own.
- **Who:** signed in
- **Query / body:** `person`, `device`, `status`, `q`, `removed` (all passed to BackTrackarr)
- **Answer:** `connected` false if there is no BackTrackarr. Otherwise BackTrackarr's answer with `connected` true. The server does not fix the other fields.
- **Errors:** 403, 404, 424 from BackTrackarr

### `POST /api/offline/{do}`
`remove` deletes downloads, `keep` keeps them after all, `stop` stops someone downloading.
- **Who:** signed in; BackTrackarr decides who may
- **Query / body:** passed to BackTrackarr as it is
- **Answer:** BackTrackarr's answer
- **Errors:** 400 (another `do`), 409 (not connected), 403, 404, 424. `remove` may ask to confirm (423).

## Not yet checked on real devices

- The messages a real Plex sends for live notices, and whether marking watched or rating in another Plex app sends any.
- Whether a tunnel or proxy in front of Frontarr passes the event line without holding it back.

## Where it is in the code

- `live.go`, `sync.go`, `later.go`, `offline.go`

## See also

- [HTTP API](HTTP-API.md)
- [Live updates](Live-Updates.md)
- [The device's own copy](The-Devices-Own-Copy.md)
- [Changes made offline](Changes-Made-Offline.md)
- [Downloads and offline play](Downloads-and-Offline-Play.md)

---

[All help pages](README.md)
