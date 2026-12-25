# HTTP API

These pages list the addresses the Frontarr server answers, for people who write or fix an app that talks to it. This page explains what they all have in common: where to send requests, how signing in works, and what the errors mean.

## Where the server is

The server listens on the address in the `LISTEN` setting. Without it, that is `127.0.0.1:8788` (this computer only). The Docker image sets `:8788`, so a server in Docker is reached at, for example, `http://192.168.1.20:8788`. Behind a web proxy it may be something like `https://frontarr.example.com`.

The server itself speaks plain HTTP. HTTPS comes from a proxy in front of it.

## Requests and answers

- Answers are JSON, with `Cache-Control: no-store`. Pictures, video, the event line and `/api/hello` are the exceptions.
- Request bodies are JSON unless a page says otherwise. Most handlers read at most 1 MB.
- A route that reads a body needs one. An empty or broken body gets 400, "that request couldn't be read".
- Field names in a body are written in lower case on these pages. The server does not care about upper or lower case there.
- Gzip is used in one place only: `GET /api/changes`, when the caller accepts it.

## Signing in

Signing in goes through Plex (see [API: Sign-in, people and the lock](API-Sign-In-People-and-Lock.md)). The server then sets one cookie.

| Cookie | How it is set |
|---|---|
| name `frontarr` | path `/`, `HttpOnly`, `SameSite=Lax`, `Secure` when the request came over HTTPS (directly, or `X-Forwarded-Proto: https`) |

The server keeps only a hash of the value. An account stays usable on a device for 90 days after it signs in, or until it signs out when "Keep me signed in as me" is on. A browser keeps a cookie 400 days at most. When an account on the device has that switch on, `GET /api/accounts` renews the cookie.

There is one other way in. A BackTrackarr that has been paired may send `Authorization: Bearer <its key>` on `GET` requests. It is then treated as the owner. It cannot change anything this way.

## Errors

An error is a status code and:

```
{"error": "A sentence that can be shown to a person."}
```

| Code | Meaning |
|---|---|
| 400 | The request was not understood or not allowed as written. |
| 401 | "Sign in first." There is no valid sign-in. |
| 403 | Signed in, but not allowed: owner only, a hidden library, a wrong PIN, past bedtime, downloads turned off, and so on. A browser request from another website is also refused with 403. |
| 404 | "That isn't in your library.", or the thing named is gone. |
| 409 | Something else got there first, or something needed is not connected. |
| 423 | The lock. See below. |
| 424 | Plex or another app failed. |
| 429 | Too many tries or too many at once. Wait and try again. |
| 500 | "Something went wrong." Details go to the server log and the Activity page. |

An address that does not exist gets a plain-text answer, not JSON.

### 423: the lock

Two kinds, told apart by one extra field:

- `{"error": …, "locked": true}`: Frontarr is locked for this sign-in. Only a few addresses still work: `/api/me`, `/api/accounts`, `/api/accounts/switch`, `/api/logout`, `/api/login/start`, `/api/login/check`, `/api/lock`, `/api/lock/unlock`, `/api/lock/now`, `/api/lock/challenge` and `/api/lock/sign`.
- `{"error": …, "confirm": true}`: not locked, but this action asks for the PIN or password again. Send it to `POST /api/lock/unlock`, then repeat the request. It then counts for 10 minutes, and each such action starts the 10 minutes again.

"Confirm" applies when the lock is set to ask before settings and deleting. It covers:

- every request under `/api/backup`, `/api/move` and `/api/hooks`, reading included
- changes (not `GET`) under `/api/library`, `/api/libraries`, `/api/meta`, `/api/arr/connect`, `/api/addresses`, `/api/timezone`, `/api/servers`, `/api/bedtime`, `/api/backtrackarr/autodelete`, `/api/backtrackarr/pair`, `/api/backtrackarr/self`, `/api/accounts/remove`, `/api/offline/remove`
- `POST /api/backtrackarr`
- `DELETE` under `/api/list`

It does not cover deleting a list with `POST /api/list/{id}/edit` and `op: "delete"`.

### 424: why not 502

The server turns 502, 503 and 504 into 424. A proxy such as Cloudflare puts its own page in place of those codes, and the apps would think Frontarr itself was gone. 424 means Frontarr answered, and Plex or another app did not.

## The quiet header

Send `X-Frontarr-Quiet: 1` on requests an app makes by itself, with nobody touching it. Such a request does not put off the lock. These addresses are always quiet: `/api/offline/sync`, `/api/notifications`, `/api/center`, `/api/notices`, `/api/lock`, `/api/copy`, `/api/events`.

## The fresh header

Send `X-Frontarr-Fresh: 1` when a person asks for a page again on purpose (a pull-down, a Refresh button). The server then sets aside the answers it keeps ready: the lists page is worked out again, and Home waits up to two seconds for Plex's own Continue watching instead of giving the previous one. Do not send it on ordinary requests; they are quicker without it.

## Owner only

"The owner" is the Plex account that owns the Plex server. Owner-only routes answer anyone else with 403, "Only the owner can do that." or a sentence of their own.

## Hidden libraries

BackTrackarr can hide Plex libraries from a person. For anyone but the owner:

- opening something in a hidden library (by key, section or picture address) gets 403, "You don't have access to that."
- every JSON answer is filtered, so titles from hidden libraries are left out

## Addresses that are not the JSON API

| Address | Sign-in | What it is |
|---|---|---|
| `GET /` | no | The web app's files, built into the server. Sent with `Cache-Control: no-cache`; the scripts and style sheet carry a version in their address. |
| `GET /healthz` | no | Answers `ok`. For health checks. |
| `GET /api/hello` | no | Says this is Frontarr, and lets an app find its server again. |
| `GET /img` | yes | Pictures. See [API: Browsing and titles](API-Browsing-and-Titles.md). |
| `GET /stream/` | yes | Video and sound from Plex. See [API: Playing and progress](API-Playing-and-Progress.md). |

## The API pages

- [API: Sign-in, people and the lock](API-Sign-In-People-and-Lock.md): signing in and out, people, accounts on a device, the PIN lock, servers, settings.
- [API: Browsing and titles](API-Browsing-and-Titles.md): Home, libraries, search, title pages, photos, folders, ratings, watched.
- [API: Playing and progress](API-Playing-and-Progress.md): starting video and music, downloads, tracks, subtitles, progress, the stream.
- [API: Lists](API-Lists.md): playlists, collections, smart lists.
- [API: Live TV and recording](API-Live-TV-and-DVR.md): the guide, tuning, recording rules.
- [API: Events, changes and offline](API-Events-Changes-and-Offline.md): live notices, the device's own copy, changes sent later, downloads kept on devices.
- [API: Owner tools](API-Owner-Tools.md): libraries, editing titles, backup, activity, checkup, webhooks, copying, addresses.
- [API: Connections and BackTrackarr](API-Connections-and-BackTrackarr.md): Sonarr, Radarr and others, and BackTrackarr.
- [API: Extras](API-Extras.md): audiobooks, explore, watch together, cast, year, reports, notifications, bedtime, ask.

## Where it is in the code

- `web.go` (`api()`, `handler()`), `lock.go`, `accounts.go`, `hide.go`, `hello.go`, `main.go`

## See also

- [Privacy and security](Privacy-and-Security.md)
- [The lock](The-Lock.md)
- [Server settings and environment](Server-Settings-and-Environment.md)

---

[All help pages](README.md)
