# go_recoll_webui

**English** | [中文](README_zh.md)

A lightweight, single-binary web UI for searching and browsing a directory tree
of **Markdown** and **HTML** files, backed by the [Recoll](https://www.recoll.org)
full-text index.

It is a Go reimplementation of the Python [recoll-webui](https://framagit.org/medoc92/recollwebui):
search runs through the `recollq` command-line tool (no Recoll Python bindings
required), Markdown is rendered with [goldmark](https://github.com/yuin/goldmark),
Joplin-exported HTML has its body extracted, and search previews highlight the
query terms.

## Features

- **Full-text search** over Markdown and HTML files via `recollq`.
- **Sorting** by relevance, date, path, filename, size, or author (ascending/descending).
- **Directory filter** (restrict the search to a subdirectory).
- **Date-range filter** (before / after).
- **Standalone result preview** in a new tab, preserving document formatting,
  in-page contents, floating hit controls and a clickable match-position rail
  aligned to the article's right edge rather than the browser edge, without
  sidebars, global search or application navigation.
- **Page rendering**: `.md` via goldmark (CommonMark); Joplin `.html` body extraction.
- **Wiki browsing**: directory expansion and sidebar scroll position persist
  within the current tab; the active document is highlighted. Root, parent and
  path controls navigate the sidebar without replacing the document. Legacy
  `/browse` URLs open the wiki shell and focus the directory, not a listing page.
  In-page contents support desktop and narrow-screen reading.
- **Shared search bar** on reading and browsing pages, with calendar date pickers
  that also accept keyboard input.
- **Manual dictionary links**: SQLite stores curated terms, aliases and manual bindings.
  Scanning never creates terms. Unique targets link directly; ambiguous terms open an
  inline chooser showing original titles and full relative paths.
- **Download** the original file.
- **CSV / JSON API** for search results, compatible with the Python
  recoll-webui endpoints: `GET /json` returns `{"query": {...}, "results": [...]}`
  and `GET /csv` returns a header row plus data rows. Both accept the same query
  parameters as `/search` (`q`, `dir`, `sort`, `desc`, `after`, `before`).
- **Result list** showing per-result number, author, date, MIME type, the
  containing folder (linked, with the common path prefix shortened), the number
  of collapsed duplicates, and Read / Highlighted preview actions.
  External open appears only with a valid HTTP/HTTPS mount mapping; unusable local
  file links are not offered.
- **Path rewriting (mounts)**: map a local `file://` path to a browsable URL
  (e.g. `https://server/docs`) for the "Open" link, configurable per top
  directory in Settings or via `webui_mount_*` in `recoll.conf`.
- **Configurable title action**: Read, highlighted preview, Download, or external
  open (falling back to Read without a valid mount URL).
- **Settings page** persisted in cookies: results-per-page, max results, snippet
  context/chars, folder-dropdown depth, default sort/order, stemming toggle,
  duplicate collapse, time format, CSV fields, click-title action, and mounts.
- **Administrator options** read from `recoll.conf`: `webui_maxperpage`
  (hard page-size cap), `webui_defaultsort`, `webui_nojsoncsv` (disable the
  CSV/JSON API), `webui_nosettings` (hide the settings page), `noresultlinks`
  (hide per-result action links), and `logquery` (log each query).
- **OpenSearch** descriptor (`/osd.xml`) for browser address-bar search.
- **Joplin mode**: serve note bodies directly from a Joplin SQLite database
  (read-only) instead of exported files — see "Joplin mode" below.
- **Draftnote temporary notebook**: independent Git input with PIN decryption,
  format detection, revision reading and decrypted-body comparison, excluded from published-document search.
- **Zero third-party services**: one static Go binary plus the `recollq` tool.

## Docker deployment

The image includes the Go web server, Git, Recoll CLI tools and the runtime needed
to index Markdown/HTML. The host needs Docker and Compose, not Go or Recoll.

Run from this project directory:

```sh
export DATA_DIR="$HOME/workspace/data"
export LOCAL_UID="$(id -u)"
export LOCAL_GID="$(id -g)"
mkdir -p "$DATA_DIR/documents"
docker compose up --build -d
```

The default host data root is `~/workspace/data`. Place published Markdown/HTML documents in `$DATA_DIR/documents/` and open
<http://127.0.0.1:8080>. To use an existing data root, set `DATA_DIR` to its
absolute path and put documents in its `documents/` subdirectory. The container
uses host port 8080 by default; set `WEB_PORT` to another port if it is occupied.
The container
runs as the specified host UID/GID, which must be able to read the documents
and write to the data directory.

One host directory is mounted at `/data`:

| Subdirectory | Contents |
|--------------|----------|
| `documents/` | Published documents; the only browsing and indexing root |
| `recoll/` | Generated Recoll configuration, index and indexing state |
| `config/` | Server-side connection settings; `draftnote.json` contains credentials/PIN with mode 0600 |
| `draftnote/` | Separate Git caches and temporary comparison files, excluded from Recoll indexing |
| `wiki.db` | Curated dictionary, document metadata and associations, mode 0600; no document bodies |

The web server starts only after initial indexing succeeds. Initial indexing
failure exits the container. Incremental indexing runs every 60 seconds after
the previous run completes, without overlapping runs. Set the Compose
`INDEX_INTERVAL` environment variable to a positive number of seconds to change
this interval. Failed updates are logged and retried next interval; the web
server stays running, but search results may temporarily be stale.
The entrypoint regenerates `recoll/recoll.conf` at startup; do not edit it manually.
Indexing does not follow document symlinks or index `.git` or `config/`.

View logs and stop:

```sh
docker compose logs --tail=50
docker compose down
```

Stopping or recreating containers does not delete host data. Stop the container
before backing up the entire data root. Roll back by switching to the previous
image while retaining current data; restoring a backup is a separate recovery
operation. Image rollback does not undo note changes already pushed to Git.
Do not run multiple writers against the same data directory.
There is no application authentication. Compose binds only to host loopback;
use a reverse proxy with access control and TLS for external access.
Keep Draftnote caches, configuration and unpublished content outside `documents/`.
Data-root backups include connection secrets and require restricted access.

### Draftnote connection

The sidebar retains two independent sections separated by a divider: Draftnote
and read-only published documents. Draftnote looks like an ordinary directory;
expanding it reveals the App's literal tags as subdirectories, including all notes, untagged notes and read-only trash;
multi-tag notes appear under each applicable tag. Expanding a directory leaves the
current page unchanged; selecting a note updates only the right-hand content while
retaining sidebar nodes, expanded directories and scroll position. URLs and browser
back/forward navigation stay synchronized. Open Settings → Draftnote and enter an HTTP/HTTPS Git URL, branch (default
`draftnote`), username, token/password and the six-digit PIN needed for encrypted
notes. Save and connect fetches once; use the temporary notebook's sync button
for subsequent updates. There is no automatic remote polling in this stage.
Tokens/PINs are never prefilled or stored in cookies. Blank inputs retain saved
values; explicit clear checkboxes remove them. Search/reading preferences remain
separate browser-cookie settings.

The adapter recognizes legacy plaintext strings, plaintext segment arrays and
`aes-gcm-siv-v1` encrypted segments. Wrong PINs, corruption and unsupported formats
produce explicit errors, never ciphertext fallback. History uses the App's revision
list and diff panel: a selected revision is compared with its predecessor, or an
empty body for the first revision. Added lines are green and deleted lines red,
with three lines of nearby context. Historical revisions using a
different PIN require that PIN in settings;
historical revisions remain read-only. Repository/branch changes use separate caches rather
than mixing old-source notes into the new source.

Current decryptable, non-trashed notes offer Edit, with CodeMirror, tag editing,
Markdown/Mermaid preview and code highlighting. Tags use the App's chips: Enter,
comma, Tab or blur commits input; Backspace with empty input removes the last tag,
and × removes an individual tag. Diagrams retain Mermaid's native styles and HTML
label layout inside a script-free, external-resource-blocked sandbox. Save (or Ctrl/Cmd+S) commits and
pushes the configured Git branch immediately; only confirmed remote success is
reported as saved. Untouched JSON fields are preserved. Concurrent changes to the
same note produce an explicit conflict, never a force push. Failed saves retain
the editing buffer and navigation warns about unsaved changes. Bodies are not
stored in browser localStorage/sessionStorage; closing the page may discard edits.
Published documents remain read-only. This iteration adds no create, delete, pin,
restore or publishing operations. Assets are served locally without a CDN; Docker
builds include the frontend asset build stage.

Outside Docker, install Git and set `-data-dir` to the application data root.
Keep `-topdir` limited to its `documents/` child, not the entire data root.
Disabled or failed Draftnote initialization does not block published-document
reading and search.

### Curated dictionary and document links

Use the independent top-right Keyword Dictionary entry to add terms and aliases;
dictionary management is not part of Settings.
The dictionary starts empty. Only the explicitly selected published-document root
is scanned; filenames never create terms and Draftnote temporary notes are excluded.
Canonical terms and aliases share a case-insensitive uniqueness constraint. Longer
known spellings take precedence where matches overlap.

Batch import accepts pasted multiline text only, one keyword per line. Blank lines
are ignored and surrounding whitespace is trimmed. Preview additions, duplicates,
alias conflicts and invalid lines before confirming. New words default to enabled
automatic matching; existing words retain aliases, enabled state and manual bindings.
Edit aliases/bindings individually. Alias conflicts or invalid lines must be corrected.
Confirmation revalidates the input and imports in one transaction, without partial writes.

- Automatic mode matches terms/aliases to document titles or filename stems,
  ignoring surrounding whitespace and numeric prefixes, with or without a space.
  Punctuation/symbol suffixes and annotations also qualify; directly attached word
  suffixes do not. Original titles and paths remain intact; no terms are generated.
- Manual mode uses only checked documents, without merging automatic matches.
  Missing bindings remain visible and are never silently redirected to another file.
- The catalog refreshes every 60 seconds by default, using Docker `INDEX_INTERVAL`
  or standalone `-catalog-interval`. Manual rescans are also available. Scans never
  overwrite curated terms or bindings.
- Linking modifies rendered published-document reading/preview HTML only. It skips
  existing links, code, scripts, styles and math, preserving inline formatting.
  Self-only targets remain plain text.
- Ambiguities open beside the term; Escape/outside clicks close the chooser.
  Preview targets open a new tab rather than replacing the preview. Changes apply
  on the next rendering; refresh already-open pages.

SQLite is the sole persistent source; rendering uses in-memory snapshots, not
per-word database queries. Recoll remains the full-text search engine. Stop the
service before backing up the complete data root; do not overwrite a live database.
Ownership/schema markers prevent adopting or resetting unknown databases. Pure
Joplin mode without explicit `-topdir` does not catalog the temporary directory.

Run container acceptance tests with host Python 3 and Docker (isolated temporary data):

```sh
python3 scripts/docker-e2e.py
```

Browser interaction checks live in `scripts/browser-e2e.py` and require Selenium,
Chromium and a matching ChromeDriver. Set `BASE_URL` to a test instance containing
documents; optionally set `SCREENSHOT_DIR` for desktop and narrow-screen captures.
These checks cover navigation state, date entry and new-tab highlighted previews
without modifying documents.
Draftnote HTTP tests use an isolated authenticated Git service and fixed
Rust-generated encrypted fixtures. Set `DRAFTNOTE_BROWSER_SCRIPT` to
`scripts/draftnote-browser-e2e.py` to additionally exercise browser interactions;
these tests do not connect to a real repository.
Set `LEXICON_BROWSER_SCRIPT` to `scripts/lexicon-browser-e2e.py` to exercise editing,
alias conflicts, candidate selection and new-tab preview links against isolated
HTTP test data. These tests never insert terms into the real dictionary.

## Requirements

- **Go** >= 1.23 (only needed to build).
- **Recoll** installed and on `PATH` (provides `recollindex` and `recollq`).
  On Debian/Ubuntu: `sudo apt install recoll`.

## Setting up the Go toolchain

You only need Go to build the binary; the deployed binary is self-contained and
does not need Go at runtime.

### Install Go

Download Go **1.23 or newer** from <https://go.dev/dl/> and install it. On Linux
(adjust the version/arch as needed):

```sh
curl -fsSL -o go.tgz https://go.dev/dl/go1.23.4.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go.tgz
export PATH=$PATH:/usr/local/go/bin
go version   # -> go version go1.23.4 ...
```

For arm64 hosts, use `go1.23.4.linux-arm64.tar.gz`. On macOS/Windows use the
respective installer from the download page. If you cannot install system-wide,
extract the tarball anywhere and set `GOROOT`/`PATH` to that location, e.g.:

```sh
tar -C "$HOME" -xzf go.tgz && mv "$HOME/go" "$HOME/goroot"
export GOROOT=$HOME/goroot
export PATH=$GOROOT/bin:$PATH
export GOPATH=$HOME/gopath      # module/build cache; any writable dir
```

### Toolchain notes

- This project pins `go 1.23.4` in `go.mod` and its dependencies to versions
  that build with Go 1.23 (`goldmark v1.7.8`, `golang.org/x/net v0.38.0`,
  `modernc.org/sqlite v1.34.1` — a pure-Go SQLite driver, no CGO, used for
  Joplin mode).
- If your installed Go is exactly 1.23.x and you want to prevent Go from
  auto-downloading a newer toolchain, set `GOTOOLCHAIN=local`:

  ```sh
  export GOTOOLCHAIN=local
  ```

- The first build downloads the two module dependencies. To build fully
  offline, run `go mod download` once while online, or vendor them with
  `go mod vendor` and build with `go build -mod=vendor ./...`.

## Build

```sh
git clone <this-repo> go_recoll_webui
cd go_recoll_webui
go build -o go_recoll_webui ./cmd/go_recoll_webui
```

This produces a single static binary `go_recoll_webui`.

To run the unit test suite:

```sh
go test ./...
```

To run the end-to-end acceptance test (builds the binary, indexes a throwaway
corpus in both file and Joplin modes, starts the server, and asserts every
user-visible feature — search, pagination, preview highlight, export, browse,
TOC, settings, Joplin notes, plus security spot-checks). It needs `recollindex`,
`recollq`, `python3`, and `curl` on `PATH`; all state is created under a temp
dir and removed on exit:

```sh
scripts/e2e.sh
```

It exits non-zero on the first failing assertion, so it is suitable for CI. The
Joplin-mode checks are skipped gracefully if the recoll Python bindings or
`rcljoplin.py` are not installed.

## Index your files with Recoll

`go_recoll_webui` only queries an existing Recoll index; it does not build one.
Point Recoll at your wiki directory and index it once:

```sh
# Use a dedicated config dir so you don't disturb your personal Recoll setup.
export RECOLL_CONFDIR=~/.recoll-wiki
mkdir -p "$RECOLL_CONFDIR"
echo 'topdirs = /path/to/your/wiki' > "$RECOLL_CONFDIR/recoll.conf"

recollindex          # build the index
```

Re-run `recollindex` whenever files change (or use Recoll's real-time monitor
mode; see the Recoll manual).

## Run

```sh
RECOLL_CONFDIR=~/.recoll-wiki \
  ./go_recoll_webui -topdir /path/to/your/wiki -addr 127.0.0.1:8080
```

Then open <http://127.0.0.1:8080>.

### Command-line flags

| Flag        | Default            | Description                                            |
|-------------|--------------------|--------------------------------------------------------|
| `-topdir`   | *(required\*)*     | Wiki root directory. Only files under it are served.   |
| `-addr`     | `127.0.0.1:8080`   | Listen address.                                        |
| `-confdir`  | *(empty)*          | Recoll config dir. Empty = `$RECOLL_CONFDIR` or `~/.recoll`. |
| `-perpage`  | `25`               | Default search results per page.                       |
| `-recollq`  | `recollq`          | Path to the `recollq` binary.                          |
| `-joplindb` | *(empty)*          | Path to a Joplin SQLite database; enables Joplin mode (see below). |

\* `-topdir` is required unless `-joplindb` is given. It must match the
`topdirs` you indexed with Recoll, so that the `file://` URLs returned by
`recollq` resolve to files under `-topdir`.

## Joplin mode (serve notes straight from a Joplin database)

If your content lives in a Joplin SQLite database rather than exported files,
`go_recoll_webui` can serve note bodies directly from it — no need to export
Markdown/HTML on every change.

How it works:

- **Search** is provided by Recoll, indexed with Recoll's own Joplin indexer
  (`rcljoplin.py`, shipped in the recoll source/filters). This step uses Python.
- **Display** is pure Go: when a search result has a `joplin://` URL, the app
  reads that note's Markdown body straight from the SQLite database, renders it
  with goldmark, and serves it. Notebook browsing (`/jbrowse`) and note preview
  highlighting (`/jpreview`) read the database too.

### 1. Index the Joplin database with Recoll

Recoll indexes a Joplin database through `rcljoplin.py`. Point it at your
database (it reads `joplindbpath` from `recoll.conf`, defaulting to
`~/.config/joplin-desktop/database.sqlite`):

```sh
export RECOLL_CONFDIR=~/.recoll-joplin
mkdir -p "$RECOLL_CONFDIR"
cat > "$RECOLL_CONFDIR/recoll.conf" <<EOF
topdirs =
joplindbpath = /path/to/joplin/database.sqlite
EOF

# Run recoll's Joplin indexer. Some recoll packages have a bug where
# recoll/rclconfig.py does a bare "import conftree" that fails; the wrapper
# below fixes it at runtime without editing any system file.
python3 scripts/rcljoplin_run.py \
  /usr/share/recoll/filters/rcljoplin.py index -c "$RECOLL_CONFDIR"
```

(If your recoll is correctly packaged you can run `rcljoplin.py` directly; the
wrapper is a no-op in that case. Re-run it to pick up changed notes — recoll
indexing is incremental by note update time.)

### 2. Run the server in Joplin mode

```sh
RECOLL_CONFDIR=~/.recoll-joplin \
  ./go_recoll_webui \
    -joplindb /path/to/joplin/database.sqlite \
    -confdir ~/.recoll-joplin \
    -addr 127.0.0.1:8080
```

The database is opened **read-only** (`mode=ro&immutable=1`); the server never
writes to your Joplin data. (The read-only opener uses a SQLite `file:` URI,
which cannot represent a path containing `?` or `#`; such a database path is
rejected with a clear error — move the database to a path without those
characters.) File mode (`-topdir`) and Joplin mode can be
combined; results from either source render correctly.

## Deployment

### systemd (Linux)

Create `/etc/systemd/system/go-recoll-webui.service`:

```ini
[Unit]
Description=go_recoll_webui
After=network.target

[Service]
Type=simple
User=www-data
Environment=RECOLL_CONFDIR=/var/lib/recoll-wiki
ExecStart=/usr/local/bin/go_recoll_webui -topdir /srv/wiki -addr 127.0.0.1:8080
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```sh
sudo cp go_recoll_webui /usr/local/bin/
sudo systemctl daemon-reload
sudo systemctl enable --now go-recoll-webui
```

Schedule index refreshes with a cron job or a systemd timer running
`recollindex` (with the same `RECOLL_CONFDIR`).

### Behind a reverse proxy (TLS)

The app listens over plain HTTP by design. Terminate TLS with nginx/Caddy in
front of it. Example nginx location:

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

## Security notes

- Path traversal is blocked: `/view`, `/preview`, and `/download` reject any
  path that resolves outside `-topdir`.
- The app has no authentication. If exposed beyond localhost, put it behind a
  reverse proxy that enforces access control.

## What is intentionally not implemented

Compared with the upstream Python recoll-webui, these features are omitted
because they rely on Recoll's Python API or do not apply to a single-index,
local Markdown/HTML wiki:

- Stemming-aware highlight (preview highlighting is plain substring matching).
- PDF page-anchored opening.
- Multiple / extra config indexes.
- Permalinks (rcludi-based stable links).
- Synonym files.

## License

Licensed under the **GNU General Public License v3.0 or later**. See
[LICENSE](LICENSE). Recoll, on which this project depends, is licensed under
GPL-2.0-or-later, which is compatible with distributing this project under
GPLv3.
