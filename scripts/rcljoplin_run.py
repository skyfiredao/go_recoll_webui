#!/usr/bin/env python3
# go_recoll_webui - Joplin indexer wrapper.
# Copyright (C) 2026 go_recoll_webui contributors. GPL-3.0-or-later.
#
# Runs recoll's own Joplin indexer (src/filters/rcljoplin.py from the recoll
# source tree) after working around a packaging bug in some recoll releases
# where recoll/rclconfig.py does a bare `import conftree` that fails unless the
# recoll package directory is importable as a top-level module.
#
# We fix it cleanly, without touching any system file, by aliasing the module:
#     sys.modules['conftree'] = recoll.conftree
#
# Usage:
#     RECOLL_CONFDIR=/path/to/jconf \
#       python3 rcljoplin_run.py /path/to/rcljoplin.py index -c /path/to/jconf
#
# The path to the real rcljoplin.py (shipped with recoll, typically under
# /usr/share/recoll/filters/rcljoplin.py or the recoll source tree
# src/filters/rcljoplin.py) is the first argument; the rest are passed through.

import sys

try:
    import recoll.conftree as _conftree
    sys.modules.setdefault("conftree", _conftree)
except Exception:
    # If the alias is unnecessary (correctly packaged recoll), just continue.
    pass

if len(sys.argv) < 2:
    sys.stderr.write("usage: rcljoplin_run.py /path/to/rcljoplin.py <index|fetch|makesig> [args...]\n")
    sys.exit(2)

script = sys.argv[1]
# Shift argv so rcljoplin.py sees itself as argv[0] and its own args after.
sys.argv = [script] + sys.argv[2:]

with open(script, "r", encoding="utf-8") as f:
    code = f.read()

exec(compile(code, script, "exec"), {"__name__": "__main__", "__file__": script})
