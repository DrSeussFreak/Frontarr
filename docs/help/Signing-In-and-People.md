# Signing In and People

You sign in to Frontarr with your Plex account; Frontarr has no user names or passwords of its own. One device can hold several people and switch between them.

## In plain words

- The first person to sign in must be the owner of the Plex server.
- After that, anyone who can open that Plex server in Plex can sign in to Frontarr.
- A device remembers the people who have signed in on it. You pick who is watching.
- People in your Plex Home who have no sign-in of their own can be picked from a list.

"The owner" in these help pages means the Plex account that owns the server.

## How to use it

### First sign-in (setting up)

1. Open Frontarr. It says to start with the account that owns your Plex server.
2. Choose one of the two ways below.
3. If your account owns more than one server, answer **Which server should Frontarr use?**
4. Frontarr then makes its own copy of your library. See [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md).

| Button | Where | What happens |
|---|---|---|
| **Sign in with Plex** | Web (not on a TV) | A Plex window opens. Approve Frontarr there, then come back. **Open Plex again** reopens it. |
| **Sign in with a code** | Web | Frontarr shows a short code. Open plex.tv/link on a phone or computer and type it in. |
| **Sign in with Plex** | Mac and Android apps | These always use the code. **Open plex.tv/link** is there to open the page. |

Outside Docker, the very first sign-in must be done on the computer the server runs on. Otherwise Frontarr says **Set Frontarr up first on the computer it runs on.** The `SETUP_FROM=any` setting turns this rule off, and the Docker image sets it. So a Docker install should be set up right after it is started. See [Server settings and environment](Server-Settings-and-Environment.md).

### Adding another person

1. Open **Accounts** (the button with your picture).
2. Choose **Add account**.
3. Sign in with that person's Plex account. If the browser is still signed in to Plex as someone else, use the code and type it where the other person is signed in.

An account added this way must be able to open the same Plex server. If not, Frontarr says **That Plex account can't open this server.**

### Who is watching

- A **Who’s watching?** page shows a face for each person on the device, and **Add account**.
- It appears when nobody is current, or when there is more than one account and none is kept. In the web app it appears once per browser session.
- Faces can be marked **Locked** (see [The lock](The-Lock.md)) or **PIN** (a Plex PIN).
- If the person has a Plex PIN, type it at **PIN for …** and choose **Switch**.

### Keep me signed in

In **Accounts**, tick **Keep me signed in as me**. Frontarr then opens straight as you on that device, without asking who is watching, until you sign out. Use it only on your own devices.

Without the tick, a sign-in ends after 90 days.

### People of your Plex Home

If your Plex account is in a Plex Home, the Accounts area also lists the people of that Home (guests are left out). Pick one to watch as them.

- If the person has a PIN, Frontarr asks for it. It does this even where Plex itself would let the Home owner skip it.
- The server must be shared with that person in Plex. Otherwise Frontarr says they can't open it and to share it with them first.

### Plex's limits apply here

What a person may see is decided in Plex, and Frontarr keeps to it. This matters most for a managed or child account.

- **Libraries.** A person sees only the libraries shared with them in Plex.
- **Ratings and labels.** If Plex limits a person by rating (nothing rated R or TV-MA, say) or by label, the same titles are kept from them in Frontarr.
- **Everywhere.** A title Plex doesn't give a person is not in their Home rows, lists, search, filters, counts, notifications, Your year or downloads. Its poster is not handed to them, and opening it, playing it or casting it is refused.
- **Nothing shared.** A person with no libraries shared sees no titles at all.
- **Downloads on a shared device.** In the Mac and Android apps a download belongs to the person who made it (from Mac 0.2.33 and Android 0.2.68). Someone else who is switched in does not see it and cannot play it, with or without a connection. See [Downloads and offline play](Downloads-and-Offline-Play.md).
- **Taken out of the Plex Home.** When Plex stops accepting a person, their copy here is emptied at the next look.

How soon a change you make in Plex shows in Frontarr:

