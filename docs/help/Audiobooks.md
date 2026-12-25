# Audiobooks

Frontarr plays audiobooks from two places: audiobook libraries in Plex, and Audiobookshelf. They look and behave a little differently.

## In plain words

- **Plex:** a Plex music library that is set up for audiobooks shows as books, by author.
- **Audiobookshelf:** if the owner has connected it in [BackTrackarr](BackTrackarr.md), its libraries appear in Frontarr's menu.
- Either way, your place is remembered.

## How to use it

### Audiobooks from Plex

Frontarr treats a Plex music library as audiobooks when it uses the audnex agent, or its name or agent mentions "audiobook". The views are Authors, Books and Parts.

On a book: **Play**, **Carry on** or **Start over**. A speed control is offered. There is no Instant mix and no lyrics. Started books appear in Home's **Continue listening** row (up to 20).

Frontarr keeps your place itself, for each person, because Plex does not.

### Audiobooks and podcasts from Audiobookshelf

If it is not set up, Frontarr says the owner connects it in BackTrackarr, under Settings, with its address and API token. It then shows up by itself. If its library has the same name as a Plex library, it is called just **Audiobookshelf** in the menu and on its page. If several of its libraries clash with Plex names, each is called "Audiobookshelf: " followed by its own name. A library whose name is free keeps it. (Android from 0.2.55, Mac from 0.2.21, and the web app.)

A book library has the tabs **Books** and **Series**. You can sort by title, author, newest first, year or longest first, show everything, started, not started or finished, and search. Podcast libraries list shows and episodes.

On a book page: **Play**, **Carry on at** your time, or **Listen again**; **Start over**; **Mark finished** or **Mark not finished**; your bookmarks (you can play from them, not change them); and chapters.

| What | Web | Mac and Android |
|---|---|---|
| Player | Its own bar with chapter back and next chapter, −15 s, +30 s, speed 0.8× to 3×, sleep timer | The files play in the music player as a queue |
| Speed | 0.8× to 3× | 0.8× to 2× |
| **Carry on listening** row in a library | Yes | Not there |

### A book that is in both

When the same book is also in a Plex library, the page offers **Play the Plex copy**. Each copy keeps its own place. Frontarr matches them by title (ignoring things like "(Unabridged)" and a leading "the") and author.

## Details

- Frontarr never talks to Audiobookshelf itself and never holds its token. Everything goes through BackTrackarr, including the sound and the covers.
- The token belongs to one person, the owner. The owner's place is kept in Audiobookshelf, so its own apps carry on where you stopped. Everyone else's place is kept in Frontarr, for each person.
- The only thing written to Audiobookshelf is the listening place, including finished or not.
- The web player reports your place every 15 seconds. A book counts as finished within 5 seconds of the end. Less than 30 seconds in does not count as started.
- What BackTrackarr reports is kept for up to 3 minutes, so a change in Audiobookshelf may take a moment to show.
- Bedtime stops Audiobookshelf sound too.
- Server routes start with `/api/abs`.

## Limits

- Frontarr does not download anything into Audiobookshelf. A podcast with no downloaded episodes shows none.
- Ebooks are not read here. See [Books and comics](Books-and-Comics.md).

## Where it is in the code

`abs.go`, `abs_twins.go`, `abs_test.go`, `web/abs.js`, `media.go`, and the Mac and Android apps.

## See also

[Music](Music.md), [BackTrackarr](BackTrackarr.md), [Connections and arr apps](Connections-and-Arr-Apps.md), [Home screen](Home-Screen.md)

---

[All help pages](README.md)
