# History Activity and Reports

Three things look back at what happened. Activity shows what the server is doing now. Reports show viewing over time. Your play history is what both your year and other features draw on.

## In plain words

- **Activity** is for the owner (the Plex account that owns the Plex server).
- **Reports** need [BackTrackarr](BackTrackarr.md). Everyone sees their own. The owner sees everyone. **Reports** is left out of the menu for someone BackTrackarr doesn't let see history, or doesn't know (in the apps from Android 0.2.70 and Mac 0.2.35).
- **History** in the menu is BackTrackarr's own page, for the owner.

## How to use it

### Activity (owner)

It refreshes every 5 seconds while open. It shows:

- **Playing now**: who, on what, whether it is **Direct**, **Direct stream** or **Converted**, and how far in. **Stop** ends a stream. You can type a message the person sees. Stopping needs Plex Pass.
- What Plex is working on, recordings, downloads from your arr apps, and any copying from Plex.
- **History**: what Frontarr itself saw. You can search it, and filter by **Everything**, **Playing**, **Sign-ins**, **Stopped by you**, **Webhooks sent**, **Plex copy** and **Problems**.

The history starts fresh each time Frontarr starts. It keeps the last 500 entries.

### Reports

Choose **Reports** in the menu. Pick the dates (**Last 7 days** up to **All time**, or your own). The owner can also pick a person.

Panels: **When**, **By person**, **By library**, **Most watched**, **By device**, **Time of day and day of the week**, **Direct or converted**, **Never watched**, **Added** and **Storage**.

On the web, **Arrange panels** moves or hides them. **Save as a new dashboard** keeps a set of dates and panels under a name. **Save as CSV** saves a panel for a spreadsheet; the Mac and Android apps can save CSV files too.

### History (owner)

With BackTrackarr connected, **History** opens BackTrackarr's page. It is read-only here. It works on the web, Mac and Android.

## Details

- Plex has no list of starts and stops to ask for. Frontarr looks every 2 minutes, and every few seconds while Activity is open, so times are that exact.
- The play history is copied from Plex, newest first. After the first full copy, only new plays are read.
- BackTrackarr works out reports and decides who sees what. Libraries hidden from you are left out. A BackTrackarr that is too old says so.
- "Direct or converted" counts only streams BackTrackarr has noted.
- Routes: `GET /api/activity`, `POST /api/activity/stop`, `GET /api/reports`.

## Where it is in the code

`activity.go`, `copy.go`, `reports.go`, `web/reports.js`, `web/app.js`, `Activity.swift`, `Reports.swift`, `Activity.kt`, `Reports.kt`, `BackTrackarr.swift`, `BackTrackarr.kt`

## See also

[Year in review](Year-in-Review.md), [Calendar](Calendar.md), [BackTrackarr](BackTrackarr.md)

---

[All help pages](README.md)
