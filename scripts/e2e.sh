#!/usr/bin/env bash
# go_recoll_webui - end-to-end acceptance test.
# Copyright (C) 2026 go_recoll_webui contributors. GPL-3.0-or-later.
#
# Builds the binary, indexes a throwaway corpus (file mode + Joplin mode),
# starts the server, and asserts every user-visible feature works. Exits non-zero
# on the first failure. Requires: go, recollindex, recollq, python3, curl.
#
# Usage:
#   scripts/e2e.sh                 # uses ./ as the Go module root
#   CORPUS=/path/to/md scripts/e2e.sh   # index a different file corpus
#
# All state is created under a temp dir and removed on exit; your ~/.recoll and
# real data are never touched.

set -uo pipefail

# ---- config ----------------------------------------------------------------
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO="${GO:-go}"
PORT="${PORT:-18099}"
BASE="http://127.0.0.1:${PORT}"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/gorecoll-e2e.XXXXXX")"
BIN="$WORK/go_recoll_webui"
SRV_PID=""

# A file corpus is required for file-mode tests. Default: create a tiny one.
CORPUS="${CORPUS:-$WORK/corpus}"

pass=0; fail=0
ok()   { printf '  \033[32mPASS\033[0m %s\n' "$1"; pass=$((pass+1)); }
bad()  { printf '  \033[31mFAIL\033[0m %s\n' "$1"; fail=$((fail+1)); }
grp()  { printf '\n== %s ==\n' "$1"; }

cleanup() {
  [ -n "$SRV_PID" ] && kill "$SRV_PID" 2>/dev/null
  rm -rf "$WORK"
}
trap cleanup EXIT

need() { command -v "$1" >/dev/null 2>&1 || { echo "missing dependency: $1" >&2; exit 2; }; }
need "$GO"; need recollindex; need recollq; need python3; need curl

# assert_contains URL PATTERN DESC
assert_contains() {
  local body; body="$(curl -s "$BASE$1")"
  if printf '%s' "$body" | grep -qE "$2"; then ok "$3"; else bad "$3 (pattern '$2' not found at $1)"; fi
}
# assert_code URL WANT DESC
assert_code() {
  local code; code="$(curl -s -o /dev/null -w '%{http_code}' "$BASE$1")"
  if [ "$code" = "$2" ]; then ok "$3"; else bad "$3 (got HTTP $code, want $2 at $1)"; fi
}
# assert_count URL PATTERN WANT DESC  (exact count of pattern occurrences)
assert_count() {
  local n; n="$(curl -s "$BASE$1" | grep -oE "$2" | wc -l | tr -d ' ')"
  if [ "$n" = "$3" ]; then ok "$4"; else bad "$4 (got $n, want $3 of '$2' at $1)"; fi
}

start_server() { # args passed through to the binary
  "$BIN" "$@" -addr "127.0.0.1:${PORT}" >"$WORK/server.log" 2>&1 &
  SRV_PID=$!
  for _ in $(seq 1 30); do
    curl -s -o /dev/null "$BASE/" && return 0
    sleep 0.2
  done
  echo "server failed to start; log:" >&2; cat "$WORK/server.log" >&2; exit 3
}
stop_server() { [ -n "$SRV_PID" ] && kill "$SRV_PID" 2>/dev/null; wait "$SRV_PID" 2>/dev/null; SRV_PID=""; }

# ---- build -----------------------------------------------------------------
grp "build"
if (cd "$ROOT" && "$GO" build -o "$BIN" ./cmd/go_recoll_webui) 2>"$WORK/build.log"; then
  ok "go build"
else
  bad "go build"; cat "$WORK/build.log" >&2; exit 1
fi

# ---- corpus + file-mode index ---------------------------------------------
grp "index (file mode)"
if [ "$CORPUS" = "$WORK/corpus" ]; then
  mkdir -p "$CORPUS/notes"
  printf '# 桂枝汤\n\n## 用法\n\n桂枝汤主之，太阳中风。\n' > "$CORPUS/notes/gui-zhi-tang.md"
  printf '# 大柴胡汤\n\n大柴胡汤加减，少阳阳明合病。\n' > "$CORPUS/notes/da-chai-hu-tang.md"
  printf '# 麻黄汤\n\n麻黄汤发汗解表。\n' > "$CORPUS/notes/ma-huang-tang.md"
