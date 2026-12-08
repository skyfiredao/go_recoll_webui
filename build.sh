#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
OUT="$ROOT/out"
IMAGE="${IMAGE:-go-recoll-webui:local}"
WITH_DRAFTNOTE_WEB="${WITH_DRAFTNOTE_WEB:-0}"

[[ "$*" == *draftnote* ]] && WITH_DRAFTNOTE_WEB=1

mkdir -p "$OUT"
if ! command -v go >/dev/null 2>&1; then
  if [ ! -x "$OUT/go/bin/go" ]; then
    GO_VER="${GO_VERSION:-$(awk '/^go /{print $2; exit}' "$ROOT/go.mod")}"
    OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
    ARCH="$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')"
    curl -fsSL "https://go.dev/dl/go${GO_VER}.${OS}-${ARCH}.tar.gz" | tar -C "$OUT" -xz
  fi
  export PATH="$OUT/go/bin:$PATH" GOPATH="$OUT/gopath" GOCACHE="$OUT/gocache"
fi

ASSETS_DIR="$ROOT/internal/server/assets/draftnote"
find "$ASSETS_DIR" -mindepth 1 ! -name '.keep' -delete

if [ "$WITH_DRAFTNOTE_WEB" = "1" ]; then
  cd "$ROOT/web/draftnote"
  [ -d node_modules ] || npm ci --ignore-scripts --no-audit --no-fund
  npm run build
fi

cd "$ROOT"
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$OUT/go_recoll_webui" ./cmd/go_recoll_webui
docker image inspect "$IMAGE" >/dev/null 2>&1 || docker build -t "$IMAGE" "$ROOT"
