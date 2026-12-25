# The Lock

The lock makes Frontarr ask for a PIN, a password, a fingerprint or a passkey before anyone can use it as you. It is off until you turn it on, and it belongs to your account on every device.

## In plain words

- Without the lock, anyone holding your signed-in device can use Frontarr as you.
- With it, Frontarr asks who you are when it opens, after you have been away, and before risky things.
- If you forget the PIN, you sign in to Plex again and the lock comes off. So the lock is only as safe as your Plex sign-in.

## How to use it

### Turning it on

1. Open **Accounts** and choose **Lock…** (also under Customize on the web, and in settings on the Mac).
2. Choose **Turn on…**.
3. Pick **PIN** or **Password** and type it.
4. Choose **Turn the lock on**.

A PIN is 4 to 32 digits. A password is 6 to 200 characters. The device you turn it on from stays open. Your other devices lock.

To change it, use **Change…**. To remove it, use **Turn off…**. Both ask for the current one.

### When it asks

Set this under **When it asks on this device**. **Use these on all my devices** copies the choice everywhere. Finish with **Save when it asks**.

| Choice | Choices | Start value |
|---|---|---|
| **When Frontarr opens** | on or off. Half an hour without use counts as opening it again. | on |
| **After being away for** | Never, 1, 5, 15, 30 minutes, 1 hour, 4 hours | 15 minutes |
| **Before settings, deleting and managing libraries** | on or off. After you type it, not again for ten minutes. | on |

It always asks when someone switches to your account.

**Lock now** locks straight away.

### The locked screen

The web screen says **Frontarr is locked.** It has a box for the PIN or password and **Unlock**, plus:

- **Use a passkey** (where one is set up)
- **Forgot it?**
- **Or switch to** another account on this device
- **Add account** and **Sign out …**

The box **Is it you?** appears before risky things.

### Fingerprint, face and passkeys

| Where | What to choose |
|---|---|
| Web | **Add a passkey for this browser…** under **Touch ID, fingerprint, face, Windows Hello**. **Remove** takes one off. |
| Mac | **Unlock with Touch ID on this Mac…** |
| Android | **Use my fingerprint or face here…** (needs Android 11 or newer and a strong fingerprint or face sensor) |

Adding one needs your current PIN or password. Passkeys work only at Frontarr's https address (or on the server computer itself, as localhost).

### Forgot it

1. Choose **Forgot it?**, then **Sign in to Plex again**.
2. Sign in as the locked account. A child, or anyone without a Plex sign-in of their own, can have the owner of the server sign in instead.
3. The lock, its fingerprints and passkeys, and its timing choices are removed. If the owner did this, the owner is not signed in by it.

## Details

### What a locked account can do

Almost nothing. The server refuses every request with code 423, except the ones needed to see who is there and to unlock: `/api/me` (which gives only the name), accounts, switching, signing out, signing in and the lock's own routes. The refusal message also says that an older Frontarr app has to be updated for this.

The live update line also ends when the account is locked. Web pages reload when they lock, so nothing stays on screen or in memory.

### Confirm again for risky things

With the third choice on, these ask again unless you typed it in the last ten minutes:

| Area | What asks |
|---|---|
| Backup, moving to a new server, webhooks | everything, including looking |
| Libraries, editing details and posters, Plex addresses, time zone, Plex servers, bedtimes, *arr connections, BackTrackarr settings and pairing, removing accounts or offline items | changing something |
| Lists | deleting |

The pages for settings, *arr apps, webhooks and libraries ask when you open them. Refreshing one title and "copy from Plex" are not on the list.

### Background requests

Some requests run by themselves (notices, live updates, the copy's status, offline sync, a widget). These do not count as using Frontarr, so they do not hold the lock open. Apps mark such requests with the `X-Frontarr-Quiet` header. "Use" is noted at most every 20 seconds.

### Wrong tries

- The first four wrong tries have no wait.
- From the fifth, you must wait: 30 seconds, then doubling, up to one hour.
- The count belongs to the account, across all devices.
- Wrong tries are written to Activity. See [History, Activity and reports](History-Activity-and-Reports.md).
- The message on a refusal for too many tries suggests **Forgot it?**

### How it is stored and checked

- The server never stores the PIN. It stores a salted hash (PBKDF2, SHA-256, 600,000 rounds).
- For fingerprint, face and passkeys the server stores only a public key. It sends a one-time challenge (good for two minutes), the device signs it, and the server checks it.
- A device key (Mac Touch ID, Android fingerprint) works only on that device. It is made to stop working if the fingerprints or face on the device change.
- A passkey works from any device or browser that holds it, at the same web address.
- An account can have 50 keys and passkeys at most.

Routes: `/api/lock`, `/api/lock/unlock`, `/api/lock/now`, `/api/lock/when`, `/api/lock/key`, `/api/lock/key/remove`, `/api/lock/challenge`, `/api/lock/sign`. See [API: sign-in, people and lock](API-Sign-In-People-and-Lock.md).

### Without the server

The Mac and Android apps keep their own salted hash of the PIN, so a locked app can still open what is on the device (downloads, and on the Mac its own copy of the lists) after your fingerprint or PIN. The hash is saved when you type the PIN while connected. If you never did, the app says it can't check it yet and to unlock once while connected. It is dropped when the lock changes. The same growing waits apply. The server unlocks when it can be reached again. See [The device's own copy](The-Devices-Own-Copy.md) and [Downloads and offline play](Downloads-and-Offline-Play.md).

### Other things the apps do

- Locking pauses the sound on Android.
- On the Mac, playing sound counts as use, so it does not lock in the middle of music.
- A download that is refused because of the lock waits and says **Waiting for Frontarr to be unlocked.** (Mac).
- Mac Shortcuts answer **Frontarr is locked. Unlock it first.**
- The Android widget shows **Frontarr is locked.**

## Limits

- The lock protects Frontarr, not your Plex account or other Plex apps.
- A casting session that was already started, and the Explore poster pictures, do not go through the lock.
- The read key that BackTrackarr is given is not subject to the lock. It can only read. See [Connections and *arr apps](Connections-and-Arr-Apps.md).

## Not yet checked on real devices

The project's build records show Touch ID on a Mac and the fingerprint on an Android phone as confirmed. Password unlocking, switching to a locked account, the away timer and downloads while locked were tried in a test copy against a pretend Plex server. Passkeys, TVs and tablets are not recorded as tried.

## Where it is in the code

| Part | File |
|---|---|
| Server | `lock.go` (behaviour tests: `lock_test.go`) |
| Web | `web/lock.js` |
| Mac | `apps/apple/Frontarr/Lock.swift` |
| Android | `Lock.kt` |

## See also

- [Signing in and people](Signing-In-and-People.md)
- [Privacy and security](Privacy-and-Security.md)
- [Changes made offline](Changes-Made-Offline.md)

---

[All help pages](README.md)
