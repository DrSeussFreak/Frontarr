# Data Folder and Database

This page says what the server keeps on disk, and what is inside its database.

**The data folder holds your Plex sign-ins, and the keys of any apps you connected. Treat it like a password. Keep it private and out of folders that sync to a cloud.**

## In plain words

Everything Frontarr remembers is in one folder. Delete the folder and Frontarr is new again: you would sign in and set it up from the start. Plex itself is not touched.

## How to use it

- In Docker the folder is `/data` inside the container. The compose file puts it at `/opt/docker/frontarr/data` on the host.
- Without Docker it is your computer's app folder, in a folder called `Frontarr`, unless `DATA_DIR` says otherwise.
- To keep a copy of everything, stop the server first, then copy the whole folder.

## Details

### What is in the folder

| Name | What it is |
|---|---|
| `frontarr.db` | The database (SQLite). Everything Frontarr knows. |
| `frontarr.db-wal`, `frontarr.db-shm` | SQLite's working files. They belong with the database. |
| `images/` | Posters and other pictures fetched from Plex, kept so they load fast. The posters of Explore are in `images/explore/`; one nobody looked at for 60 days is removed. |

The folder and database are created so that only the server's own user can read them. The database is not encrypted.

The `images/` folder can be deleted while the server is stopped. Pictures are fetched again when needed.

### Database tables

**People and sign-ins**

| Table | In plain words |
|---|---|
| `users` | People who have signed in, whether each is the owner, and their Plex sign-in tokens. |
| `sessions` | Each signed-in browser or app. Only a fingerprint of the sign-in is stored. Lasts 90 days. |
| `device_users` | Which accounts may be switched between on one device. |
| `locks`, `lock_when`, `lock_keys` | The optional lock: a scrambled form of the PIN or password, when it locks, and passkeys (their public half). |
| `servers`, `user_servers` | Shared Plex servers that were added, and each person's token for them. |

**The copy of your library**

| Table | In plain words |
|---|---|
| `sections` | The libraries. |
| `items` | One line per film, show, season, episode, artist, album, track and so on. |
| `details` | The full Plex record of each title, compressed. |
| `tags` | Genres, people, labels and the like. |
| `state` | Per person: watched, where you stopped, rating. |
| `plays` | Play history. |
| `listening` | Where each person is in an audiobook or similar. |

**Lists**

| Table | In plain words |
|---|---|
| `lists`, `list_items` | Playlists, collections, smart lists and watchlists, and what is in them. |
| `list_order`, `list_out` | The order you gave a smart list, and titles you left out of it. |
| `list_place` | Where each person is in a list. |
| `list_mirror` | Smart playlists that are also kept on Plex. |
| `list_gen`, `list_changed` | Counters for all lists and for each list, so the lists page knows which to work out again. |
| `lists_page` | Each person's lists page as last worked out, so it is quick after a restart. |
| `watch_gen` | The same for Up next: it moves when something is watched or an episode changes. |

**Waiting and syncing**

| Table | In plain words |
|---|---|
| `outbox` | Changes to watched state and the like that Plex has not taken yet. |
| `bt_outbox` | List changes BackTrackarr has not taken yet. |
| `continue_hidden` | Titles removed from Continue. |
| `sync` | A journal of what each person's devices have been sent, for their own copies. |
| `later_taken`, `later_stamp` | Changes devices made while no server answered, so each is taken only once and the newest wins. |

**One-off values**

| Table | In plain words |
|---|---|
| `kv` | Single named values. |

### Some names in `kv`

| Name | What it holds |
|---|---|
| `client_id` | This server's own id towards Plex. |
| `machine_id`, `server_name`, `plex_url` | Which Plex server this is, and the address in use. |
| `plex_home`, `plex_away`, `plex_mode` | The home and away addresses to Plex. |
| `time_zone` | The time zone chosen in the app. |
| `prefs:<person>` | One person's settings (theme, sidebar, playing choices). |
| `homelists:<person>` | One person's Home row choices. |
| `bedtimes` | Children's bedtimes. |
| `arrs`, `arr_prefs` | Connected download apps, **with their keys**. |
| `backtrackarr` | The BackTrackarr connection, **with its key**. |
| `hooks`, `hook_in` | Webhooks, and the secret part of the incoming address. |
| `feed` | Recent notifications. |
| `backup_undo`, `move_undo` | What a restore or a move replaced, so it can be undone. |

## Limits

- The database is meant for the server alone. Editing it by hand is not supported.
- Do not run two servers on the same folder.

## Where it is in the code

- `store.go` (tables, folder, sign-ins, and the indexes that keep Search, Up next, New TV, Your year and the Plex copy page quick)
- `lock.go`, `later.go`, `sync.go`, `playlists.go`, `mirror.go`, `listcache.go`, `upnext.go` (more tables)
- `images.go` (pictures)

## See also

- [Backup and restore](Backup-and-Restore.md)
- [Privacy and security](Privacy-and-Security.md)
- [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md)

---

[All help pages](README.md)