fi
FCONF="$WORK/fconf"; mkdir -p "$FCONF"
echo "topdirs = $CORPUS" > "$FCONF/recoll.conf"
RECOLL_CONFDIR="$FCONF" recollindex >"$WORK/idx.log" 2>&1 && ok "recollindex (file)" || { bad "recollindex (file)"; cat "$WORK/idx.log" >&2; }

# ---- file-mode server ------------------------------------------------------
start_server -topdir "$CORPUS" -confdir "$FCONF"

grp "A. search"
assert_contains "/search?q=%E6%A1%82%E6%9E%9D%E6%B1%A4" '找到约 [0-9]+ 条结果' "A1 full-text search"
assert_contains "/search?q=%E6%A1%82%E6%9E%9D%E6%B1%A4&sort=url" '<option value="url" selected>' "A2 sort selector"
assert_contains "/search?q=%E6%A1%82%E6%9E%9D%E6%B1%A4&dir=nope" '找到约 0 条' "A3 dir filter (no match)"
assert_code     "/search?q=%E6%A1%82%E6%9E%9D%E6%B1%A4&after=2020-01-01" 200 "A4 date filter"
assert_contains "/search?q=%E6%A1%82%E6%9E%9D%E6%B1%A4" '<mark data-idx="[0-9]+">' "A6 result-list highlight"

grp "A5. pagination total is stable across pages (regression)"
# every page must report the SAME total; the historical bug showed 0 on page>=2.
tot1="$(curl -s "$BASE/search?q=%E6%B1%A4&page=1" | grep -oE '找到约 [0-9]+ 条结果' | grep -oE '[0-9]+')"
tot2="$(curl -s "$BASE/search?q=%E6%B1%A4&page=2" | grep -oE '找到约 [0-9]+ 条结果' | grep -oE '[0-9]+')"
if [ -n "$tot1" ] && [ "$tot1" = "$tot2" ] && [ "$tot1" != "0" ]; then
  ok "A5 total stable across pages ($tot1)"
else
  bad "A5 total unstable: page1=$tot1 page2=$tot2 (pagination bug regression)"
fi

