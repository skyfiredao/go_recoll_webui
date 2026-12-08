#!/usr/bin/env python3
import fcntl
import os
from pathlib import Path
import signal
import subprocess
import sys
import time


child = None
stopping = False


def stop(signum, frame):
    global stopping
    stopping = True
    if child is not None and child.poll() is None:
        child.terminate()


def main():
    global child
    if len(sys.argv) < 3 or sys.argv[1] != "-c":
        print("usage: recoll-index.py -c CONFDIR [recollindex arguments]", file=sys.stderr)
        return 2
    lock_path = Path(sys.argv[2]) / "webui-index.lock"
    fd = os.open(lock_path, os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    try:
        while not stopping:
            try:
                fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
                break
            except BlockingIOError:
                time.sleep(0.05)
        if stopping:
            return 0
        child = subprocess.Popen(["recollindex", *sys.argv[1:]])
        if stopping:
            child.terminate()
        result = child.wait()
        return result if result >= 0 else 128 - result
    finally:
        os.close(fd)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    sys.exit(main())
