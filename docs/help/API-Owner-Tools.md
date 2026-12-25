# API Owner Tools

These addresses are behind the owner's tools: managing Plex libraries, editing titles, backups, moving, activity, the checkup, webhooks and server settings. They are for developers; the general rules (sign-in cookie, lock, error shape) are in [HTTP API](HTTP-API.md).

## Rules that apply to the whole page

- Bodies and answers are JSON unless said otherwise. An error is `{"error": "..."}`.
- **Who** "signed in" means no session gives 401. "Owner only" means anyone else gets 403.
- A locked sign-in gets 423. With the lock's "ask before settings, deleting and managing libraries" choice on, some requests here get 423 with `"confirm": true` until the PIN or password is typed again. These are: everything under `/api/backup`, `/api/move` and `/api/hooks` (reading too), and every change (not GET) under `/api/library`, `/api/libraries`, `/api/meta`, `/api/addresses` and `/api/timezone`. See [The lock](The-Lock.md).
- A paired BackTrackarr may make GET requests with the key it was given (`Authorization: Bearer ...`), as the owner.
- A failure of Plex or another app that would be a 502, 503 or 504 is sent as **424**.
- A title or library Plex does not have gives 404.

## Libraries

"Own library" below means a library on the owner's own Plex server (a short number). A library on somebody else's server gives 400.

### `POST /api/library/{id}`
Tells Plex to do something with one library. (`GET` of the same address is in [Browsing and titles](API-Browsing-and-Titles.md).)
- **Who:** owner only (checked inside the handler).
- **Query / body:** `do` is one of `scan`, `refresh` (download details again), `stop`, `analyze`, `trash` (empty the trash), `rename`, `folders`, `set`. `value` is the new name or setting value. `id` is the setting's name for `set`. `folders` is the list of whole folder paths for `folders`.
- **Answer:** `{"ok": true}`. After `scan`, `refresh`, `analyze`, `trash`, `rename` and `folders`, the server waits for Plex to finish and then copies what changed.
- **Errors:** 400 unreadable body, unknown `do`, empty or too long name, bad folder, unknown setting or value; 403 not the owner; 404 library gone.

### `DELETE /api/library/{id}`
Removes a library from Plex and from Frontarr's copy.
- **Who:** owner only (checked inside the handler).
- **Query / body:** `confirm` must be the library's name, typed exactly (spaces at the ends are ignored).
- **Answer:** `{"ok": true}`.
- **Errors:** 400 unreadable body or wrong name; 403; 404.

### `GET /api/libraries`
Lists the Plex libraries and what Plex is doing with them.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** an array of `id`, `title`, `type`, `kind` (`movie`, `show`, `artist`, `photo`, `video`), `folders`, `busy`, `doing`, `progress`, `scanned` (time), `settings` (empty here).
- **Errors:** 403; 424 if Plex fails.

### `POST /api/libraries`
Makes a new library on Plex.
- **Who:** owner only.
- **Query / body:** `name`; `kind` (`movie`, `show`, `artist`, `photo`, `video`); `language` (such as `en` or `en-US`; not used for `photo` and `video`); `folders` (1 to 50 whole paths on the Plex computer).
- **Answer:** `{"ok": true}`.
- **Errors:** 400 missing name, unknown kind, bad language or folder; 403; 424.

### `POST /api/libraries/scan`
Has Plex look for new files.
- **Who:** owner only.
- **Query / body:** `ids` (library numbers; none means all); `full` (also download posters and details again). An empty body is allowed and means all.
- **Answer:** `{"started": n}`, the number of libraries named; `0` when all were asked for.
- **Errors:** 400 unreadable body or an id that is not a number; 403; 424.

### `GET /api/libraries/browse`
Shows folders on the Plex computer, for choosing a library's folders.
- **Who:** owner only.
- **Query / body:** `path` (empty for the starting places).
- **Answer:** `path`, `up` (the folder above), `folders` (each with a path and a title, sorted by title; see `browseFolders` in `browse.go`).
- **Errors:** 400 a path that is too long or has line breaks; 403; 424.

