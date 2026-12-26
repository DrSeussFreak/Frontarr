# API Sign In People and Lock

These addresses sign you in through Plex, switch between people and accounts on a device, and run the PIN or password lock. They also hold a person's settings and the choice of extra Plex servers.

The common rules (cookie, errors, 423) are on [HTTP API](HTTP-API.md). Below, each "Errors" line lists what the endpoint adds to those.

## Signing in

### `GET /api/hello`
Says that this is a Frontarr server. With `id` and `n`, it proves that the server knows a sign-in, so an app that lost its server can find it at another address without sending the sign-in first.
- **Who:** anyone
- **Query / body:** none, or both of: `id` (first 16 hex characters of the SHA-256 hash of the sign-in cookie), `n` (a random number, 32 hex characters)
- **Answer:** with neither: `{"app":"frontarr"}`. With both: plain text, the hex HMAC-SHA256 of `frontarr-hello:<n>`, keyed with the full hash of the sign-in.
- **Errors:** 400 (badly formed), 404 (no live sign-in starts with that `id`). Both are plain text.

### `GET /api/me`
Says who is using this sign-in and what the app should show.
- **Who:** anyone
- **Query / body:** none
- **Answer:** not signed in: `signedIn` false, `setUp` (has a Plex server been chosen). Signed in: `signedIn`, `id` (the server's number for the person, the same after a rename in Plex), `name`, `owner`, `server` (the Plex server's name), `sections` (libraries: `id`, `title`, `type`, `kind`), `live` (has Live TV), `prefs`, `copiedAt`, `bedtime` (null, or `from`, `to`, `in` seconds), `backtrackarr` (is one connected), `names` (`name`, `display`; from BackTrackarr), `dvr` (may record, so DVR is in their menu), `reports` (BackTrackarr hasn't said they can't see reports). Locked: the same shape with `locked` true, the name, and everything else empty.
- **Errors:** none of its own

### `POST /api/login/start`
Starts a Plex sign-in.
- **Who:** anyone
- **Query / body:** `code` (true: give a short code to type at plex.tv/link, for a TV), `reset` (true: this sign-in is to take off a forgotten lock)
- **Answer:** `id`, and either `url` (the Plex page to open) or `code`. The sign-in lasts 15 minutes.
- **Errors:** 400 (`reset` with no lock on), 429 (200 sign-ins already waiting)

