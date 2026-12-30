# Keyboard Shortcuts

You can drive Frontarr from a keyboard on the web, the Mac and Android. TV remotes and game controllers work too. Press **?** to see the list in the app.

## In plain words

- **/** searches.
- **G** then a letter goes to a page.
- While a video plays, **Space** pauses and the arrows skip.
- You can change the single-letter keys, on the web.

## Everywhere

| Do this | Web | Mac | Android keyboard |
|---|---|---|---|
| Search | **/** | **/** or **⌘F** | **/**, **Ctrl F** or **Ctrl K** |
| Show the list of keys | **?** | **?** or **⌘/** | **?** |
| Home | **G H** | **G H** or **⌘1** | **G H** |
| Live TV | **G L** | **G L** or **⌘2** | **G L** |
| Recordings (DVR) | **G D** | **G D** or **⌘3** | **G D** |
| Watchlist | **G W** | **G W** or **⌘4** | **G W** |
| Notices | **G N** | Not on the Mac, which has no Notices page | **G N** |
| Settings | **G S** | **G S**, or **⌘,** | **G S** |
| Move and choose | Arrows, Enter | | Arrows, Enter |
| Back | The browser's Back | | **Esc** or **Alt ←** |

Press the second key within about a second and a half. Shortcuts are ignored while you are typing in a box.

## While a video plays

| Do this | Key | Web | Mac | Android |
|---|---|---|---|---|
| Play or pause | **Space** or **K** | Yes | Yes | Yes |
| Back 10 seconds | **←** or **J** | Yes | Yes | Yes |
| Forward 30 seconds | **→** or **L** | Yes | Yes | Yes |
| Sound off and on | **M** | Yes | Yes | Yes |
| Next episode | **N** | Yes | Yes | Yes |
| Start again | **P** | Yes | Yes | Yes |
| Full screen | **F** | Yes | Yes | No |
| Close | **Esc** | Yes (also Backspace) | Yes | Yes |

On Android, the arrows and Space skip and pause only while the video's buttons are hidden. When they show, the arrows move between buttons.

## Changing the keys

Web only: **Settings** → **Keyboard shortcuts**. Click a key and press the new one. **Use the usual keys** puts them back. You can change search, the list, play or pause, back, forward, sound, next, start again and full screen. Each must be one character. **G** is taken. Two actions cannot share a key.

Your keys are saved with your settings, so they also work in the Mac and Android apps. **Space**, the arrows, **Esc** and the **G** pairs cannot be changed.

## Other keys

- **Web and Mac, in a library:** type a letter to jump to titles starting with it.
- **Web, picking several titles:** **Space** ticks, **Shift**-click picks a range, **Esc** stops.
- **Mac, picking several titles:** **Shift**-click picks a range, **Esc** stops.
- **Photo viewer (web and Mac):** **←** and **→** change photo.
- **Web menu:** when arranging, **Alt ↑** and **Alt ↓** move an item.
- **Mac music:** **⌘→** next, **⌘←** previous (the Playing menu). The keyboard's media keys work too.
- **Mac:** **⌘R** reloads the page.

## TV remote (Android TV)

| Button | What it does |
|---|---|
| Arrows, OK | Move and choose |
| Hold OK | More actions for a title |
| Back | Go back; hide the video's buttons |
| ← → | Skip while the video's buttons are hidden |
| Play/Pause, rewind, fast-forward | Work everywhere |

## Game controller (web and Android)

| Button | What it does |
|---|---|
| Stick or D-pad | Move |
| A | Choose |
| B | Back |
| X or Start | Play or pause |
| Y | More actions for a title |
| L1, R1 | Back 10 seconds, forward 30 |
| L2, R2 | Start again, next episode |
| Select | Search |

## Limits

- Keys cannot be changed inside the Mac or Android apps.
- On the Mac with "full keyboard access" turned on, Space and the arrows go to the button in focus instead of the video.

The Mac app also works with Siri, Shortcuts and Spotlight (continue watching, play a title, search, open a page, pause). That is not a keyboard feature; see [Mac app](Mac-App.md).

## Where it is in the code

`web/keys.js`, `tests/keys_test.js`, `Keyboard.swift`, `KeyTable.swift`, `Keys.kt`, `KeysTest.kt`, `Tv.kt`.

## See also

[Playing and resume](Playing-and-Resume.md), [Settings](Settings.md), [Mac app](Mac-App.md), [Android app](Android-App.md)

---

[All help pages](README.md)