grp "B. preview + hit navigation"
PPATH="$(curl -s "$BASE/search?q=%E6%A1%82%E6%9E%9D%E6%B1%A4" | grep -oE 'href="/preview\?p=[^"]*"' | head -1 | sed 's/href="//;s/"$//;s/&#43;/+/g;s/&amp;/\&/g')"
if [ -n "$PPATH" ]; then
  assert_contains "$PPATH" '<mark data-idx="[0-9]+">' "B1 preview highlight"
  assert_contains "$PPATH" 'class="hitnav"' "B2 sticky hit-nav bar"
else
  bad "B preview link not found"
fi
assert_contains "/search?q=%E6%A1%82%E6%9E%9D%E6%B1%A4" '/preview\?p=[^"]*#hit-0' "B3 entry anchor #hit-0"

grp "C. export API"
assert_code     "/csv?q=%E6%A1%82%E6%9E%9D%E6%B1%A4" 200 "C1 CSV endpoint"
assert_contains "/csv?q=%E6%A1%82%E6%9E%9D%E6%B1%A4" '^filename,title,author' "C1b CSV header"
if curl -s "$BASE/json?q=%E6%A1%82%E6%9E%9D%E6%B1%A4" | python3 -c 'import sys,json; d=json.load(sys.stdin); sys.exit(0 if set(["query","results"]).issubset(d) and len(d["query"])==9 else 1)' 2>/dev/null; then
  ok "C2 JSON {query(9 keys),results}"
else
  bad "C2 JSON shape"
fi

grp "D. download"
DPATH="${PPATH/\/preview/\/download}"
[ -n "$DPATH" ] && assert_code "$DPATH" 200 "D1 download original file" || bad "D1 download link not found"

grp "F. browse + TOC"
assert_count    "/browse" '<details([[:space:]][^>]*)?>' 1 "F1 tree sidebar present"
assert_count    "/browse" '<details open>' 0 "F1b tree DEFAULT collapsed"
assert_code     "/browse" 200 "F2 legacy browse URL returns wiki shell"
VPATH="$(curl -s "$BASE/search?q=%E6%A1%82%E6%9E%9D%E6%B1%A4" | grep -oE 'href="/view\?p=[^"]*"' | head -1 | sed 's/href="//;s/"$//;s/&#43;/+/g;s/&amp;/\&/g')"
[ -n "$VPATH" ] && assert_contains "$VPATH" 'class="toc"' "F3 in-page TOC (md headings)" || bad "F3 view link not found"

grp "H. OpenSearch + settings"
assert_contains "/osd.xml" 'OpenSearchDescription' "H1 osd.xml"
assert_contains "/settings" 'name="maxresults"' "H2 settings: maxresults"
assert_contains "/settings" 'name="title_link"' "H2b settings: title_link"
assert_contains "/settings" 'name="dirdepth"' "H2c settings: dirdepth"

grp "security regressions (spot)"
assert_code "/view?p=..%2f..%2f..%2fetc%2fpasswd" 400 "SEC path traversal blocked"
assert_code "/set?perpage=1" 405 "SEC /set rejects GET (CSRF)"
stop_server

# ---- Joplin mode (optional; needs recoll python bindings) ------------------
grp "index (Joplin mode)"
JDB="$WORK/joplin.sqlite"
python3 - "$JDB" <<'PY'
import sqlite3, sys
db = sqlite3.connect(sys.argv[1])
db.executescript("""
CREATE TABLE folders(id TEXT PRIMARY KEY,title TEXT,parent_id TEXT);
CREATE TABLE notes(id TEXT PRIMARY KEY,title TEXT,body TEXT,parent_id TEXT,created_time INTEGER,updated_time INTEGER,author TEXT);
INSERT INTO folders VALUES('f1','医案','');
INSERT INTO folders VALUES('f2','桂枝类','f1');
INSERT INTO notes VALUES('n1','大柴胡汤','# 大柴胡汤\n\n## 用法\n大柴胡汤加减。','f1',1,1788176900000,'胡希恕');
INSERT INTO notes VALUES('n2','桂枝汤','## 桂枝汤\n\n桂枝汤主之。','f2',1,1788176901000,'刘渡舟');
""")
db.commit(); db.close()
PY
JCONF="$WORK/jconf"; mkdir -p "$JCONF"
printf 'topdirs =\njoplindbpath = %s\n' "$JDB" > "$JCONF/recoll.conf"
# recoll ships rcljoplin.py; find it in standard locations. Override with
# RCLJOPLIN=/path/to/rcljoplin.py. Skip Joplin tests gracefully if absent.
RCLJOPLIN="${RCLJOPLIN:-}"
if [ -z "$RCLJOPLIN" ]; then
  for cand in \
    /usr/share/recoll/filters/rcljoplin.py \
    /usr/local/share/recoll/filters/rcljoplin.py \
    /opt/recoll/share/recoll/filters/rcljoplin.py; do
    [ -f "$cand" ] && { RCLJOPLIN="$cand"; break; }
  done
fi
if [ -z "$RCLJOPLIN" ] || ! python3 -c 'import recoll.conftree' 2>/dev/null; then
  printf '  \033[33mSKIP\033[0m Joplin mode (rcljoplin.py or recoll python bindings not available)\n'
else
  if RECOLL_CONFDIR="$JCONF" python3 "$ROOT/scripts/rcljoplin_run.py" "$RCLJOPLIN" index -c "$JCONF" >"$WORK/jidx.log" 2>&1; then
    ok "rcljoplin index"
    start_server -topdir "$CORPUS" -joplindb "$JDB" -confdir "$JCONF"
    grp "E. Joplin mode"
    assert_contains "/search?q=%E5%A4%A7%E6%9F%B4%E8%83%A1" '/jnote\?id=n1' "E1 search finds joplin note"
    assert_contains "/jnote?id=n1" '大柴胡汤加减' "E3 note body rendered"
    assert_contains "/jnote?id=n1" 'class="toc"' "E2 note TOC"
    assert_contains "/jbrowse" '/jbrowse\?f=f1' "E4 notebook listing"
    assert_contains "/jpreview?id=n1&q=%E5%A4%A7%E6%9F%B4%E8%83%A1" '<mark data-idx="[0-9]+">' "E6 note preview highlight"
    assert_contains "/" '浏览笔记本' "E7 notebook entry on home"
    stop_server
  else
    bad "rcljoplin index"; cat "$WORK/jidx.log" >&2
  fi
fi

# ---- summary ---------------------------------------------------------------
printf '\n== summary ==\n  passed: %d\n  failed: %d\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