### `POST /api/refresh/{key}`
Has Plex fetch one title's details again, then copies it here when Plex has them.
- **Who:** owner only.
- **Query / body:** none. `key` must be a title on the owner's own server.
- **Answer:** `{"ok": true}` at once; the copy happens afterwards.
- **Errors:** 400 a title from another server; 403; 424.

## Copying from Plex

### `GET /api/copy`
Says how the copy from Plex is going and how much there is for you.
- **Who:** signed in (not owner only).
- **Query / body:** none.
- **Answer:** `status` (`running`, `who`, `step`, `done`, `total`, `error`, `finished`); `counts` (`movies`, `shows`, `episodes`, `artists`, `tracks`, `photos`, `ratings`, `playlists`, `smart`, `smartLive`, `collections`, `watchlist`, `full`, and `plays` for the owner); `prefs`; `copiedAt`; `lastCopy` (`at`, `problems`).
- **Errors:** 500 if the database fails.

### `POST /api/copy`
Starts a copy from Plex now.
- **Who:** signed in (not owner only).
- **Query / body:** `full=1` asks for a full copy; it only counts from the owner.
- **Answer:** `{"ok": true}`.
- **Errors:** 409 a copy is already running.

See [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md).

## Plex addresses and time zone

### `GET /api/addresses`
Shows the home and away addresses the server uses to reach Plex.
- **Who:** owner only (checked inside the handler).
- **Query / body:** none.
- **Answer:** `home`, `away`, `mode` (`auto`, `home`, `away`), `using` (`home` or `away`), `works` (true or false), `name` (the Plex server), and `before` (`home`, `away`, `mode`) when there is an earlier setting to put back.
- **Errors:** 403.

### `POST /api/addresses`
Saves the Plex addresses and switches to the one that works.
- **Who:** owner only (checked inside the handler).
- **Query / body:** `home` (such as `http://192.168.1.20:32400`), `away` (must be https, such as `https://plex.example.com`), `mode` (`home`, `away`, anything else means `auto`).
- **Answer:** the same as `GET /api/addresses`.
- **Errors:** 400 unreadable body, bad address, no address at all, the chosen mode has no address, or an address answers as a different Plex server; 403.

### `POST /api/addresses/test`
Tries the addresses without saving them.
- **Who:** owner only (checked inside the handler).
- **Query / body:** `home`, `away`.
- **Answer:** `home` and `away`, each with `address` (as cleaned up), `ok`, `why`.
- **Errors:** 400 unreadable body; 403.

See [Plex servers and addresses](Plex-Servers-and-Addresses.md).

### `GET /api/timezone`
Says which time zone the server uses.
- **Who:** signed in (not owner only).
- **Query / body:** none.
- **Answer:** `zone` (the one set in Frontarr, may be empty), `using` (the one in effect), `fromEnv` (the `TZ` variable).
- **Errors:** none of its own.

### `POST /api/timezone`
Sets the server's time zone.
- **Who:** owner only (checked inside the handler).
- **Query / body:** `zone`, a zone name such as `America/New_York`; empty goes back to the server's own.
- **Answer:** the same as `GET /api/timezone`.
- **Errors:** 400 unreadable body or unknown zone; 403.

## Editing titles

All owner only, and only for titles on the owner's own server. `key` is the title's number in Plex. See [Editing metadata and posters](Editing-Metadata-and-Posters.md).

Errors shared by every `/api/meta/{key}` address: 400 the title is on somebody else's server, or is a kind that cannot be changed; 403; 404 no such title; 424 Plex failed or refused.

`kind` for pictures is a query value: `poster` (the default), `art` (background) or `logo`. Anything else gives 400.

### `GET /api/meta/{key}`
Reads a title fresh from Plex, ready for editing.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `key`, `type`, `title`, `year`; `fields` (each `id`, `label`, `value`, `locked`, `long`); `tags` (each `id`, `label`, `tags` of `tag` and `role`, `locked`, `roles`); `canMatch`, `matched`, `art` (has a background), `pictures` (which picture kinds), `files` (each `id`, `name`, `size`, `resolution`, `container`), `section` (library number).
- **Errors:** the shared ones.

