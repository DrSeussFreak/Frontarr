# Calendar

The calendar shows what is airing or coming out, day by day. There are two of them: BackTrackarr's Calendar, and the list in **Queue and calendar**.

## In plain words

Both are for the owner (the Plex account that owns the Plex server). Both depend on apps such as Sonarr and Radarr to know what is coming.

## How to use it

### Calendar (needs BackTrackarr)

Choose **Calendar** in the menu, on the web, Mac or Android. It appears when [BackTrackarr](BackTrackarr.md) is connected.

- **← Earlier**, **Today**, **Later →**
- **Month** or **Week**
- **★ Only mine**: only shows you watch and titles on your watchlist

Items marked ★ are yours. "✓ ready" means you already have it. If Live TV recording is set up, your scheduled recordings appear on the same days.

The web draws a grid. The Mac and Android list the days that have something, and today. Choosing an item looks for it in your library (the web runs a search; the apps open the title or say it is not in Plex yet).

If BackTrackarr has no Sonarr or Radarr, the page says to connect one there.

### Queue and calendar

Choose **Queue and calendar**, then **Calendar**. This uses the apps connected to Frontarr itself: Sonarr, Radarr, Lidarr and Readarr (see [Connections and arr apps](Connections-and-Arr-Apps.md)). It lists what is due from yesterday to 30 days ahead, monitored items only.

## Details

- BackTrackarr's calendar is read from BackTrackarr when you open it (`GET /api/backtrackarr/page`). The recordings come from Frontarr (`GET /api/recordings`).
- The **Queue and calendar** list uses `GET /api/arr/list/calendar`.

## Where it is in the code

`backtrackarr.go`, `arrfull.go`, `web/app.js`, `web/arr.js`, `BackTrackarr.swift`, `BackTrackarr.kt`, `Arrs.swift`, `Arrs.kt`

## See also

[Live TV and DVR](Live-TV-and-DVR.md), [BackTrackarr](BackTrackarr.md), [History, activity and reports](History-Activity-and-Reports.md)

---

[All help pages](README.md)
