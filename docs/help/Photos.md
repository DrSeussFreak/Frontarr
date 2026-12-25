# Photos

A photo library shows your pictures, and the videos among them, as albums, as one big grid, or as folders.

## In plain words

Open a photo library from the menu. Click a picture to see it full size. Click a video to play it.

## How to use it

At the top, **Show** picks the view:

| View | What you see |
| --- | --- |
| **Albums** | Your albums and the pictures beside them |
| **All photos** | Every picture and video in the library, newest first, with filters |
| **Folders** | The files the way they are arranged on disk |

In **All photos** you can narrow by the year taken, the month taken, and the kind (**Photos and videos**, **Photos**, **Videos**). The page says how many match. If nothing does, it says "Nothing matches. Try another year or month." The choices are remembered for each library.

The whole library is there at once, so you can scroll straight to any part of it. Pictures load as you reach them.

### Looking at one photo

- **Web:** **Back**, **Next**, **Play video** and **Close**. The left and right arrow keys move; Escape closes.
- **Mac:** **Previous** and **Next**, or drag sideways. **Play video** for a video.
- **Android:** swipe, or use **Previous** and **Next**.

There is no slideshow that moves on by itself.

## Details

- Photos are read from Plex when you look (`GET /api/photos`). Up to 5,000 are listed.
- A photo's date is the day Plex says it was taken.
- The device's own copy (used when no server answers) does not keep photos.
- Search does not look for photos.

## Where it is in the code

`media.go`, `web/app.js`, `Folders.swift`, `Browse.swift`, `Folders.kt`, `Pages.kt`

## See also

[Libraries](Libraries.md), [The device's own copy](The-Devices-Own-Copy.md)

---

[All help pages](README.md)
