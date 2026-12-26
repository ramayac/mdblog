#!/usr/bin/env bash
set -euo pipefail

PORT=${PORT:-8091}
export PORT

if ! command -v node &> /dev/null; then
  echo "Error: node is required to run layout lint."
  exit 1
fi

echo "Building bin/mdblog and content artifacts..."
mkdir -p bin
CGO_ENABLED=0 go build -ldflags "-s -w" -o bin/mdblog ./cmd/mdblog
./bin/mdblog build > /dev/null

SERVER_PID=""
cleanup() {
  if [ -n "$SERVER_PID" ]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
}
trap cleanup EXIT

for theme in assets/css/*.style.css; do
  echo "Running layout checks for theme: $theme..."
  MDBLOG_CSS_THEME="$theme" ./bin/mdblog serve > /dev/null 2>&1 &
  SERVER_PID=$!

  for _ in {1..25}; do
    if curl -sf "http://localhost:$PORT/" > /dev/null 2>&1; then
      break
    fi
    sleep 0.2
  done

  if ! kill -0 "$SERVER_PID" 2>/dev/null; then
    echo "Error: Server failed to start for theme $theme."
    exit 1
  fi

  node scripts/lint-layout.mjs "http://localhost:$PORT"

  kill "$SERVER_PID" 2>/dev/null || true
  wait "$SERVER_PID" 2>/dev/null || true
  SERVER_PID=""
done
