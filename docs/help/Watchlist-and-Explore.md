# Watchlist and Explore

The watchlist is the list of things you want to watch. Explore shows what is trending, popular and coming on services such as Trakt, so you can find new things to add.

## In plain words

Your watchlist comes from your Plex account. Frontarr copies it. To change it, change it in Plex.

Explore needs [BackTrackarr](BackTrackarr.md). It is on the web app only.

## How to use it

### Watchlist

Choose **Watchlist** in the menu. Titles you do not have show as not in your library. Frontarr cannot add to or remove from your Plex watchlist.

The library filters and smart playlists can use it: **On my watchlist**.

The owner (the Plex account that owns the Plex server) with BackTrackarr connected also sees **BackTrackarr watchlist**. That one can be changed here (see [Playlists and collections](Playlists-and-Collections.md)).

### Explore (web)

1. Choose **Explore** in the menu.
2. Pick a service. One that is not set up shows "(off)".
3. Pick a list, then **Films** or **Shows**, or use the search box.
4. Scroll. The next titles load by themselves as you near the end.

A ✓ means you have it. A ★ means it is on the watchlist. Click a title to see its scores and description. Depending on what you are allowed:

- **Open in your library**
- **Add to watchlist** / **Take off the watchlist** (BackTrackarr's watchlist, not Plex's)
- **Request it** (asks Seerr for it, through BackTrackarr)
- **Ask for this** (a request to the owner, when requests are on)
- **On …** (the service's own page)

### Where your watches go (web)

This page shows which services BackTrackarr sends your plays to. Open it from **Connections**. It shows each service and whether it is connected. The owner can retry failed items with **Try the failed ones again**.

The owner can also turn off **Frontarr tells BackTrackarr about finished plays too**. It is on by default. It catches plays Plex does not report, such as a download watched away from home. BackTrackarr does not count a play twice.

## Details

- The sources are Plex Discover, Trakt, Simkl, AniList, MyAnimeList and TMDB, all through BackTrackarr. BackTrackarr holds the keys.
- Frontarr only adds whether you have a title, using the libraries you can see. It matches by IMDb, TMDB or TVDB id, or by exact name and year.
- Posters are passed through your server, only from those services' picture servers.
- A finished play is reported at 90 percent, for films and episodes.
- Who may request or change the watchlist is decided by BackTrackarr.
- Routes: `/api/explore/...`, `/api/watches`.

## Where it is in the code

`explore.go`, `posters.go`, `btlists.go`, `copy.go`, `web/explore.js`

## See also

[Playlists and collections](Playlists-and-Collections.md), [BackTrackarr](BackTrackarr.md), [Notices, requests and notifications](Notices-Requests-and-Notifications.md)

---

[All help pages](README.md)
