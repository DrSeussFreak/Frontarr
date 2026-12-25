# Backup and Restore

This page covers saving your Frontarr settings and lists to a file, putting them back, and moving your setup to another server. All of this is for the owner only.

## In plain words

There are three different things. Pick the one you need.

| You want to... | Use | Who |
|---|---|---|
| Save everyone's settings and your lists, to restore later | **Back up Frontarr** | Owner |
| Move from the Mac app's server to a Docker server | **Bring my setup from this Mac…** | Owner |
| Save just your own look and choices | **Keep a copy** | Anyone |

You do not need to back up your library. Frontarr copies it from Plex again by itself.

## How to use it

### Save a backup

- **Web:** **Customize**, then **Back up Frontarr**, then **Save a backup**.
- **Mac:** **Settings**, then **Account**, then **Back up Frontarr**, then **Save a backup…**.
- **Android:** there is no backup button. Use the web.

You get one file, with a name like `frontarr-backup-` and the date, ending in `.json`.

If you use the lock, you may be asked for your PIN or password first. See [The lock](The-Lock.md).

### Restore a backup

1. Choose **Restore from a backup…** and pick the file.
2. Frontarr shows **What changes** in plain words, and **Skipped** for anything it cannot use. Nothing has changed yet.
3. If the file matches the server, it says **Nothing would change**.
4. Choose **Restore**.

### Undo a restore

After a restore, the same place shows **Last restore** with **Undo the last restore** (Mac: **Undo it…**). It puts things back as they were, and removes the lists the restore added. Only the most recent restore can be undone.

### Move from the Mac app's server to another one

This is for moving, for example, from the server inside the Mac app to one in Docker.

1. Set up the new server and sign in as the owner. See [Installing the server](Installing-the-Server.md).
2. In the Mac app, connect to the new server.
3. Open **Settings**, then **Connection**. Choose **Bring my setup from this Mac…**.
4. Read the list of what will come over. Choose **Bring it**.
5. **Put back** undoes it straight afterwards.

The button shows only on a Mac connected to a server other than its own inside one, and only for the owner. The web and Android apps cannot start a move.

### Keep a copy of your own settings

- **Web:** **Customize**, then **Keep a copy**, then **Save my settings to a file** or **Load settings**.
- **Mac:** in settings, **Keep a copy**, then **Save my settings to a file…** or **Load settings…**.

This is your theme, Home, sidebar and playing choices only. **Reset everything** goes back to the original look and order. Themes you made stay in the list.

## Details

### What a backup holds

| In the file | Not in the file |
|---|---|
| Each person's settings (including own themes) | Plex sign-ins, passwords, tokens |
| Each person's Home rows | Plex addresses |
| Bedtimes | Connected apps and their keys |
| The time zone | BackTrackarr's connection |
| Lists people made in Frontarr, with their titles and rules | Webhooks |
| | Lists copied from Plex or BackTrackarr (they come back by copying) |
| | The lock |
| | The order you gave a smart list by hand, and titles you left out of it |
| | Watched state and ratings (these are in Plex) |

No tokens or keys go in the file. It does contain people's names, list names and titles, so keep it private.

### How a restore works

- People are matched by their Plex account. Someone who is not on this server is skipped.
- A list is matched by its owner, kind and name. A matching list goes back to the file's version. A missing one is added.
- Lists you have now that are not in the file are kept.
- Bedtimes and the time zone go back to the file's.
- A file made by a newer Frontarr is refused: **Update this server first.**
- The server reads at most 32 MB. If you go through SWAG with the sample setting, uploads are limited to 20 MB, so restore a very large file at home.

### How a move works

It carries only what cannot be copied from Plex again:

- the owner's look, Home and sidebar
- the download app connections, **including their keys**
- webhooks
- Plex's home and away addresses

The Mac app reads this from its own server and hands it to the new one. It is held in memory only and never written to a file. It goes over your network to the new server, so do it at home or over `https`. It is refused if the two servers belong to different Plex servers. What was there before on the new server is replaced.

### A full copy of everything

For a complete copy, including sign-ins, stop the server and copy the data folder. See [Data folder and database](Data-Folder-and-Database.md). That copy holds your sign-ins, so keep it very safe.

### BackTrackarr's own backups

With BackTrackarr connected, **Connections** also says when BackTrackarr last backed itself up. It warns if none has passed its check, or the next one is well overdue. That is BackTrackarr's backup, not Frontarr's. See [BackTrackarr](BackTrackarr.md).

### Server routes

| Route | Does |
|---|---|
| `GET /api/backup` | Makes the file |
| `POST /api/backup/check` | Says what a file would change |
| `POST /api/backup/restore` | Restores |
| `GET /api/backup/undo`, `POST /api/backup/undo` | When the last restore was; undo it |
| `GET /api/move`, `POST /api/move`, `POST /api/move/undo` | Move out, move in, undo |

## Limits

- Backups are not made automatically.
- There is no backup or restore in the Android app.

## Not yet checked on real devices

- The backup and restore screens in the Mac app are not recorded as tried by hand.

## Where it is in the code

- `backup.go`, `move.go`, `btbackups.go`
- `web/app.js` (`backupBox`)
- `apps/apple/Frontarr/Webhooks.swift` (`ServerBackup`), `apps/apple/Frontarr/Lists.swift` (`BringSetup`), `apps/apple/Frontarr/ServerSettings.swift` (`KeepACopy`)

## See also

- [Data folder and database](Data-Folder-and-Database.md)
- [Installing the server](Installing-the-Server.md)
- [Settings](Settings.md)
- [API: owner tools](API-Owner-Tools.md)

---

[All help pages](README.md)
