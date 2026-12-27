# Libraries

A library is one collection from your Plex server, such as your films or your music. Each library has its own page where you can browse, sort and filter it.

## In plain words

Pick a library in the menu. Scroll through it, change the order, or narrow it down. Your choices are remembered for each library, just for you.

## How to use it

### Kinds of library

Films, shows, music, audiobooks and photos. Photos work differently (see [Photos](Photos.md)). Libraries hidden from you do not appear at all.

### The top of the page

- **Show** picks what is listed: films; shows or episodes; artists, albums or tracks; or authors, books or parts. There is also **Folders**.
- **Sorted by** changes the order.
- **Shuffle** plays it in random order (not for audiobooks).
- **Filters** narrows the list.
- **Select** lets you pick several titles at once (see below).
- **Manage library** is for people allowed to manage it (see [Managing libraries](Managing-Libraries.md)). On the web and Android it is under **More**, with **Then sort by…** for a second sort (shown in the row once you have chosen one).
- The count shows how many titles match.

### Long lists

Every list is there at its full length from the start: libraries, music, search, playlists, collections, photos and books. There is no "Show more". The scroll bar and the letter strip can take you anywhere in it at once.

Titles and posters load just ahead of your scrolling, and only near what is on the screen, so a library of 50,000 titles scrolls like a small one. A poster that does not come is asked for again by itself until it does.

### Selecting several titles

Press **Select** in a library, in [Search](Search.md) or in a [list](Playlists-and-Collections.md). It works on the web, the Mac and Android, not on a TV and not in **Folders**. Each poster gets a tick instead of opening, and a bar at the bottom says how many are chosen:

- **Add to list…** adds them all to a list, or makes a new one. Titles already there are skipped and counted.
- **Edit together…** (owner only) changes some details of all of them. See [Editing details and posters](Editing-Metadata-and-Posters.md).
- **Select all** ticks the whole list, also what you have not scrolled to: up to 5,000 titles.
- **Clear** takes the ticks away. **Done** ends selecting, as do **Esc** on the Mac and the web and Back on Android.

What is ticked stays ticked when you scroll it away. On the Mac and Android, the ticks are taken away when you change the filters, the order or the search words. On the web and the Mac, **Shift**-click ticks everything from the last one to this one.

### Filters

Quick picks come first. For music: Genre and Decade. For films: Watched, In progress, Genre, Decade, Age rating, Resolution, Sound language and On my watchlist. For shows: Watched, In progress, Genre, Decade, Age rating, Network and Number of seasons.

For more, choose **Show titles matching** all filters or any filter, then **Add a rule** or **Add a group**. **Clear filters** removes them. **Save as a smart playlist** keeps them (see [Smart playlists](Smart-Playlists.md)).

### The letter strip

A strip down the side jumps through a long list. Click or drag it, and a large letter shows where you are. Typing a letter also jumps when the list is sorted by title.

What the strip shows depends on the order:

| Sorted by | Strip shows |
| --- | --- |
| Title or show name | # and A to Z |
| Year or release date | Years |
| A rating | Whole numbers, such as 7+ |
| Date added, changed, watched or rated | Months, or years if it covers more than 3 years |
| Anything else | No strip |

### Folders

**Folders** shows the library the way the files are arranged on disk. A title Plex has but Frontarr has not copied yet says so ("Not in Frontarr's copy yet"). On the web, Back and Forward work inside folders.

## Details

- Titles load 100 at a time (`GET /api/items`).
- Up to 200 filter rules.
- The folder view is read from Plex at that moment, up to 5,000 entries (`GET /api/folders`). It is not from Frontarr's copy.
- When no server answers and a device uses its own copy, you can sort only by title or date added, and filters are not used (see [The device's own copy](The-Devices-Own-Copy.md)).

## Where it is in the code

`web.go`, `marks.go`, `smart.go`, `folders.go`, `media.go`, `web/app.js`, `Browse.swift`, `Folders.swift`, `Strip.swift`, `Pages.kt`, `Folders.kt`, `Strip.kt`

## See also

[Search](Search.md), [Title pages](Title-Pages.md), [Smart playlists](Smart-Playlists.md), [Managing libraries](Managing-Libraries.md)

---

[All help pages](README.md)
