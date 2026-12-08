#!/bin/sh
set -eu

mkdir -p /data/documents /data/recoll /data/config

cat > /data/recoll/recoll.conf <<'EOF'
topdirs = /data/documents
dbdir = /data/recoll/xapiandb
defaultcharset = UTF-8
skippedNames+ = .git
followLinks = 0
noaspell = 1
EOF

cat > /data/recoll/mimeconf <<'EOF'
[index]
text/markdown = internal text/plain
EOF

if [ ! -d /data/recoll/xapiandb ]; then
  (flock /data/recoll/webui-index.lock nice -n 19 recollindex -c /data/recoll || true) &
fi

export GOGC="${GOGC:-50}"
export GOMEMLIMIT="${GOMEMLIMIT:-128MiB}"

exec go_recoll_webui \
  -addr 0.0.0.0:8080 \
  -data-dir /data \
  -topdir /data/documents \
  -confdir /data/recoll
