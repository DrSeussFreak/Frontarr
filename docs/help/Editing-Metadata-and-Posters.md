# Editing Metadata and Posters

The owner can change a title's words and pictures, or fix a wrong match, without opening Plex. The changes are made in Plex itself. Other people cannot do this.

## In plain words

- Open a title and choose **Edit**.
- Change the name, description, poster and so on.
- What you change is **locked**, so Plex does not overwrite it later. **Unlock** lets Plex fill it in again.
- Only titles on your own server can be edited.

## How to use it

The edit window works on the web (**Edit**), the Mac (**Edit…**) and Android (**Edit**). It works for films, shows, seasons, episodes, artists, albums and tracks. On the web it has these tabs:

| Tab | What you can do |
|---|---|
| **Details** | Title, sort title, original title, description, year, release date, tagline, content rating, studio. Which fields appear depends on the kind of title |
| **Tags & people** | Genres, labels, collections, directors, writers, producers, cast (with **Part played**), countries, styles, moods |
| **Poster**, **Background**, **Logo** | Pick from Plex's pictures, upload your own, or paste a web address |
| **Fix match** | Search again and choose the right title, or **Unmatch** |
| **Files & tools** | **Refresh details**, **Analyse**, see the files, **Delete file** |

The Mac and Android apps offer the same actions in their own window.

### Pictures

- Uploads can be JPEG, PNG, WebP or GIF, up to 15 MB.
- A web address must be a public one. An address on your home network is refused.
- Episodes and tracks have only one picture. Logos are for films and shows.

### Fix match

Works for films, shows, artists and albums. Type a title and year, **Search**, then **Choose** a result; each has a score. **Unmatch** makes Plex forget its details, poster and description until you match again. Your files are not touched.

### Deleting a file

This removes the file from the disk. It cannot be undone. You must type DELETE to confirm, and **Allow media deletion** must be on in Plex's settings.

### Editing several titles at once

On the web, the Mac and Android (not on a TV). In a library, in Search or in a list, press **Select**, tick titles, then **Edit together…**. All of them must be of one kind. You can set year, content rating, studio and release date, and add or take away tags (not cast). Only what you fill in changes. Up to 500 titles, all from one library of your own server; ticked titles from somebody else's server are left out.

## Details

- Everything is sent to Plex. Frontarr then reads the title again, so the page shows the change at once. After a new match it reads it a few more times while Plex downloads the details.
- A show has no year field, because Plex works it out from the first air date. For shows, "studio" is called **Network**; for albums, **Record label**.
- Server routes start with `/api/meta/`. All are for the owner only. See [API: owner tools](API-Owner-Tools.md).

## Where it is in the code

`meta.go`, `metamore.go`, `metamore_test.go`, `web/app.js`, `Edit.swift`, `Select.swift`, `Choosing.swift`, `Edit.kt`, `Select.kt`, `Choosing.kt`.

## See also

[Title pages](Title-Pages.md), [Managing libraries](Managing-Libraries.md), [Privacy and security](Privacy-and-Security.md)

---

[All help pages](README.md)
