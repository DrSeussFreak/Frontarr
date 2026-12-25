#!/bin/bash
# Builds the signed Frontarr APK for phones, tablets, Google TV and Fire TV.
# The signing key is made once, outside this folder. Keep it: Android only
# installs updates signed with the same key.
#   ./build.sh            the signed app, in build/Frontarr.apk
#   ./build.sh debug      a test build that can be pointed at another server
# Each release: raise versionCode and versionName in app/build.gradle.kts, and set
# VERSION and rewrite ITEMS in WhatsNew.kt (the "What's new" card). A unit test
# fails when the card is for another version.
set -euo pipefail
cd "$(dirname "$0")"
export ANDROID_HOME="${ANDROID_HOME:-$HOME/Library/Android/sdk}"
JBR="/Applications/Android Studio.app/Contents/jbr/Contents/Home"
[ -d "$JBR" ] && export JAVA_HOME="$JBR"
KEYS="${KEYS:-$HOME/.frontarr-signing}"; export KEYS
if [ ! -f "$KEYS/frontarr.p12" ]; then
  (umask 077; mkdir -p "$KEYS"; openssl rand -hex 24 > "$KEYS/frontarr.pass")
  "$JAVA_HOME/bin/keytool" -genkeypair -keystore "$KEYS/frontarr.p12" -storetype PKCS12 -storepass:file "$KEYS/frontarr.pass" \
    -alias frontarr -keyalg RSA -keysize 4096 -validity 10000 -dname "CN=Frontarr" 2>/dev/null
  chmod 600 "$KEYS/frontarr.p12"
fi
# Built from a copy outside OneDrive, which touches files while Gradle runs.
WORK="${TMPDIR:-/tmp}/frontarr-android"
mkdir -p "$WORK"
rsync -a --delete --exclude build --exclude .gradle ./ "$WORK/"
RES="$WORK/app/src/main/res"
mkdir -p "$RES/drawable-nodpi"
cp ../banner.png "$RES/drawable-nodpi/banner.png"
# The translations are the website's own files.
mkdir -p "$WORK/app/src/main/assets/lang"
cp ../../web/lang/*.json "$WORK/app/src/main/assets/lang/"
for pair in mdpi:48 hdpi:72 xhdpi:96 xxhdpi:144 xxxhdpi:192; do
  mkdir -p "$RES/mipmap-${pair%%:*}"
  sips -z "${pair##*:}" "${pair##*:}" ../logo.png --out "$RES/mipmap-${pair%%:*}/ic_launcher.png" >/dev/null
done
GRADLE="${GRADLE:-$(command -v gradle || ls -d "$HOME"/.gradle/wrapper/dists/gradle-9*/*/gradle-9*/bin/gradle | sort -V | tail -1)}"
KIND="${1:-release}"
"$GRADLE" -q -p "$WORK" ":app:assemble$([ "$KIND" = debug ] && echo Debug || echo Release)"
mkdir -p build
OUT="build/Frontarr$([ "$KIND" = debug ] && echo -debug || true).apk"
cp "$WORK/app/build/outputs/apk/$KIND/app-$KIND.apk" "$OUT"
echo "Built $OUT"
