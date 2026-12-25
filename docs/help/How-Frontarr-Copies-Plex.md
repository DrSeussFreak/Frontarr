# How Frontarr Copies Plex

Frontarr keeps its own copy of your Plex library so that pages open quickly and lists can do things Plex can't. Copying only reads from Plex.

## In plain words

- A full look happens every 6 hours.
- Every two minutes Frontarr also picks up what you did in other Plex apps.
- What you do in Frontarr (watching, rating and so on) is written to Plex.
- If Plex is off, some of those changes wait and are sent later.
- Each person has their own copy of watched state and ratings, made with their own sign-in.

## How to use it

In the web app, open **Plex copy** in the sidebar. It shows the progress, **Last complete copy**, any problems, and counts of what was copied.

| Button | What it does | Who |
|---|---|---|
| **Copy changes now** | Looks again and fetches full details only for new or changed titles | anyone signed in |
| **Copy everything again** | Reads every title's full details again (posters already kept are not downloaded again) | owner |

Only one copy runs at a time. No matching page was found in the Mac or Android apps.

## Details

### What is copied

In this order:

1. Libraries. If Plex lists none, nothing is changed.
2. Whether there is live TV.
3. Films, shows, seasons, episodes, artists, albums, tracks and photos.
4. Other servers you added. See [Plex servers and addresses](Plex-Servers-and-Addresses.md).
5. Removal of things you can no longer see, only if everything was read.
6. Full records (including skip markers and chapters), only for new or changed titles.
7. Collections and playlists, including smart ones. Photo playlists are left out. A smart list becomes editable in Frontarr only if Frontarr can show the rules give the same titles; otherwise Plex's own rule keeps running it.
8. Your watchlist, up to 50 titles at a time, and fewer if Plex refuses that many.
9. Play history (owner only; after the first time, only new plays).
10. Posters of films, shows, seasons, albums and artists. It stops after 50 failures.

Lists you edited or hid in Frontarr are left alone. The copy's result shows in Activity.

A copy counts as soon as the libraries are in (after step 5). From then on the two-minute check and Plex's live events work for that person, even if a later part, such as a playlist, can't be read. The Plex copy page then says what went wrong. If Frontarr is restarted before the rest is done, it copies again about a minute after it starts.

During **Copy everything again**, **Full records kept** starts at 0 and counts up as they are read again.

### Timings

| What | When |
|---|---|
| Full copy | A person whose last copy or attempt is more than 6 hours old gets one, and so does one whose copy a restart cut short. Frontarr checks every minute. |
| Reading back from other Plex apps | Every 2 minutes |
| After an incoming webhook or a Plex live event | A short, targeted look: about 3 seconds (playback), 4 seconds (Plex says done), 20 seconds (new items), and 45 seconds then 4 minutes (*arr apps) |

The two-minute read-back takes, in each film, TV and music library, the 60 titles most recently viewed and the 60 most recently rated. Other changes, such as something removed from a list or marked unwatched long ago, wait for the 6-hour copy.

The short look for new items reads the 100 most recently added in each library and copies the ones it does not know. It is skipped while a full copy is running.

See [Webhooks](Webhooks.md) and [Live updates](Live-Updates.md).

### What Frontarr changes on Plex

| Change | Notes |
|---|---|
| Your place and playing state | Plex shows the device as, for example, Frontarr · Mac |
| Watched and unwatched | |
| Ratings | |
| Remove from Continue | |
| Audio and subtitle choice | |
| Playlists and collections | including a Plex copy of some smart playlists |
| Live TV tuning and recordings | See [Live TV and DVR](Live-TV-and-DVR.md) |
| Editing details, posters, matching, deleting files | See [Editing metadata and posters](Editing-Metadata-and-Posters.md) |
| Library management | See [Managing libraries](Managing-Libraries.md) |

The copy here is updated at once, so your own screens do not wait.

### When Plex is off

If Plex can't be reached, watched marks, ratings and your place (not the reports during playing) are kept and sent later, oldest first. Only the newest of each is kept.

- A waiting change is dropped if the title was watched somewhere else since (ratings are not dropped for this).
- A place at 90% or more counts as watched.
- Changes wait up to 30 days.
- A sign-in refused by Plex, or a title that no longer exists, is not queued.

This is the server waiting for Plex. A device waiting for the server is described in [Changes made offline](Changes-Made-Offline.md).

### Stored pictures

Pictures are resized by Plex and kept in the `images` folder: posters 400×600, stills 480×270, background art 1280×720, photos 1920×1440. Four are fetched at a time, and nothing over 20 MB is kept. A new picture in Plex gets a new name, so the old one is never shown by mistake.

### Lists kept ready

The answer for the lists page is kept ready. When a list changes, only that list is worked out again, at once. The rest is refreshed in the background after 30 seconds. All of it is worked out again when you refresh the page, or when a library is hidden or shown. It is also kept in the database, so a restart doesn't mean working out every list again.

### Other answers kept ready

- **Continue watching:** Plex's last answer, also after a restart. See [Home screen](Home-Screen.md).
- **Up next:** the series that have something next are kept until anyone watches something or an episode is added, changed or removed. Then they are worked out again on the next look.
- **What BackTrackarr says** about hidden libraries and names to show: its last answer, also after a restart. See [BackTrackarr](BackTrackarr.md).

So Home, Up next and Search do not wait for Plex or BackTrackarr once each has answered once. `nowait_test.go` checks this.

## Limits

- The copy is not instant for changes made elsewhere.
- Copying uses each person's own Plex access, so people see only what Plex lets them see. A limit changed in Plex holds here from that person's next copy: see [Signing in and people](Signing-In-and-People.md#plexs-limits-apply-here).
- For anyone but the owner, an empty list of libraries from Plex is believed (nothing is shared with them any more) and their copy empties. For the owner it is treated as a fault at Plex and nothing is changed.
- Frontarr needs Plex to play.

## Where it is in the code

| Part | File |
|---|---|
| The copy | `copy.go` |
| The 6-hour schedule | `main.go` (`copyOften`) |
| Read-back and waiting changes | `tracking.go` |
| Short looks | `hooks.go` (`lookSoon`), `live.go` |
| Lists kept ready | `listcache.go` |
| Continue watching and Up next kept ready | `continue.go`, `upnext.go` |
| Pictures | `images.go` |
| Mirrored smart playlists | `mirror.go` |

## See also

- [Live updates](Live-Updates.md)
- [The device's own copy](The-Devices-Own-Copy.md)
- [Data folder and database](Data-Folder-and-Database.md)
- [Smart playlists](Smart-Playlists.md)

---

[All help pages](README.md)
