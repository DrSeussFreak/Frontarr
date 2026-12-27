# Search

Search finds titles, people, music and books. You can also describe what you want in plain words, such as "90s comedies under 2 hours".

## In plain words

Type part of a title, or the start of an actor's or director's name. Only what you are allowed to see is found.

## How to use it

### Ordinary search

- **Web:** choose **Search** in the menu (or press `/`). Type and press Enter.
- **Mac and Android:** results appear as you type.

It looks at films, shows, episodes, artists, albums and tracks. It does not look for seasons or photos. Matches that start with your words come first. Episodes and tracks come after. Everything that matches is listed, however much it is.

On the web, clicking a name in a title page's cast searches for it.

**Select** ticks several of the titles found, to add them to a list or edit them together (see [Libraries](Libraries.md)).

### Plain words

Under the search box, press **Read it as plain words**. It is read on your server, with no AI.

| You can say | For example |
| --- | --- |
| Length | "under 2 hours", "over 90 minutes", "short" (1 h 30 or less), "long" (2 h 30 or more) |
| Years | "after 2015", "before 1990", "the 90s", "1999" |
| Kind | "films", "movies", "shows", "series", "tv" |
| Watched | "unwatched", "unseen", "new", "watched", "seen" |
| Genre | "comedy", "funny", "horror", "scary", "sci-fi", "cartoons", "documentary", "family", "western" and more |
| Order | "best", "top", "recent", "latest" |
| Picture | "4k" |

The page shows what it understood ("Looking for: …") and which words it left out. Only films and shows from your own server are searched. Everything that matches is listed, the best first.

### Having AI read it

If BackTrackarr is connected, you can press **Have AI read it** for harder requests (countries, languages, people). It tries Gemini first, then OpenAI. Claude is used only if the owner (the Plex account that owns the Plex server) says yes to **Use Claude this once**, for that one question. Other people cannot say yes.

### Voice and shortcuts

- **Android:** "Play … on Frontarr" and search requests from the system open Frontarr. Long press the app icon for shortcuts: continue, search, live TV and downloads. Google connects its Assistant abilities only for apps in its Play Store; the shortcuts work everywhere.
- **Mac:** Siri, Shortcuts and Spotlight can play a title, continue watching, open a title or page, search, find with plain words, and pause. They are refused if the app is locked, signed out, or cannot reach the server.

## Details

- Routes: `GET /api/search` and `GET /api/ask`.
- Android voice requests wait until you are signed in and unlocked, and are dropped after 2 minutes.
- On a device using its own copy (no server), search is by title only.

## Not yet checked on real devices

- Siri, Shortcuts and Google Assistant have not been tried.
- Search in the Android app has not been looked at on a phone.
- Plain words read by AI through BackTrackarr has not been confirmed to work. It needs a BackTrackarr new enough to offer it.

## Where it is in the code

`web.go`, `ask.go`, `web/app.js`, `Voice.kt`, `Players.kt`, `Shortcuts.swift`, `Browse.swift`, `Pages.kt`

## See also

[Libraries](Libraries.md), [Keyboard shortcuts](Keyboard-Shortcuts.md), [BackTrackarr](BackTrackarr.md)

---

[All help pages](README.md)
