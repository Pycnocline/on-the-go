#!/usr/bin/env sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
VERSION="${VERSION:-0.1.0}"
COMMIT="dev"

if command -v git >/dev/null 2>&1; then
  COMMIT="$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || printf dev)"
fi

mkdir -p "$ROOT/dist"
cd "$ROOT"

go test ./...
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w -X main.version=$VERSION -X main.commit=$COMMIT" \
  -o "$ROOT/dist/on-the-go-linux-amd64" .

printf 'Built %s\n' "$ROOT/dist/on-the-go-linux-amd64"
