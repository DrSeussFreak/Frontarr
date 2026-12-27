# Building from Source

This page is for turning the code into a running server, Docker image, Mac app or Android app.

## In plain words

You only need this if you want to build Frontarr yourself. To just run the server, use the ready-made image. See [Installing the server](Installing-the-Server.md).

The Mac and Android apps are built on a Mac with these scripts.

## How to use it

### The server

You need Go 1.26 (the version in `go.mod`).

```
go run .
```

It opens on `http://127.0.0.1:8788`. To make a program file: `go build -o frontarr .`

The web app is built into the program, so there is no separate web build.

### The Docker image

```
docker build -t frontarr .
```

or with Compose:

```
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
```

The Compose way names the image `frontarr:local`. The `Dockerfile` builds with `golang:1.26-alpine`, then puts just the program on a very small base image (`distroless/static`). Test files and the apps are left out of the build.

### The Mac app

You need the Apple developer tools (for `swiftc`), Go and Python 3. The app needs macOS 15 or newer.

```
cd apps/mac
./build.sh
```

It installs to `/Applications/DSF Tools/Frontarr.app`. To put it elsewhere:

```
OUT="$HOME/Applications/Frontarr.app" ./build.sh
```

`OUT` must end in `/Frontarr.app`. Build to a folder that does not sync to a cloud, because syncing breaks the app's signature. The script removes any app already at `OUT` and puts the new one there.

### The Android app

You need a Mac with the Android SDK, a Java runtime (the one inside Android Studio is used when present) and Gradle 9.

```
cd apps/android
./build.sh          # the signed app: build/Frontarr.apk
./build.sh debug    # a test build: build/Frontarr-debug.apk
```

The first run makes a signing key in `~/.frontarr-signing`. **Back that folder up.** Android only installs an update that is signed with the same key. Without it, you cannot install over the old app.

## Details

### What the Mac build does, in order

1. Checks that `OUT` ends in `/Frontarr.app`.
2. Runs `check-whatsnew.sh`: the build stops if the What's new card is for a different version than the app.
3. Runs `check-kept.sh`: tries the Mac's own offline copy with made-up data.
   Then `check-downloads.sh`: tries whose a download is (each person only their own, older downloads to whoever is signed in, once).
   Then `check-autodelete.sh`: tries what the auto-delete box counts as not saved, and what it says after a save.
   Then `check-names.sh`: tries what an Audiobookshelf library is called beside the Plex libraries.
   Then `check-menu.sh`: tries the menu’s groups (every entry in one group, an old saved order keeps everything, owner-only entries stay owner-only).
   Then `check-home.sh`: tries the order of Home’s rows (every row is listed and moves, a new one too, and what is saved is right).
   Then `check-daytext.sh`: tries the day shown in the Calendar and Missing lists (short this year, with its year for any other).
   Then `check-choosing.sh`: tries selecting several titles (ticks, ranges, what can be edited together and what is said).
4. Copies the Swift code to a temporary folder.
5. Compiles the app and the server for both Apple and Intel processors, at the same time, and joins each pair into one program.
6. If Xcode is installed, adds what Siri and Shortcuts need. Without it the build still works, but they will not list Frontarr.
7. Makes the icon from `apps/logo.png`.
8. Runs `lang.py`, which turns the web app's dictionaries (`web/lang/*.json`) into the Mac's format.
9. Writes `Info.plist`, which holds the version numbers.
10. Signs the server and the app for this Mac (an ad-hoc signature) and checks the signature.
11. Copies the app to `OUT`.

The server inside the app is `Contents/MacOS/frontarr-server`.

For a new release: raise `CFBundleShortVersionString` and `CFBundleVersion` in `build.sh`, set `WhatsNew.version` to match, and rewrite `WhatsNew.items`.

### What the Android build does

1. Makes the signing key if there is none.
2. Copies the project to a temporary folder outside any synced folder.
3. Adds the TV banner, the icons and the translation files from the web app.
4. Runs Gradle and copies the finished file to `apps/android/build/`.

| Setting | Value |
|---|---|
| App id | `com.drseussfreak.frontarr` |
| Smallest Android | API 26 |
| Target | API 36 |
| Compile SDK | 37 |
| Java | 17 |
| Gradle plugin | Android 9.5.1, Kotlin 2.5.0 |

The release build is shrunk. The version is `versionCode` and `versionName` in `app/build.gradle.kts`. For a new release, raise both, and set `VERSION` and `ITEMS` in `WhatsNew.kt`. A unit test fails if they do not match.

A debug build is signed with a different key from the release build. It can be pointed at another server for testing.

One app covers phones, tablets, Google TV and Fire TV.

Script variables: `ANDROID_HOME` (default `~/Library/Android/sdk`), `KEYS` (default `~/.frontarr-signing`), `GRADLE` (default: the one on your path, or the newest Gradle 9 that was downloaded before). The project has no Gradle wrapper script of its own.

## Limits

- There is no Windows or Linux desktop app.
- There is no iPhone or iPad app.
- GitHub builds only the server image. It does not build the apps.
- The scripts use Mac tools, so the apps are built on a Mac.

## Where it is in the code

- `go.mod`, `Dockerfile`, `docker-compose.build.yml`
- `apps/mac/build.sh`, `check-kept.sh`, `check-downloads.sh`, `check-autodelete.sh`, `check-names.sh`, `check-menu.sh`, `check-home.sh`, `check-daytext.sh`, `check-choosing.sh`, `check-whatsnew.sh`, `lang.py`
- `apps/android/build.sh`, `build.gradle.kts`, `app/build.gradle.kts`, `settings.gradle.kts`

## See also

- [Running the tests](Running-the-Tests.md)
- [Project layout](Project-Layout.md)
- [Mac app](Mac-App.md)
- [Android app](Android-App.md)

---

[All help pages](README.md)
