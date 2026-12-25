# Frontarr help

Frontarr is your own front end for Plex. Plex stays the server that holds and plays your films, shows, music and photos. Frontarr keeps its own copy of the library's details and gives you the screens: in a browser, in a Mac app, and in an Android app for phones, tablets and TVs.

These help pages explain every part of it. Each page starts in plain words and puts the technical detail after.

## Where to begin

| If you want to... | Read |
|---|---|
| Understand what Frontarr is and how its pieces fit | [What is Frontarr](What-Is-Frontarr.md) |
| Put the server on a machine with Docker or Portainer | [Installing the server](Installing-the-Server.md) |
| Sign in for the first time and add the people of your home | [Signing in and people](Signing-In-and-People.md) |
| Get the app on a Mac | [Mac app](Mac-App.md) |
| Get the app on an Android phone, tablet or TV | [Android app](Android-App.md) |
| Find out why something is not working | [Troubleshooting](Troubleshooting.md) |
| Look up a word | [Glossary](Glossary.md) |

## The pieces

- **The server and the web app.** One program, written in Go, that runs in Docker. It talks to Plex, keeps its own copy of your library's details, and serves the web app to any browser. See [Installing the server](Installing-the-Server.md) and [Web app](Web-App.md).
- **The Mac app.** A native app with a server inside, so it can also run with no Docker at all. See [Mac app](Mac-App.md).
- **The Android app.** One native app for phones, tablets, Google TV and Fire TV. See [Android app](Android-App.md).
- **BackTrackarr.** The owner's other app. Frontarr uses it for connections to Sonarr, Radarr and similar apps, for suggestions, reports and more. See [BackTrackarr](BackTrackarr.md) and [Connections and the *arr apps](Connections-and-Arr-Apps.md).

There is no iPhone or iPad app.

## Setting up the server

- [Installing the server](Installing-the-Server.md)
- [Updating the server](Updating-the-Server.md)
- [Server settings and environment](Server-Settings-and-Environment.md)
- [Data folder and database](Data-Folder-and-Database.md)
- [Backup and restore](Backup-and-Restore.md)
- [Checkup](Checkup.md)

## People and safety

- [Signing in and people](Signing-In-and-People.md)
- [The lock](The-Lock.md)
- [Plex servers and addresses](Plex-Servers-and-Addresses.md)
- [Privacy and security](Privacy-and-Security.md)

## Using Frontarr, area by area

**Finding things**
- [Home](Home-Screen.md)
- [The menu](The-Menu.md)
- [Libraries](Libraries.md)
- [Search](Search.md)
- [Title pages](Title-Pages.md)

**Watching, listening, reading**
- [Playing and resume](Playing-and-Resume.md)
- [Music](Music.md)
- [Audiobooks](Audiobooks.md)
- [Books and comics](Books-and-Comics.md)
- [Photos](Photos.md)
- [Live TV and DVR](Live-TV-and-DVR.md)
- [Downloads and offline play](Downloads-and-Offline-Play.md)
- [Casting and remote](Casting-and-Remote.md)
- [Watch together](Watch-Together.md)

**Lists and looking back**
- [Playlists and collections](Playlists-and-Collections.md)
- [Smart playlists](Smart-Playlists.md)
- [Watchlist and Explore](Watchlist-and-Explore.md)
- [History, Activity and Reports](History-Activity-and-Reports.md)
- [Calendar](Calendar.md)
- [Year in review](Year-in-Review.md)

**Looking after the library (owner)**
- [Editing metadata and posters](Editing-Metadata-and-Posters.md)
- [Managing libraries](Managing-Libraries.md)
- [Connections and the *arr apps](Connections-and-Arr-Apps.md)
- [BackTrackarr](BackTrackarr.md)
- [Notices, requests and notifications](Notices-Requests-and-Notifications.md)
- [Webhooks](Webhooks.md)

**Making it yours**
- [Settings](Settings.md)
- [Themes and language](Themes-and-Language.md)
- [Keyboard shortcuts](Keyboard-Shortcuts.md)

## How it works

