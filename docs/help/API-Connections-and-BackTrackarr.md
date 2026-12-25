# API Connections and BackTrackarr

These addresses connect Frontarr to Sonarr, Radarr and the other download apps, and to BackTrackarr (recommendations, notices, requests, auto-delete and where watches go). They are for developers; the general rules are in [HTTP API](HTTP-API.md).

## Rules that apply to the whole page

- Bodies and answers are JSON. An error is `{"error": "..."}`.
- **Signed in:** no session gives 401. **Owner only:** anyone else gets 403. A locked sign-in gets 423.
- With the lock set to ask before settings, changes to `/api/arr/connect`, `/api/backtrackarr`, `/api/backtrackarr/autodelete`, `/api/backtrackarr/pair` and `/api/backtrackarr/self` get 423 with `"confirm": true` until the PIN or password is typed. See [The lock](The-Lock.md).
- A paired BackTrackarr has a key that opens three addresses, as the owner: `GET /api/me`, `GET /api/activity` and `POST /api/changed`.
- A failure of another app that would be a 502, 503 or 504 is sent as **424**.
- Libraries that BackTrackarr hides from a person are left out of their answers, and opening one of their titles gives 403.
- "BackTrackarr's errors" means: 409 BackTrackarr is not connected; 424 not answering, key refused, or an unexpected answer; 400, 403, 404, 409 or 429 when BackTrackarr says no.

## What BackTrackarr tells Frontarr

