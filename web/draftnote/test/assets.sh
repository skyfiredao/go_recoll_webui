#!/bin/sh
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/../../.." && pwd)
docker run --rm -v "$root:/src:ro" --entrypoint sh golang:1.27.3-trixie -c '
set -eu
mkdir -p /tmp/draftnote-assets-test/assets/draftnote
cp /src/internal/server/draftnote_assets.go /tmp/draftnote-assets-test/
cp /src/internal/server/assets/draftnote/.keep /tmp/draftnote-assets-test/assets/draftnote/
cd /tmp/draftnote-assets-test
go mod init assets-test
go test .
cp /src/web/draftnote/test/assets_test.go.txt assets_test.go
cp -r /src/internal/server/assets/draftnote/. assets/draftnote/
test -z "$(gofmt -l draftnote_assets.go assets_test.go)"
go vet .
go test -race -v .
'
