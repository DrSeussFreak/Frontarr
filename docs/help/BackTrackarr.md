# BackTrackarr

BackTrackarr is the owner's other app. It keeps history and statistics, makes suggestions, and manages the download apps. When you pair it with Frontarr, those things appear inside Frontarr.

## In plain words

Frontarr works on its own. BackTrackarr adds more:

- **For you** suggestions.
- **Auto-delete**: files are deleted after the people you choose have watched them.
- BackTrackarr's **History**, **Calendar** and **Year in BackTrackarr** inside Frontarr.
- [Notices and requests](Notices-Requests-and-Notifications.md).
- One shared set of [connections to Sonarr, Radarr and others](Connections-and-Arr-Apps.md).
- Discord channels for [Webhooks](Webhooks.md).

Playing never waits for BackTrackarr. If it is down, you can still watch.

## Pairing

Pairing is done on the **web** only, on the **Connections** page, by the owner.

### Let Frontarr find it

1. Frontarr looks for BackTrackarr on your network and says "Found BackTrackarr at …". Press **Pair**. If nothing is found, type its address under **Address of BackTrackarr** and press **Pair with this address**.
2. Frontarr shows a six-digit code.
3. Press **Open BackTrackarr to allow**, and allow Frontarr there. Check that the code is the same.
4. The page says **Paired with BackTrackarr**.

The request runs out after 10 minutes. You can also start from BackTrackarr: its admin chooses Pair there, Frontarr's page opens, and it pairs by itself. A BackTrackarr too old to pair says so; update it, or use an API key.

### Or paste an API key

Open **Connect with an API key instead**. Give the home address, an away address if you have one, and an API key made in BackTrackarr under Settings → API keys.

To change or remove it later, open **Change the key, or disconnect**. An empty key box keeps the saved key.

## Addresses, and finding it again

Under **Addresses** you see BackTrackarr at home and away, and this Frontarr at home and away from home. **Change addresses**, then **Save addresses**. Frontarr also tells BackTrackarr.

Home is tried first, and away when home does not answer. After that, away is tried first for 2 minutes.

If BackTrackarr moves, Frontarr finds it again:

- It checks 90 seconds after starting, then every 15 minutes, that the home address still works.
- If not, it asks over the away address, or searches the network.
- It only accepts a BackTrackarr that takes the saved key.
- **Find BackTrackarr again now** does this at once.

**Open BackTrackarr's Frontarr page** takes you to BackTrackarr's side of the pairing.

## When it stops answering

Frontarr checks every 15 minutes. After three misses in a row the owner gets "BackTrackarr isn't answering", and later "BackTrackarr is back". The Connections box says since when. Changes made meanwhile are kept and sent when it returns.

The box also says whether BackTrackarr can reach Frontarr. BackTrackarr needs that for its own Play in Frontarr and Health features.

## For you

A **For you** page in web, Mac and Android, for everyone, when BackTrackarr is connected.

- Tabs for **Movies** and **Shows**.
- Suggestions are for the BackTrackarr person whose name matches your Plex name (capitals and spaces do not matter). Otherwise BackTrackarr's default is used.
- Each says whether it is already in Plex, with ratings, where it streams, and why it was suggested.
- The owner can press **Add to Radarr** or **Add to Sonarr**. BackTrackarr does the adding.
- People allowed to make requests see **Ask for this** (web and Android; the Mac does not have it).

## Auto-delete and keep

On a film or show page, the owner sees **Auto-delete** (web, Mac, Android).

- Turn on **Delete after watching** and tick who has to watch it first.
- Choose **Then wait**: how long after watching.
- For shows, **Delete the whole show when finished** takes the show out of Sonarr with every file, once everyone ticked has watched every episode and the show has ended. Until then no episode is deleted unless **Delete after watching** is also on.
- For shows, with a newer BackTrackarr, **Always keep the newest N episodes** (0 to 500; 0 means none).
- Anything in a Plex playlist stays, when BackTrackarr is set that way.
- Each Sonarr or Radarr copy has its own setting.
- If auto-delete is switched off in BackTrackarr, the box says nothing is deleted until it is on.
- **Nothing is sent until you press Save.** Flipping the switch or ticking a name only changes what is on screen.

The box is plain about what BackTrackarr really holds (Android from 0.2.54, Mac from 0.2.20, and the web app):

- After any change it says "Not saved yet" until you save.
- After saving, it reads the rule back from BackTrackarr and shows that. If BackTrackarr left someone out because it does not know them, the notice names them.
- A refusal is shown in plain words, for example "Tick who has to watch it first."
- If BackTrackarr cannot be read, the box says so with **Try again**, instead of showing nothing.
- If BackTrackarr does not find the title in Radarr or Sonarr, the box says auto-delete cannot be set for it here.