| When | What happens |
|---|---|
| The person is switched to, or signs in, on a device | Their copy is read from Plex again if it is more than 10 minutes old. It takes from seconds to a few minutes, by the size of the libraries. |
| The person presses **Refresh Frontarr** | Their copy is read again at once. |
| Otherwise | Within 6 hours, at the next full copy. |

Until then a title you have just taken away may still be listed with its name and poster. Plex itself refuses to play it from the moment you change the limit.

The owner is not limited: Plex gives the owner everything on their own server.

### Signing out

Choose **Sign out …** in **Accounts** (or **Sign out** in settings or on the **Plex copy** page). That account is taken off this device. If other accounts remain, you can pick one of them.

## Details

### The sign-in itself

- The sign-in goes through Plex's own PIN service on plex.tv.
- A sign-in that is waiting for approval lasts 15 minutes. After that: **That sign-in ran out. Start again.**
- At most 200 sign-ins can be waiting at once.
- At first setup, Frontarr must be able to reach the chosen server. It tries the server's local addresses first, then the remote ones. See [Plex servers and addresses](Plex-Servers-and-Addresses.md).

### Sessions and the cookie

- The device gets one cookie named `frontarr`. It cannot be read by page scripts, is sent only to Frontarr's own site, and is marked secure when the connection is https.
- The server stores only a fingerprint (hash) of the session code, not the code itself.
- A new session code is made at each sign-in and each switch.
- Each account on a device has its own end date: 90 days after it signed in or typed its Plex PIN. Switching to it without a PIN does not move the date.
- A kept account has no end date until it signs out.
- The cookie itself lasts up to 400 days and is renewed while someone on the device is kept.

### Switching

- Only an account already on the device can be switched to. Others: **That account has to sign in here again. Choose Add account.**
- Frontarr asks Plex whether the account has a PIN. If Plex can't be asked, only an account already known to have no PIN can be switched to. An account known to have a PIN keeps asking for it until Plex's list of the Home says the PIN is gone.
- Five wrong Plex PINs in five minutes: **Too many wrong PINs. Wait five minutes.**
- The Android app stops the music and sends waiting download progress before switching.
- In the Mac and Android apps, the downloads shown change with the person. The files of the person who left stay on the device for when they are back, and a download of theirs that was running waits until then.
- The device's own copy for reading offline is emptied when another person signs in, and filled again for them.

### Server routes

`/api/login/start`, `/api/login/check`, `/api/me`, `/api/accounts`, `/api/accounts/switch`, `/api/accounts/keep`, `/api/accounts/remove`, `/api/logout`, `/api/people`, `/api/people/switch`. See [API: sign-in, people and lock](API-Sign-In-People-and-Lock.md).

## Limits

- A limit changed in Plex shows here when that person's copy is next read: see **Plex's limits apply here** above. It is not instant.
- Audiobookshelf is not part of Plex. Who may open which audiobooks there is decided by BackTrackarr and Audiobookshelf, not by Plex's limits.
- Signing out takes the account off the device. No code was found that erases the person's stored Plex sign-in from the server, and the 6-hour copy still runs for every person the server knows.
- There is a server route for removing another account from a device, but no button for it was found in the apps.
- The Mac and Android apps have only the code way of signing in.

## Not yet checked on real devices

These are not recorded as checked: the Android changes for accounts on a phone, the live web app while signed in, and **Add account** / **Sign out** with real accounts.

## Where it is in the code

| Part | File |
|---|---|
| Sign-in | `web.go` (`loginStart`, `loginCheck`, `me`) |
| Accounts on a device | `accounts.go` |
| Plex Home people | `people.go` |
| Sessions and stored users | `store.go` |
| Web screens | `web/app.js` |
| Mac screens | `apps/apple/Frontarr/App.swift`, `apps/apple/Frontarr/Lists.swift` |
| Android screens | `MainActivity.kt`, `People.kt` |

## See also

- [The lock](The-Lock.md)
- [Privacy and security](Privacy-and-Security.md)
- [Plex servers and addresses](Plex-Servers-and-Addresses.md)
- [Which way in](Which-Way-In.md)

---

[All help pages](README.md)
