# Wiki runtime dependency decisions

Audit date: 2026-10-29. Scope: the candidate Wiki Docker image, its Recoll filters, Git HTTPS transport and the runtime announcements identified in the dependency review. No production data was mounted.

## Changes

- Runtime base: official `python:3.15.2-slim-trixie`, replacing Debian Python 3.13.5. Python 3.13 is no longer installed in the candidate.
- Recoll: `1.43.0-1` to `1.43.16-1~bpo13+1` from Debian's signed trixie-backports repository. Only `recollcmd` and its matching `librecoll39` explicitly select backports; other packages keep normal stable/security priority.
- Retain libcurl `8.14.1-2+deb13u7`. The available backport `8.21.0-2~bpo13+1` is not a suitable security upgrade: the HTTP/2 upload UAF is fixed in the installed stable-security revision. The backport's July 2026 changelog and six-entry Debian patch series were inspected; they do not contain the October HTTP/2 security fix.

## Necessary dependency paths

| Component | Why present | Actual path |
| --- | --- | --- |
| Python | Required | Service/indexer supervision and Recoll Markdown/archive filters. Recoll recommends Python but does not require the Debian Python package, permitting the official interpreter without two Python installations. |
| Git/libcurl | Required | Draftnote Git fetch/push over HTTP(S). `git-remote-https` dynamically links GnuTLS libcurl. |
| libxml2/libxslt | Required by the packaged Recoll binary | `librecoll.so.39` has versioned imports of `xmlCreatePushParserCtxt`, `xmlParseChunk`, `xsltApplyStylesheet`, and related functions. XML/XSLT document handlers use these; ordinary HTML uses Recoll's own `MyHtmlParser`, and the Markdown filter emits escaped HTML. |
| Expat | Present in Python | `pyexpat` reports 2.9.0. Recoll's Dia filter imports it; the ordinary Markdown path does not. |
| SQLite | Two distinct engines | Wiki Go databases use modernc SQLite 1.61.0, whose runtime `SELECT sqlite_version()` returns 3.54.1. Python uses Debian SQLite 3.46.1-7+deb13u2 for optional Recoll helpers; this is not the engine used by the Wiki's Go stores. |
| Recoll | Required | Real document indexing, querying and erasure. |

