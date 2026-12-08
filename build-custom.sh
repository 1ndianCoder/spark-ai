#!/bin/sh
# Build "Spark AI.app": a customised build of Ollama's open-source chat app (MIT licence),
# built from this source tree around the Ollama engine (copied from an official Ollama.app).
#
# - No Xcode needed: only the app (Go + React) is compiled; the engine is copied as-is.
# - No auto-updater: updates can't overwrite this copy (pull new Ollama source by hand).
# - Signed with the local "Local AI Developer" certificate when it's in the keychain, so
#   macOS permissions survive rebuilds.
#
# Usage: ./build-custom.sh            → dist/Spark AI.app
#        ./build-custom.sh install    → also copies it to /Applications

set -e
cd "$(dirname "$0")"
# the engine copied once from the official Ollama.app (ollama server, runners, Metal libraries)
ENGINE="$(pwd)/engine"
OUT="dist/Spark AI.app"
VERSION="$(git describe --tags --always 2>/dev/null | sed -e 's/^v//')-custom"

[ -x "$ENGINE/ollama" ] || { echo "Missing engine/ (copy Contents/Resources from an official Ollama.app)"; exit 1; }
command -v go >/dev/null || { echo "Go isn't installed (brew install go)"; exit 1; }

echo ">>> chat interface"
(cd app/ui/app && npm run build >/dev/null)

echo ">>> app (arm64)"
mkdir -p dist
CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 CGO_CFLAGS="-mmacosx-version-min=14.0" CGO_LDFLAGS="-mmacosx-version-min=14.0" \
  go build -o dist/ollama-custom-app -ldflags="-s -w -X=github.com/ollama/ollama/app/version.Version=${VERSION}" ./app/cmd/app

echo ">>> bundle"
rm -rf "$OUT"
cp -a app/darwin/Ollama.app "$OUT"
mkdir -p "$OUT/Contents/MacOS" "$OUT/Contents/Resources"
cp dist/ollama-custom-app "$OUT/Contents/MacOS/Ollama"
plutil -replace CFBundleShortVersionString -string "$VERSION" "$OUT/Contents/Info.plist"
plutil -replace CFBundleVersion -string "$VERSION" "$OUT/Contents/Info.plist"
plutil -replace CFBundleName -string "Spark AI" "$OUT/Contents/Info.plist"
plutil -replace CFBundleDisplayName -string "Spark AI" "$OUT/Contents/Info.plist" 2>/dev/null || plutil -insert CFBundleDisplayName -string "Spark AI" "$OUT/Contents/Info.plist"
plutil -replace CFBundleIdentifier -string "com.sparkai.app" "$OUT/Contents/Info.plist"
# the engine (ollama server, runners, Metal libraries) from the installed Ollama
(cd "$ENGINE" && tar -cf - .) | (cd "$OUT/Contents/Resources" && tar -xf -)
# Spark's own icons (not the Ollama llama): app icon, and the menu bar icons
cp branding/icon.icns "$OUT/Contents/Resources/icon.icns"
for f in ollama ollamaDark ollamaUpdate ollamaUpdateDark; do
  cp branding/tray.png "$OUT/Contents/Resources/$f.png"
  cp branding/tray@2x.png "$OUT/Contents/Resources/$f@2x.png"
done

# the native helper for the file and window tools (window list, clicks, PDF text…)
# Spark AI: browser extension helper
swiftc -O -parse-as-library extension/SparkBridge.swift -o "$OUT/Contents/Resources/spark-bridge" 2>/dev/null
# the extension itself, so people with the dmg can load it (never the private key)
rm -rf "$OUT/Contents/Resources/extension" && mkdir -p "$OUT/Contents/Resources/extension"
rsync -a --exclude '*.pem' extension/spark "$OUT/Contents/Resources/extension/"
# Spark AI: always-on training scripts
mkdir -p "$OUT/Contents/Resources/training"
cp training/train.sh training/prepare.py training/fix_shared.py "$OUT/Contents/Resources/training/"
swiftc -O app/localtools/native/winhelper.swift -o "$OUT/Contents/Resources/winhelper" 2>/dev/null

