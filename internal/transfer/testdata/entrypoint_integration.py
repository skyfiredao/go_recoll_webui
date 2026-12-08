import fcntl
import os
from pathlib import Path
import subprocess
import sys
import time
import urllib.error
import urllib.request


def wait_for(predicate, label):
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        if predicate():
            return
        time.sleep(0.1)
    raise AssertionError("timed out: " + label)


def search(token):
    result = subprocess.run(
        ["recollq", "-c", "/data/recoll", "-b", token],
        stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=5,
    )
    return result.stdout


def web_ready():
    try:
        with urllib.request.urlopen("http://127.0.0.1:8080/", timeout=1) as response:
            return response.status == 200
    except (urllib.error.URLError, TimeoutError):
        return False


def main():
    if os.environ.get("TRANSFER_ISOLATED_ENTRYPOINT") != "1":
        raise RuntimeError("run only in an isolated container with a temporary /data mount")
    documents = Path("/data/documents")
    conf = Path("/data/recoll")
    documents.mkdir(parents=True)
    conf.mkdir(parents=True)
    (documents / "initial.html").write_text("<p>initialtransferindextoken</p>")
    lock_fd = os.open(conf / "webui-index.lock", os.O_CREAT | os.O_RDWR, 0o600)
    fcntl.flock(lock_fd, fcntl.LOCK_EX)
    process = None
    log_path = Path("/data/entrypoint.log")
    try:
        with log_path.open("w") as log:
            process = subprocess.Popen(
                [sys.executable, "/src/scripts/docker-entrypoint.py"],
                stdout=log, stderr=subprocess.STDOUT,
            )
            wait_for(lambda: (conf / "recoll.conf").exists(), "entrypoint startup")
            time.sleep(0.3)
            assert process.poll() is None, "entrypoint failed before initial indexing"
            assert not (conf / "xapiandb").exists(), "initial index bypassed shared lock"
            fcntl.flock(lock_fd, fcntl.LOCK_UN)
            wait_for(web_ready, "web readiness after initial index")
            assert "initial.html" in search("initialtransferindextoken"), "initial content not indexed"
            print("PASS: initial indexing waits for shared lock and finishes before web readiness", flush=True)
            fcntl.flock(lock_fd, fcntl.LOCK_EX)
            (documents / "periodic.html").write_text("<p>periodictransferindextoken</p>")
            time.sleep(2.2)
            assert "periodic.html" not in search("periodictransferindextoken"), "periodic index bypassed shared lock"
            fcntl.flock(lock_fd, fcntl.LOCK_UN)
            wait_for(lambda: "periodic.html" in search("periodictransferindextoken"), "periodic index after unlock")
            print("PASS: periodic indexing waits for shared lock and indexes after unlock", flush=True)
    finally:
        fcntl.flock(lock_fd, fcntl.LOCK_UN)
        os.close(lock_fd)
        if process is not None:
            process.terminate()
            try:
                process.wait(timeout=12)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()
                raise AssertionError("entrypoint did not stop its children")
        if sys.exc_info()[0] is not None and log_path.exists():
            print(log_path.read_text(), file=sys.stderr)
    assert process.returncode == 0, "entrypoint exited with " + str(process.returncode)
    print("PASS: entrypoint stops cleanly", flush=True)


if __name__ == "__main__":
    main()