Once BackTrackarr has deleted every file of a title, the title leaves Plex and so leaves Frontarr too. The rule itself stays in BackTrackarr.

The waits offered differ:

| App | Choices |
|---|---|
| Web | Straight away, 1 hour, 6 hours, 1 day, 3 days, 1 week, 30 days |
| Mac and Android | Straight away, minutes and hours up to 1 day, or **Custom…** |

Below, a list shows what is waiting to be deleted, with a date or "at the next check". **Keep** stops one from being deleted. **Allow again** undoes that.

## BackTrackarr's pages inside Frontarr

The owner gets **History**, **Calendar** and **Year in BackTrackarr** in the sidebar (web, Mac, Android). They are read-only views of BackTrackarr's pages. Search boxes that only look things up work.

The Calendar has **← Earlier**, **Today**, **Later →**, **Month**, **Week** and **★ Only mine**, and includes planned Plex recordings. The web draws a grid. The Mac and Android apps show a list of days that have something on them.

## Watching BackTrackarr's backups

The Connections box says when BackTrackarr last backed up. It warns if none of the backups passed its check, or if a backup is overdue (later than one and a half times its interval, plus an hour). Owner only. Nothing shows if BackTrackarr is too old or not answering.

## Lists from BackTrackarr

BackTrackarr's watchlist and lists appear among the owner's lists.

- They are copied in soon after starting and every 5 minutes.
- A change made in Frontarr shows at once and is sent to BackTrackarr, again until it is taken. The newest change wins.
- A list deleted in BackTrackarr disappears.
- Only the owner can change them. Films and shows only.
- You cannot reorder, rename or delete them in Frontarr.
- You can make a new collection that is kept in BackTrackarr.

See [Playlists and collections](Playlists-and-Collections.md) and [Watchlist and Explore](Watchlist-and-Explore.md).

## Hidden libraries

If BackTrackarr hides a library from a person, Frontarr leaves it out of everything it shows them, and refuses to open it: "You don't have access to that." Frontarr refreshes this about every 3 minutes. The last answer is kept, also after a restart, so a hidden library stays hidden when BackTrackarr is away. The owner never has hidden libraries.

## Other things that use it

- **Explore**, **Reports** and your downloads list. See [Downloads and offline play](Downloads-and-Offline-Play.md).
- "Have AI read it" on title pages.
- Audiobookshelf features. See [Audiobooks](Audiobooks.md).
- People's names: BackTrackarr's "Name to show" is used.
- Ratings and watched marks are reported to BackTrackarr at once, cleared ratings too.
- The owner's ratings go the other way too: one given in BackTrackarr, or in another Plex app that BackTrackarr hears about, shows here within a second or two. Other people's show at the next two-minute look.
- Discord status. See [Settings](Settings.md).

## The work report

The server can report its own background jobs at `GET /api/work` (owner only): copying libraries (every 6 hours and when Plex says something was added), watched and progress both ways (every 2 minutes), listening to Plex, smart playlists (every minute), BackTrackarr lists (every 5 minutes) and the BackTrackarr link check (every 15 minutes). It also says whether the server runs on its own or inside the Mac app.

At present no app shows this report on screen.

## What works without BackTrackarr

Playing, libraries, direct connections to the download apps, [webhooks](Webhooks.md) to ntfy, Discord or elsewhere, and Frontarr's own [notifications](Notices-Requests-and-Notifications.md).

## Details

- The key is kept on the server only. Apps and browsers never get it.
- Pairing also gives BackTrackarr a key that lets it read from Frontarr as the owner, not change anything.
- Searching for BackTrackarr tries the usual names and addresses, then the addresses on small private networks, on port 8787.
- A device showing its own copy because no server answers has no BackTrackarr pages. See [The device's own copy](The-Devices-Own-Copy.md).
- Connecting and pairing can ask for the lock. See [The lock](The-Lock.md).

## Where it is in the code

`backtrackarr.go`, `btklink.go`, `btkcurrent.go`, `btkpair_test.go`, `btcenter.go`, `btlists.go`, `btbackups.go`, `ownwork.go`, `hide.go`; `web/arr.js`, `web/app.js`; `BackTrackarr.swift`, `ForYou.swift`; `BackTrackarr.kt`, `ForYou.kt`, `Center.kt`, `Checkin.kt`.

## See also

- [Connections and the *arr apps](Connections-and-Arr-Apps.md)
- [Notices, requests and notifications](Notices-Requests-and-Notifications.md)

---

[All help pages](README.md)
