#!/usr/bin/env python3
import os
from pathlib import Path
import signal
import subprocess
import sys
import time


children = []
stopping = False


def stop(signum, frame):
    global stopping
    stopping = True
    for child in children:
        if child.poll() is None:
            child.terminate()


def start(args):
    child = subprocess.Popen(args)
    children.append(child)
    if stopping:
        child.terminate()
    return child


def main():
    interval = os.environ.get("INDEX_INTERVAL", "60")
    if not interval.isdecimal() or int(interval) < 1:
        print("INDEX_INTERVAL must be a positive number of seconds", file=sys.stderr, flush=True)
        return 1
    for directory in ("documents", "recoll", "config"):
        Path("/data", directory).mkdir(parents=True, exist_ok=True)
    Path("/data/recoll/recoll.conf").write_text(
        "topdirs = /data/documents\n"
        "dbdir = /data/recoll/xapiandb\n"
        "defaultcharset = UTF-8\n"
        "skippedNames+ = .git\n"
        "followLinks = 0\n"
        "noaspell = 1\n"
    )
    index_command = [sys.executable, str(Path(__file__).with_name("recoll-index.py")),
                     "-c", "/data/recoll"]
    print("Building initial document index", flush=True)
    initial = start(index_command)
    result = initial.wait()
    children.remove(initial)
    if stopping:
        return 0
    if result != 0:
        print("Initial indexing failed; refusing to start search", file=sys.stderr, flush=True)
        return 1

    web = start(["go_recoll_webui", "-addr", "0.0.0.0:8080",
                 "-data-dir", "/data",
                 "-catalog-interval", interval + "s",
                 "-topdir", "/data/documents", "-confdir", "/data/recoll"])
    index = None
    next_index = time.monotonic() + int(interval)
    while not stopping:
        if web.poll() is not None:
            print("Web server exited", file=sys.stderr, flush=True)
            return web.returncode or 1
        if index is not None and index.poll() is not None:
            if index.returncode != 0:
                print("Index update failed; retrying at next interval", file=sys.stderr, flush=True)
            children.remove(index)
            index = None
            next_index = time.monotonic() + int(interval)
        if index is None and time.monotonic() >= next_index:
            index = start(index_command)
        time.sleep(0.25)
    return 0


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    try:
        exit_code = main()
    finally:
        stop(None, None)
        for child in children:
            try:
                child.wait(timeout=10)
            except subprocess.TimeoutExpired:
                child.kill()
                child.wait()
    sys.exit(exit_code)
