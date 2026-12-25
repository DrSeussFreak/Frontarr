# Glossary

Words used in these help pages and in the app, in plain language.

| Word | Meaning |
|---|---|
| **Frontarr** | Your own front end for Plex: a server with a web app, a Mac app and an Android app. See [What is Frontarr](What-Is-Frontarr.md). |
| **Plex** | The media server that holds and plays your files. Frontarr sits in front of it and never replaces it. |
| **Plex Home** | Plex's way of putting several people under one account, each with an optional PIN. Frontarr shows them under "who is watching". See [Signing in and people](Signing-In-and-People.md). |
| **The owner** | The Plex account that owns the Plex server. The first person to sign in to Frontarr must be the owner. Some pages are for the owner only. |
| **The server** | The Frontarr server program (not Plex), unless the page says "Plex server". It normally runs in Docker on port 8788. |
| **The copy** | Frontarr's own copy of your library's details, kept in the server's data folder. See [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md). |
| **The device's own copy** | A smaller copy the Mac and Android apps keep on the device, for reading with no server. See [The device's own copy](The-Devices-Own-Copy.md). |
| **Data folder** | The one folder where the server keeps everything it remembers, including Plex sign-ins. See [Data folder and database](Data-Folder-and-Database.md). |
| **Docker** | A way to run a program in a sealed box (a container) on an always-on machine. See [Installing the server](Installing-the-Server.md). |
| **Image** | The packaged server program that Docker downloads and runs. |
| **Portainer** | A web page for looking after Docker containers. A "stack" in Portainer is one set of containers described by one file. |
| **SWAG** | A reverse proxy from linuxserver.io. It gives the server an `https` address for use away from home. |
| **Reverse proxy** | A program that stands between the internet and your server and passes requests through. |
| **Home address / Away address** | The two addresses the apps can hold for the server: one that works on your home network, one that works anywhere. See [Which way in](Which-Way-In.md). |
| **At home, Away, No server, Offline** | The small sign that says which way in the app is using. See [Which way in](Which-Way-In.md). |
| **Offline** | The app cannot reach the server and is showing its own copy. Not the same as "No server", which is the moment before. |
| **Changes made offline** | Things you did with no server (watched, a rating and a few more) that the device keeps and sends later. See [Changes made offline](Changes-Made-Offline.md). |
| **Newest wins** | When the same thing was changed in two places, the change made last is kept and the older one is left out. |
| **Live updates / live events** | Plex tells Frontarr what happens as it happens, and open pages update at once. See [Live updates](Live-Updates.md). |
| **Tracking** | Keeping watched state and progress the same in Frontarr and Plex, in both directions. |
| **Progress / resume** | Where you stopped in a title, so it can carry on from there. See [Playing and resume](Playing-and-Resume.md). |
| **Continue watching** | The Home row of titles you have started. See [Home](Home-Screen.md). |
| **Up next** | The next episode you are due in shows you follow. See [Home](Home-Screen.md). |
| **Library** | One collection on Plex: films, shows, music, photos. Plex calls it a section. See [Libraries](Libraries.md). |
| **Title** | One film, show, season, episode, artist, album or track. |
| **Key** | The number Plex gives a title. It appears in addresses and in the [HTTP API](HTTP-API.md). |
| **Collection** | A group of titles inside a library, made in Plex or in Frontarr. See [Playlists and collections](Playlists-and-Collections.md). |
| **Playlist** | An ordered list of titles to play. |
| **Smart playlist** | A list made by rules ("films from the 1990s I have not watched") that fills itself. See [Smart playlists](Smart-Playlists.md). |
| **Watchlist** | Your list of things to watch later, from your Plex account. See [Watchlist and Explore](Watchlist-and-Explore.md). |
| **Metadata** | The details about a title: name, year, summary, poster, cast. See [Editing metadata and posters](Editing-Metadata-and-Posters.md). |
| **Match** | Plex's decision about which film or show a file is. "Fix match" changes it. |
| **Scan** | Plex looking through its folders for new or changed files. See [Managing libraries](Managing-Libraries.md). |
| **Converting (transcoding)** | Plex changing a video as it plays so a device or a slow connection can handle it. |
| **Direct play / original** | Playing the file as it is, with no converting. |
| **Live TV / DVR** | Watching and recording broadcast channels through a tuner connected to Plex. See [Live TV and DVR](Live-TV-and-DVR.md). |
| **Guide** | The timetable of what is on each channel. |
| **Casting** | Sending what is playing to another screen, such as a Chromecast. See [Casting and remote](Casting-and-Remote.md). |
| **Download** | A title kept on the device to play with no server. See [Downloads and offline play](Downloads-and-Offline-Play.md). |
| **The lock** | An optional PIN or password on a Frontarr account, with fingerprint or Touch ID where the device has it. See [The lock](The-Lock.md). |
| **Cookie** | The small sign-in code the server gives a browser or app after you sign in. It is named `frontarr`. |
| **BackTrackarr** | The owner's other app. Frontarr uses it for connections to the *arr apps, suggestions, reports, notices and requests. See [BackTrackarr](BackTrackarr.md). |
| **The *arr apps** | Sonarr (shows), Radarr (films), Lidarr (music), Readarr (books), Bazarr (subtitles), Prowlarr (indexers) and similar apps that find and fetch media. See [Connections and the *arr apps](Connections-and-Arr-Apps.md). |
| **Connections** | The owner's page that shows those apps, their queues and their problems. |
| **Queue** | What one of those apps is fetching right now. |
| **Audiobookshelf** | A separate server for audiobooks that Frontarr can show and play from. See [Audiobooks](Audiobooks.md). |
| **Webhook** | A message one program sends another when something happens. See [Webhooks](Webhooks.md). |
| **Notice** | A message for you in Frontarr's notice centre. See [Notices, requests and notifications](Notices-Requests-and-Notifications.md). |
| **Request** | Asking the owner to add a title. |
| **Activity** | The owner's page of who is playing what right now, and what Frontarr did lately. See [History, Activity and Reports](History-Activity-and-Reports.md). |
| **Checkup** | The owner's page that finds duplicates, missing episodes and the like. See [Checkup](Checkup.md). |
| **What's new card** | The card the Mac and Android apps show once after an update. See [The What's new card](Whats-New-Card.md). |
| **Theme** | The colours and look of the app. See [Themes and language](Themes-and-Language.md). |
| **API** | The addresses the apps use to talk to the server. See [HTTP API](HTTP-API.md). |
| **Environment variable** | A named setting given to the server when it starts. See [Server settings and environment](Server-Settings-and-Environment.md). |
| **PUID / PGID** | The user and group numbers the server runs as in Docker. |
| **Stand-in Plex** | The pretend Plex server the tests use, so no real server is touched. See [Running the tests](Running-the-Tests.md). |

---

[All help pages](README.md)
