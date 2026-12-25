# Which Way In

The Mac and Android apps can hold two addresses for Frontarr: one for home and one for everywhere else. They pick the right one by themselves and show which is in use.

## In plain words

At home your device can reach the server directly. Away from home it needs a public address. Give the app both, and it uses the home address whenever that answers. When you leave, it moves to the away address. When you come back, it moves home again. Something that is playing carries on from the same second.

## How to use it

The browser has none of this. It uses whatever address you typed.

**First run.** The app asks "Where is your Frontarr server?" Fill in **Home address**, **Away address** or both, and press **Connect**. One is enough.

**Later.** Open **Settings**, then **Frontarr addresses**. Press **Change…** (Mac) or **Change** (Android), then **Save**. **Save anyway** keeps an address that did not answer. **Put back…** (Mac) or **Put back** (Android) restores what you had. The one in use is marked "in use".

With both addresses set, **Use** offers **Automatic**, **Home only** or **Away only**.

The away address must start with `https://`: "The away address has to start with https://, so nobody on the way can read your sign-in." A home address typed without the rest gets `http://` and port 8788.

When trying an address the app answers with one of:

- "Works"
- "That's Plex's address, not Frontarr's. Frontarr usually answers on port 8788."
- "No answer from there."
- "Something answers there, but it isn't Frontarr."
- "That's another Frontarr server, so you'd sign in again there."

### The sign

| Sign | Colour | Meaning |
|---|---|---|
| **At home** | green | Using the home address |
| **Away** | orange | Using the away address |
| **No server** | red | Neither answers |
| **Offline** | red | Showing [the device's own copy](The-Devices-Own-Copy.md) |

On the Mac it sits at the bottom of the sidebar (only the dot when the sidebar is narrow). On Android it is in the menu, and also in the top bar on narrow screens when you are not at home. With only one address, an `https` address counts as Away and any other as Home.

### Home Wi-Fi (optional)

In **Home Wi-Fi (optional)** you can name your home network, or several, with commas. **Use the one I'm on now** fills it in. With this set:

- On home Wi-Fi, the home address is tried up to three times, a second apart.
- On other Wi-Fi (and, on Android, mobile data) the away address is used straight away.

This needs permission to use location, because that is how systems protect Wi-Fi names. The name stays on the device. On a cable or a VPN the network cannot be told, and the app just tries the addresses.

## Details

- The app looks every 30 seconds, or every 10 seconds when nothing answers. The Mac looks while the app is in front or music is playing. Android looks while the app is on screen. Both only while signed in.
- It also looks again 2.5 seconds after the network changes, and when a request fails (at most once every 8 seconds).
- The Mac goes onto its own copy after two looks in a row with no answer. Android does so after one.
- Errors 502 to 504 and 520 to 524 count as "this way failed". A read is tried once more.
- While something plays through the away address, home is checked every 60 seconds. Downloads prefer home.
- Playing carries on: the stream is reopened at the other address from the same second. The apps keep trying for about two minutes before giving up.

### Making sure it is your server

Before the app sends your sign-in to an address, it asks that server to prove it already knows it. The app sends a random number to `/api/hello`, and only your own server can answer correctly. Without a sign-in yet, the app just checks that something answers at `/healthz`.

### Other extras

- **Android** can search your home network for the server if it has moved. This happens when the home address is plain `http`, there is no away address and you are signed in. If you typed Plex's address on the first screen it may say Frontarr was found on the network at another address, and ask you to tap **Connect**.
- **Mac** can keep a list of several Frontarr servers, under **Settings** → **Account** → **Frontarr servers**, with **Add a server…**, **Switch**, **Sign out** and **Remove**. Android has **Use another server**.

## Limits

- The two addresses must lead to the same server. A different server means signing in again.
- The web app has no sign and no switching.

## Not yet checked on real devices

Checked on an Android emulator with a stand-in server: the sign followed the home address being cut, restored and both being cut, and songs played on through switches. Not checked: the Mac app on screen, and walking off home Wi-Fi with a real phone.

## Where it is in the code

`Way.swift`, `Way.kt`, `WayTest.kt`, `Connection.swift`, `Connection.kt`, `API.swift`, `Api.kt` (`lookAtWay`, `choose`, `noServer`), `hello.go`.

## See also

[The device's own copy](The-Devices-Own-Copy.md), [Mac app](Mac-App.md), [Android app](Android-App.md), [Installing the server](Installing-the-Server.md)

---

[All help pages](README.md)
