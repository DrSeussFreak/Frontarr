# Smart Playlists

A smart playlist fills itself from rules you choose, such as "unwatched comedies under 100 minutes". As your library changes, so does the list. A smart collection works the same way.

## In plain words

You say what you want. Frontarr finds it. You can sort it, limit it, and keep it on Plex.

## How to use it

Choose **New smart playlist** or **New smart collection**.

1. Pick a starting point from **Start from:** if you like.
2. Choose the kind of title, and set the rules. On the web you can fill in the sentence "Show me …", and open **More rules** for more.
3. Choose the order, and how many titles (leave empty for all).
4. Watch the preview count ("… titles right now").
5. Name it, choose where to keep it, and save.

### Starting points

Unwatched films, Next episodes, Under 2 hours, Best rated (100), Added lately (last 30 days), 90s comedies, By an actor, Not watched for a year.

### Kinds of title

Films, TV series, episodes, films and TV together, films, series, seasons and episodes together, artists, albums and songs. In a mixed list, a rule can apply to every kind, or only to films, series, seasons or episodes.

### Rules

Choose **all rules** or **any rule**, and use groups for both at once.

| Group | Fields |
| --- | --- |
| Titles | Title, original title, show or artist, album, description, studio, network, edition, first letter, library, collection, label |
| What it is | Genre, age rating, suitable from age, country, year, decade, release date, length, season, number, number of episodes, number of seasons |
| People | Actor, director, writer, producer |
| Ratings | Critic, audience, my rating, IMDb, TMDB, Rotten Tomatoes, popularity (music), date I rated it |
| My watching | Watched, in progress, percent watched, unwatched episodes, times watched, last watched, times skipped (music), on my watchlist |
| Picture | Resolution, height, HDR, HDR format, Dolby Vision, HDR10+, video format |
| Sound and subtitles | Sound language and format, speakers, Dolby Atmos, subtitle language and format, has subtitles |
| Music | Mood, style, release format, album type |
| File | Date added, date changed, size, bitrate, file type, folder or file name, versions, not matched by Plex, file missing |

Text can be "contains", "does not contain", "is", "is not" or "starts with". Numbers can be "at least", "at most", "more than" and so on. Dates can be "in the last", "not in the last", "after" and "before".

A value Plex does not have (such as an unknown year) never matches. Episodes use their show's genres and people.

### Order and limit

You can sort by newest added, title, rating, year, episode order, longest since watched, shuffled, your own order, and many more. A second order can break ties.

**Only unwatched** hides a title once you watch it. It comes back to the same place if you mark it unwatched. A half-watched title stays.

### After it is made

Open the list to **Leave out** titles you don't want. They go to **Left out**, where you can **Bring back** them. You can drag titles into your own order. You then choose where new titles go: the end, the start, or next to their series.

## Details

### Lists copied from Plex

Frontarr keeps Plex's own filter. If it can turn it into editable rules that find exactly the same titles, you can edit them. If not, Plex's own filter is run each time the list is opened. If Plex cannot run it, you see what it gave last time.

If you edit a list that came from Plex, you choose **Change it only in Frontarr** (Plex copies then stop updating it) or **Change it on Plex too**.

### Keeping a list on Plex

A list saved on Plex must be films, episodes or songs, of one kind, from one library, and Plex's filter must find exactly the same titles. If not, you are told "Plex can't hold these rules…" and can change them or save it only in Frontarr.

Some Frontarr-only video lists (mixed, own order, Only unwatched, or with titles left out) are also kept on Plex as an ordinary playlist named "Name (Frontarr)". This is on by default. You can **Stop keeping it on Plex** or **Keep it on Plex too**.

- Frontarr checks every minute and asks Plex about once every 10 minutes unless something changed.
- Changes made to that playlist in Plex are put back.
- If it is deleted in Plex, you can **Make it again**.
- Only titles from one server, no songs.

### Limits

- Up to 200 rules, and groups only a few levels deep.
- Dates in rules use the time zone set in **Customize**.

Routes: `GET /api/smart`, `GET /api/smart/values`, `POST /api/smart/preview`, `POST /api/lists`.

## Where it is in the code

`smart.go`, `mirror.go`, `copy.go`, `web.go`, `web/app.js`, `Lists.swift`, `Lists.kt`

## See also

[Playlists and collections](Playlists-and-Collections.md), [Libraries](Libraries.md), [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md)

---

[All help pages](README.md)
