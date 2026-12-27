# Playlists and Collections

Playlists and collections are lists of titles. Frontarr copies the ones you have in Plex, and lets you make your own.

## In plain words

A **playlist** is a list you play in order. A **collection** is a group of titles that belong together. A **smart** list fills itself from rules (see [Smart playlists](Smart-Playlists.md)). The **watchlist** is what you want to watch (see [Watchlist and Explore](Watchlist-and-Explore.md)).

You choose where a new list is kept: on Plex, so every Plex app has it, or only in Frontarr.

## How to use it

### Finding lists

The menu has **Playlists**, **Collections**, **Smart lists** and **Watchlist**. Lists are grouped by Music, TV, Movies, Audiobooks, Photos, Mixed and Empty. Each group has **Play all** and **Shuffle** buttons.

### Making one

Press **New playlist** or **New collection** (the Mac and Android have a **New** button). Give it a name and choose **Where to keep it**:

| Choice | Meaning |
| --- | --- |
| **On Plex, so every Plex app has it** | Needs at least one title |
| **Only in Frontarr** | You can mix anything |
| **In BackTrackarr, shown here too** | Collections only, owner with BackTrackarr, films and shows |

A collection on Plex holds one kind of title from one library. Adding a show or an album to a playlist adds all its episodes or tracks.

### Adding titles

On a title page choose **Add to a list**. Or press **Select** in a library, in Search or in another list, tick several, then **Add to list…**. You can make a new list right there. Titles already in the list are skipped, and you are told how many. See [Libraries](Libraries.md) for more about Select.

### Using a list

- **Resume**, **Carry on** or **Play** starts from your place. **Start over** forgets your place, for this list only.
- **Play all** and **Shuffle** play the whole list. Shuffle does not move your place.
- **Only unwatched** is for lists with rules.
- **Edit** (or **Arrange or leave out** for a smart list): drag or use the arrows, **Remove**, **Add titles**. This works anywhere in the list, however long it is.
- **Show on Home** puts it on your [Home screen](Home-Screen.md). On the web, **Pin to menu** adds it to the menu, under **Playlists**.
- **Rename** and **Delete**.

**Play all**, **Shuffle**, **Only unwatched** and **Edit** are in the row. **Start over**, **Edit rules**, **Show on Home**, **Pin to menu**, **Rename** and **Delete** are under **More**, in that order, on the web, the Mac and Android.

### Removing a list

| List | What happens |
| --- | --- |
| Made in Frontarr | Deleted. Its copy on Plex, if it has one, too |
| Copied from Plex or BackTrackarr | **Hide** only hides it here, so the next copy does not bring it back |
| **Delete from Plex** | Gone from every Plex app. This cannot be undone. The titles themselves stay |

## Details

### What is written back to Plex

Changes to a list that lives on Plex are made on Plex first, then copied back. Only the Plex server's owner can change collections. Otherwise you see "Plex didn't allow that. Only a server's owner can change its collections." Moving titles in a Plex collection switches it to custom order.

Lists only in Frontarr stay in Frontarr.

### BackTrackarr lists

With [BackTrackarr](BackTrackarr.md) connected, its watchlist and lists appear for the owner. Films and shows only. Only the owner can change them. Changes are queued, and the two are synced every 5 minutes. You cannot move titles, rename or delete those lists here. A title not found in your libraries shows as not in your library.

### Limits

- A list name can be up to 200 characters.
- Up to 500 titles can be added at once.
- A list page shows the first 5,000 titles.
- Smart lists cannot have titles added or moved by hand in the usual way ("This list fills itself. Change its rules instead.").
- Plex's own watchlist is changed in Plex.

### Routes

`GET /api/lists`, `GET /api/list/{id}`, `POST /api/lists/new`, `POST /api/list/{id}/edit`, `DELETE /api/list/{id}`, `GET /api/lists/play`.

## Where it is in the code

`lists.go`, `playlists.go`, `listcache.go`, `btlists.go`, `web.go`, `web/app.js`, `Lists.swift`, `Lists.kt`

## See also

[Smart playlists](Smart-Playlists.md), [Watchlist and Explore](Watchlist-and-Explore.md), [Home screen](Home-Screen.md), [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md)

---

[All help pages](README.md)
