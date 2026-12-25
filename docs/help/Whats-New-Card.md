# Whats New Card

After an update, the Mac and Android apps show a short card saying what changed. It shows once.

## In plain words

The card is titled "What's new in" and the version number. It has a few short lines and an **OK** button. A fresh install does not show it, since everything is new then. The web app has no card.

## How to use it

It appears only when you are fully in: past the address, sign-in, lock and "who's watching" screens. It never appears over a film. Press **OK** to close it. On the Mac, Esc also works.

To read it again:

- **Mac:** **Settings** → **General** → **This Mac** → **What's new…**
- **Android:** **Settings** → **What's new**

## Details

- Each device remembers for itself which version it has shown.
- The Mac treats an install as used before if it already has a saved server address. Android compares the first install time with the last update time.

### At the time of writing

Mac:

- "With no server you can still mark things watched, rate them, and add to or take from your playlists and collections. This Mac keeps each change and sends it when the server answers."
- "Settings you change are kept the same way."
- "The line that says Offline also says how many changes are waiting."
- "If the same thing was changed somewhere else after you, the newer change stays and this Mac tells you."

Android says much the same, with "The phone" in place of "This Mac". It also mentions that where you stopped in a download is kept.

### How a release updates it

The person making a release:

1. Raises the app's version.
2. Sets the card's version to match and rewrites its lines (one to six, each a full sentence).
3. Adds the sentences to the language files in `web/lang`.

The Mac build runs `apps/mac/check-whatsnew.sh`, which stops the build if the versions differ. On Android, `WhatsNewTest` fails for the same reason.

## Limits

- Only the latest release is listed, not a history.

## Not yet checked on real devices

- Android was checked on an emulator: nothing on a fresh install, shown once after an update, stays closed, and opens again from Settings.
- The Mac card has not been seen on screen.

## Where it is in the code

`WhatsNew.swift`, `WhatsNewCard.swift`, `WhatsNew.kt`, `WhatsNewTest.kt`, `apps/mac/check-whatsnew.sh`.

## See also

[Mac app](Mac-App.md), [Android app](Android-App.md), [Building from source](Building-from-Source.md), [Themes and language](Themes-and-Language.md)

---

[All help pages](README.md)
