# Troubleshooting

What to try when something does not work, starting with the most common problems. Each answer points to the page that explains the part in full.

## First, three quick checks

1. **Is the server up?** Open `http://192.168.1.20:8788/healthz` in a browser (use your server's own address). It should answer `ok`. If it does not, the container is stopped or the address is wrong.
2. **Is Plex up?** Frontarr needs Plex to play anything. Its pages still open from its own copy when Plex is off, but nothing plays.
3. **What does the sign say?** In the Mac and Android apps a small sign says **At home**, **Away**, **No server** or **Offline**. See [Which way in](Which-Way-In.md).

## Setting up

| What you see | Why | What to do |
|---|---|---|
| "Set Frontarr up first on the computer it runs on." | The first sign-in is only allowed from the computer the server runs on, unless the server was started with `SETUP_FROM=any`. | Do the first sign-in on that computer. The Docker image already sets `SETUP_FROM=any`. See [Server settings and environment](Server-Settings-and-Environment.md). |
| "That Plex account doesn't own a server. The owner has to sign in first." | The first person to sign in must own the Plex server. | Sign in first with the account that owns the Plex server. See [Signing in and people](Signing-In-and-People.md). |
| Portainer cannot pull the image | The image is public and needs no sign-in, so the machine cannot reach `ghcr.io`, or an old registry sign-in for `ghcr.io` has run out. | Check the machine's connection. Remove any `ghcr.io` entry under Registries, or renew its token. See [Installing the server](Installing-the-Server.md). |
| The container stops at once and the log shows a `sudo chown -R ...` line | You gave the container a `user:` that cannot write to the data folder. | Run the command the log prints, or remove the `user:` line and let the server set the folder up by itself. |
| The log says "Staying root, as before" | The container is not allowed to change user. | Nothing is broken. To run as an ordinary user, do not drop the rights it needs for that. See [Installing the server](Installing-the-Server.md). |

## Signing in and the lock

| What you see | Why | What to do |
|---|---|---|
| The phone, Mac or TV app cannot sign in through your proxy | Another sign-in page (such as Authelia) is in front of Frontarr. | Take it away for Frontarr's address. Frontarr has its own sign-in through Plex. See [Privacy and security](Privacy-and-Security.md). |
| The app asks for a PIN or password | The lock is on for that account, and it locked when the app opened or after time away. | Type it, or use the fingerprint or Touch ID. See [The lock](The-Lock.md). |
| The app asks for the PIN again before a setting | The lock asks once more before settings, deleting and managing libraries. | Type it again. This can be turned off in the lock's settings. |
| A locked app with no server says it cannot check the PIN yet | The device only remembers the lock after you have unlocked once while connected. | Unlock once while the server can be reached. |
| A person is missing from "who is watching" | People come from the Plex Home of the account that signed in. | Add them in Plex, or sign in with their own Plex account. See [Signing in and people](Signing-In-and-People.md). |

## Pages look old or wrong

| What you see | Why | What to do |
|---|---|---|
| The web app looks the same after an update | A proxy or the browser kept old files. | Reload the page. If a proxy in front caches for a fixed time, clear its cache. See [Updating the server](Updating-the-Server.md). |
| A new film is not there yet | Frontarr hears from Plex as things happen, and also copies every 6 hours. A film appears when Plex has finished adding it. | Wait a moment, or as the owner use **Manage library** to scan, or copy from Plex again. See [Managing libraries](Managing-Libraries.md) and [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md). |
| Watched state from another Plex app is late | Plex's live events cover most of it; a check every two minutes catches the rest. | Wait up to two minutes. See [Live updates](Live-Updates.md). |
| A library you expect is missing | It may be hidden from you through BackTrackarr, or not shared with your Plex account. | Ask the owner. See [BackTrackarr](BackTrackarr.md). |

## Playing

| What you see | Why | What to do |
|---|---|---|
| Video stutters or will not start away from home, but works at home | The proxy is keeping the stream on disk before passing it on. | Use the sample proxy file, which turns buffering off for `/stream/`. See [Installing the server](Installing-the-Server.md). |
| Playing is slow to start or lower quality | Plex is converting the video. | Pick the original quality where your connection allows. See [Playing and resume](Playing-and-Resume.md). |
| "Plex wouldn't stop it. Stopping streams needs Plex Pass." | The owner tried to stop somebody's stream on the Activity page, and Plex refused. | This needs Plex Pass on the Plex server. |
| A child cannot play late in the evening | A bedtime is set for that person. | The owner changes it. See [Playing and resume](Playing-and-Resume.md). |
| A message that names another app (Sonarr, Bazarr, Plex...) | That app failed, not Frontarr. Frontarr passes its plain words on. | Fix it in that app. See [Connections and the *arr apps](Connections-and-Arr-Apps.md). |

## With no server

| What you see | Why | What to do |
|---|---|---|
| **No server**, then **Offline** | Neither address answered, so the app is showing what the device kept. | Nothing: it looks again by itself every few seconds and returns when the server answers. See [The device's own copy](The-Devices-Own-Copy.md). |
| "You're offline, so this can't be done now. Frontarr is tried again by itself." | That action needs the server. Only some changes are kept for later. | Do it when the server is back. See [Changes made offline](Changes-Made-Offline.md). |
| A notice that a change made offline was left out | Something newer was already there (for example a rating from another device). | Nothing was lost by mistake: the newest wins. The owner can see it in Activity. |
| Play does nothing while Offline | Playing needs the server, unless the title was downloaded. | Download titles before you leave. See [Downloads and offline play](Downloads-and-Offline-Play.md). |
| The app stays on **Away** at home | The home address did not answer, or home Wi-Fi is not named. | Check the home address under **Frontarr addresses**. See [Which way in](Which-Way-In.md). |
| "That's Plex's address, not Frontarr's. Frontarr usually answers on port 8788." | You typed the Plex server's address. | Use the Frontarr server's address and port 8788. |
| The away address is refused | It must start with `https://`, so nobody on the way can read your sign-in. | Put the server behind a proxy with a certificate. See [Installing the server](Installing-the-Server.md). |

## The apps

| What you see | Why | What to do |
|---|---|---|
| An Android update will not install over the old app | It was signed with a different key. | Build with the same signing key as before. Keep that key backed up. See [Building from source](Building-from-Source.md). |
| No What's new card after an update | It shows once per release, and never on a fresh install. | Open it again from Settings. See [The What's new card](Whats-New-Card.md). |
| Something the web app has is missing in the Mac or Android app | Not every page exists in every app. | See [App differences](App-Differences.md). |

## The owner's pages

| What you see | Why | What to do |
|---|---|---|
| Connections is empty | No app is connected yet, directly or through BackTrackarr. | See [Connections and the *arr apps](Connections-and-Arr-Apps.md) and [BackTrackarr](BackTrackarr.md). |
| For you, Reports, notices or requests are missing | They come from BackTrackarr. | Connect BackTrackarr. See [BackTrackarr](BackTrackarr.md). |
| A webhook does not arrive | The address is wrong, or the other end refused it. | Use the test button on the Webhooks page. See [Webhooks](Webhooks.md). |
| A large backup will not restore through the proxy | The sample proxy file allows uploads up to 20 MB; the server itself accepts 32 MB. | Restore it at home on port 8788. See [Backup and restore](Backup-and-Restore.md). |
| "Manage library" is missing on a library | Libraries shared by somebody else cannot be managed. | Manage it on the Plex server that owns it. See [Managing libraries](Managing-Libraries.md). |

## For developers: what the status codes mean

| Code | Meaning |
|---|---|
| 401 | Not signed in. |
| 403 | Signed in, but not allowed (owner only, or a hidden library). |
| 423 | The lock: either unlock, or type the PIN again for a risky action. Background jobs should try again later, never treat it as signed out. |
| 424 | Another app or Plex failed. Frontarr uses 424 instead of 502 to 504, because a proxy would replace those with its own page. |
| 429 | Too many at once (for example too many live-event lines for one person). |

See [HTTP API](HTTP-API.md).

## Still stuck

- The owner's **Checkup** page finds library problems. See [Checkup](Checkup.md).
- `frontarr check` plays a little of a film, a track and a live channel from the real Plex server and says what failed. See [Checkup](Checkup.md).
- The server's log (for Docker: `docker logs frontarr`) says what it was doing.

---

[All help pages](README.md)
