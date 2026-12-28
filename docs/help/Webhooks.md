# Webhooks

Webhooks are automatic messages between programs. Frontarr can tell other services what happens, and other services can tell Frontarr to look for changes. Only the owner can set them up.

## In plain words

- **Frontarr tells others:** for example, a Discord message when something is added.
- **Others tell Frontarr:** Plex, Sonarr or Radarr send a note to a private address, and new titles show up in about a minute.

## Where to find it

| App | Where |
|---|---|
| Web | **Settings** → **Set up webhooks** |
| Mac | **Webhooks** in the sidebar, or the Settings window |
| Android | **Webhooks** in the menu |

If the lock is set to ask before settings, it asks before you can open this page. See [The lock](The-Lock.md).

## Frontarr tells others

### Add one

1. Press **Add a webhook**.
2. Give it a name (up to 60 characters).
3. Pick where to **Send to**:

| Kind | What it needs |
|---|---|
| A Discord channel, picked from a list | BackTrackarr. No address to paste. |
| Discord, with a pasted webhook address | the address from Discord |
| ntfy | your ntfy address |
| Home Assistant or anything else | an address that accepts JSON |

4. Add a **Secret** if you want messages signed (pasted-address kinds only).
5. Under **Send when**, tick the events.
6. Press **Save**, then **Send a test**. It says "It arrived".

**Remove** deletes it. You can have up to 20, each with an on/off switch. Saved addresses and secrets are never shown again; you see only the host name. Leave a box empty to keep what is saved.

### Events

| On screen | When | Ticked to start |
|---|---|---|
| Started playing | someone presses play | no |
| Paused | paused | no |
| Carried on | resumed | no |
| Stopped | stopped | no |
| Watched | finished (90% or more), or marked watched | yes |
| Rated | someone rates a title | no |
| Added to the library | something new | yes |
| Recording finished | a DVR recording is done | no |
| Recording failed | a DVR recording failed | no |
| Plex stopped answering | after two missed checks | yes |
| Plex is back | it answers again | yes |

Playing events come from Frontarr's own apps. Watched and rated also come from other Plex apps, within about two minutes.

### Discord through BackTrackarr

Pick a channel from the list, grouped by category. A channel not yet set up is added when you save. If a list is empty, add a Discord bot or channel on BackTrackarr's Notifications page. If the channel is later removed there, the webhook is marked "needs a new channel" and stays quiet until you pick one.

## Others tell Frontarr

1. Under **Others tell Frontarr**, press **Turn on**.
2. Copy the address (**Copy** on Android, **Copy address** on Mac).
3. Paste it into Plex (Settings, Webhooks; this needs Plex Pass), and into Sonarr and Radarr (Settings, Connect, Webhook).
   - With two copies of one app, give each its own **Instance Name** (in Sonarr or Radarr: Settings, General). Otherwise both call themselves "Radarr" here. An **Application URL** that is the same as the address under Connections works too.

Anyone who has the address can make Frontarr look for changes, so keep it private. **Make a new address** stops the old one. **Turn off** stops it altogether. If the address says localhost and the other app runs on another computer, use this computer's network address instead.

### What a message makes Frontarr do

Frontarr does not trust what is inside. It only uses the message as a nudge to check for itself.

| Message | What happens |
|---|---|
| Plex, about the library | looks for new titles after 20 seconds |
| Plex, about playing | checks watched state after 3 seconds |
| Sonarr or Radarr (not test, grab or health) | looks after 45 seconds, and again after 4 minutes |

Many messages at once lead to one look, not many.

## Details

### What is sent

- Discord: a line of text. It cannot ping anyone.
- ntfy: plain text, with the title "Frontarr".
- Anything else: JSON with `event`, `text`, `at`, `user`, `item`, `position` (milliseconds), `rating`, `count` and `app`.
- With a secret, the header `X-Frontarr-Signature: sha256=<hex>` carries an HMAC-SHA256 of the body, so the receiver can check it came from you.

### Delivery

- Each try has 15 seconds. Redirects are not followed.
- No answer, a server error or "too many requests" is tried again after 10 seconds, 1 minute and 10 minutes. Other refusals are not retried.
- At most 200 messages wait; more are dropped.
- A test is sent once.
- **Sent lately** and **Received lately** keep the last 30 each, only until the server restarts. Sends also appear in [Activity](History-Activity-and-Reports.md).

### Incoming address

`POST /hook/{token}` needs no sign-in: the long random token is the protection. A wrong or switched-off address answers "not found". The body may be JSON or Plex's form upload, up to 8 MB.

## Limits

- Owner only.
- Events that happen while the message queue is full are lost.

## Where it is in the code

`hooks.go`, `hookchannels_test.go`; `web/app.js`; `Webhooks.swift`; `Hooks.kt`. The README also has a Webhooks section.

## See also

- [BackTrackarr](BackTrackarr.md)
- [Live updates](Live-Updates.md)
- [Privacy and security](Privacy-and-Security.md)

---

[All help pages](README.md)
