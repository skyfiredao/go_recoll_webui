#!/usr/bin/env bash
set -euo pipefail

ROOT=$HOME/workspace/go_recoll_webui
CONTAINER_NAME="${CONTAINER_NAME:-go-recoll-webui}"
IMAGE="${IMAGE:-go-recoll-webui:local}"
DATA_DIR="${1:-${DATA_DIR:-$HOME/data/go-recoll-webui}}"
BIND_HOST="${BIND_HOST:-0.0.0.0}"
WEB_PORT="${WEB_PORT:-8080}"
INDEX_INTERVAL="${INDEX_INTERVAL:-60}"
LOCAL_UID="${LOCAL_UID:-$(id -u)}"
LOCAL_GID="${LOCAL_GID:-$(id -g)}"

mkdir -p "$DATA_DIR/documents"

for CID in $(docker ps | grep go-recoll-webui | awk -F' ' {'print $1'})
do
    docker stop $CID
done

docker run --rm -d \
  --name "$CONTAINER_NAME" \
  --user "${LOCAL_UID}:${LOCAL_GID}" \
  -p "${BIND_HOST}:${WEB_PORT}:8080" \
  -e "INDEX_INTERVAL=${INDEX_INTERVAL}" \
  -e "HOME=/data" \
  -v "${ROOT}/out/go_recoll_webui:/usr/local/bin/go_recoll_webui:ro" \
  -v "${DATA_DIR}:/data" \
  "$IMAGE" >/dev/null

echo "started $CONTAINER_NAME at http://${BIND_HOST}:${WEB_PORT} (DATA_DIR=${DATA_DIR})"