### `POST /api/meta/{key}`
Saves changed words and locks them so Plex keeps them.
- **Who:** owner only.
- **Query / body:** `values` (field id to new text); `unlock` (one field id that Plex may fill in again).
- **Answer:** `{"ok": true}`.
- **Errors:** 400 a field this kind of title does not have, an empty title, text too long, a bad year or date, or nothing to change.

### `GET /api/meta/{key}/pictures`
Lists the pictures Plex offers.
- **Who:** owner only.
- **Query / body:** `kind`.
- **Answer:** an array of `url` (Plex's name for the picture), `src` (address to show it), `selected`, `provider`.
- **Errors:** the shared ones.

### `POST /api/meta/{key}/pictures`
Uses one of the offered pictures.
- **Who:** owner only.
- **Query / body:** query `kind`; body `url` from the list above.
- **Answer:** `{"ok": true}`.
- **Errors:** 400 the picture is no longer one of the choices.

### `POST /api/meta/{key}/upload`
Sends your own picture to Plex.
- **Who:** owner only.
- **Query / body:** query `kind`. The body is the picture file itself, not JSON, with `Content-Type` `image/jpeg`, `image/png`, `image/webp` or `image/gif`. At most 15 MB.
- **Answer:** `{"ok": true}`.
- **Errors:** 413 too large; 415 not one of those picture types; 400 empty or cut off.

### `GET /api/meta/{key}/matches`
Asks Plex for possible matches, as "Fix match" does.
- **Who:** owner only.
- **Query / body:** `title` (empty means the current one), `year`.
- **Answer:** an array of `guid`, `name`, `year`, `score`, `src`, `summary`.
- **Errors:** 400 this kind cannot be matched (only films, shows, artists and albums can), name too long, bad year.

### `POST /api/meta/{key}/match`
Gives the title the chosen match.
- **Who:** owner only.
- **Query / body:** `guid`, `name`, `year`.
- **Answer:** `{"ok": true}`. The title is copied again a few times while Plex downloads details.
- **Errors:** 400 no result chosen, or this kind cannot be matched.

### `POST /api/meta/{key}/unmatch`
Removes the title's match.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `{"ok": true}`.
- **Errors:** 400 this kind cannot be matched.

### `POST /api/meta/{key}/tags`
Replaces one list of names, such as genres or cast, and locks it; or unlocks it.
- **Who:** owner only.
- **Query / body:** `field` (`genre`, `label`, `collection`, `director`, `writer`, `producer`, `actor`, `country`, `style`, `mood`; which ones apply depends on the kind of title); `tags` (each `tag`, and `role` for the cast); `unlock` (true unlocks and ignores `tags`).
- **Answer:** `{"ok": true}`.
- **Errors:** 400 a field this kind does not have, more than 500 names, or a name over 200 characters.

### `POST /api/meta/{key}/link`
Has Plex fetch a picture from a web address.
- **Who:** owner only.
- **Query / body:** query `kind`; body `url`, a public `http` or `https` address.
- **Answer:** `{"ok": true}`.
- **Errors:** 400 not a web address, or an address on a private network.

### `POST /api/meta/{key}/analyze`
Has Plex look at the title's files again.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `{"ok": true}`.
- **Errors:** the shared ones.

### `POST /api/meta/{key}/deletefile`
Deletes one of a title's files from the disk, through Plex.
- **Who:** owner only.
- **Query / body:** `media`, the file's `id` from `GET /api/meta/{key}`.
- **Answer:** `{"ok": true}`.
- **Errors:** 400 the file is not there, or Plex refused because "Allow media deletion" is off in Plex.

### `POST /api/meta/batch`
Changes up to 500 titles of one kind, from one library, at once.
- **Who:** owner only.
- **Query / body:** `keys`; `values` (only `year`, `contentRating`, `studio`, `originallyAvailableAt`); `add` and `remove` (tag field to list of names; not the cast).
- **Answer:** `{"ok": true, "changed": n}`.
- **Errors:** 400 none or more than 500 keys, mixed kinds or libraries, a field that cannot be changed in bulk, bad value, or nothing to change.

## Backup

The file holds people's settings and Home rows, bedtimes, the time zone and the lists made in Frontarr. It never holds sign-ins, addresses or app keys. See [Backup and restore](Backup-and-Restore.md).

### `GET /api/backup`
Downloads the settings file.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** a JSON file (sent as an attachment): `frontarr_backup` (format number), `made`, `server`, `people` (`id`, `name`, `prefs`, `home`), `bedtimes`, `time_zone`, `lists` (`user`, `name`, `kind`, `rules`, `plex`, `note`, `hidden`, `items` of `key`, `guid`, `title`, `year`, `type`).
- **Errors:** 403.

### `POST /api/backup/check`
Says what restoring a file would change, without changing anything.
- **Who:** owner only.
- **Query / body:** `file`, the whole settings file. At most 32 MB.
- **Answer:** `made`, `server`, `changes` (sentences), `skipped` (sentences).
- **Errors:** 400 not a settings file, unreadable, made by a newer Frontarr, or a list with no name; 403.

### `POST /api/backup/restore`
Restores the file.
- **Who:** owner only.
- **Query / body:** `file`.
- **Answer:** `changes`, `skipped`, and `undo: true`. If nothing would change, `changes` is empty and there is no `undo`.
- **Errors:** as for `check`.

### `GET /api/backup/undo`
Says whether there is a restore to undo.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `{"at": time}`; `0` when there is none.
- **Errors:** 403.

### `POST /api/backup/undo`
Puts back what the last restore replaced.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `{"undone": true}`.
- **Errors:** 400 nothing to undo; 403.

## Moving to another server

This carries the owner's look and Home, the connections to other apps, webhooks and Plex's addresses. Unlike a backup, it **contains keys and webhook secrets** that the server stores.

### `GET /api/move`
Reads this server's set-up.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `version`, `server` (the Plex server's id), `prefs`, `arrs`, `hooks`, `plex` (`plex_home`, `plex_away`, `plex_mode`).
- **Errors:** 403.

