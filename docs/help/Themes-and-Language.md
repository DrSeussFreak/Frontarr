# Themes and Language

You can change Frontarr's colours and the language of its own words. There are 101 ready-made themes, you can make your own, and the screens come in English and Spanish.

## In plain words

- Pick a theme and the screens change at once.
- A theme choice follows your account to your other devices.
- The language is chosen separately on each device.
- Names of films, shows and people are never translated.

## Themes

### How to use it

1. Open **Customize** (web) or **Settings** (Mac, Android).
2. Open **Theme** and pick one. The web has a **Find a theme** box.

The starting theme is **Plum**. Your own themes are listed first, under **Yours**.

**Dark** (70): Plum, Ink, Forest, Dusk, Midnight, Ocean, Deep sea, Storm, Slate, Graphite, Charcoal, Espresso, Cocoa, Ember, Wine, Cherry, Rose, Orchid, Violet, Grape, Aurora, Nebula, Synthwave, Moss, Pine, Jade, Desert, Gold, Popcorn, Cinema, Steel, Arctic night, Abyss, Harbor, Lagoon, Glacier, Twilight, Sunset, Sunrise, Campfire, Lava, Brick, Terracotta, Copper, Bronze, Whiskey, Honey, Olive, Fern, Jungle, Emerald, Mint night, Teal, Peacock, Denim, Navy, Royal, Indigo, Plum wine, Magenta, Raspberry, Bubblegum, Cotton candy, Vaporwave, Arcade, Comic, Film noir, Sepia, Haunted, Holiday.

**True black** (15): Black, High contrast, Blue, Green, Red, Amber, Purple, Pink, Grey, Matrix, Amber terminal, Turquoise, Orange, Gold leaf, Lime.

**Light** (16): Paper, Snow, Linen, Mint, Sky, Lavender, Blush, Sand, Sage, Lemon, Cloud, Peach, Seafoam, Ice, Paperback, Rosewater.

### Follow light or dark

Turn on **Follow this device's light or dark** (Mac: **Follow this Mac's light or dark**). While the device is light, a light theme is used; choose it under **While it's light** (web: **While the device is light**). It starts as **Paper**.

### Accent colour

On the web, **Accent colour** changes the highlight of a ready-made dark theme. Picking another theme resets it.

### Make your own

1. Press **Make my own from "…"**.
2. Name it and set the colours: **Background**, **Sidebar**, **Cards**, **Text**, **Dim text**, **Buttons**, **Highlight**, **Borders**.
3. Choose the **Letters**.
4. Press **Save**.

**Change "…"** edits one you made, and it can be deleted. Frontarr warns when something is hard to read; the web has a **Make it readable** button.

| | Web | Mac | Android |
|---|---|---|---|
| Colours | yes | yes | yes, with red, green and blue sliders |
| Letters | The usual, Rounded, Serif, Fixed width | the same four | The usual, Serif, Fixed width |
| **Corners**, **Space between posters** | yes | no | no |
| **CSS, for more** | yes | no | no |
| **Make a light version** / **dark version** | yes | no | no |
| **Copy**, **Save as a file**, **Bring in a theme** | yes | no | no |

You can have up to 30 of your own.

### Own CSS (web only)

CSS is for people who know it. It is limited to 16,000 characters. It cannot load pictures, fonts or anything from elsewhere. It is never used on the sign-in, lock or Customize pages, so a mistake can be undone there. Putting `?safe` in the address (before the `#`) turns it off and shows Plum.

## Language

### How it is chosen

| App | Choices | When it changes |
|---|---|---|
| Web | Same as this device, English, Español | the page reloads |
| Mac | Same as this Mac, English, Español | after you close and reopen the app |
| Android | Same as this device, English, Español | at once |

"Same as this device" uses the device's language if Frontarr has it, otherwise English. The choice is kept on that device only.

A sentence that has no translation stays in English.

## Details

### The dictionary

- All translations live in `web/lang`, one file per language (`es.json` for Spanish). The English sentence is the key.
- `strings` holds whole sentences. `{}` marks a place where a value goes. `pieces` holds parts of sentences that a value is joined to.
- The web translates text as it appears on screen (`web/i18n.js`).
- Android copies the files into the app when it is built, and uses the same method (`Tr.kt`).
- The Mac build turns them into the system's own format with `apps/mac/lang.py`. A sentence may have up to three values.

### Adding a new sentence

1. Write the screen in English.
2. Add that exact sentence to `web/lang/es.json` with its translation.
3. If it contains values, write `{}` for each, the same number in both.
4. Rebuild the Mac and Android apps so they carry the new file.

`lang_test.go` checks that each dictionary is well formed and that the `{}` counts match. It does not check that every sentence on screen has a translation.

### Where themes come from

The ready-made themes are in `web/themes.json`. The Mac and Android apps fetch that list from the server. Your own themes are part of your settings.

## Limits

- Only English and Spanish.
- The Mac and Android apps use a theme's colours and letters, not its CSS.

## Where it is in the code

`web/theme.js`, `web/themes.json`, `web/i18n.js`, `web/lang/es.json`, `lang_test.go`; `OwnThemes.swift`, `Language.swift`, `apps/mac/lang.py`; `OwnThemes.kt`, `Tr.kt`.

## See also

- [Settings](Settings.md)
- [Web app](Web-App.md)

---

[All help pages](README.md)
