FROM node:26.13.0-trixie-slim AS frontend
RUN npm install --global npm@12.2.1 --no-audit --no-fund
WORKDIR /src/web/draftnote
COPY web/draftnote/package.json web/draftnote/package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY web/draftnote/src ./src
COPY web/draftnote/vite.config.js ./
RUN npm run build

FROM golang:1.27.3-trixie AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY --from=frontend /src/internal/server/assets/draftnote ./internal/server/assets/draftnote
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/go_recoll_webui ./cmd/go_recoll_webui

FROM python:3.15.2-slim-trixie
RUN printf '%s\n' 'deb http://deb.debian.org/debian trixie-backports main' > /etc/apt/sources.list.d/trixie-backports.list \
    && apt-get update \
    && apt-get install -y --no-install-recommends recollcmd/trixie-backports librecoll39/trixie-backports ca-certificates git \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir /data && chown 1000:1000 /data
ENV LANG=C.UTF-8 \
    HOME=/data \
    RECOLL_CONFDIR=/data/recoll \
    INDEX_INTERVAL=60
COPY --from=build /out/go_recoll_webui /usr/local/bin/go_recoll_webui
COPY scripts/docker-entrypoint.py /usr/local/bin/docker-entrypoint.py
COPY scripts/recoll-index.py /usr/local/bin/recoll-index.py
EXPOSE 8080
USER 1000:1000
ENTRYPOINT ["python3", "/usr/local/bin/docker-entrypoint.py"]
