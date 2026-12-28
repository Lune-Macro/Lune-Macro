#!/bin/sh
# Serves a copy of the frontend on http://localhost:8765 for the browser tests.
# The tests swap the Go backend for mock.js (an in-memory stand-in), so no Windows or Roblox is needed.
set -e
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
OUT="${TMPDIR:-/tmp}/lune-ui"
rm -rf "$OUT" && cp -r "$ROOT/frontend" "$OUT" && cp "$ROOT/internal/gear/catalog.json" "$OUT/gear/"
cd "$OUT" && exec python3 -m http.server 8765
