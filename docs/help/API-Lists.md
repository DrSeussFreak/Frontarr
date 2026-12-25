# API Lists

These addresses show, make and change playlists, collections and smart lists. Smart lists are lists made by rules, which fill themselves.

The common rules are on [HTTP API](HTTP-API.md). Cards are described on [API: Browsing and titles](API-Browsing-and-Titles.md). Lists are each person's own.

## Looking

### `GET /api/lists`
All your lists, each with up to 4 cards, grouped as Music, TV, Movies, Audiobooks, Photos, Mixed, Empty.
- **Who:** signed in
- **Query / body:** none
- **Answer:** a list of `id`, `name`, `kind`, `source`, `note`, `edited`, `rules` (smart lists), `count`, `group`, `cards`. The answer is kept ready; a list that changed is worked out again at once, and after 30 seconds all of it is, in the background.
- **Errors:** none of its own

### `GET /api/lists/play`
Every title of all lists in one group, to play in a row. No title twice, 5000 at most.
- **Who:** signed in
- **Query / body:** `kind` (the list kind), `group`
- **Answer:** a list of cards
- **Errors:** none of its own

### `GET /api/list/{id}`
One list.
- **Who:** signed in
- **Query / body:** `whole=1` for a list of any length, a part at a time (see [API: Browsing and titles](API-Browsing-and-Titles.md))
- **Answer:** `list` (`id`, `name`, `kind`, `source`, `note`, `edited`, `rules`, `plex`), `total`, `cards` (up to 5000), `missing` (`title`, `year`: on the list but not in the library), `home` (is it on Home). Smart lists add `out` (titles left out by hand) and `counts` (`shown`, `watched`, `out`), and `mirror` (`on`, `made`, `at`, `gone`, `note`) when there is a copy on Plex. Usually also `next` (what Play starts), `place`, `end`, `again`, and `queue` when the list holds whole shows or seasons. With `whole=1`, `cards` is the first 100, `view` names the list, `plays` says if there is anything to play instead of sending `queue`, and `at` is the title at your place.
- **Errors:** 404, "That list doesn't exist."

## Making and changing

### `POST /api/lists/new`
Makes a plain playlist or collection.
- **Who:** signed in; `where: "backtrackarr"` is owner only
- **Query / body:** `name` (1 to 200 characters), `kind` (`fixed` for a playlist, or `collection`), `keys` (titles, up to 500), `plex` (make it on Plex too), `where` (`backtrackarr` to make it in BackTrackarr)
- **Answer:** `id`
- **Errors:** 400 (no name, wrong kind, too many, or Plex cannot hold that mix), 404 (a title that is not yours), 403, 409 (BackTrackarr not connected), 424

### `POST /api/lists`
Saves a smart list's rules, here or also on Plex.
- **Who:** signed in
- **Query / body:** `id` (0 or left out for a new one), `name`, `kind` (`smart`, the default, or `collection`), `plex`, `rules` (below)
- **Answer:** `id`
- **Errors:** 400 (no name, rules not valid, more than 200 rules), 404, 409 ("Plex can't hold these rules: …"), 403, 424

With `plex` on, the list is saved on Plex only when Plex finds the same titles with the translated rules.

The `rules` object: `type` (`movie`, `show`, `season`, `episode`, `artist`, `album`, `track`, empty for films and shows, or `mixed`), `match` (`all` or `any`), `rules`, `sort`, `desc`, `limit`, `then`, `thenDesc`, `kinds` (for `mixed`), `unwatched`, `newAt`. One rule is `field`, `op`, `value`, with optional `scope` (`show` or `episode`) and `kind`. A group is `match` plus `rules`.

### `POST /api/list/{id}/edit`
Changes a list. What it does depends on `op`.
- **Who:** signed in; a BackTrackarr list is owner only
- **Query / body:** `op`, and as needed `name`, `keys`, `item` and `next` (`key`, `nth`: which appearance, from 0), `after`, `once`, `title`, `year`, `on`, `at`

| `op` | Uses | Does |
|---|---|---|
| `add` | `keys`, `once` | adds titles; `once` skips those already there |
| `remove` | `item` | removes one row |
| `move` | `item`, `next`, `after` | puts `item` before or after `next` |
| `rename` | `name` | renames |
| `delete` | | deletes, on Plex too for a list that came from Plex |
| `played` | `item` | remembers the last title played |
| `startover` | | starts the list again from the top |
| `out`, `back` | `item` | smart lists: leave a title out, or take it back |
| `unwatched` | `on` | smart lists: hide what is watched |
| `newAt` | `at` (`start`, `series`, empty for the end) | smart lists with their own order |
| `mirror` | `on` | smart lists: keep a copy on Plex, or stop |
| `remake` | | make the Plex copy again after it was deleted |
| `drop` | `title`, `year` | BackTrackarr lists: remove a title that is not in the library |

- **Answer:** `add`: `id`, `added`, `already`. `rename`, `delete`, `remove`, `move`: usually `id` (the others, and a smart list's `move`: `ok`).
- **Errors:** 404, 400 (the watchlist is changed in Plex; a smart list cannot be added to by hand; unknown `op`), 409, "The list has changed. Open it again.", 403, 424

`op: "delete"` does not ask the lock to confirm. `DELETE /api/list/{id}` does.

### `POST /api/list/{id}/home`
Puts a list on Home or takes it off.
- **Who:** signed in
- **Query / body:** `on`
- **Answer:** `home`, `prefs`
- **Errors:** 404, 400 (30 lists on Home already)

### `DELETE /api/list/{id}`
Removes a list. A list made only in Frontarr is deleted, with its copy on Plex. Any other list is only hidden in Frontarr.
- **Who:** signed in
- **Query / body:** none
- **Answer:** `ok`
- **Errors:** 404, 424 (the Plex copy could not be deleted, so nothing was). May ask to confirm (423).

## Smart list building blocks

### `GET /api/smart`
What the rule builder offers.
- **Who:** signed in
- **Query / body:** none
- **Answer:** `fields` (name to kind: `text`, `choice`, `tag`, `collection`, `number`, `date`, `yesno`), `ops` (kind to comparisons), `names` (labels), `sorts` (pairs of id and label), `groups` (`name`, `fields`), `starters` (`name`, `blank`, `rules`), `kinds`
- **Errors:** none of its own

### `GET /api/smart/values`
The values that exist for one rule's value box.
- **Who:** signed in
- **Query / body:** `field`, `section` (optional library id)
- **Answer:** a list of text values; empty for fields with no list
- **Errors:** none of its own

### `POST /api/smart/preview`
Shows what rules would find, without saving.
- **Who:** signed in
- **Query / body:** the `rules` object itself, as the whole body
- **Answer:** `total`, `cards` (first 24)
- **Errors:** 400 (rules not valid)

## Where it is in the code

- `web.go`, `lists.go`, `playlists.go`, `smart.go`, `mirror.go`, `btlists.go`, `listcache.go`

## See also

- [HTTP API](HTTP-API.md)
- [Playlists and collections](Playlists-and-Collections.md)
- [Smart playlists](Smart-Playlists.md)

---

[All help pages](README.md)
