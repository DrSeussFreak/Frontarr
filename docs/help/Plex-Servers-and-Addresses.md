# Plex Servers and Addresses

This page is about how the Frontarr server reaches your Plex server, and about other Plex servers shared with you. The address your phone or computer uses to reach Frontarr is a different thing: see [Which way in](Which-Way-In.md).

## In plain words

- Frontarr finds your Plex server when you first sign in.
- You can give it a home address and an away address. It picks the one that works and changes if it stops working.
- Servers that other people share with you can be added next to your own.
- The owner sets the time zone Frontarr uses for dates.

## How to use it

### Choosing the server

The server is chosen at the first sign-in. If your account owns several, Frontarr asks **Which server should Frontarr use?** See [Signing in and people](Signing-In-and-People.md).

### Your own addresses (owner only)

Web: Customize, **Plex addresses**. Mac and Android: **Plex addresses** in settings.

1. Look at which address is **In use**.
2. Choose **Change**.
3. Fill in **Home address** (for example `192.168.1.20` or `http://192.168.1.20:32400`) and/or **Away address** (for example `https://plex.example.com`).
4. Choose which to use: **Automatic**, **Home only** or **Away only**.
5. Choose **Save**. Frontarr tests the addresses first.

If one address does not work from where the server is, it says **Not saved yet** (wording differs slightly between apps). **Save anyway** keeps it. **Put back** returns to the previous settings.

The test answers with one of these:

| Answer | Meaning |
|---|---|
| **Works** | Good |
| **No answer from there.** | Nothing replied |
| **Something answers there, but it isn't Plex.** | Wrong address or port |
| That's another Plex server | It answers, but it is not yours |

### Servers shared with you

1. Web: Customize, **Servers**. Mac and Android: **Servers** in settings.
2. Each is tagged **Main**, **Yours** or **Shared** (web).
3. Choose **Add** or **Remove**.

Adding a server starts a copy. Its libraries appear next to yours, with the server's name added to the title. This choice is per person.

### Time zone (owner only)

Web: Customize, **Time zone**. Mac: **Time zone** in settings. The web app has a button to use this device's zone. No time zone setting was found in the Android app.

## Details

### Rules for addresses

| Rule | Detail |
|---|---|
| Home address without `http` | `http://` and port 32400 are added |
| Home address on plain http | Only for private network addresses and names. A public internet address must use https. |
| Away address | Must be https, so your sign-in stays private. `https://` is added if missing. No port is added. |
| `.plex.direct` address without a port | Port 32400 is added |
| Other | No user names, passwords or query text in an address |

At least one address is needed to save. An address that answers as a different Plex server is refused.

### How Frontarr picks

Frontarr only picks between addresses once you have set a home or away address.

1. It tries home first: the certified `.plex.direct` address found at sign-in, then your home address. Each gets 2 seconds.
2. Then it tries the away address, for 8 seconds.
3. **Home only** and **Away only** limit which are tried.
4. Each must answer as your own server (checked by its identifier, without sending your sign-in).

It checks again every 20 seconds, and at once when a request to Plex gets no answer or an error from the server side (code 502 or higher).

At the very first sign-in, Frontarr tries the server's local addresses, then its remote ones, 3 seconds each. It does not use Plex's relay.

### Shared servers

- Titles from them have keys that start with `s2_` and so on.
- If a shared server can't be reached, what was copied stays.
- Removing a server clears its items at the next copy.
- Possible messages: the server may be off or its owner hasn't turned on remote access; your Plex account can't open it; the main server can't be added.
- Their libraries can't be managed from Frontarr. See [Managing libraries](Managing-Libraries.md).

### Time zone

- It decides the dates used in smart-list rules and in Frontarr's log. See [Smart playlists](Smart-Playlists.md).
- Order: the setting in Frontarr, then the `TZ` environment setting, then UTC (or the computer's own zone when Frontarr runs outside a container).
- An unknown name is refused with **Frontarr doesn't know that time zone.**

### Routes

`/api/addresses`, `/api/addresses/test`, `/api/servers`, `/api/timezone`. Changing these asks again if [The lock](The-Lock.md) is set to. Moving to a new server carries the addresses along: see [Backup and restore](Backup-and-Restore.md).

## Limits

- Only the owner can see or change the Plex addresses and the time zone.
- The addresses apply to the whole Frontarr server, not to one person.

## Where it is in the code

| Part | File |
|---|---|
| Reaching Plex and sending requests | `plex.go` |
| Home and away addresses | `address.go` |
| Time zone | `timezone.go` |
| Shared servers | `shared.go` |
| Mac | `apps/apple/Frontarr/PlexAddresses.swift`, `apps/apple/Frontarr/ServerSettings.swift` |
| Android | `PlexAddresses` in the Kotlin sources |

## See also

- [Which way in](Which-Way-In.md)
- [Server settings and environment](Server-Settings-and-Environment.md)
- [Settings](Settings.md)
- [How Frontarr copies Plex](How-Frontarr-Copies-Plex.md)

---

[All help pages](README.md)
