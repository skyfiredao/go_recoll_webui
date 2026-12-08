# go_recoll_webui

**English** | [中文](README_zh.md)

A Go web UI for searching and browsing **Markdown** and **HTML** documents with
[Recoll](https://www.recoll.org), with a Git-backed Draftnote notebook and a curated
keyword dictionary. Search uses `recollq`; rendering uses
[goldmark](https://github.com/yuin/goldmark). Frontend assets are embedded in the binary.

## Features

- **Full-text search** over Markdown and HTML files via `recollq`.
- **Sorting** by relevance, date, path, filename, size, or author;
  non-relevance sorts support ascending/descending order.
- **Directory filter** (restrict the search to a subdirectory).
- **Date-range filter** (before / after).
- **Standalone result preview** in a new tab, preserving document formatting,
  in-page contents, floating hit controls and a clickable match-position rail
  aligned to the article's right edge rather than the browser edge, without
  sidebars, global search or application navigation.
- **Page rendering**: Markdown via goldmark with GFM tables and strikethrough;
  HTML extracts `#rendered-md`, or the body when that marker is absent.
  Mermaid diagrams and JSON/shell code highlighting are available in reading pages and previews.
- **Wiki browsing**: directory expansion and sidebar scroll position persist
  within the current tab; the active document is highlighted. Root, parent and
  path controls navigate the sidebar without replacing the document. Legacy
  `/browse` URLs open the wiki shell and focus the directory, not a listing page.
  An icon button collapses the sidebar to a visible 36px strip; its state persists
  within the tab. Narrow screens start collapsed. In-page contents support desktop
  and narrow-screen reading.
- **Shared search bar** on reading and browsing pages, with calendar date pickers
  that also accept keyboard input.
- **Manual dictionary links**: SQLite stores curated terms, aliases and manual bindings.
  Scanning never creates terms. Unique targets link directly; ambiguous terms open an
  inline chooser showing original titles and full relative paths.
- **Download** the original file.
- **CSV / JSON API** for search results: `GET /json` returns a `query` object and
  a `results` array; `GET /csv` returns a header row plus data rows. Both accept the same query
  parameters as `/search` (`q`, `dir`, `sort`, `desc`, `after`, `before`).
  Exported abstracts remain Recoll snippets, not the UI's body summaries.
- **Result list**: numbered title, then up to 100 Unicode characters from the
  rendered body as unhighlighted plain text on one line. The containing folder
  and Highlighted preview share the next line; long text is visually truncated.
  Author, date and MIME type are not displayed. Collapsed duplicate counts remain visible.
  Unavailable bodies and embedded-document results have no body summary.
  External open appears only with a valid HTTP/HTTPS mount mapping; unusable local
  file links are not offered.
- **Path rewriting (mounts)**: map a local `file://` path to a browsable URL
  (e.g. `https://server/docs`) for the "Open" link, configurable per top
  directory in Settings or via `webui_mount_*` in `recoll.conf`.
- **Configurable title action**: Read, highlighted preview, Download, or external
  open (falling back to Read without a valid mount URL).
- **Settings page** persisted in cookies: results-per-page, max results,
  folder-dropdown depth, default sort/order, stemming toggle, duplicate collapse,
  CSV time format/fields, click-title action, and mounts. The retained context/chars
  controls do not change the fixed 100-character UI summary or Recoll's CLI snippets.
- **Administrator options** read from `recoll.conf`: `webui_maxperpage`
  (hard page-size cap), `webui_defaultsort`, `webui_nojsoncsv` (disable the
  CSV/JSON API), `webui_nosettings` (hide the settings page), `noresultlinks`
  (hide per-result action links), `shortenpaths` (shorten folder labels), and
  `logquery` (log each query). `webui_nosettings` also disables dictionary and
  Draftnote writes and document transfers/deletion.
- **OpenSearch** descriptor (`/osd.xml`) for browser address-bar search.
- **Joplin mode**: serve note bodies directly from a Joplin SQLite database
  (read-only) instead of exported files.
- **Draftnote notebook**: PIN decryption, editing, tags, deletion, history and
  decrypted-body comparison. Notes enter published-document search only after publication.
- **Document operations**: copy a published document to Draftnote, publish a note
  as Markdown/HTML, explicitly overwrite an existing document, or delete a published document.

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
The container runs as the specified host UID/GID, which must be able to read the documents
and write to the data directory.

One host directory is mounted at `/data`:

| Path | Contents |
|--------------|----------|
| `documents/` | Published documents; the only browsing and indexing root |
| `recoll/` | Generated Recoll configuration, index and indexing state |
| `config/` | Server-side connection settings; `draftnote.json` contains credentials/PIN with mode 0600 |
| `draftnote/` | Separate Git caches and temporary comparison files, excluded from Recoll indexing |
| `wiki.db` | Curated dictionary, document metadata and associations, mode 0600; no document bodies |
| `transfers.db` / `transfers.lock` | Persistent copy/publish/delete operation journal and write lock |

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
Keep Draftnote caches, configuration and unpublished content outside `documents/`.
Data-root backups include connection secrets and require restricted access.

### Draftnote connection

The sidebar shows the published-document tree and, when a repository URL is
configured, a separate Draftnote tree. A sync failure keeps the Draftnote entry visible.
Draftnote looks like an ordinary directory;
expanding it reveals the App's literal tags as subdirectories, including all notes, untagged notes and read-only trash;
multi-tag notes appear under each applicable tag. Expanding a directory leaves the
current page unchanged; selecting a note updates only the right-hand content while
retaining sidebar nodes, expanded directories and scroll position. URLs and browser
back/forward navigation stay synchronized. Open Settings → Draftnote and enter an HTTP/HTTPS Git URL, branch (default
`draftnote`), username, token/password and the six-digit PIN needed for encrypted
notes. Save and connect fetches once; use the temporary notebook's sync button
for subsequent updates. Remote updates are fetched manually.
Tokens/PINs are never prefilled or stored in cookies. Blank inputs retain saved
values; explicit clear checkboxes remove them. Search/reading preferences remain
separate browser-cookie settings.

The adapter recognizes legacy plaintext strings, plaintext segment arrays and
`aes-gcm-siv-v1` encrypted segments. Wrong PINs, corruption and unsupported formats
produce explicit errors, never ciphertext fallback. History uses the App's revision
list and diff panel: a selected revision is compared with its predecessor, or an
empty body for the first revision. Added lines are green and deleted lines red,
with three lines of nearby context. Historical revisions using a different PIN
require that PIN in settings. Repository/branch changes use separate caches.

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
Current notes also support tag changes from the reading page and deletion from
the configured Git branch. Historical revisions and trash remain read-only.
There is no blank-note creation, pinning or revision restoration UI.
Assets are served locally without a CDN; Docker builds include the frontend build.

Outside Docker, install Git and set `-data-dir` to the application data root.
Keep `-topdir` limited to its `documents/` child, not the entire data root.
Disabled or failed Draftnote initialization does not block published-document
reading and search.

### Copy, publish and delete

- **Copy to Draftnote** creates a new Git note from a published Markdown/HTML file,
  leaving the source unchanged. HTML is converted to Markdown; conversion warnings
  identify unsupported formatting and embedded content. Local links are rewritten
  to Wiki routes, not copied as attachments.
- **Publish** writes a current, decryptable note to a relative `.md` or `.html`
  path under the document root. Existing targets require explicit overwrite approval.
  Source and destination versions are checked again after preview.
- Publication refreshes the document catalog and Recoll index. Optional source-note
  deletion occurs only after the published file and indexing are confirmed.
  Pending indexing or Git cleanup can be retried using the same operation.
- **Delete published document** removes the file and updates the catalog and search
  index. It preserves Draftnote notes and works without a configured Git connection.
  A changed or reappearing target produces a conflict.

These controls require a writable `-data-dir` and an explicit `-topdir`.
`webui_nosettings` disables them. Published files have no inline editor; use the
copy/edit/publish workflow to modify them.

### Curated dictionary and document links

Use the top-right Keyword Dictionary entry to add terms and aliases.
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

SQLite stores the dictionary; rendering uses in-memory snapshots.
Ownership/schema markers prevent adopting or resetting unknown databases. Pure
Joplin mode without explicit `-topdir` does not catalog the temporary directory.

## Requirements

- **Docker deployment**: Docker and Compose on the host.
- **Source build**: Go **1.27.3 or newer**, Node.js **26.13.0** and npm **12.2.1**
  (the Docker build versions). Install Go from [go.dev](https://go.dev/dl/).
- **Standalone runtime**: Recoll's `recollq` for search; Git for Draftnote;
  `recollindex` for file indexing and publication/deletion. Joplin indexing also
  needs Python 3, Recoll's Python bindings and `rcljoplin.py`.
  Scheduled locked refreshes with `scripts/recoll-index.py` need Python 3;
  the Go server itself does not.

[go.mod](go.mod) pins goldmark v2.1.9, `golang.org/x/net` v0.62.0 and
`modernc.org/sqlite` v1.61.0. SQLite is pure Go and serves both Joplin and application
databases. The binary needs neither Go nor Node.js at runtime. Offline builds
require pre-cached Go modules and npm packages.

## Build

Run from the `go_recoll_webui/` directory of this repository:

```sh
cd web/draftnote
npm ci --ignore-scripts --no-audit --no-fund
npm run build
cd ../..
CGO_ENABLED=0 go build -o go_recoll_webui ./cmd/go_recoll_webui
```

Build the frontend before Go so the binary embeds the current assets.
The result is a static binary.

To run the unit test suite:

```sh
go test ./...
```

Container acceptance tests need host Python 3 and Docker. They build an image
and use isolated temporary data:

```sh
python3 scripts/docker-e2e.py
```

Browser checks require Selenium, Chromium and a matching ChromeDriver.
`scripts/browser-e2e.py` uses `BASE_URL` and optional `SCREENSHOT_DIR` to check
navigation, search layout, dates and highlighted previews without document writes.
Go HTTP tests use isolated Git and dictionary fixtures. Enable their browser checks
with these environment variables, then run the Go tests:

| Variable | Script |
|----------|--------|
| `SEARCH_LAYOUT_BROWSER_SCRIPT` | `scripts/browser-e2e.py` |
| `DRAFTNOTE_BROWSER_SCRIPT` | `scripts/draftnote-browser-e2e.py` |
| `DRAFTNOTE_WORKSPACE_BROWSER_SCRIPT` | `scripts/draftnote-workspace-browser-e2e.py` |
| `DRAFTNOTE_EDITOR_UI_BROWSER_SCRIPT` | `web/draftnote/test/editor_workspace_browser.py` |
| `TRANSFER_WORKSPACE_BROWSER_SCRIPT` | `web/draftnote/test/transfer_workspace_browser.py` |
| `LEXICON_BROWSER_SCRIPT` | `scripts/lexicon-browser-e2e.py` |
| `LEXICON_IMPORT_BROWSER_SCRIPT` | `scripts/lexicon-import-browser-e2e.py` |

## Index your files with Recoll

For standalone deployment, create a dedicated Recoll index. Docker handles this
at startup. The Go search handler queries the index; publication/deletion also
invokes `recollindex` to update it.

```sh
export DATA_DIR="$HOME/workspace/data"
export RECOLL_CONFDIR="$DATA_DIR/recoll"
mkdir -p "$DATA_DIR/documents"
mkdir -p "$RECOLL_CONFDIR"
printf 'topdirs = %s\n' "$DATA_DIR/documents" > "$RECOLL_CONFDIR/recoll.conf"
recollindex -c "$RECOLL_CONFDIR"
```

Place documents in `$DATA_DIR/documents/` before indexing. Standalone external file
changes need an index refresh. When scheduling refreshes alongside publication,
use `scripts/recoll-index.py` with the same configuration to share the index lock.
`-catalog-interval` refreshes dictionary metadata, not the full-text index.

## Run

```sh
./go_recoll_webui -data-dir "$DATA_DIR" -topdir "$DATA_DIR/documents" \
  -confdir "$RECOLL_CONFDIR" -addr 127.0.0.1:8080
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
| `-data-dir` | *(empty)* | Writable application data root for settings, dictionary, Git caches and operation journal. Empty disables these integrations. |
| `-catalog-interval` | `1m` | Published-document catalog refresh interval; positive Go duration, e.g. `30s`. Does not schedule Recoll indexing. |

\* `-topdir` is required unless `-joplindb` is given. It must match the
`topdirs` you indexed with Recoll, so that the `file://` URLs returned by
`recollq` resolve to files under `-topdir`.
The application data root must be outside the served document tree.
Pass `-confdir` explicitly for publish/delete index updates, even if search uses
`RECOLL_CONFDIR`.

## Joplin mode (serve notes straight from a Joplin database)

Joplin mode reads Markdown note bodies directly from a SQLite database.
The supplied Compose service runs file mode; Joplin requires a standalone setup
with the Python bindings and filter listed below.

- **Search** is provided by Recoll, indexed with Recoll's own Joplin indexer
  (`rcljoplin.py`, shipped in the recoll source/filters). This step uses Python.
- **Display** is pure Go: when a search result has a `joplin://` URL, the app
  reads that note's Markdown body straight from the SQLite database, renders it
  with goldmark, and serves it. Notebook browsing (`/jbrowse`) and note preview
  highlighting (`/jpreview`) read the database too.

### 1. Index the Joplin database with Recoll

Use a Joplin export/backup database at `$DATA_DIR/joplin.sqlite`.
Recoll reads its path from `joplindbpath`:

```sh
export RECOLL_CONFDIR="$DATA_DIR/recoll-joplin"
mkdir -p "$RECOLL_CONFDIR"
cat > "$RECOLL_CONFDIR/recoll.conf" <<EOF
topdirs =
joplindbpath = $DATA_DIR/joplin.sqlite
EOF

python3 scripts/rcljoplin_run.py \
  /usr/share/recoll/filters/rcljoplin.py -c "$RECOLL_CONFDIR" index
```

Adjust the filter path for your Recoll installation. The wrapper handles a
`conftree` import issue in some packages. Re-run it to index changed notes.

### 2. Run the server in Joplin mode

```sh
./go_recoll_webui -joplindb "$DATA_DIR/joplin.sqlite" \
  -confdir "$RECOLL_CONFDIR" -addr 127.0.0.1:8080
```

The database is opened **read-only** with `mode=ro&immutable=1`; use a snapshot,
not a database being changed by a running Joplin instance. Paths containing `?`
or `#` are rejected by this implementation. File mode (`-topdir`) and Joplin mode
can be combined. Without an explicit `-topdir`, the file dictionary is disabled.

## Deployment

### systemd (Linux)

Run the binary under a dedicated service account with `-topdir`, `-confdir` and
`-data-dir`. The account needs read access to documents and write access to the
data root; publishing/deletion also need write access to the document root.
Schedule locked index refreshes with cron or a systemd timer using
`scripts/recoll-index.py -c` and the server's configuration directory.

### Behind a reverse proxy (TLS)

Terminate TLS and enforce access control with a reverse proxy such as nginx or
Caddy. Preserve the request's Host header, including a non-default port, so
same-origin write checks match the browser's Origin.

## Security notes

- Path traversal is blocked: `/view`, `/preview`, and `/download` reject any
  path that resolves outside `-topdir`.
- The app serves plain HTTP and has no authentication. Compose binds to host
  loopback. External access requires access control and TLS at the proxy, including
  protection for settings and all write endpoints.
- Markdown rendering omits raw HTML. Imported HTML body content is embedded in
  reading pages; use trusted documents. The Mermaid sandbox is not a sanitizer
  for an entire imported HTML document.

## Limitations

Preview highlighting uses case-insensitive substring matching, not stemming.
There is no PDF page-anchored opening, multiple-index querying, rcludi permalink
UI or synonym-file management.

## License

Licensed under the **GNU General Public License v3.0 or later**.
See [LICENSE](LICENSE).
