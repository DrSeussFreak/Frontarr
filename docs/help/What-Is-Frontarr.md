# What Is Frontarr

Frontarr is your own front end for Plex. This page says what that means and how the pieces fit together.

## In plain words

Plex is the program that holds your films, shows, music and photos and plays them. Frontarr does not replace it. Frontarr sits in front of it:

- **Plex stays the server.** Your files stay where they are. Plex still does the playing, the converting and the library scanning.
- **Frontarr keeps its own copy of the library's details.** Names, posters, what you have watched, your ratings, collections, playlists, the watchlist and play history. Because it has its own copy, its pages open quickly and it can do things Plex's own apps do not.
- **Frontarr gives you the screens.** A web app in any browser, a Mac app, and an Android app for phones, tablets and TVs.

You sign in to Frontarr with your Plex account. Nobody needs a separate Frontarr password.

## The pieces

```
   Browser          Mac app          Android app
  (web app)     (native, SwiftUI)  (phone, tablet, TV)
      \               |                 /
       \              |                /
        +-------------+---------------+
                      |
              Frontarr server  ---------  BackTrackarr
          (Go, in Docker, port 8788)     (connections to Sonarr,
                      |                   Radarr and the like)
                      |
                 Plex server
              (your files, playing)
```

| Piece | What it is | Where to read more |
|---|---|---|
| Frontarr server | One Go program. It talks to Plex, keeps the copy in its data folder, and answers the apps. Normally it runs in Docker so it is always on. | [Installing the server](Installing-the-Server.md) |
| Web app | The pages the server gives to a browser. Nothing to install. | [Web app](Web-App.md) |
| Mac app | A native Mac app. It has a server inside, so a Mac can run Frontarr by itself, or it can use the always-on server instead. | [Mac app](Mac-App.md) |
| Android app | One native app for phones, tablets, Google TV and Fire TV. It connects to a running server. | [Android app](Android-App.md) |
| BackTrackarr | The owner's other app. Frontarr uses it to reach Sonarr, Radarr and similar apps, and for suggestions, reports, notices and requests. Frontarr works without it; those parts are simply not there. | [BackTrackarr](BackTrackarr.md) |

There is no iPhone or iPad app.

## What is copied from Plex

Every library with each item's full record, watched state, ratings, collections, playlists, the watchlist, play history and posters. The copy is refreshed every 6 hours, and copying only reads from Plex. On top of that, Plex tells Frontarr what happens as it happens, so pages update at once. See [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md) and [Live updates](Live-Updates.md).

## What Frontarr changes on Plex

For an ordinary person, only these:

- where you are in a title, and whether you have watched it
- your rating, when you pick one
- the sound and subtitle track you choose
- tuning a live channel

Tracking goes both ways. What you do in Frontarr is sent to Plex at once. If Plex is off, it is kept and sent later. What you do in other Plex apps is read back every two minutes.

The owner of the Plex server can do more on purpose: edit a title's details and posters, manage libraries, and set recordings. See [Editing metadata and posters](Editing-Metadata-and-Posters.md), [Managing libraries](Managing-Libraries.md) and [Live TV and DVR](Live-TV-and-DVR.md).

## The owner and everybody else

The first person to sign in sets Frontarr up, and must be the Plex account that owns the Plex server. That person is "the owner" throughout these help pages. Some pages are for the owner only: Connections, Webhooks, Activity, backup, managing libraries, editing. Everybody else sees their own libraries, progress and lists. See [Signing in and people](Signing-In-and-People.md).

## When the server cannot be reached

The Mac and Android apps keep working when the server is far away or gone:

- They know a home address and an away address for the server and pick the one that answers. A small sign says which: **At home**, **Away**, **No server** or **Offline**. See [Which way in](Which-Way-In.md).
- Each device keeps its own copy of the library's details for reading with no server. See [The device's own copy](The-Devices-Own-Copy.md).
- Some changes made with no server are kept on the device and sent later. See [Changes made offline](Changes-Made-Offline.md).
- Titles you downloaded play with no server at all. See [Downloads and offline play](Downloads-and-Offline-Play.md).

## Where it is in the code

- The server: the `.go` files at the top of the repository, starting at `main.go`.
- The web app: `web/`.
- The Mac app: `apps/apple` (code) and `apps/mac` (build scripts).
- The Android app: `apps/android`.
- Docker and proxy files: `Dockerfile`, `docker-compose.yml`, `deploy/`.

See [Project layout](Project-Layout.md) for the full map.

## See also

- [Glossary](Glossary.md)
- [Privacy and security](Privacy-and-Security.md)
- [App differences](App-Differences.md)

---

[All help pages](README.md)
