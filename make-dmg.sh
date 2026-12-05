#!/bin/sh
# Make "dist/Spark AI.dmg": a styled installer window (dark gradient background, the app
# on the left, Applications on the right, a glowing arrow between them).
# Usage: ./make-dmg.sh   (builds the app first if dist/Spark AI.app isn't there)
set -e
cd "$(dirname "$0")"
APP="dist/Spark AI.app"
VOL="Spark AI"
[ -d "$APP" ] || ./build-custom.sh

# background at 1x and 2x (sharp on Retina screens)
mkdir -p dist/dmg-bg
swiftc -O dmg/background.swift -o dist/dmg-bg/bg && dist/dmg-bg/bg dmg/background.png
sips -z 400 960 dmg/background.png --out dist/dmg-bg/bg1x.png >/dev/null
sips -z 800 1920 dmg/background.png --out dist/dmg-bg/bg2x.png >/dev/null
tiffutil -cathidpicheck dist/dmg-bg/bg1x.png dist/dmg-bg/bg2x.png -out dist/dmg-bg/background.tiff >/dev/null

# a writable disk image with the app, an Applications shortcut and the hidden background
STAGE=$(mktemp -d)
ditto "$APP" "$STAGE/Spark AI.app"
ln -s /Applications "$STAGE/Applications"
mkdir "$STAGE/.background"
cp dist/dmg-bg/background.tiff "$STAGE/.background/background.tiff"
rm -f dist/rw.dmg "dist/Spark AI.dmg"
hdiutil detach "/Volumes/$VOL" -quiet 2>/dev/null || true
hdiutil create -volname "$VOL" -srcfolder "$STAGE" -fs HFS+ -format UDRW -ov dist/rw.dmg >/dev/null
rm -rf "$STAGE"
hdiutil attach dist/rw.dmg -readwrite -noverify -noautoopen >/dev/null
sleep 2

# lay out the window in Finder (twice: on a brand-new volume Finder only saves it the second time)
layout() {
  osascript <<OSA
tell application "Finder"
  tell disk "$VOL"
    open
    set w to container window
    set current view of w to icon view
    set toolbar visible of w to false
    set statusbar visible of w to false
    set bounds of w to {200, 120, 1160, 548}
    set o to icon view options of w
    set arrangement of o to not arranged
    set icon size of o to 128
    set text size of o to 13
    set background picture of o to (POSIX file "/Volumes/$VOL/.background/background.tiff" as alias)
    set position of item "Spark AI.app" of w to {315, 200}
    set position of item "Applications" of w to {645, 200}
    update without registering applications
    delay 3
    close
  end tell
end tell
OSA
}
layout
sleep 2
layout
# Finder saves the layout to .DS_Store a few seconds after closing: wait for it
for i in $(seq 1 40); do
  sleep 1
  now=$(stat -f %z "/Volumes/$VOL/.DS_Store" 2>/dev/null || echo 0)
  [ "$now" -gt 6148 ] && break
done
sleep 3
sync
hdiutil detach "/Volumes/$VOL" -quiet || hdiutil detach "/Volumes/$VOL" -force -quiet
hdiutil convert dist/rw.dmg -format UDZO -imagekey zlib-level=9 -o "dist/Spark AI.dmg" >/dev/null
rm -f dist/rw.dmg
rm -rf dist/dmg-bg
echo ">>> made dist/Spark AI.dmg ($(du -h "dist/Spark AI.dmg" | cut -f1))"
