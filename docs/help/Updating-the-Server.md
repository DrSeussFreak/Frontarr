# Updating the Server

This page explains how a new version of the server is built, and how to put it on your machine.

## In plain words

When a change to the server is saved to the project's main branch on GitHub, GitHub tests it and builds a new server image by itself. Your machine does not change until you tell it to download the new image.

Your data stays where it is. You update the program, not the data folder.

## How to use it

First wait for GitHub to finish. The job is called **Image**, under the project's Actions.

**Portainer:** open the `frontarr` stack and redeploy it, with the option to pull the image again turned on.

**Docker Compose:**

```
docker compose pull
docker compose up -d
```

**If you build the image yourself:** get the new code, then

```
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
```

Then reload any open browser tab.

Updating the server does not update the Mac or Android apps. Those are built separately. See [Building from source](Building-from-Source.md). The server inside the Mac app changes only when the Mac app is built again.

## Details

### What starts a new build

The workflow is `.github/workflows/image.yml`. It runs on a push to `main` that changes any of:

- a `.go` file, `go.mod` or `go.sum`
- anything in `web/`
- `Dockerfile` or `.dockerignore`
- the workflow file itself

It can also be started by hand (`workflow_dispatch`). Changes to only the apps, the README, the compose files or `deploy/` do not build a new image.

### What it tests first

No image is published unless these pass:

1. `go vet ./...`
2. `go test ./...`
3. The container builds, starts and answers `/healthz`, `/api/me` and the themes file.
4. It owns its data folder and does not stay `root`: with an empty folder owned by `root`, after a restart, with a folder made by the old helper, and with `PUID`/`PGID`.
5. Started as a user that cannot write, it says what to do.
6. Run as `root` on purpose with very few rights, it stays `root`.

### What it publishes

- The image `ghcr.io/drseussfreak/frontarr`.
- Tags: `latest`, and one made from the short commit id (the build tool normally writes it as `sha-` followed by seven characters).
- Built for two kinds of processor: `linux/amd64` and `linux/arm64`.

To stay on one version, or go back to one, put its short-id tag in place of `latest` in your compose file or stack.

### Why the web pages change at once

A proxy such as Cloudflare can keep old files. To stop that, the server tells browsers and proxies to check the pages again each time (`Cache-Control: no-cache`). The main page also names each script and the style sheet with a fingerprint of its contents (`app.js?v=...`), so a changed file has a new address.

### What happens to your data

- The data folder is outside the image, so it is kept.
- At start, the server adds any new tables or columns the new version needs to the database. It may also re-read some facts from the copy it already holds.
- Sign-ins last 90 days and are stored in the database, so an update does not sign anyone out.

It is a good idea to copy the data folder before a big update. See [Backup and restore](Backup-and-Restore.md).

## Limits

- The server does not update itself and does not tell you a new image is ready.
- There is no built-in way to undo an update to the database.

## Not yet checked on real devices

- Going back to an older image after a newer one has changed the database has not been checked for this page.

## Where it is in the code

- `.github/workflows/image.yml`
- `Dockerfile`, `.dockerignore`
- `web.go` (`versionedIndex` and the no-cache header)
- `store.go` (database changes at start)

## See also

- [Installing the server](Installing-the-Server.md)
- [Running the tests](Running-the-Tests.md)
- [Data folder and database](Data-Folder-and-Database.md)
- [What's New card](Whats-New-Card.md)

---

[All help pages](README.md)
