# Connections and Arr Apps

Frontarr can talk to the apps that fetch your films, shows, music, books, comics and subtitles (often called the *arr apps). You connect them once, and then you can see what they are doing and tell them what to get, without leaving Frontarr. Only the owner can use any of this.

## In plain words

- The **Connections** page is where you connect each app, with its address and API key.
- **Add titles** finds something new and adds it.
- A title page has an **In your apps** box for that film, show, artist or author.
- **Queue and calendar** shows what is downloading, what is coming and what is missing.
- If BackTrackarr is paired, it keeps the list of apps and their keys. See [BackTrackarr](BackTrackarr.md).

"The owner" means the Plex account that owns the server.

## Which apps

| App | What it is used for in Frontarr | Queue | Calendar and missing | Add a title |
|---|---|---|---|---|
| Sonarr | TV shows | yes | yes | yes |
| Radarr | films | yes | yes | yes |
| Whisparr | listed as an app you can connect | yes | no | no |
| Lidarr | music | yes | yes | yes |
| Readarr | books and audiobooks | yes | yes | yes |
| Mylar3 | comics | no (counts only) | no | no |
| Bazarr | subtitles | no | no | no |
| Prowlarr | indexers (where searches look) | no | no | no |

No other apps are named by the code.

### More than one of the same app

You can connect up to nine copies of each, for example a second Radarr. Each can have its own name, up to 40 characters.

- **Add another Radarr** (or Sonarr, and so on) adds a copy.
- **Send new titles here** makes a copy the usual place for new titles.
- On the web only, **Where new titles go, by library** lets each Plex library pick a copy. **The usual** follows the choice above.
- You can change the order: arrows on web and Mac, **Up** and **Down** on Android.

## How to use it

### Connect an app

1. Open **Connections**.
2. On the web, open **Connect** under the app. On Android, press **Connect**.
3. Give the address, such as `http://192.168.1.20:8989`, and the API key. The key is in the app under Settings, General.
4. Press **Save**. Frontarr checks that the app answers before it keeps anything.

To change it, use **Change name or connection** (web) or **Change** (Android). Leave the key empty to keep the saved one. A new address needs the key again.

**Disconnect…** (web) or **Disconnect** removes it. The app itself is not touched. If BackTrackarr is paired, it is removed there too.

### What the Connections page shows

For each connected app: problems it reports, its health messages, what is in its queue, and how much is missing. Bazarr shows missing subtitles and subtitle providers with problems. Prowlarr shows how many indexers are on. Mylar3 shows the number of comic series and wanted issues. On the web the page refreshes every 20 seconds.

### Find and add a title (web only)

1. Open **Add titles** in the sidebar.
2. Pick the app, type the title, press **Search**.
3. Choose **Quality** and **Folder**. **Start searching for it** is ticked to begin with.
4. Press **Add**. Titles you already have show **Already added**.

It needs a connected Sonarr, Radarr, Lidarr or Readarr. Up to 20 results are shown. You can also add from a title page on web, Mac and Android.

### The "In your apps" box on a title page

On web, Mac and Android, for each copy:

- **Add to X**, with quality, folder and **Start searching for it**, if the app does not have it.
- Whether it is **Monitored**, and facts such as quality and size, how many episodes, tracks or books there are.
- **Monitor** or stop monitoring the whole thing, or one season, episode or album.
- **Search now**, to ask the app to look.
- **Choose a release**, to pick the exact download yourself (not for Readarr).
- A quality picker.
- **History** (web only).
- **Remove…**, with a choice to delete the files too. Deleted files are gone from the disk and from Plex. This cannot be undone.

Frontarr matches a film by its TMDB or IMDb number, a show by TVDB (or IMDb or TMDB), and an artist, album or author by name. If Plex does not say which title it is, add it from **Add titles** on the web.

### Choosing a release

Frontarr asks the app to search the indexers. It can take a minute. Up to 150 releases are shown, the ones the app accepts first, and the others with the reason. Press **Get this one**, or **Get it anyway** for one the app would not take by itself. It goes to the download client.

### Queue and calendar

The page has four tabs: **Queue**, **Calendar**, **Missing** and **History**. You can look at one app or **All together**.

