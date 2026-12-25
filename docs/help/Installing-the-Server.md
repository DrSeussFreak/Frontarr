# Installing the Server

This page shows how to put the Frontarr server on a computer, and how to set it up the first time. The usual way is Docker, on a machine that is always on.

## In plain words

The server is one program. It talks to Plex, keeps its own copy of your library's details, and shows the web app in a browser. Your Mac and Android apps connect to it.

After you install it, you sign in once with the Plex account that owns your Plex server. That account is "the owner". Until someone has done this, Frontarr is not set up.

**Do that first sign-in before you make Frontarr reachable from the internet.** The first owner of any Plex server to sign in sets it up.

## How to use it

Pick one way.

### With Portainer

1. While the server image is private, Portainer needs permission to pull it (skip steps 1 and 2 if the image is public). Go to **Registries**, then **Add registry**, then **Custom registry**.
2. Use the address `ghcr.io`. Turn authentication on. Enter your GitHub name and a GitHub token (classic) that has only the `read:packages` permission.
3. Go to **Stacks**, then **Add stack**, then **Web editor**. Name the stack `frontarr`.
4. Paste the file `deploy/portainer/stack.yml`. Everything is in it. No env file or variables are needed.
5. Deploy the stack.
6. Do the first sign-in (below).

### With Docker Compose

1. While the image is private, log in to `ghcr.io` on that machine with a GitHub token that has only `read:packages` (for example with `docker login ghcr.io`).
2. Use `docker-compose.yml` from the project.
3. Run `docker compose up -d`.
4. Do the first sign-in (below).

To build the image from the source code instead of downloading it:

```
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
```

### With plain Docker

The image needs a folder for its data and port 8788:

```
docker run -d --name frontarr --restart unless-stopped -p 8788:8788 -v /opt/docker/frontarr/data:/data ghcr.io/drseussfreak/frontarr:latest
```

### First sign-in

1. From a computer on your home network, open `http://192.168.1.20:8788` (use your server's own address).
2. Choose **Sign in with Plex**, or **Sign in with a code**.
3. Sign in with the Plex account that owns your Plex server.
4. If that account owns more than one server, the page asks **Which server should Frontarr use?**

The Plex server must be on, and reachable from the machine Frontarr runs on. An account that does not own a server is turned away at this first step.

After that, the other people of your home can sign in. See [Signing in and people](Signing-In-and-People.md).

### Why "set up from another computer" is allowed in Docker

Normally Frontarr only lets the first set-up happen from the computer it runs on, so nobody else on the network can claim it. Inside a container it cannot tell which computer is asking. So the Docker image sets `SETUP_FROM=any`, which allows set-up from any computer. That is why you should set it up right after starting it.

### Behind SWAG

SWAG is the linuxserver.io reverse proxy. It gives Frontarr an `https` address for use away from home.

1. Do the first sign-in at home, on port 8788, before turning this on.
2. Copy `deploy/swag/frontarr.subdomain.conf.sample` to `/config/nginx/proxy-confs/frontarr.subdomain.conf` (drop `.sample`).
3. Make sure your certificate covers `frontarr.example.com` (your own domain). Add `frontarr` to SWAG's `SUBDOMAINS`, or use a wildcard certificate.
4. If SWAG and Frontarr share a Docker network, keep `$upstream_app frontarr`. If not, put the Frontarr machine's home network address there.
5. Restart SWAG.

Do not put Authelia or another sign-in page in front of it. The phone, Mac and TV apps cannot get through one. Frontarr has its own sign-in, through Plex.

The sample also turns off buffering for video and music (the `/stream/` part), and allows uploads up to 20 MB.

## Details

### The account the server runs as

In Docker, the server starts as `root` only long enough to make the data folder its own. Then it gives up `root` for good, before it opens the database or listens. No helper container and no `user:` line are needed.

| Setting | What it does |
|---|---|
| `PUID`, `PGID` | The user and group the server runs as. Default 65532 for both. |
| `PUID=0` | Stay `root`. |

- On each start, only files that belong to someone else are changed, so later starts are quick.
- If the container is not allowed to change owners or users (for example `cap_drop: ALL`), it stays `root` and writes a "Staying root, as before" line in the log.
- If you set a `user:` line yourself and that user cannot write to the data folder, the server stops and prints the `chown` command to run.

### Resource limits

The compose file and the Portainer stack limit the container to 512 MB of memory and 1 CPU. The port is 8788. The data folder on the host is `/opt/docker/frontarr/data`. The restart rule is `unless-stopped`.

### Checking that it is alive

`http://192.168.1.20:8788/healthz` answers `ok`. It needs no sign-in. The image and compose files do not define a Docker health check of their own.

### Without Docker

- **From the source code:** `go run .` in the project folder. It listens on `http://127.0.0.1:8788`, so only that computer can reach it. Set `LISTEN=:8788` to let other devices in. The first set-up must then still be done on that computer.
- **The Mac app's server:** the Mac app has the server inside. On a new Mac the app asks where your server is. Under **No server yet?** choose **Use the server in this Mac app**. It listens on port 8788, so phones and TVs on your network can use it. **Settings**, then **Connection**, shows **Address for other devices**. It stops when you quit the app. Closing the window does not quit it, and quitting asks first. See [Mac app](Mac-App.md).

To move from the Mac app's server to a Docker server later, see [Backup and restore](Backup-and-Restore.md).

## Limits

- The server needs a Plex server. It does not play or hold files on its own.
- One Frontarr server is set up for one Plex server. Shared servers from other people can be added afterwards.
- The data folder holds Plex sign-ins. Keep it private. See [Data folder and database](Data-Folder-and-Database.md).

## Where it is in the code

- `Dockerfile`, `docker-compose.yml`, `docker-compose.build.yml`
- `deploy/portainer/stack.yml`, `deploy/swag/frontarr.subdomain.conf.sample`
- `main.go`, `privileges_linux.go`, `web.go` (first set-up)
- `apps/apple/Frontarr/App.swift` (the server inside the Mac app)

## See also

- [Updating the server](Updating-the-Server.md)
- [Server settings and environment](Server-Settings-and-Environment.md)
- [Data folder and database](Data-Folder-and-Database.md)
- [Plex servers and addresses](Plex-Servers-and-Addresses.md)

---

[All help pages](README.md)
