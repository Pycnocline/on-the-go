#!/usr/bin/env sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
VERSION="${VERSION:-}"
COMMIT="dev"

if command -v git >/dev/null 2>&1; then
  COMMIT="$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || printf dev)"
fi

if [ -z "$VERSION" ] && command -v git >/dev/null 2>&1; then
  VERSION="$(git -C "$ROOT" describe --tags --exact-match 2>/dev/null || true)"
fi

if [ -z "$VERSION" ] && command -v git >/dev/null 2>&1; then
  TAG="$(git -C "$ROOT" describe --tags --abbrev=0 2>/dev/null || true)"
  if [ -n "$TAG" ]; then
    VERSION="${TAG}-dev"
  fi
fi

if [ -z "$VERSION" ]; then
  VERSION="v0.0.0"
fi

case "$VERSION" in
  v*) ;;
  V*) VERSION="v$(printf '%s' "$VERSION" | cut -c 2-)" ;;
  *) VERSION="v$VERSION" ;;
fi

mkdir -p "$ROOT/dist"
cd "$ROOT"

OUTPUT="$ROOT/dist/on-the-go-$VERSION-linux-amd64"

go test ./...
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w -X main.version=$VERSION -X main.commit=$COMMIT" \
  -o "$OUTPUT" .

printf 'Built %s (%s)\n' "$OUTPUT" "$VERSION"
