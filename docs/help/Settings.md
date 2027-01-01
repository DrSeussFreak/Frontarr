# Settings

This page lists the settings in the web, Mac and Android apps, and where each one is kept.

## In plain words

There are three kinds of setting:

- **Yours:** kept on the server for your account. It follows you to every device.
- **This device:** kept only on the phone, Mac or browser you are using.
- **Everyone:** set by the owner for the whole server.

Settings save by themselves. The page is called **Settings** in every app (the web called it **Customize** before); it is the last entry in [the menu](The-Menu.md). The Mac has a **Settings** page and a Settings window (Command-comma); the window has the nine sections below as its tabs. Android has **Settings**.

## The nine sections

Since Android 0.2.58 and Mac 0.2.24 the page has the same nine sections, in the same order, in every app. On the web, the buttons at the top of the page jump to a section.

| Section | What is in it |
|---|---|
| **Account and sign-in** | who is signed in, **Accounts**, **Sign out**, the Plex servers shared with you, saving your settings to a file and loading them (web, Mac), **Reset everything** (web), **Use another server** (Android) |
| **Appearance** | theme, your own themes, text and poster size, language, the **Easier to use** ticks (web) |
| **Playback** | play the next one by itself, **Still watching?**, video quality, sleep timer, music quality and loudness (Android), bedtime for children (owner; web, Mac), keyboard shortcuts (web), keys and remote (Android) |
| **Downloads and offline copy** | **Download quality**, a way to the Downloads page, **Plex copy** (web), how much room kept pictures may take (Mac) |
| **Menu** | what is hidden from the menu, the way to **Edit menu**, the rows on Home |
| **Notifications** | the way to Notices, BackTrackarr's notices on the phone (Android), **Let BackTrackarr do the notifying** (owner, web), **Discord status**, webhooks (owner) |
| **Lock and PIN** | the lock: PIN, password, fingerprint or passkey |
| **Connections** | **Refresh Frontarr** (reads Plex again; nothing is scanned: see [Managing libraries](Managing-Libraries.md#two-kinds-of-refresh)), Frontarr's own addresses (Mac, Android), Plex's addresses (owner), the way to the Connections page (owner), time zone and backup (owner; web, Mac) |
| **About** | the app's version and **What's new** (Mac, Android), **Open at login** (Mac), and the address Frontarr is reached at, home or away |

What moved: **Download quality** was on the Downloads page. That page now shows what is chosen, with a way to Settings. On the web, **Discord status** was at the very bottom and is now under Notifications. On the Mac, the lock was under Account and the time zone under General. No saved value was changed.

## Looks

| Setting | What it does | Web | Mac | Android | Kept |
|---|---|---|---|---|---|
| **Theme**, your own themes, follow light or dark | colours. See [Themes and language](Themes-and-Language.md) | yes | yes | yes | Yours |
| **Accent colour** | changes the highlight colour | yes | picker not shown | picker not shown | Yours |
| **Text** size (80 to 180%) | size of the writing | yes | no | no | Yours |
| **Posters** / **Poster size** | size of posters | slider 90 to 300 | slider 90 to 300 | Small, Medium, Large, Very large | Yours |
| **Language** | the language of Frontarr's own words | yes | yes | yes | This device |

## Easier to use (web only)

| Setting | What it does | Kept |
|---|---|---|
| **Easier-to-read text** | more space between letters, words and lines | Yours |
| **Bigger highlight** | thicker outline on what is selected | Yours |
| **Underline links** | links do not depend on colour | Yours |
| **Less motion** | turns off fades and smooth movement | Yours |

## Playing

| Setting | What it does | Where | Kept |
|---|---|---|---|
| **Play the next one by itself** | episodes and playlists carry on after a countdown. On to start. | all | Yours |
| **Ask "Still watching?"** | Never, or after 2, 3 (to start), 4 or 6 in a row with nothing touched | web, Mac | Yours |
| **Video quality** | Best or Original, 1080p, 720p, 480p | all | Yours |
| **Sleep timer** | pauses after a set time or after this one | Mac, Android settings; also in the players | This device, only while the app runs |
| Subtitle size, colour, backing, place | how text subtitles look | player options | Yours |
| Subtitle timing | earlier or later | player options | web: Yours; Mac and Android: this playback only |
| Sound delay | moves the sound | player options (web, Android) | This device |
| **Even loudness** | quiet speech up, loud parts down | web player | Yours |
| Music **Quality** | Original, or 320 to 96 kbps | music player | Yours |
| Music **Loudness** | as recorded, or even by song or album | music player | Yours |
| **Between songs** | fade, or leave the gap | web music player | Yours |
| Match the screen to the film | changes the screen's refresh rate. On to start on a TV. | Android player | Yours |
| Dolby and DTS untouched to a receiver | passes sound through. On to start. | Android player | Yours |

See [Playing and resume](Playing-and-Resume.md) and [Music](Music.md).

## Menu, Home and keys

| Setting | What it does | Kept |
|---|---|---|
| Menu | order inside each group, rename, hide. Arrange it on the menu itself with **Edit menu**; **Settings** → **Menu** lists what is hidden. See [The menu](The-Menu.md). | Yours |
| Folded groups of the menu | which groups are folded away | Yours: the same in every app |
| Menu width, icons only or full (web, Mac) | how wide the menu is | This device |
| **Home rows** | order and show or hide the rows on Home. Web: arrows and Hide. Mac: arrows, drag and switches (the arrows from 0.2.32). Android: **Up**, **Down** and switches. | Yours |
| **Keyboard shortcuts** (web) | change the letter keys. See [Keyboard shortcuts](Keyboard-Shortcuts.md) | Yours |
| Library views and filters | how each library is sorted and shown | Yours |
| Report boards | your own [report](History-Activity-and-Reports.md) layout | Yours |

## This device only

| Setting | What it does | Where |
|---|---|---|
| **Open at login, quietly** | the Mac app starts with no window when you log in, so downloads the owner removes are still deleted. macOS may ask you to allow it under Login Items. | Mac |
| **Keep pictures up to** | 250 MB, 500 MB, 1 GB (to start), 2 GB or 5 GB of posters. The oldest go first. **Clear** empties it. | Mac |
| Download quality | original or a smaller copy | **Settings**, under Downloads and offline copy, all |
| **Show BackTrackarr's notices on this phone** | off to start | Android |
| Audiobook speed, TV guide filter | remembered choices | where you use them |
| **What's new** | shows the news card again | Mac, Android |
| **Keys, remote and controller** | help on buttons | Android |

## Addresses and servers

| Setting | What it does | Where | Kept |
|---|---|---|---|
| **Frontarr addresses** | where this device finds Frontarr: **Home**, **Away**, **Home Wi-Fi**, and **Use** Automatic, Home only or Away only. **Change** tries each address first. **Put back** undoes the last change. | Mac, Android | This device |
| **Use another server** (Android), **Add a server…** (Mac) | connect to a different Frontarr | Android, Mac | This device |
| **Frontarr servers** | switch, sign out or remove servers this Mac has used | Mac | This device |
| **Plex addresses** | the server's home and away address for Plex | all, owner | Everyone |
| **Servers** / **Plex servers** | add or remove servers others shared with you | all | On the server |
| **Address for other devices** | shown when the server inside the Mac app is in use | Mac | information only |
| **Bring my setup from this Mac…** | copies theme, Home, download apps, webhooks and Plex addresses from the Mac's built-in server to another. **Put back** undoes it. | Mac, owner | Everyone |

See [Which way in](Which-Way-In.md) and [Plex servers and addresses](Plex-Servers-and-Addresses.md).

## Account

| Setting | What it does | Where |
|---|---|---|
| **Accounts** | switch who is watching, or add an account | all |
| **Keep me signed in as me** | this device opens as you until you sign out | Accounts box, all |
| **Lock…** | PIN, password or passkey. See [The lock](The-Lock.md) | all (on Android, under **Accounts**) |
| **Sign out** | sign out | all |
| **Show what I'm watching in Discord** | appears when BackTrackarr is paired. The owner picks the channel on the web. | all |

## Owner settings (for everyone)

| Setting | What it does | Where |
|---|---|---|
| **Bedtime** | children in your Plex Home cannot play between these times. Warning 5 minutes before. | web, Mac |
| **Time zone** | for dates in smart lists, bedtimes and the log | web, Mac |
| **Webhooks** | see [Webhooks](Webhooks.md) | all |
| **BackTrackarr pairing and addresses** | points to Connections. See [BackTrackarr](BackTrackarr.md) | web |
| Discord channel for watching now | where the status goes | web |
| **Back up Frontarr** | **Save a backup**, **Restore from a backup…**, **Undo the last restore**. No passwords, tokens, keys or addresses go in the file. | web, Mac |

## Keep a copy and reset (web and Mac)

- **Save my settings to a file** and **Load settings**. A file from one works in the other.
- **Reset everything** goes back to the original look and order. Themes you made stay.

## Details

- Your settings are stored on the server, one set per person.
- `POST /api/prefs` saves all of them at once; `POST /api/pref` changes one. The server does not limit the names to a fixed list: a single name may be 1 to 64 letters, digits, `_`, `.` or `-`, and the whole set may be up to 256 KB.
- Names the apps use: `theme`, `themeLight`, `themes`, `followDevice`, `accent`, `text`, `posters`, `spaced`, `bigfocus`, `underline`, `calm`, `autoplay`, `stillWatching`, `quality`, `zoom`, `subs`, `nightSound`, `musicQuality`, `evenMusic`, `musicFade`, `matchRate`, `passthrough`, `side`, `home`, `library`, `filters`, `keys`, `reports`.
- **Picture size** in the web player (whole picture, fill, zoom) is also kept as yours.
- On the Mac, the Settings pages ask for the lock when it is set to.
- A change made with no server reachable is kept and sent later. See [Changes made offline](Changes-Made-Offline.md).

## Not yet checked on real devices

- Settings changed while offline, and then sent, have been covered by tests but not tried on screen.

## Where it is in the code

`web/app.js`, `web/together.js`, `web/lock.js`, `web/keys.js`, `web/player.js`; `shared.go` (`savePrefs`), `later.go` (`savePref`); `Lists.swift` (`SettingsView`), `ServerSettings.swift`, `AtLogin.swift`, `Pictures.swift`, `Connection.swift`; Android `Pages.kt` (`SettingsPage`), `Connection.kt`, `PlayerMore.kt`.

## See also

- [Themes and language](Themes-and-Language.md)
- [The lock](The-Lock.md)
- [Backup and restore](Backup-and-Restore.md)

---

[All help pages](README.md)
