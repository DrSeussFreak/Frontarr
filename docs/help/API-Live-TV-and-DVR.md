# API Live TV and DVR

These addresses show the TV guide, start a channel and manage recordings. Plex does the tuning and recording; Frontarr asks it to.

The common rules are on [HTTP API](HTTP-API.md).

**Who may change recordings:** the owner, and people the owner has allowed. Below this is "may record". Their changes go to Plex with the owner's sign-in. Anyone else gets 403, "Only the owner can change recordings."

## The guide

### `GET /api/guide`
A window of the guide.
- **Who:** signed in
- **Query / body:** `from` (time in seconds; default now), `hours` (default 4, at most 12; up to 48 for one channel), `channel` (only this one), `days` (any value: also say how many days the guide covers)
- **Answer:** `now`, `from`, `until`, `channels` (`id`, `dvr`, `number`, `name`, `logo`, `fav`, `hidden`, `airings`), `owner` (here it means "may record"), `days`
- **Errors:** 424

An airing has: `title`, `show`, `season`, `episode`, `summary`, `thumb`, `begins`, `ends`, `new`, and where they apply `guid`, `type`, `channel`, `channelId`, `logo`, `number`, `kind` (`film`, `sport`, `news`), `sub` (the recording rule), `series`, `op` (the planned recording), `clash`. In the guide, the channel's own fields are not repeated on each airing.

### `GET /api/guide/search`
Finds shows and films in the guide and their coming showings.
- **Who:** signed in
- **Query / body:** `q` (up to 100 characters)
- **Answer:** `results` (up to 12: `guid`, `title`, `type`, `year`, `thumb`, `sub`, `showings`), `owner` ("may record"; left out when `q` is empty or too long)
- **Errors:** 424

### `POST /api/guide/channel`
Marks a channel as a favourite or hides it, for you only.
- **Who:** signed in
- **Query / body:** `id`, `fav`, `hidden` (leave one out to keep it)
- **Answer:** `fav` and `hidden`, both lists of channel ids
- **Errors:** 400

## Watching

### `POST /api/tune`
Starts a channel. It uses a tuner until watching stops.
- **Who:** signed in
- **Query / body:** `dvr`, `channel`, `session` (as on [API: Playing and progress](API-Playing-and-Progress.md)), `quality` (empty, `1080`, `720`, `480`), `live` (a session already tuned, to change quality without tuning again)
- **Answer:** `url`, `live`, and `bedtimeIn` if a bedtime is set
- **Errors:** 400, 403 (past bedtime), 424 (Plex could not tune; all tuners may be busy)

## Recording

### `GET /api/recordings`
What is planned, the recording rules, and what was recorded lately.
- **Who:** signed in
- **Query / body:** none
- **Answer:** `now`, `scheduled` (airings with `status`), `failed`, `rules` (`title`, `what`, `airings`, `library`, `thumb`, `state` which is `active`, `waiting` or `old`, `next`, `last`, `sub`, `folder`, `series`, `order`), `recorded` (`key`, `type`, `title`, `show`, `season`, `episode`, `added`, `thumb`; last 30 days), `tuners`, `canRecord`, `owner`
- **Errors:** 424

### `GET /api/dvr/options`
The choices for recording a programme, or for changing a rule.
- **Who:** signed in; may record (checked inside)
- **Query / body:** `guid` (a programme) or `sub` (a rule)
- **Answer:** `title`, `choices` (`type`, `title`, `series`, `settings`, `library`, `folder`), `libraries` (`id`, `title`, `folders` as `id`, `path`). A setting is `id`, `label`, `type`, `value`, `options` (pairs of value and label), `more`.
- **Errors:** 403, 400, 404 (the rule has gone), 424

### `POST /api/record`
Records one showing or a whole series.
- **Who:** signed in; may record
- **Query / body:** `guid`, `series`, `prefs` (setting id to value), `library`, `folder`, `at` and `channel` (one showing of several). Without `prefs`, `library` and `folder`, Plex's own suggestions are used.
- **Answer:** `ok`, `message`
- **Errors:** 400 (programme not valid, Plex cannot record it, or a choice Plex does not offer), 403, 424

### `POST /api/unrecord`
Removes a recording rule.
- **Who:** signed in; may record
- **Query / body:** `sub`
- **Answer:** `ok`
- **Errors:** 400, 403, 404, 424

### `POST /api/dvr/rule`
Changes a rule's choices and where its recordings go.
- **Who:** signed in; may record
- **Query / body:** `sub`, `prefs`, `library`, `folder`
- **Answer:** `ok`, `message`
- **Errors:** 400, 403, 404, 424

### `POST /api/dvr/move`
Changes a rule's priority. When two recordings clash, the higher rule wins.
- **Who:** signed in; may record
- **Query / body:** `sub`, `after` (the rule to go behind; empty for first)
- **Answer:** `ok`
- **Errors:** 400, 403, 424

### `POST /api/dvr/skip`
Leaves out one planned recording. The rest of the series stays.
- **Who:** signed in; may record
- **Query / body:** `op`
- **Answer:** `ok`, `message`
- **Errors:** 400, 403, 424

### `GET /api/dvr/showings`
Other showings of one programme, for sorting out a clash.
- **Who:** signed in
- **Query / body:** `guid`, `show` (the show's guid, if it has one)
- **Answer:** `showings` (airings)
- **Errors:** 400, 424

## Who else may record

### `GET /api/dvr/people`
People who have signed in here, and whether they may record.
- **Who:** owner only
- **Query / body:** none
- **Answer:** `people` (`id`, `name`, `may`)
- **Errors:** 403

### `POST /api/dvr/people`
Allows or stops one person.
- **Who:** owner only
- **Query / body:** `id`, `may`
- **Answer:** `ok`
- **Errors:** 403, 400 (that person is not known here)

## Where it is in the code

- `media.go` (`guide`, `recordings`, `tuneIn`, `record`, `unrecord`), `dvr.go`

## See also

- [HTTP API](HTTP-API.md)
- [Live TV and DVR](Live-TV-and-DVR.md)

---

[All help pages](README.md)