- [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md)
- [Live updates](Live-Updates.md): Plex says what happens as it happens, and pages update at once
- [Which way in](Which-Way-In.md): At home, Away, No server, Offline
- [The device's own copy](The-Devices-Own-Copy.md): reading your library with no server
- [Changes made offline](Changes-Made-Offline.md): kept on the device and sent later
- [The What's new card](Whats-New-Card.md)

## The apps

- [Web app](Web-App.md)
- [Mac app](Mac-App.md)
- [Android app](Android-App.md)
- [App differences](App-Differences.md)

## For developers

- [Project layout](Project-Layout.md)
- [Building from source](Building-from-Source.md)
- [Running the tests](Running-the-Tests.md)
- [HTTP API](HTTP-API.md), endpoint by endpoint:
  [sign-in, people and lock](API-Sign-In-People-and-Lock.md),
  [browsing and titles](API-Browsing-and-Titles.md),
  [playing and progress](API-Playing-and-Progress.md),
  [lists](API-Lists.md),
  [Live TV and DVR](API-Live-TV-and-DVR.md),
  [events, changes and offline](API-Events-Changes-and-Offline.md),
  [owner tools](API-Owner-Tools.md),
  [connections and BackTrackarr](API-Connections-and-BackTrackarr.md),
  [extras](API-Extras.md)

## About these pages

Every page was written from the code. Where a feature has only been tried on an emulator or in tests, and not yet on a real phone, TV or Mac screen, the page says so under "Not yet checked on real devices". Examples use made-up addresses such as `192.168.1.20` and `frontarr.example.com`.

## Every page

**Start**
- [What is Frontarr](What-Is-Frontarr.md)
- [Glossary](Glossary.md)
- [Troubleshooting](Troubleshooting.md)

**Setting up the server**
- [Installing the server](Installing-the-Server.md)
- [Updating the server](Updating-the-Server.md)
- [Server settings and environment](Server-Settings-and-Environment.md)
- [Data folder and database](Data-Folder-and-Database.md)
- [Backup and restore](Backup-and-Restore.md)
- [Checkup](Checkup.md)

**People and safety**
- [Signing in and people](Signing-In-and-People.md)
- [The lock](The-Lock.md)
- [Plex servers and addresses](Plex-Servers-and-Addresses.md)
- [Privacy and security](Privacy-and-Security.md)

**Using Frontarr**
- [Home](Home-Screen.md)
- [The menu](The-Menu.md)
- [Libraries](Libraries.md)
- [Search](Search.md)
- [Title pages](Title-Pages.md)
- [Playing and resume](Playing-and-Resume.md)
- [Music](Music.md)
- [Audiobooks](Audiobooks.md)
- [Books and comics](Books-and-Comics.md)
- [Photos](Photos.md)
- [Live TV and DVR](Live-TV-and-DVR.md)
- [Playlists and collections](Playlists-and-Collections.md)
- [Smart playlists](Smart-Playlists.md)
- [Watchlist and Explore](Watchlist-and-Explore.md)
- [History, Activity and Reports](History-Activity-and-Reports.md)
- [Calendar](Calendar.md)
- [Year in review](Year-in-Review.md)
- [Downloads and offline play](Downloads-and-Offline-Play.md)
- [Editing metadata and posters](Editing-Metadata-and-Posters.md)
- [Managing libraries](Managing-Libraries.md)
- [Casting and remote](Casting-and-Remote.md)
- [Watch together](Watch-Together.md)
- [Connections and the *arr apps](Connections-and-Arr-Apps.md)
- [BackTrackarr](BackTrackarr.md)
- [Notices, requests and notifications](Notices-Requests-and-Notifications.md)
- [Webhooks](Webhooks.md)
- [Settings](Settings.md)
- [Themes and language](Themes-and-Language.md)
- [Keyboard shortcuts](Keyboard-Shortcuts.md)

**How it works**
- [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md)
- [Live updates](Live-Updates.md)
- [Which way in](Which-Way-In.md)
- [The device's own copy](The-Devices-Own-Copy.md)
- [Changes made offline](Changes-Made-Offline.md)
- [The What's new card](Whats-New-Card.md)

**The apps**
- [Web app](Web-App.md)
- [Mac app](Mac-App.md)
- [Android app](Android-App.md)
- [App differences](App-Differences.md)

**For developers**
- [Project layout](Project-Layout.md)
- [Building from source](Building-from-Source.md)
- [Running the tests](Running-the-Tests.md)
- [HTTP API](HTTP-API.md)
  - [Sign-in, people and lock](API-Sign-In-People-and-Lock.md)
  - [Browsing and titles](API-Browsing-and-Titles.md)
  - [Playing and progress](API-Playing-and-Progress.md)
  - [Lists](API-Lists.md)
  - [Live TV and DVR](API-Live-TV-and-DVR.md)
  - [Events, changes and offline](API-Events-Changes-and-Offline.md)
  - [Owner tools](API-Owner-Tools.md)
  - [Connections and BackTrackarr](API-Connections-and-BackTrackarr.md)
  - [Extras](API-Extras.md)

---

Written from the code. Where something has not been tried on a real device, the page says so.
