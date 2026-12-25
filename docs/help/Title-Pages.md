# Title Pages

Every film, show, season, episode, artist and album has its own page. It tells you about the title and holds the buttons to play it and act on it.

## In plain words

Click a poster to open its page. From there you can play, mark as watched, rate it, add it to a list and more. Which buttons you see depends on the kind of title and on whether you are the owner (the Plex account that owns the Plex server).

## How to use it

### What the page shows

Poster, year, age rating, length, studio, picture size and your own rating. Then badges (such as HDR and Dolby Atmos), scores from IMDb, Rotten Tomatoes and TMDB, links to those sites, a description, genres, who directed it and who is in it. On the web, clicking a cast name searches for that person.

For a show: **Episodes**, with a **Season** picker (and **Specials**). For an artist: the albums. For an album: the songs. Further down are **Trailers and extras** and **More like this**.

### Buttons

The row is the same on the web, the Mac and Android: the main action first, a few common ones beside it, and the rest under **More**, in this order.

| Button | Where | What it does |
| --- | --- | --- |
| **Play** / **Resume** | In the row | Plays it. For a show, plays the episode you are due |
| **Download** | In the row | A film or episode (see [Downloads and offline play](Downloads-and-Offline-Play.md)) |
| **Mark as watched** / **Mark as unwatched** | In the row | Works on a film, episode, season or whole show |
| **Add to a list** | In the row (music: under More on the web and the Mac) | A playlist or collection |
| **Shuffle**, **Instant mix** | In the row, for music | An album's or artist's songs; songs like these |
| **Start over** | More | From the beginning |
| **Shuffle episodes** | More | A show's episodes |
| **Remove from Continue** | More | Takes it off Continue watching |
| **My rating** | More (Android: in the row) | **Not rated**, or 1 to 10 of 10 |
| **Share** (Mac: **Copy a link**), **Play on another device** | More | See [Watch together](Watch-Together.md) |
| **Ask for this** | More | When requests are on (on the Mac from 0.2.31) |
| **Play next**, **Add to queue** | More, for music (Mac, Android) | Into the music queue |
| **File details** | More | What the file holds. It can also **Find subtitles** |
| **Edit…** | More | Owner only (see [Editing metadata and posters](Editing-Metadata-and-Posters.md)) |
| **Refresh details** | More (web) | Owner only: Plex downloads the poster and details again |
| **Smart playlist like this** | More (web) | A smart playlist of the same genre |

Before Android 0.2.65 and Mac 0.2.30 more of these sat in the row, and **Refresh details** was called **Refresh**.

A music album shows **Play** or **Carry on**.

### Extras for the owner

With [BackTrackarr](BackTrackarr.md) connected, the owner sees an **Auto-delete** box on films and shows. The owner may also see boxes for Sonarr and Radarr (see [Connections and arr apps](Connections-and-Arr-Apps.md)).

On the web, when BackTrackarr is connected, a few more scores are added.

## Details

- **Rating:** saved to Plex. If Plex is away, it is kept and sent later. BackTrackarr and any webhooks are told.
- **Watched:** sent to Plex. If Plex is away, it is kept and sent later, and marked here meanwhile. Your other devices update.
- **Cast:** up to 20 names are read; the apps show 10.
- **Extras** come from Plex. **More like this** is worked out from Frontarr's copy: shared genre, actors and directors, up to 20.
- File paths are not sent to the page.
- Server routes: `GET /api/title/{key}`, `GET /api/more/{key}`, `POST /api/rate/{key}`, `POST /api/watched/{key}`.

"Who has it" (who has downloaded what) is not part of title pages. It is on the Downloads page.

## Where it is in the code

`web.go`, `shared.go`, `media.go`, `web/app.js`, `Browse.swift`, `Pages.kt`

## See also

[Playing and resume](Playing-and-Resume.md), [Playlists and collections](Playlists-and-Collections.md), [Home screen](Home-Screen.md)

---

[All help pages](README.md)
