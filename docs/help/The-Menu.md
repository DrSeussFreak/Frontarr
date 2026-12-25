The menu is the list of pages down the side of Frontarr: the sidebar on the web and the Mac, the drawer on a phone. Since Android 0.2.57 and Mac 0.2.23 it is in groups by kind of media, the same in all three apps.

## In plain words

Home and Search are at the top. Under them are groups, one for each kind of thing you have, each with a small heading. Click or tap a heading to fold the group away or open it again. A group with only one thing in it shows just that thing, with no heading. Settings is always the last thing in the menu.

## The groups

| Group | What is in it |
|---|---|
| (no heading) | **Home**, **Search** |
| **Movies** | every film library |
| **TV** | every show library |
| **Live TV** | **Live TV**, **DVR** |
| **Books** | audiobook libraries from Plex and from Audiobookshelf, together |
| **Music** | every music library |
| **Photos** | every photo library |
| **Other libraries** | a library of any other kind |
| **Playlists** | **Watchlist**, **Playlists**, **Smart lists**, **Collections**, and any list you pinned |
| **Discover** | **For you**, **Explore**, **Requests**, and **Add titles** (owner only) |
| **Yours** | **Notices**, **History**, **Calendar**, **Your year**, **Year in BackTrackarr**, **Reports**, **Downloads**, **Watch together**, **Remote** |
| **Manage** (owner only) | **Activity**, **Connections**, **Queue and calendar**, **Checkup**, **Libraries**, **Plex copy**, **Webhooks** |
| (bottom) | **Settings** |

You only see what applies to you. A group with nothing in it for you is not shown. Not every app has every page: **Explore**, **Add titles** and **Plex copy** are on the web, **Webhooks** is a menu entry on the Mac and Android (on the web it is in Settings). See [App differences](App-Differences.md).

**Manage** starts folded. Which groups are folded is yours and is the same everywhere: fold **Manage** on the Mac and it is folded on the web and on your phone too, within a moment if they are open. Each person has their own, also on a shared device. With no connection the app remembers the change and sends it when the server is back; the newest change wins. (Before Android 0.2.62 and Mac 0.2.27 each device remembered its own; what your device had was carried over once.) A folded group whose page you are on is highlighted, and on the web a folded **Yours** shows the number of unread notices.

Below the groups are **Edit menu**, **Refresh Frontarr** (Frontarr reads Plex again; nothing is scanned) and, for the owner, **Scan Plex libraries** (Plex looks for new files). See [Managing libraries](Managing-Libraries.md#two-kinds-of-refresh) for the difference.

## Names that look alike

- **Your year** is your own year from the play history Frontarr copies from Plex. **Year in BackTrackarr** (called **Year in review** before) is BackTrackarr's page, for the owner. They read different records, so both stay. See [Year in review](Year-in-Review.md).
- **Calendar** (in **Yours**) is BackTrackarr's calendar. **Queue and calendar** (in **Manage**) is what Sonarr, Radarr and the like are fetching and when their releases are due. See [Calendar](Calendar.md) and [Connections and arr apps](Connections-and-Arr-Apps.md).
- **Smart lists** was called **Smart playlists** in the Mac and Android menus.

## Arranging it

1. Choose **Edit menu** under the groups.
2. **Move an entry anywhere**, also into another group:
   - The **up and down arrows** beside an entry move it one place. At the edge of its group it goes on into the next group. On the web, Alt with the up or down arrow key does the same for the entry you are on.
   - **Move to…** (web), **⋮** (Android) or **⋯** (Mac) sends an entry straight to any group, also one that is empty and so not shown.
   - **Drag** an entry: on the web onto any entry of any group; on the Mac and Android inside its group.
   - Home and Search stay at the top, and Settings at the bottom.
3. **Move a whole group** with the arrows beside its name; on the web you can also drag the name. This works for a group with one entry too, so TV can come before Movies.
4. Type a new name in an entry's box to rename it.
5. **Hide** takes an entry out of the menu (on Android and the Mac it is in the entry's ⋮ or ⋯ menu). It appears under **Hidden** with a **Show** button.
6. **Reset** puts everything back the way it came: order, groups, names and hidden entries.

**Leaving the editor.** **Done** is always in sight: in a bar at the top of the editor on the web and the Mac, and under the list on Android. On the Mac there is a second **Done editing the menu** at the foot of the sidebar, and Escape or Return leaves; on the web Escape leaves; on Android, Back leaves.

An entry you moved into another group stays there. A library added later lands in the group for its kind. A group with nothing in it is not shown, and a group with one entry shows that entry without a heading.

Your order, groups, names and hidden entries are yours and follow you to every device, within a moment if the other app is open. An app older than Android 0.2.64 or Mac 0.2.29 doesn't know about moved groups: it shows the menu its old way, and arranging the menu there can undo them. On the web and the Mac you can also choose **Icons only**; that and the width are kept on the device.

A hidden entry can still be opened: **Settings**, then **Menu**, lists what is hidden, each with a way to open it and a **Show** button.

## Pinned lists

Open a playlist or collection and choose **Pin to menu**. It is added at the end of **Playlists**. Remove it with **Unpin from menu** or with ✕ in **Edit menu**. See [Playlists and collections](Playlists-and-Collections.md).

## What changed from the old menu

- For one version (Android 0.2.56, Mac 0.2.22) all libraries, Live TV and DVR were in one group called **Library**, and the lists were under **Lists**. They are now split by kind, and **Lists** is called **Playlists**.
- The menu used to be one long list in any order you liked. An order saved before is still used, inside each group. Nothing is lost.
- You could make your own groups and dividers. Those are gone; the fixed groups replace them. What was saved for them stays in your settings but is not shown.
- The web's settings page was called **Customize**. It is **Settings** now, like in the apps.

## For developers

The table of groups is in one file per app, each with its own test: `web/menu.js` (`tests/menu_test.js`), `apps/android/.../MenuGroups.kt` (`MenuGroupsTest.kt`) and `apps/apple/Frontarr/MenuGroups.swift` (`apps/mac/check-menu.sh`). Change all three together. The tests check that every entry lands in exactly one group, that an older saved order still shows every entry, and that owner-only entries never show for anyone else. Entry ids never change: the saved order (`side.order` in a person's settings) is a flat list of ids. A library is placed by its kind (movie, show, artist, audiobook, photo); anything from Audiobookshelf goes to Books. Folded groups are the setting `menuShut` (`{at, shut}`) in the person's settings on the server; the server keeps the newest (`shared.go`) and tells the person's other open apps with a `prefs` line on `/api/events`.

Related pages: [Settings](Settings.md), [Home](Home-Screen.md), [Web app](Web-App.md), [Mac app](Mac-App.md), [Android app](Android-App.md).