### `POST /api/move`
Shows what a set-up would change, or applies it.
- **Who:** owner only.
- **Query / body:** `copy` (the answer of `GET /api/move`), `apply` (false only previews).
- **Answer:** `changes` (sentences) and `done`.
- **Errors:** 400 other format version, a different Plex server, or a part that cannot be read; 403.

### `POST /api/move/undo`
Puts back what was there before the last move.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `{"ok": true}`.
- **Errors:** 400 nothing to put back; 403.

## Activity

### `GET /api/activity`
Shows what the server is doing now, and a short history (kept in memory, at most 500 lines).
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `streams` (each `id`, `who`, `title`, `show`, `season`, `episode`, `type`, `thumb`, `device`, `app`, `home`, `state`, `mode` of `direct`, `stream` or `convert`, `why`, `quality`, `mbps`, `offset`, `duration`); `problem` (if Plex did not say what is playing); `tasks` (`title`, `subtitle`, `progress`); `recording`; `downloads` (`app`, `title`, `status`, `done`, `left`); `copy` (copy status); `sent` (webhook messages sent); `history` (`at`, `kind`, `who`, `what`, `ok`); `now`.
- **Errors:** 403. A Plex failure is reported in `problem`, not as an error.

### `POST /api/activity/stop`
Stops someone's stream.
- **Who:** owner only.
- **Query / body:** `session` (the stream's `id`), `reason` (shown to the viewer; up to 500 characters; optional).
- **Answer:** `{"ok": true}`.
- **Errors:** 400 no session or message too long; 403; 404 the stream already ended; 424 Plex would not stop it (needs Plex Pass).

See [History, activity and reports](History-Activity-and-Reports.md).

## Checkup

### `GET /api/checkup`
Looks through the copy for things worth fixing. Plex is not asked.
- **Who:** owner only.
- **Query / body:** `kind` is `duplicates`, `missing`, `quality` (below 720p) or `subtitles`; `section` limits it to one library of films or shows.
- **Answer:** `kind`, `total`, `rows` (at most 500; each `key`, `title`, `year`, `library`, `note`, and `copies` of `key`, `library`, `note` for duplicates), `unknown` (titles whose subtitles are not known yet), `libraries` (`id`, `title`, `type`).
- **Errors:** 400 no such check, or a library that cannot be checked; 403.

See [Checkup](Checkup.md).

## Webhooks

See [Webhooks](Webhooks.md).

### `GET /api/hooks`
Lists the webhooks. Addresses and secrets are never sent back.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `hooks` (each `id`, `name`, `kind`, `host`, `events`, `on`, `signed`, `channel`, `gone`); `events` (pairs of id and label: `started`, `paused`, `resumed`, `stopped`, `watched`, `rated`, `added`, `recorded`, `recordfail`, `offline`, `online`); `address` (the incoming path `/hook/...`, or empty); `sent` and `came` (the last 30 of each, with `at`, `name`, `what`, `ok`).
- **Errors:** 403.

### `POST /api/hooks`
Adds or changes a webhook. At most 20.
- **Who:** owner only.
- **Query / body:** `id` (empty for a new one); `name` (up to 60); `kind` (`json`, `discord`, `ntfy`, `backtrackarr`); `url`; `secret` (signs messages); `events`; `on`; `channel` (for `backtrackarr`). When changing one, an empty `url` or `secret` keeps the old one.
- **Answer:** `{"id": "..."}`.
- **Errors:** 400 bad name, kind, event, address or channel, or already 20; 404 the webhook is gone; for `backtrackarr`, BackTrackarr's own errors (409 not connected, 424 not answering).

### `POST /api/hooks/address`
Makes the address for incoming messages, or turns it off.
- **Who:** owner only.
- **Query / body:** `on`. Turning it on again makes a new address.
- **Answer:** `{"ok": true}`.
- **Errors:** 400 unreadable body; 403.

### `GET /api/hooks/channels`
Lists the Discord channels BackTrackarr can post to.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `{"paired": false}`, or `paired: true` with `problem`, or `paired`, `channels` (`id`, `name`), `bot`, `discord` (servers, each with `name` and `channels` of `discord_id`, `name`, `category`, `channel`).
- **Errors:** 403. Trouble reaching BackTrackarr is put in `problem`.

### `POST /api/hooks/channels`
Has BackTrackarr make a Discord channel ready to post to.
- **Who:** owner only.
- **Query / body:** `discord_id`.
- **Answer:** `id`, `name`.
- **Errors:** 400 no channel; 403; 409 not connected; 424 BackTrackarr could not add it.

### `POST /api/hooks/{id}/test`
Sends a test message once.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `{"ok": true}`.
- **Errors:** 403; 404 the webhook is gone; 409 its Discord channel is gone; 424 it did not arrive.

### `DELETE /api/hooks/{id}`
Removes a webhook.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `{"ok": true}`, also when there was no such webhook.
- **Errors:** 403.

### `POST /hook/{token}`
Receives a message from Plex or from Sonarr, Radarr and the like. The message is not trusted; it only makes Frontarr go and look.
- **Who:** anyone who has the secret address. No sign-in and no lock.
- **Query / body:** Plex's form upload (a `payload` part holding JSON with `event`) or plain JSON with `eventType` and `instanceName`. At most 8 MB.
- **Answer:** 204, nothing. `library.` and `media.` events and most app events plan a look; `test`, `grab` and `health` app events do not.
- **Errors:** 404 wrong token or incoming messages are off; 400 unreadable.

## The server's own work

### `GET /api/work`
Says when each background job last ran.
- **Who:** owner only.
- **Query / body:** none.
- **Answer:** `jobs` (each `id` of `copy`, `track`, `live`, `mirror`, `btlists`, `btk`; `title`; `every`; `at`, `0` if not since the server started; `problem`; `off`), `started`, `now`, `insideApp` (the server runs inside the Mac app), `line` (a sentence saying which).
- **Errors:** 403.

## See also

[HTTP API](HTTP-API.md), [Managing libraries](Managing-Libraries.md), [Connections and BackTrackarr API](API-Connections-and-BackTrackarr.md)

---

[All help pages](README.md)
