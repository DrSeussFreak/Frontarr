#!/bin/bash
# Builds Frontarr.app (Apple and Intel) with the server inside it.
# The app itself is the SwiftUI code in ../apple.
#   OUT="/Applications/DSF Tools/Frontarr.app" ./build.sh
# Build to a folder that isn't synced: OneDrive breaks the signature.
# Each release: raise the two version numbers below (CFBundleShortVersionString and
# CFBundleVersion), set WhatsNew.version to the same and rewrite WhatsNew.items
# (../apple/Frontarr/WhatsNew.swift). The build stops when the card is for another version.
set -euo pipefail
cd "$(dirname "$0")"
OUT="${OUT:-/Applications/DSF Tools/Frontarr.app}"
case "$OUT" in */Frontarr.app) ;; *) echo "OUT must end in /Frontarr.app" >&2; exit 1 ;; esac
./check-whatsnew.sh
./check-kept.sh
./check-downloads.sh
./check-autodelete.sh
./check-names.sh
./check-menu.sh
./check-home.sh
./check-daytext.sh
./check-choosing.sh
WORK="$(mktemp -d)"
trap 'rm -rf -- "$WORK"' EXIT
APP="$WORK/Frontarr.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
mkdir "$WORK/src"; cp ../apple/Frontarr/*.swift "$WORK/src/" # OneDrive may touch the originals while this runs
# What Shortcuts and Siri can ask for is read from the code while it is built.
echo '["AppIntent","EntityQuery","AppEntity","TransientEntity","AppEnum","AppShortcutProviding","AppShortcutsProvider","AnyResolverProviding","AppIntentsPackage","DynamicOptionsProvider"]' > "$WORK/protocols.json"
one() { # Apple or Intel, both at the same time
  swiftc -module-name Frontarr -emit-const-values-path "$WORK/$1.swiftconstvalues" -Xfrontend -const-gather-protocols-file -Xfrontend "$WORK/protocols.json" \
    -O -wmo -parse-as-library -swift-version 5 -target "$1-apple-macos15.0" "$WORK"/src/*.swift -o "$WORK/app-$1"
  (cd ../.. && CGO_ENABLED=0 GOOS=darwin GOARCH="$2" go build -trimpath -ldflags="-s -w" -o "$WORK/server-$1" .)
}
one arm64 arm64 & A=$!
one x86_64 amd64 & B=$!
wait "$A"; wait "$B"
lipo -create "$WORK/app-arm64" "$WORK/app-x86_64" -output "$APP/Contents/MacOS/Frontarr"
lipo -create "$WORK/server-arm64" "$WORK/server-x86_64" -output "$APP/Contents/MacOS/frontarr-server"
if INTENTS="$(xcrun -f appintentsmetadataprocessor 2>/dev/null)"; then
  ls "$WORK"/src/*.swift > "$WORK/sources"
  echo "$WORK/arm64.swiftconstvalues" > "$WORK/values"
  "$INTENTS" --toolchain-dir "$(dirname "$(dirname "$(dirname "$INTENTS")")")" --module-name Frontarr --sdk-root "$(xcrun --sdk macosx --show-sdk-path)" --xcode-version "$(xcodebuild -version | awk '/Build version/{print $3}')" \
    --platform-family macOS --deployment-target 15.0 --target-triple arm64-apple-macos15.0 --source-file-list "$WORK/sources" --swift-const-vals-list "$WORK/values" --output "$APP/Contents/Resources" --force --quiet-warnings
else echo "Xcode isn't installed: this build works, but Shortcuts and Siri won't list Frontarr." >&2; fi
mkdir "$WORK/i.iconset"
for s in 16 32 128 256; do
  sips -z $s $s ../logo.png --out "$WORK/i.iconset/icon_${s}x${s}.png" >/dev/null
  sips -z $((s*2)) $((s*2)) ../logo.png --out "$WORK/i.iconset/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$WORK/i.iconset" -o "$APP/Contents/Resources/AppIcon.icns"
# The translations are the website's own files, in the form the Mac wants.
python3 lang.py ../../web/lang "$APP/Contents/Resources"
cat > "$APP/Contents/Info.plist" <<'P'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>Frontarr</string>
  <key>CFBundleIdentifier</key><string>com.drseussfreak.frontarr</string>
  <key>CFBundleExecutable</key><string>Frontarr</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleDevelopmentRegion</key><string>en</string>
  <key>CFBundleLocalizations</key><array><string>en</string><string>es</string></array>
  <key>CFBundleShortVersionString</key><string>0.2.36</string>
  <key>CFBundleVersion</key><string>37</string>
  <key>LSMinimumSystemVersion</key><string>15.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSLocalNetworkUsageDescription</key><string>Frontarr connects to your Plex server on your home network, and to a Chromecast when you choose one.</string>
  <key>NSBonjourServices</key><array><string>_googlecast._tcp</string></array>
  <key>NSLocationWhenInUseUsageDescription</key><string>Frontarr reads the name of your Wi-Fi to tell whether you are at home, only if you fill in Home Wi-Fi. The name stays on this Mac.</string>
  <key>NSLocationUsageDescription</key><string>Frontarr reads the name of your Wi-Fi to tell whether you are at home, only if you fill in Home Wi-Fi. The name stays on this Mac.</string>
  <key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict></plist>
P
codesign --force -s - "$APP/Contents/MacOS/frontarr-server"
codesign --force -s - "$APP"
codesign --verify --strict "$APP"
mkdir -p "$(dirname "$OUT")"
rm -rf -- "$OUT"
ditto "$APP" "$OUT"
echo "Built $OUT"
