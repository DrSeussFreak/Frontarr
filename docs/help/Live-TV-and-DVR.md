# Live TV and DVR

If your Plex server has a TV tuner with a guide set up, Frontarr shows live TV and lets you record. **Live TV** then appears in the menu, and **DVR** for people who may record.

## In plain words

- **Live TV** shows the guide: which programme is on which channel, and when.
- Pick a programme to watch it or record it.
- **DVR** shows what will be recorded, what was recorded and what failed.
- The owner can record. The owner can also let other people record.

## How to use it

### The guide

| What | Web | Mac | Android |
|---|---|---|---|
| Grid of channels and times | **Grid** | Yes | Yes |
| One channel, a day at a time | **One channel** | Click a channel | Hold a channel, **This channel’s list** |
| Move in time | Day buttons, **Earlier**, **Now**, **Later** | Same | Same |
| Show only some | Everything, Favourites, Films, Sport, News, New episodes, Set to record | Same | Same |
| Search | **Find a show or film** | Same | Same |
| Favourite or hide channels | **Your channels…** | Same | Same, or hold a channel |

The web grid shows 6 hours and starts about half an hour before now. A red line marks now. Favourite channels come first. Your favourites and hidden channels are yours alone. Channels cannot be renamed.

### Watching

Choose a programme that is on now and press **Watch**, or tap the channel. It uses one of the tuners until you stop. You can change the quality without losing the channel. If every tuner is busy, Frontarr says Plex could not tune the channel.

On the web, the live player has no full seek bar; the left and right keys move within what has already arrived.

### Recording

In the programme window:

- **Record this one** (or **Record the rest** if it has started) records at once with Plex's usual settings.
- **Record the series…** asks for your choices first.
- **Skip this one** leaves out one episode of a series.
- **Don’t record** or **Stop recording the series** removes it. What is already recorded stays.
- **Change the series…** changes the choices.

Plex may only be able to record a single showing and not a series. Frontarr then says so.

### The choices

| Choice | Options |
|---|---|
| Which episodes | New and repeats, or New only |
| Channel | Any channel, or one |
| Time of day | Any time, or one |
| Start early, End late | Minutes, 0 to 180 |
| How many to keep | All of them, or a number |
| Delete after watching | Never, or a choice |
| Under **More choices** | Picture (HD when there is one, or HD only), Adverts (as the DVR is set, leave them in, cut them out, or mark them), record even if it has started, swap for a sharper copy |
| Where it goes | Library and folder |

### The DVR page

Tabs: **Recording now**, **Scheduled**, **Series rules**, **Recorded**, **Failed**. It also shows how many tuners are recording and warns when recordings clash.

- **Clashes:** when there are more recordings at once than tuners, **Other showings** finds another time. On the web it then asks whether to skip the one that clashes. The Mac and Android skip it for you.
- **Priority:** in **Series rules**, move a rule up or down. When two clash, the higher one records.
- **Rule state:** Active (something is planned), Waiting (nothing planned, but episodes in the last year), Old (nothing for over a year). Old rules can be removed together.
- **Failed:** shows what Plex says went wrong, with **Find another showing**.
- **Recorded:** the last 30 days, up to 60 items.

### Who may record

The owner always may. The owner can tick other people under **Who else can record**, on the web DVR page's **Series rules** tab. They use the owner's DVR and can set, change and remove recordings. Others can watch and browse the guide only, and **DVR** is left out of their menu (in the apps from Android 0.2.70 and Mac 0.2.35).

## Details

- The guide reaches as far ahead as Plex has listings, at most about three weeks.
- How far ahead Plex has listings is slow to find out, so the guide never waits for it. The server remembers the last answer, also over a restart, and checks again once an hour behind the scenes. The very first guide after a new setup may show only today; the other days are there the next time it opens.
- The open guide refreshes every 5 minutes when no window is open.
- The server keeps Plex's listings for a few minutes, because they are Plex's slowest answer and rarely change. Listings under 3 minutes old are shown as they are. Up to 30 minutes old they are still shown at once and fetched again behind the scenes. So a change to the listings in Plex can take a few minutes to show. What is set to record is always asked fresh.
- While someone has used the guide in the last two weeks, the server fetches the listings every 15 minutes, from an hour back to eight hours ahead, so that the guide opens without waiting for Plex.
- On Android a channel has no previous, next or running time. Back 10 and forward 30 seconds stay: they work within what has been received.
- To build the guide the server asks Plex for the channels, the listings and what is set to record, all at the same time, so the guide takes as long as the slowest of them and not all of them added up.
- Recordings are Plex's own. Frontarr asks Plex to set them up, and Plex records.
- Bedtime applies to live TV. See [Playing and resume](Playing-and-Resume.md).
- The Calendar with [BackTrackarr](BackTrackarr.md) also shows recordings.
- Server routes: `GET /api/guide`, `POST /api/tune`, `GET /api/recordings`, `POST /api/record`, `POST /api/unrecord`, and `/api/dvr/…`. See [API: live TV and DVR](API-Live-TV-and-DVR.md).

## Limits

- Needs a tuner and DVR set up in Plex. Frontarr does not set these up.
- With no connection to the server there is no live TV.

## Where it is in the code

`web.go`, `media.go`, `dvr.go`, `dvr_test.go`, `guidedays_test.go`, `gridkept_test.go`, `web/dvr.js`, `DVR.swift`, `Browse.swift` (the Mac guide), `Guide.kt`, `Dvr.kt`.

## See also

[Calendar](Calendar.md), [Playing and resume](Playing-and-Resume.md), [App differences](App-Differences.md)

---

[All help pages](README.md)
