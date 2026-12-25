# Home Screen

Home is the first page you see. It is made of rows of posters, such as what you are part way through and what was added lately.

## In plain words

Each person has their own Home. Changing yours changes nothing for anyone else. The server saves your choices, so they follow you to your other devices.

A row with nothing in it is not shown.

## How to use it

### The rows

In the order they come unless you move them:

| Row | What is in it |
| --- | --- |
| **Continue watching** | What you are part way through |
| **Up next** | The next episode or film for you |
| **New movies** | The films added most recently |
| **New TV** | The shows that got an episode most recently, newest first. One card for each show, however many episodes came; under the name it says which episode is the newest (for example "S1 E2 · The Sorting Hat"). The card opens the show. |
| **Continue listening** | Audiobooks you are part way through |
| **New in** (library name) | The newest albums in each music or audiobook library |
| A playlist or collection | Only if you put it on Home |

**For you** is not a row on Home. It is its own page (see below).

### Continue watching

This is the list Plex keeps, with anything you started in Frontarr that it lacks. Music is never in it. Audiobooks have their own row.

To take something off:

- On the web, right-click it (or long press) and choose **Remove from Continue**.
- On the Mac, right-click it and choose **Remove from Continue**.
- On Android, long press it (or press the Menu button on a TV remote).
- On its title page, choose **Remove from Continue**.

It comes back by itself when you play it again.

### Up next

Up next is worked out from what you have watched:

- the episode after the last one you watched
- new episodes of series you follow
- the next film in a collection made only of films (2 to 40 titles)

Choose **Not now** to hide one (for an episode, this hides the whole series). It comes back when you watch more of it, or a new episode arrives.

### Choosing, ordering and hiding rows

- **Web:** open **Settings**, then **Home rows**. Use the arrows to move a row and **Hide** or **Show**. Only rows that have something in them are listed.
- **Mac:** press **Change** on a row on Home and choose **Move this row up** or **Move this row down** (from 0.2.32). Or open Settings, then **Home rows** (under **Menu**): use the arrows beside a row or drag it, and the switch to show or hide it. Every row Home has is listed, new ones too. A row that is empty today keeps its place for when it is back.
- **Android:** press **Change** on a row on Home (on a TV, long press a poster and choose **Change this row**) and choose **Move this row up** or **Move this row down** (from 0.2.67). Or open Settings, then **Home**: use **Up**, **Down** and the switch.

### Changing one row

Press **Change** on the row. On the Mac and Android the same menu also moves the row up or down on Home. On a TV, long press a poster and choose **Change this row**.

| Setting | Choices |
| --- | --- |
| **Poster size** | Small, Medium, Large, Very large |
| **Show only** | **Not watched yet** |
| Genre | **Any genre** or one genre |
| Decade | **Any decade** or one decade |
| Library | **Any library** or one library |
| **Sorted by** | As it comes, Newest added, Title, Year, Release date, Rating, Last watched, Length |
| **Reverse the order** | Turns the order round |

**Put this row back as it was** undoes all of it. **Hide this row** takes it off Home. **See all** opens the full list.

There are no separate genre rows. Genre is a filter you set on a row.

### Putting a playlist or collection on Home

Open the list and choose **Show on Home**. **Take off Home** removes it. No list is on Home until you put one there. If you had hidden a row with the same name, adding the list shows it again.

### For you

**For you** appears in the menu when the server is connected to BackTrackarr (see [BackTrackarr](BackTrackarr.md)). It shows suggestions under **Movies** and **Shows**: **Already in Plex**, and **Not in Plex yet**.

The owner (the Plex account that owns the Plex server) can press **Add to Radarr** or **Add to Sonarr**. On the web and Android, others can press **Ask for this** when requests are turned on. The Mac app has no **Ask for this** there.

## Details

- Continue watching comes from Plex's own list. Home does not wait for Plex: it shows Plex's last answer, with everything you watched since, and asks Plex again behind it. If the new answer is different, the page is told and draws the row again.
- Only when Plex has never answered yet, or when you refresh the page yourself, does Home wait, for 2 seconds at most.
- Plex is also asked every 10 minutes, so the row is current when you open Home. If Plex has been away for more than a day, Frontarr uses its own copy.
- What you mark watched or unwatched, or take off a row, shows on the next look, whatever Plex's last answer said.
- Continue watching can also include titles in progress on servers shared with you.
- **Remove from Continue** also tells Plex, for films and episodes. It is not sent for books.
- Continue listening holds up to 20 books.
- Up next holds up to 40. A series not watched for a year drops out, unless a new episode arrived in the last 90 days. Specials are never picked as next by themselves.
- A row sends 30 posters at first and 60 more at a time as you scroll.
- Up to 30 lists can be on Home. After that you see "Home has 30 lists already. Take one off first."
- Server routes: `GET /api/home`, `GET` and `POST /api/home/row`, `GET /api/home/genres`, `GET /api/upnext`, `DELETE /api/continue/{key}`, `DELETE /api/upnext/{key}`, `POST /api/list/{id}/home`, `GET /api/backtrackarr/recs`.
- On Google TV and Fire TV, some rows also go to the TV's own home screen (see [Android app](Android-App.md)).

## Where it is in the code

`web.go`, `homerows.go`, `continue.go`, `upnext.go`, `web/app.js`, `HomeRows.swift`, `HomeRows.kt`, `ForYou.swift`, `ForYou.kt`

## See also

[Playlists and collections](Playlists-and-Collections.md), [Title pages](Title-Pages.md), [Playing and resume](Playing-and-Resume.md), [BackTrackarr](BackTrackarr.md)

---

[All help pages](README.md)
