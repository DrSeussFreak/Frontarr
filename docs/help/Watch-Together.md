# Watch Together

Two or more people can watch the same film or episode, each on their own screen. When one pauses, plays or jumps, it happens for everyone.

## In plain words

- One person plays something and starts a room.
- They send the code or the link.
- The others join. Everyone needs to be able to sign in to this Frontarr.

## How to use it

### Start a room

While something plays, choose **Watch together** in the player. You get a code of 6 letters and numbers, and a link.

### Join a room

Open **Watch together** in the menu and type the code, or open the link. The web, Mac and Android apps can all join.

### While watching

- Anyone in the room can pause, play, jump or choose another title.
- You are told who did it, and when someone joins or leaves.
- **Leave the room** to go on alone. Closing the player also leaves.

### Share a link

**Share** (on a title page, and in the player) makes a link to a title. From the player, the link includes the moment you are at. It opens for anyone who signs in to this Frontarr.

The link uses the away address if the owner has set one, otherwise the home address. With neither set, it may only work on the computer that made it.

## Details

- Rooms are held in the server's memory. After a restart, join again.
- A person not heard from for 45 seconds is dropped. An empty room is kept for 30 minutes. At most about 200 rooms can be open.
- On the web, everyone plays at normal speed while in a room, and a player that drifts more than a few seconds catches up by itself.
- If a browser will not start a video by itself, press Play to join in.
- You cannot join a room that is showing something your account is not allowed to see.
- Server routes: `/api/together`, `/api/together/{id}`, `GET /api/share/{key}`.

### Discord status

A separate extra: a line in a Discord channel saying what you are watching. It needs [BackTrackarr](BackTrackarr.md). The owner chooses the channel (on the web, under Customize), and each person turns it on for themselves. Only people who turn it on are shown. It goes away when you stop. Server routes: `GET` and `POST /api/status`.

## Limits

- It does not carry sound or chat between people. Each plays the title from the server.
- Not available while an app is working from its own offline copy.

## Where it is in the code

`together.go`, `together_test.go`, `web/together.js`, `Together.swift`, `Together.kt`.

## See also

[Casting and remote](Casting-and-Remote.md), [Playing and resume](Playing-and-Resume.md), [Signing in and people](Signing-In-and-People.md), [Server settings and environment](Server-Settings-and-Environment.md)

---

[All help pages](README.md)
