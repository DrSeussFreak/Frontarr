# Checkup

Checkup is a page that finds things worth fixing in your libraries. There are also a few command-line checks for testing the server against Plex. The page is for the owner only.

## In plain words

Checkup looks through Frontarr's copy of your library and lists:

- films you have more than once
- episodes missing from the middle of a season
- videos with a small picture
- titles with no subtitles

It only reports. It does not delete or change anything.

## How to use it

1. Open **Checkup** in the sidebar (web and Mac) or in the menu (Android). The web page is titled **Library checkup**.
2. Choose **Duplicates**, **Missing episodes**, **Low quality** or **No subtitles**.
3. Choose a library under **Library**, or keep **All libraries**.
4. Select a title to open its page.

If there is nothing to report it says **Nothing found. All good here.**

## Details

### What each check does

| Check | What it lists |
|---|---|
| **Duplicates** | Films with the same Plex match, or the same name and year, in one library or several. Also films and episodes with more than one file. Each copy shows its size, such as 1080p or 4K. |
| **Missing episodes** | Gaps between episodes you have, season by season. Specials are not counted. |
| **Low quality** | Films and episodes smaller than 720p, the worst first, grouped by library. |
| **No subtitles** | Films and shows with no subtitles at all, in any language. A show says how many of its episodes lack them. |

- Only your own film and TV libraries are checked. Libraries shared by other people and audiobook libraries are left out. For **Missing episodes** only TV libraries are offered.
- At most 500 results are shown. The page then says how many there are in all.
- A very long list of missing numbers in one season is shortened after 30.
- **No subtitles** only counts titles whose full record has been copied. The page says how many are not checked yet. See [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md).
- Plex is not asked. The answer is as fresh as the copy.

The server route is `GET /api/checkup?kind=duplicates|missing|quality|subtitles&section=<library>`.

### The command-line checks

These are different. They test the server against your real Plex server. Run them where the server's data is, for example `docker exec frontarr /frontarr check`. Somebody must have signed in first. The owner's sign-in is used.

| Command | What it does |
|---|---|
| `frontarr check` | Starts a converted film (the newest one), a music track (the newest) and, if you have a tuner, the first live channel. It reads a little of each and stops them. It prints **ok** or **FAILED** for the film and the channel, and the answer code and size for the track. |
| `frontarr filters` | For each library, lists Plex's filters and sorts, and which ones Frontarr has or lacks. |
| `frontarr rules` | Turns your smart lists, then one trial rule for each filter, into Plex searches and prints how many titles come back. Nothing is changed on Plex. |
| `frontarr probe /path` | Prints what Plex answers at a path. Tokens, secrets, passwords, sign-in fields, file paths, addresses and summaries are left out, and long lists are shortened. |

`check` really plays: Plex converts a little video, and the live test uses a tuner for a moment. Do not run it while you need every tuner.

The output of `probe`, `filters` and `rules` can include your titles and library names. Read it before you share it.

## Limits

- **Missing episodes** cannot see episodes after the last one you have in a season, or a whole season you do not have.
- Checkup does not fix anything. Fix duplicates and missing subtitles in Plex or in the download apps. See [Editing metadata and posters](Editing-Metadata-and-Posters.md) and [Connections and the *arr apps](Connections-and-Arr-Apps.md).

## Not yet checked on real devices

- The Checkup page in the Android app has not been looked at on a real phone.

## Where it is in the code

- `checkup.go`, `check.go`, `filters.go`, `probe.go`
- `web/app.js` (`checkup`)
- `apps/apple/Frontarr/Checkup.swift`
- `apps/android/app/src/main/java/com/drseussfreak/frontarr/Checkup.kt`

## See also

- [Libraries](Libraries.md)
- [Managing libraries](Managing-Libraries.md)
- [Server settings and environment](Server-Settings-and-Environment.md)
- [Troubleshooting](Troubleshooting.md)

---

[All help pages](README.md)
