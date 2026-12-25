# Managing Libraries

The owner can look after Plex's libraries from Frontarr: scan, refresh, rename, change folders and settings, add and delete. These change your real Plex server.

## In plain words

- "Scan" looks for new, moved or removed files.
- "Refresh" downloads posters and descriptions again.
- Deleting a library removes it from Plex, with its watch history. Your files stay on disk.
- Only the owner can do these things, and only on their own server, not on servers shared with them.

## How to use it

### All libraries

Open **Libraries** (sidebar on web and Mac, menu on Android).

- **Scan all libraries**
- **Choose libraries…**
- **Add a library** (web: a section on the page; Mac and Android: **Add a library…**)
- **Manage** next to each library

## Two kinds of refresh

There are two, and they do different things.

| | What it does | Who |
|---|---|---|
| **Refresh Frontarr** | Frontarr reads Plex again, now, so every screen shows how things are: libraries, lists, what you watched, your ratings. It also drops the answers the server keeps for a while and tells your open apps to reload. The owner's also asks BackTrackarr to bring its own copy up to date. **Plex is asked to scan nothing** and nothing in Plex changes. | Anyone signed in, for their own copy |
| **Scan Plex libraries** (called "Refresh libraries" before Android 0.2.63 and Mac 0.2.28) | Plex looks through its folders for new, moved and removed files. | The owner |

Use **Refresh Frontarr** when Plex already has something and Frontarr doesn't show it yet. Use **Scan Plex libraries** when a file is on the disk and Plex itself doesn't have it yet.

**Refresh Frontarr** is in the menu, below the groups, and in **Settings → Connections**, in the same place on the web, the Mac and Android. Its box says when it last ran, shows the steps while it runs, and then what it found: how many titles are in your copy and how many are new or gone. Only one runs at a time for you. Frontarr reads Plex by itself every six hours and whenever Plex says something changed, so this is for the moments in between.

If BackTrackarr is paired, the box also says how BackTrackarr's own reading is going. An older BackTrackarr doesn't know how: the box then says **BackTrackarr couldn't be refreshed: update it**, and Frontarr's own refresh is still done.

On Android, pulling down from the top and **↻ Refresh** in the menu are a third, lighter thing: they only ask the Frontarr server again for the page you are on.

**Scan Plex libraries** in the sidebar or menu opens a box where you tick libraries (**All** or **None**). On the web, **Also download posters and details again** does the slow, full version, which can take hours.

### One library

Choose **Manage library** on the library's page, or **Manage** in the list.

| Job | What it does |
|---|---|
| **Scan for new files** | Finds titles you added, moved or removed. |
| **Refresh all metadata** | Downloads posters, descriptions and ratings again. Can take hours. Asks first. |
| **Analyze files** | Reads picture and sound details of each file again. |
| **Empty trash** | Forgets titles whose files are gone. Asks first. |

Press **Start** beside a job. While something runs, you see its name, the percentage and **Stop**.

Lower down:

- **Name**, then **Save**
- **Folders**, then **Save folders**
- **Settings in Plex**: Plex's own settings for the library
- **Delete library…**: type the library's exact name to confirm. It cannot be undone.

If a drive is disconnected, connect it before you use **Empty trash**, or its titles are removed with their watch history.

### Adding a library

1. Give it a name.
2. Pick a kind: **Films**, **TV**, **Music**, **Photos** or **Other videos**.
3. Pick the language for titles and descriptions (not for **Other videos**).
4. Add folders. Use **Browse Plex’s folders…** (web), or type the path the way the computer running Plex sees it, such as `/data/movies`.
5. Choose **Add library**.

### One title

**Refresh** on a title, or **Refresh details** in the editor, asks Plex to fetch that title's details and pictures again. Locked fields stay. Only titles on your own server can be refreshed. See [Editing metadata and posters](Editing-Metadata-and-Posters.md) and [Title pages](Title-Pages.md).

### Copy from Plex again

That is a different thing: it updates Frontarr's copy and changes nothing in Plex. See [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md).

### Hiding libraries

- **Edit menu** hides a library from your own menu. This only tidies the menu. See [Libraries](Libraries.md).
- When BackTrackarr is connected, it can hide libraries from a person who is not the owner. Frontarr then leaves them out of Home, search, lists and suggestions, and refuses to open them. Frontarr asks BackTrackarr again after about 3 minutes. See [BackTrackarr](BackTrackarr.md).

## Details

- After a job, Frontarr checks every 5 seconds until Plex has been quiet twice (for up to 6 hours), then copies the changes.
- After one title's refresh, it waits up to about two minutes for Plex to finish, then copies it again.
- Folders must be full paths. A library needs at least one, and can have at most 50.
- A name can be up to 200 characters.
- A deleted library is also removed from Frontarr's copy and menus.
- **Browse Plex’s folders…** reads Plex's own folder list and changes nothing.
- A library that is gone from Plex gives **That library isn't on your Plex server any more.**
- If [The lock](The-Lock.md) asks before risky things, library changes ask. Refreshing one title does not.

Routes: `/api/libraries`, `/api/libraries/scan`, `/api/libraries/browse`, `/api/library/{id}`, `/api/refresh/{key}`. See [API: owner tools](API-Owner-Tools.md).

## Limits

- Libraries on servers shared with you can't be managed.
- The settings offered are the ones Plex itself lists for that library.
- The strip of letters, years or ratings beside long lists is not part of managing libraries. See [Libraries](Libraries.md).

## Where it is in the code

| Part | File |
|---|---|
| Manage, add, delete, scan, refresh | `manage.go` |
| Folder browser | `browse.go` |
| Libraries hidden by BackTrackarr | `hide.go`, `btcenter.go` |
| Mac | `apps/apple/Frontarr/Libraries.swift`, `Refresh.swift`, `Browse.swift` |
| Android | `Libraries.kt`, `Manage.kt`, `Refresh.kt` |

## See also

- [Libraries](Libraries.md)
- [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md)
- [Checkup](Checkup.md)
- [The lock](The-Lock.md)

---

[All help pages](README.md)