# Spark AI notifications with the Spark icon
NOTE="$OUT/Contents/Resources/Spark AI Notify.app"
mkdir -p "$NOTE/Contents/MacOS" "$NOTE/Contents/Resources"
swiftc -O -parse-as-library app/notifier/SparkNotify.swift -o "$NOTE/Contents/MacOS/SparkNotify"
cp branding/icon.icns "$NOTE/Contents/Resources/icon.icns"
cat > "$NOTE/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>Spark AI</string>
  <key>CFBundleDisplayName</key><string>Spark AI</string>
  <key>CFBundleIdentifier</key><string>com.sparkai.notify</string>
  <key>CFBundleExecutable</key><string>SparkNotify</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>LSUIElement</key><true/>
</dict></plist>
PLIST

# Spark Lens: ⌘⌥⌃Space shrinks the screen into a frame with an AI helper beside it
LENS="$OUT/Contents/Resources/Spark Lens.app"
mkdir -p "$LENS/Contents/MacOS" "$LENS/Contents/Resources"
swiftc -O -parse-as-library app/lens/SparkLens.swift -o "$LENS/Contents/MacOS/Spark Lens"
cp branding/icon.icns "$LENS/Contents/Resources/icon.icns"
cat > "$LENS/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>Spark Lens</string>
  <key>CFBundleDisplayName</key><string>Spark Lens</string>
  <key>CFBundleIdentifier</key><string>com.sparkai.lens</string>
  <key>CFBundleExecutable</key><string>Spark Lens</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$VERSION</string>
  <key>LSMinimumSystemVersion</key><string>14.0</string>
  <key>LSUIElement</key><true/>
</dict></plist>
PLIST

ID="-"
security find-identity -p codesigning 2>/dev/null | grep -q '"Local AI Developer"' && ID="Local AI Developer"
# sign Spark Lens on its own first (--deep skips apps inside Resources), so its
# Screen Recording permission survives updates
codesign --force --sign "$ID" --identifier com.sparkai.lens "$OUT/Contents/Resources/Spark Lens.app"
codesign --force --sign "$ID" --identifier com.sparkai.notify "$OUT/Contents/Resources/Spark AI Notify.app"
codesign --force --deep --sign "$ID" "$OUT"
echo ">>> built $OUT (signed: $ID)"

if [ "$1" = "install" ]; then
  # copy the new app in first; only swap it over once the copy is complete and valid
  NEW="/Applications/.Spark-new.app"
  rm -rf "$NEW"
  ditto "$OUT" "$NEW"
  xattr -cr "$NEW"
  codesign --verify --deep "$NEW"
  osascript -e 'tell application id "com.sparkai.app" to quit' 2>/dev/null || true
  osascript -e 'tell application id "com.localai.ollama-custom" to quit' 2>/dev/null || true
  sleep 2
  pkill -f "/Applications/Spark AI.app/Contents/MacOS/Ollama" 2>/dev/null || true
  sleep 1
  pkill -f "Spark Lens.app/Contents/MacOS/" 2>/dev/null || true
  rm -rf "/Applications/Spark AI.app"
  mv "$NEW" "/Applications/Spark AI.app"
  # the older build of this app (named Ollama.app) is removed only if it's really ours
  if [ "$(defaults read /Applications/Ollama.app/Contents/Info CFBundleIdentifier 2>/dev/null)" = "com.localai.ollama-custom" ]; then
    rm -rf "/Applications/Ollama.app"
  fi
  rm -rf "$OUT"
  open "/Applications/Spark AI.app"
  echo ">>> installed /Applications/Spark AI.app"
  ./extension/install-helper.sh
fi
