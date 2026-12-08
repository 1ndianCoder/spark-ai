#!/bin/bash
# Spark AI: register the browser helper (native messaging host) with Chrome, Edge, Brave and Arc.
# Only the Spark extension (its fixed ID) is allowed to start it.
set -e
HERE="$(cd "$(dirname "$0")" && pwd)"
ID="$(cat "$HERE/extension-id.txt")"
BIN="${1:-/Applications/Spark AI.app/Contents/Resources/spark-bridge}"
JSON=$(cat <<J
{
  "name": "com.sparkai.bridge",
  "description": "Spark AI browser helper",
  "path": "$BIN",
  "type": "stdio",
  "allowed_origins": ["chrome-extension://$ID/"]
}
J
)
AS="$HOME/Library/Application Support"
for d in "Google/Chrome" "Microsoft Edge" "BraveSoftware/Brave-Browser" "Arc/User Data"; do
  [ -d "$AS/$d" ] || continue
  mkdir -p "$AS/$d/NativeMessagingHosts"
  printf '%s\n' "$JSON" > "$AS/$d/NativeMessagingHosts/com.sparkai.bridge.json"
  echo ">>> helper registered for $d"
done