### `POST /api/changed`
Says that the owner's rating of a title changed in Plex. Frontarr asks Plex what it is now, then tells the open pages.
- **Who:** a paired BackTrackarr with its key, or the owner.
- **Query / body:** `key` (the title's Plex id), `what` (`rating`).
- **Answer:** `ok`.
- **Errors:** 400, 403.

## Download apps (all owner only)

An app's name is its kind (`sonarr`, `radarr`, `lidarr`, `readarr`, `whisparr`, `mylar`, `bazarr`, `prowlarr`); a second instance has a number, such as `radarr-2` (up to `-9`). Keys stay on the server and are never sent back by these addresses. See [Connections and download apps](Connections-and-Arr-Apps.md).

Naming an app that is not connected gives 404. An app that cannot be reached or refuses gives 424.

### `GET /api/arr`
Shows each app and how it is doing (asks the apps).
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** an array of `name`, `kind`, `title`, `connected`, `default`, `copy`, `next` (name another instance would get), `url`, `canAdd`, `error`, `health`, `queue` (`id`, `title`, `status`, `done`, `left`), `missing`, `facts`.
- **Errors:** 403. One app's failure appears in its `error`.

### `POST /api/arr/connect`
Connects, changes or disconnects one app.
- **Who:** owner only.
- **Query / body:** `name`; `url` (such as `http://192.168.1.20:8989`; empty disconnects); `key` (may be empty if the address is unchanged); `title` (name on screen, up to 40; left out keeps it). With BackTrackarr connected, the change is made there.
- **Answer:** `{"ok": true}`.
- **Errors:** 400 unknown app, bad address, missing key or name too long; 424 the app did not answer or refused the key; BackTrackarr's errors.

### `GET /api/arr/find`
Searches one app's catalog for something to add.
- **Who:** owner only.
- **Query / body:** `app`, `q`.
- **Answer:** `results` (up to 20: `ref`, `title`, `year`, `overview`, `have`), `profiles` and `folders` (each `id`, `name`).
- **Errors:** 400 the app cannot add, or no words.

### `POST /api/arr/add`
Adds a result to the app.
- **Who:** owner only.
- **Query / body:** `app`, `q` (the same search), `ref`, `profile` (quality id), `folder` (folder id), `search` (start looking at once).
- **Answer:** `{"ok": true}`.
- **Errors:** 400 nothing chosen, or no quality or folder; 404 no longer in the results.

### `GET /api/arr/apps`
The quick list of connected apps, without asking them.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `apps` (`name`, `kind`, `title`, `canAdd`, `queue`, `default`), `libraries` (`id`, `title`, `kind`, `app`), `shared` (BackTrackarr is connected).
- **Errors:** 403.

### `POST /api/arr/prefs`
Saves the order of the apps and which one new titles go to.
- **Who:** owner only.
- **Query / body:** `order` (names), `def` (kind to name), `lib` (library id to name; empty removes it).
- **Answer:** `{"ok": true}`.
- **Errors:** 400 unreadable body. Names that are not connected are ignored.

### `GET /api/arr/title/{key}`
Shows what the apps know about one title, including missing subtitles from Bazarr.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `type`, `title`, `show`, `kind`, `term`, `ref`, `apps` (`name`, `kind`, `title`, `default`, `have`, `id`, `monitored`, `profile`, `profiles`, `folders`, `facts`, `seasons` of `season`, `monitored`, `have`, `total`; `part` of `what`, `id`, `season`, `monitored`, `have`, `note`; `link`, `error`) and `subs` (`app`, `title`, `kind`, `id`, `series`, `missing`, `count`, `have`). Some fields are only there when they apply.
- **Errors:** 404 the title is not in the copy.

### `POST /api/arr/do`
Changes or starts something for a title an app already has.
- **Who:** owner only.
- **Query / body:** `app`, `id` (the app's own number), `do` (`monitor`, `profile`, `search`, `refresh`, `delete`), and as needed `season`, `episodes` (ids), `album`, `on` (for monitor), `profile`, `files` (also delete the files).
- **Answer:** `{"ok": true}`.
- **Errors:** 400 no title, no quality, or unknown action.

### `GET /api/arr/releases`
Searches the indexers by hand.
- **Who:** owner only.
- **Query / body:** `app`, plus `episode`, or `id` and `season` (Sonarr); `id` (Radarr, Whisparr); `album` or `id` (Lidarr).
- **Answer:** `releases` (up to 150: `guid`, `indexerId`, `title`, `indexer`, `size`, `bytes`, `age`, `quality`, `seeders`, `protocol`, `rejected`, `why`, `score`, `fullSeason`) and `total`. Ones the app would take come first.
- **Errors:** 400 nothing to search for.

### `POST /api/arr/grab`
Sends a chosen release to the download client.
- **Who:** owner only.
- **Query / body:** `app`, `guid`, `indexerId`.
- **Answer:** `{"ok": true}`.
- **Errors:** 400 no release chosen.

### `GET /api/arr/list/{what}`
One list across the apps. `what` is `queue`, `calendar`, `missing` or `history`.
- **Who:** owner only.
- **Query / body:** `app` (only that one), `page`, `id` (history of one title).
- **Answer:** `items`, `problems` (apps that failed), `apps` (`name`, `title`, `kind`), `total`, `page`. Every item has `app`, `appTitle`, `title`, `sub` and `id`, and `key` when the title is in Plex. The queue adds `status`, `done`, `left`, `size`, `client`, `why`, `problem`; the calendar `when`, `have`, `monitored`, `series`; missing `when`, `series`, `episode`, `album`; history `when`, `event`, `said`, `release`, `quality`, `failed`, `canFail`.
- **Errors:** 404 another `what`.

### `POST /api/arr/queue/remove`
Removes a download from an app's queue.
- **Who:** owner only.
- **Query / body:** `app`, `id`, `blocklist`, `keep` (leave it in the download client).
- **Answer:** `{"ok": true}`.
- **Errors:** 400 no download chosen.

### `POST /api/arr/subs`
Has Bazarr find and download the best subtitle.
- **Who:** owner only.
- **Query / body:** `app` (a Bazarr), `kind` (`movie`, `episode`, `series`), `id`, `series`, `lang` (not needed for a series), `hi`, `forced`.
- **Answer:** `{"ok": true}`.
- **Errors:** 400 no title or language.

### `GET /api/arr/subs/find`
Lists what the subtitle providers have, to choose by hand.
- **Who:** owner only.
- **Query / body:** `app`, `kind` (`movie` or `episode`), `id`.
- **Answer:** `found` (up to 100: `provider`, `subtitle`, `lang`, `hi`, `forced`, `score`, `release`, `format`, `uploader`).
- **Errors:** 400 not a film or an episode.

### `POST /api/arr/subs/get`
Downloads the chosen subtitle.
- **Who:** owner only.
- **Query / body:** as `/api/arr/subs`, plus `provider`, `subtitle`, `format`.
- **Answer:** `{"ok": true}`.
- **Errors:** 400 no subtitle chosen.

## Linking BackTrackarr

See [BackTrackarr](BackTrackarr.md).

### `GET /api/backtrackarr`
Says whether BackTrackarr is connected and working.
- **Who:** signed in (more for the owner).
- **Query / body:** none.
- **Answer:** `connected`; then `version` and `using` (`home` or `away`), or `problem`. The owner also gets `url`, `away`, `selfHome`, `selfAway`, `moved`, `goneSince`, `backup` (`line`, `warn`) and `back` (`line`, `warn`). The key is never sent.
- **Errors:** none of its own.

### `POST /api/backtrackarr`
Saves the address and API key by hand, or disconnects.
- **Who:** owner only.
- **Query / body:** `url` (empty disconnects), `key` (empty keeps the saved one), `away`.
- **Answer:** `{"ok": true, "version": "..."}` (no `version` when disconnecting).
- **Errors:** 400 bad address or no key; 403; BackTrackarr's errors.

### `GET /api/backtrackarr/find`
Looks for a BackTrackarr on the network (port 8787).
- **Who:** owner only.
- **Query / body:** `hint` (a host to try).
- **Answer:** `{"found": [addresses]}`.
- **Errors:** 403.

### `POST /api/backtrackarr/pair`
Starts pairing without copying keys.
- **Who:** owner only.
- **Query / body:** `url` (BackTrackarr's), `self` (this Frontarr's address), `invite`.
- **Answer:** `code` (six digits, shown in both apps) and `allow` (the page to open to allow it).
- **Errors:** 400 bad address; 403; 424 nothing answers there, too old, or refused.

### `GET /api/backtrackarr/pair`
Asks whether the pairing was allowed; keeps the key when it was.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `{"state": "..."}`: `none`, `waiting`, `paired`, or another word BackTrackarr sends. A pairing lasts 10 minutes.
- **Errors:** 403.

### `POST /api/backtrackarr/self`
Saves this server's own home and away addresses and tells BackTrackarr.
- **Who:** owner only.
- **Query / body:** `home`, `away`.
- **Answer:** `{"ok": true}`, with `problem` if BackTrackarr was not told.
- **Errors:** 400 bad address; 403.

### `POST /api/backtrackarr/refind`
The "Find again now" button, for when BackTrackarr has moved.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `{"message": "..."}`.
- **Errors:** 403; 409 not connected.

## For you, pages and auto-delete

### `GET /api/backtrackarr/recs`
BackTrackarr's "For you" list for the signed-in person.
- **Who:** signed in.
- **Query / body:** `kind` (`movie` or `show`).
- **Answer:** `user`, `items` (`id`, `kind`, `title`, `year`, `reason`, `imdb`, `tmdb`, `tvdb`, `in_plex`, `added_to`, `providers`, `overview`, `tmdb_rating`, `rt`, `on_watchlist`, `key`, `thumb`), `add_to`, `can_add` (owner).
- **Errors:** BackTrackarr's errors.

### `POST /api/backtrackarr/recs/{id}/add`
Has BackTrackarr add a recommended title to Sonarr or Radarr.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `ok`, `message`.
- **Errors:** 400 bad id; 403; 500 or 424 if BackTrackarr says it could not; BackTrackarr's errors.

### `GET /api/backtrackarr/page`
Fetches one of BackTrackarr's own pages about watching, to draw inside Frontarr.
- **Who:** owner only.
- **Query / body:** `path` (`/`, `/history`, `/calendar`, `/year`, `/show`, or under `/year/` or `/title/`); `data=1` with `/calendar` gets the calendar's data.
- **Answer:** BackTrackarr's JSON, passed through.
- **Errors:** 403; 404 a path not allowed; 409 not connected; 424 not answering or unreadable.

### `GET /api/backtrackarr/autodelete`
The auto-delete rules for a film or show.
- **Who:** owner only.
- **Query / body:** `key`.
- **Answer:** BackTrackarr's answer, passed through; `{"rules": []}` for other kinds of title.
- **Errors:** 400 no title; 403; 409; BackTrackarr's errors.

### `POST /api/backtrackarr/autodelete`
Saves a rule. BackTrackarr carries it out.
- **Who:** owner only.
- **Query / body:** `instance`, `arr_id`, `enabled`, `users`, `wait_minutes`, and optionally `whole_series`, `keep_last`.
- **Answer:** `{"ok": true}`.
- **Errors:** 400 not valid; 403; BackTrackarr's errors.

### `GET /api/backtrackarr/autodelete/waiting`
One title's files waiting to be deleted, and those kept.
- **Who:** owner only.
- **Query / body:** `instance`, `arr_id`.
- **Answer:** BackTrackarr's answer, passed through.
- **Errors:** 400 no title; 403; BackTrackarr's errors.

### `POST /api/backtrackarr/autodelete/keep`
Keeps one of those files, or lets it go after all.
- **Who:** owner only.
- **Query / body:** `instance`, `arr_id`, `key` (the file), `keep`.
- **Answer:** `{"ok": true}`.
- **Errors:** 400 no file; 403; BackTrackarr's errors.

## Notices and requests

Frontarr keeps none of this. BackTrackarr decides what each person sees and may do. A person is matched by their Plex name; the owner is BackTrackarr's owner. See [Notices, requests and notifications](Notices-Requests-and-Notifications.md).

### `GET /api/center`
Says whether Notices and Requests should show, and how many notices are new.
- **Who:** signed in.
- **Query / body:** none.
- **Answer:** `{"connected": false}`, or `{"connected": true, "linked": false}`, or `connected`, `linked`, `notices`, `requests`, `manage` (true or false each), `unread`.
- **Errors:** BackTrackarr's errors.

### `GET /api/notices`
The notice list.
- **Who:** signed in.
- **Query / body:** `show` (empty, `dismissed` or `all`), `seen=1` (marks them seen).
- **Answer:** BackTrackarr's answer, passed through.
- **Errors:** 400 other `show`; BackTrackarr's errors.

### `GET /api/notices/{id}`
One notice.
- **Who:** signed in.
- **Query / body:** none.
- **Answer:** passed through.
- **Errors:** 400 bad id; BackTrackarr's errors.

### `POST /api/notices/{id}`
Presses a button on a notice.
- **Who:** signed in.
- **Query / body:** `do`: `dismiss`, `undo`, `on`, `silent`, `mute`, `pause:1h`, `pause:8h`, `pause:1d`, `pause:1w`, `pause:forever`.
- **Answer:** passed through.
- **Errors:** 400 bad id or action; BackTrackarr's errors.

### `GET /api/requests`
The request list.
- **Who:** signed in.
- **Query / body:** `all=1`.
- **Answer:** passed through.
- **Errors:** BackTrackarr's errors.

### `POST /api/requests`
Asks for something.
- **Who:** signed in.
- **Query / body:** `kind` (`title`, `download`, `access`, `other`), `title`, `detail`, `perm`.
- **Answer:** passed through.
- **Errors:** 400 unknown kind, or neither `title` nor `perm`; BackTrackarr's errors.

### `POST /api/requests/{id}/{do}`
Approves, denies or cancels a request. `do` is `approve`, `deny` or `cancel`.
- **Who:** signed in; BackTrackarr decides who may.
- **Query / body:** `answer` (optional; the body may be empty).
- **Answer:** passed through.
- **Errors:** 400 bad id; 404 another `do`; BackTrackarr's errors.

## Where watches go

See [Watchlist and Explore](Watchlist-and-Explore.md).

### `GET /api/watches`
How BackTrackarr is passing plays on to other services.
- **Who:** signed in.
- **Query / body:** none.
- **Answer:** BackTrackarr's sync status, plus `direct` (Frontarr reports finished plays itself), `owner`, and for the owner `reported` (`recorded`, `known`, `failed`, `last_at`, `last`, `last_error`; counted since the server started).
- **Errors:** BackTrackarr's errors.

### `POST /api/watches`
Turns Frontarr's direct report of finished plays on or off.
- **Who:** owner only.
- **Query / body:** `direct`.
- **Answer:** `ok`, `direct`.
- **Errors:** 400 unreadable body; 403.

### `POST /api/watches/{name}/retry`
Has BackTrackarr try one service again.
- **Who:** owner only.
- **Query / body:** none. `name` is small letters, digits and `-`.
- **Answer:** passed through.
- **Errors:** 403; 404 bad name; BackTrackarr's errors.

## See also

[HTTP API](HTTP-API.md), [Owner tools API](API-Owner-Tools.md), [Extras API](API-Extras.md)

---

[All help pages](README.md)