### `POST /api/login/check`
Asks whether the sign-in was approved. The app asks again while the answer says `waiting`.
- **Who:** anyone
- **Query / body:** `id` (from `login/start`), `server` (the chosen server's id, when asked to choose)
- **Answer:** one of: `waiting` true; `choose` (list of `id`, `name`); `done` true (the cookie is set); `done` and `reset` true (the lock was taken off)
- **Errors:** 400 (the sign-in ran out, or a server that is not yours was chosen), 403 (first set-up not from the server's own computer unless `SETUP_FROM=any`; the account owns no server; the account cannot open this server; a lock reset by another Plex account that is not the owner), 424 (the server could not be reached)

### `POST /api/logout`
Signs the current account off this device. Other accounts on the device stay.
- **Who:** signed in (works while locked)
- **Query / body:** none
- **Answer:** `ok`
- **Errors:** none of its own

## People of a Plex Home

### `GET /api/people`
Lists the people of the Plex Home. Guests are left out.
- **Who:** signed in
- **Query / body:** none
- **Answer:** `people` (`id`, `uuid`, `title` which is the person's name, `thumb`, `protected` meaning they have a PIN, `restricted`, `admin`, `guest`), `me` (your id). The list is empty when you are not in a Plex Home.
- **Errors:** 424 if Plex fails

### `POST /api/people/switch`
Switches this device to another person of the Home. A person with a PIN is asked for it, whoever is switching.
- **Who:** signed in
- **Query / body:** `uuid`, `pin`
- **Answer:** `pin` true (send again with the PIN), or `done` and `name`
- **Errors:** 400 (no `uuid`), 429 (five wrong PINs in five minutes), 403 (wrong PIN, or that person cannot open this Plex server), 424

## Accounts on this device

### `GET /api/accounts`
Lists who can be switched to on this device. It also answers when nobody is signed in just now.
- **Who:** anyone (only shows accounts tied to the device's cookie)
- **Query / body:** none
- **Answer:** `accounts` (`id`, `name`, `thumb`, `on`, `keep`, `pin`, `lock`), `keep` (the current person stays signed in), `pick` (should the app ask who is watching)
- **Errors:** none of its own

### `POST /api/accounts/switch`
Switches to an account already on this device.
- **Who:** anyone with this device's cookie
- **Query / body:** `id`, `pin`
- **Answer:** `pin` true, or `done` and `name`
- **Errors:** 403 (that account must sign in here again, Plex signed it out, or wrong PIN), 429 (too many wrong PINs), 424 (Plex could not be asked about the PIN)

### `POST /api/accounts/keep`
Turns "Keep me signed in as me" on or off for the current person.
- **Who:** signed in
- **Query / body:** `on`
- **Answer:** `ok`
- **Errors:** 401

### `POST /api/accounts/remove`
Takes an account off this device.
- **Who:** anyone (only touches this device)
- **Query / body:** `id`
- **Answer:** `ok`
- **Errors:** none of its own. Refused while locked, and may ask to confirm (423).

## The lock

### `GET /api/lock`
Says whether this account has a lock and how it is set.
- **Who:** signed in (works while locked)
- **Query / body:** none
- **Answer:** no lock: `on` false, `locked` false. Otherwise: `on`, `kind` (`pin` or `password`), `locked`, `proved` (PIN given in the last 10 minutes), `when` (`open`, `away` in minutes, `danger`), `keys` (`id`, `kind`, `name`, `at`, `here`; while locked only those usable here), `wait` (seconds before the next try), `set` (when it was set), `name`
- **Errors:** none of its own

### `POST /api/lock/set`
Turns the lock on, or changes the PIN or password. Other devices are then asked for it.
- **Who:** signed in
- **Query / body:** `kind` (`pin`: 4 to 32 digits; `password`: 6 to 200 characters), `secret`, `current` (needed when a lock is already on)
- **Answer:** `ok`
- **Errors:** 400 (bad kind or length), 403 (current one wrong), 429 (wait), 409 (a lock was just set elsewhere)

### `POST /api/lock/off`
Turns the lock off.
- **Who:** signed in
- **Query / body:** `current`
- **Answer:** `ok`
- **Errors:** 400 (nothing typed), 403, 429

### `POST /api/lock/when`
Sets when the lock asks, for this device or for all.
- **Who:** signed in
- **Query / body:** `open` (ask when Frontarr opens), `away` (minutes, 0 is never, at most 1440), `danger` (ask before settings and deleting), `all` (every device), `current`
- **Answer:** `ok`
- **Errors:** 400 (no lock, or bad time), 423 (the PIN is needed), 403, 429, 401

### `POST /api/lock/unlock`
Opens the lock with the PIN or password. It is also how a "confirm" is answered.
- **Who:** signed in (works while locked)
- **Query / body:** `secret`
- **Answer:** `ok`
- **Errors:** 400, 403 (wrong), 429 (waits start after five wrong tries in a row and double, up to an hour)

### `POST /api/lock/now`
Locks this sign-in now.
- **Who:** signed in (works while locked)
- **Query / body:** `opened` (true: the app has just been opened; then it locks only if set to ask on opening)
- **Answer:** `locked`
- **Errors:** none of its own

### `POST /api/lock/challenge`
Gives a random number to sign, for Touch ID, a fingerprint, a face or a passkey. It is good once, for two minutes.
- **Who:** signed in (works while locked)
- **Query / body:** a POST with nothing the handler reads
- **Answer:** `challenge`, `rp` (the host name), `user`, `name`, `keys` (those usable here)
- **Errors:** 400 (no lock on)

### `POST /api/lock/sign`
Opens the lock with a signature over that number.
- **Who:** signed in (works while locked)
- **Query / body:** `id` (the key), `signature`, `client`, `auth` (the last three as base64; `client` and `auth` are for passkeys)
- **Answer:** `ok`
- **Errors:** 403, "That couldn't be checked. Use your PIN or password."

### `POST /api/lock/key`
Adds a fingerprint, face, Touch ID or passkey. The device keeps the private half; the server gets the public half.
- **Who:** signed in
- **Query / body:** `current` (PIN or password), `name`, `public` (base64); for a passkey also `id`, `client`, `auth`
- **Answer:** `id`
- **Errors:** 400 (no lock, unusable key, or 50 keys already), 403, 429

### `POST /api/lock/key/remove`
Removes one of your keys. It does not ask for the PIN.
- **Who:** signed in
- **Query / body:** `id`
- **Answer:** `ok`
- **Errors:** none of its own

## Servers and settings

### `GET /api/servers`
Lists the Plex servers your account can open.
- **Who:** signed in
- **Query / body:** none
- **Answer:** a list of `id`, `name`, `main` (the server Frontarr is set up with), `owned`, `added`
- **Errors:** 424

### `POST /api/servers`
Adds another Plex server to your own libraries, or removes it. A copy then starts.
- **Who:** signed in
- **Query / body:** `id`, `add`
- **Answer:** `ok`; when adding also `copying` (did a copy start)
- **Errors:** 400 (the main server), 404 (your account cannot open it), 424 (not reachable). May ask to confirm (423).

### `POST /api/prefs`
Saves all your settings at once. They are kept on the server, so every device looks the same.
- **Who:** signed in
- **Query / body:** one JSON object, at most 256 KB
- **Answer:** `ok`
- **Errors:** 400 (too large)

### `POST /api/pref`
Changes one setting and leaves the others alone.
- **Who:** signed in
- **Query / body:** `key` (1 to 64 letters, digits, `_ . -`), `value` (null removes it)
- **Answer:** `ok`, `prefs`
- **Errors:** 400

## Where it is in the code

- `web.go`, `accounts.go`, `people.go`, `lock.go`, `hello.go`, `shared.go`, `later.go`

## See also

- [HTTP API](HTTP-API.md)
- [Signing in and people](Signing-In-and-People.md)
- [The lock](The-Lock.md)

---

[All help pages](README.md)
