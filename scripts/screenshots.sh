#!/usr/bin/env bash
set -euo pipefail

port=58100
tmp=$(mktemp -d)

HOST=127.0.0.1 PORT=$port GRODT_TEST_NOW=2026-12-16T10:00:00Z TMPDIR="$tmp" bin/grodt demo >"$tmp/log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; rm -rf "$tmp"' EXIT

ready=
for _ in $(seq 1 60); do
  if HOST=127.0.0.1 PORT=$port bin/grodt health >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 1
done
if [ -z "$ready" ]; then
  echo "grodt demo did not start:"
  cat "$tmp/log"
  exit 1
fi

mkdir -p docs/screenshots
(cd web && BASE_URL="http://127.0.0.1:$port" OUT_DIR="$PWD/../docs/screenshots" npm run screenshots)
echo "Screenshots in docs/screenshots."