- **Queue**: up to 100 items per app. It refreshes by itself. A download shows how long it still needs when the app has an estimate (past a day as `1d 02:03:04`); while there is none, only its status shows.
- **Calendar**: from yesterday to 30 days ahead, monitored things only. A day in another year shows its year.
- **Missing**: 50 to a page, with **Search** and **Choose a release**. Each row shows its date, with the year when it is not this year.
- **Missing** and **History** can be long. More loads by itself as you scroll.
- A tab is empty until its own titles have loaded.
- **History**: for example "Sent to the download client", "Imported", "Download failed".

Rows link to the title in Plex when Frontarr can find it.

### Removing something from a queue

Press **Remove…** or **Remove**. By default the download is also removed from the download client.

| Choice | Web | Mac | Android |
|---|---|---|---|
| Never take this release again (the app looks for another) | yes | yes | yes |
| Leave it in the download client | yes | no | no |

### Subtitles through Bazarr

With Bazarr connected, a title page gets a **Subtitles** box.

- For a show: how many episodes miss subtitles, and **Search for all missing**.
- For a film or episode: what it has and what is missing.
- **Search and download** a language, including forced and for-the-deaf versions.
- **Choose by hand** lists what the providers have (up to 100). **Get this one** downloads it.

## Details

### Direct or through BackTrackarr

**Without BackTrackarr**, the server talks to each app itself and keeps the addresses and keys in its database, in the data folder. Pages and apps are only told that a key is saved. A server move carries these connections along; the server backup file does not. See [Backup and restore](Backup-and-Restore.md).

**With BackTrackarr paired**, BackTrackarr keeps the one set of apps.

- Frontarr reads that list, and keeps it for one minute before reading again. If BackTrackarr does not answer, Frontarr uses the copy it has.
- If BackTrackarr says to go through it, Frontarr keeps no keys, and every call passes through BackTrackarr.
- The first time, apps you had connected only in Frontarr are handed over once.
- Changes made in Frontarr are saved in BackTrackarr.
- If you disconnect BackTrackarr, the apps it was passing calls to leave Frontarr too.

The web page says: "These apps are kept in BackTrackarr".

### Limits and timings

- An address must start with `http://` or `https://`.
- Redirects from an app are not followed.
- A call to an app can take up to 90 seconds. A release search has 85 seconds. Answers over 32 MB are refused.
- Mylar3 takes its key in the address of each request. The others take it in a header.

### Errors

Messages name the app, for example "Couldn't reach Sonarr.", "Sonarr refused the API key." or "That address doesn't answer like Sonarr." If BackTrackarr keeps the app and is down, Frontarr says so, and that playing still works. One broken app gets its own line; the others still show.

When the server would answer with code 502, 503 or 504, it sends 424 instead. A proxy such as Cloudflare would replace those codes with its own error page, and the apps would think the Frontarr server itself was gone.

### The lock

If the lock is set to ask "Before settings, deleting and managing libraries", it asks again before connecting or disconnecting an app. See [The lock](The-Lock.md).

### Server routes

All are owner only. `GET /api/arr`, `POST /api/arr/connect`, `GET /api/arr/find`, `POST /api/arr/add`, `GET /api/arr/apps`, `POST /api/arr/prefs`, `GET /api/arr/title/{key}`, `POST /api/arr/do`, `GET /api/arr/releases`, `POST /api/arr/grab`, `GET /api/arr/list/{queue|calendar|missing|history}`, `POST /api/arr/queue/remove`, `POST /api/arr/subs`, `GET /api/arr/subs/find`, `POST /api/arr/subs/get`. See [Connections and BackTrackarr API](API-Connections-and-BackTrackarr.md).

## Limits

- **Add titles** and the per-library choice are on the web only.
- Pairing with BackTrackarr is done on the web only.
- Readarr has no **Choose a release**.

## Where it is in the code

- `arr.go`, `arrfull.go`, `arrshare.go`, `arr_mylar_test.go`
- `web/arr.js`
- `apps/apple/Frontarr/Arrs.swift`, `Browse.swift`
- Android: `Arrs.kt`, `Pages.kt`

## See also

- [BackTrackarr](BackTrackarr.md)
- [Title pages](Title-Pages.md)
- [Calendar](Calendar.md)
- [Managing libraries](Managing-Libraries.md)

---

[All help pages](README.md)