Source checks: installed package dependency declarations, `ldd` for Recoll and Git HTTPS, ELF undefined-symbol inspection, installed Recoll `mimeconf`, `rclmd.py`, `rclzip.py`, `rcltar.py`, and [Recoll 1.43.16 source archive](https://deb.debian.org/debian/pool/main/r/recoll/recoll_1.43.16.orig.tar.gz), specifically `internfile/mh_html.cpp`, `myhtmlparse.cpp`, and `mh_xslt.cpp`.

## Announcement decisions

| Announcement or family | Decision | Evidence |
| --- | --- | --- |
| Python ZIP decompression memory exhaustion, CVE-2026-15310 | Update to Python 3.15.2 | Recoll actually calls `ZipFile.read` for archive members. The official record lists the 3.15 fix at 3.15.0rc2. Normal BZIP2, LZMA and Zstandard archive members were indexed successfully after updating. |
| Python Expat entropy, CVE-2026-7210 | Python side updated; Expat requirement already met | New interpreter is 3.15.2 and Expat is 2.9.0, above the required 2.8.0. |
| Python tar extraction path traversal family | No Recoll extraction-to-disk path identified; also update interpreter | `rcltar.py` uses `extractfile(...).read()`, not `extract`/`extractall`; `rclzip.py` reads members into memory. Archive-member-size limits are checked. The active default tar mapping is commented out. |
| Python IMAP/POP, CSV sniffing and TLS-server callbacks | Not in the inspected service/Markdown/archive path | Supervision scripts do not implement these protocols; no matching calls were found in the inspected Recoll filter search. |
| libcurl HTTP/2 upload UAF, CVE-2026-92392 | Already fixed; retain installed security revision | Debian explicitly fixes trixie in `8.14.1-2+deb13u7`. An upstream-version-only scan would misclassify this package. |
| libcurl WebSocket/GnuTLS disclosure, CVE-2026-107928 | Not used by the Git transport | Project Git commands allow only HTTP/HTTPS, not WebSockets. The source-package announcement remains open. |
| libcurl SSH, LDAP, FTP, IMAP, TFTP, wolfSSL and OpenSSL-specific paths | Not the selected transport/backend | Project restricts Git protocols to HTTP/HTTPS and uses GnuTLS libcurl. Do not rank unused protocol/backend findings as current application vulnerabilities. |
| libcurl proxy, netrc, client-certificate and authentication-reuse families | Retain stable/security package | Project strips inherited proxy environment, disables system/global Git configuration, disables redirects, and supplies credentials through its own askpass helper. Optional netrc/GSSAPI behavior inside Git/libcurl was not declared impossible. No newer fixed trixie package is available; do not replace the patched stable library with the less-safe backport. |
| Git open unimportant announcements | Retain | Remote progress goes to a discarded stderr stream, not a user terminal; the ANSI terminal-escape announcements do not have a terminal sink here. This is not a mirror-repository workflow. The installed stable/security package is current. |
| libxml2 CVE-2026-86137 through CVE-2026-86144, CVE-2026-6653 and remaining XML/catalog findings | Retain current ABI-compatible package; record XML/XSLT exposure | There is no updated package in trixie stable/security or backports. Fixed upstream 2.15.4 uses `libxml2.so.16`; the Recoll binary requires `libxml2.so.2` and versioned old symbols. A direct replacement is incompatible. The XPath/schema/XInclude/catalog conditions must not be attributed to ordinary Markdown/HTML indexing. |
| libxslt CVE-2025-10911 and CVE-2025-11731 | Retain current compatible package | XML/XSLT support is compiled into Recoll. No fixed trixie or backports package is available. Retain bundled stylesheets and the current XML ABI rather than silently dropping supported document formats. |
| Expat remaining reset/entity/large-attribute findings | Retain 2.9.0 | 2.9.0 is the latest official release. Debian also has no newer fixed release. The Dia/XML filter path remains the relevant optional document path. |
| SQLite session changeset and zipfile-extension findings | Keep system package; Go engine already current | Project source has no session/changeset/load-extension calls. The inspected Joplin filter issues SELECT statements, not attacker-supplied SQL. Wiki Go stores use SQLite 3.54.1, the current upstream release, not the older Python-linked system engine. |

Git command restrictions are in `internal/draftnote/manager.go:269-274`; credentials are supplied in `manager.go:323-331` and `write.go:140-149`. They were reviewed from source, not from user configuration.

## Primary references

- [Official Python releases](https://www.python.org/downloads/), [official image definitions](https://raw.githubusercontent.com/docker-library/official-images/master/library/python), [Python 3.15.2 security notes](https://raw.githubusercontent.com/python/cpython/v3.15.2/Misc/NEWS.d/3.15.2.rst)
- [Python ZIP announcement and fixed versions](https://security-tracker.debian.org/tracker/CVE-2026-15310), [Python Expat entropy announcement](https://security-tracker.debian.org/tracker/CVE-2026-7210)
- [Debian curl HTTP/2 fix](https://security-tracker.debian.org/tracker/CVE-2026-92392), [curl upstream advisory](https://curl.se/docs/CVE-2026-92392.html), [GnuTLS WebSocket advisory](https://curl.se/docs/CVE-2026-107928.html)
- [Debian curl backport packaging source](https://deb.debian.org/debian/pool/main/c/curl/curl_8.21.0-2~bpo13+1.debian.tar.xz), `debian/changelog` and `debian/patches/series`
- [libxml2 tracker](https://security-tracker.debian.org/tracker/source-package/libxml2), [upstream ABI change and fixes](https://raw.githubusercontent.com/GNOME/libxml2/v2.15.4/NEWS)
- [libxslt announcement](https://security-tracker.debian.org/tracker/CVE-2025-10911), [Expat tracker](https://security-tracker.debian.org/tracker/source-package/expat), [latest Expat release](https://api.github.com/repos/libexpat/libexpat/releases/latest)
- [SQLite release history](https://sqlite.org/changes.html), [Debian SQLite announcements](https://security-tracker.debian.org/tracker/source-package/sqlite3)

## Verification

Observed candidate versions: Python 3.15.2, libcurl 8.14.1-2+deb13u7, Recoll/librecoll39 1.43.16-1~bpo13+1, and Expat 2.9.0-1~deb13u1.

Candidate-image checks returned:

```text
PASS candidate entrypoint, HTTP Markdown/GFM/Chinese/Mermaid fence, bundled assets, real Recoll indexing/query; synthetic tmpfs only
PASS Python 3.15.2 Recoll filters: Markdown, HTML, BZIP2/LZMA/Zstandard ZIP members, Chinese member paths; no archive files extracted to disk
```

The complete compiled Go transfer test suite also passed inside the actual candidate runtime, including real Recoll indexing, search, erasure and retry tests. A fresh apt update followed by simulated upgrade returned `0 upgraded, 0 newly installed, 0 to remove and 0 not upgraded`.

Two full Go race/browser runs passed in the candidate-derived test image with Python 3.15.2, Recoll 1.43.16, Selenium 4.52.0, Go 1.27.3 and Chromium/ChromeDriver 156.0.8078.73. Each enabled all eight browser suites and had 182 line-anchored PASS results, zero FAIL and zero SKIP. Separate browser-fix verification also passed twice with the earlier Python 3.13/Selenium 4.24.4 test environment. Independent Standards and Spec review approved the browser and runtime changes.
