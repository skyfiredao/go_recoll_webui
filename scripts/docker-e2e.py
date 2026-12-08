#!/usr/bin/env python3
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid


root = Path(__file__).resolve().parents[1]
image = os.environ.get("IMAGE", "go-recoll-webui:e2e")
name = "go-recoll-e2e-" + uuid.uuid4().hex[:12]
user = f"{os.getuid()}:{os.getgid()}"


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True).strip()


def eventually(check):
    deadline = time.monotonic() + 120
    while True:
        try:
            if check():
                return
        except (urllib.error.URLError, ConnectionError, TimeoutError):
            if time.monotonic() >= deadline:
                raise
        if time.monotonic() >= deadline:
            raise AssertionError("condition did not become true within 120 seconds")
        time.sleep(1)


subprocess.run(["docker", "build", "-t", image, str(root)], check=True)
temp_root = "/tmp/opencode" if Path("/tmp/opencode").is_dir() else None
with tempfile.TemporaryDirectory(prefix="go-recoll-docker-", dir=temp_root) as work:
    data = Path(work)
    docs = data / "documents"
    docs.mkdir()
    (data / "config").mkdir()
    (data / "config" / "private.md").write_text("configsecretunique", encoding="utf-8")
    (data / "draftnote").mkdir()
    (data / "draftnote" / "unpublished.md").write_text("draftnoteunpublishedunique", encoding="utf-8")
    (docs / "private-link.md").symlink_to("../config/private.md")
    note = docs / "example.md"
    note.write_text("# 桂枝汤\n\n## 用法\n\n桂枝汤 initialunique\n", encoding="utf-8")
    (docs / "page.html").write_text("<html><body><h2>HTML</h2>htmlunique</body></html>")
    try:
        docker("run", "-d", "--name", name, "--user", user, "-p", "127.0.0.1::8080",
               "-e", "INDEX_INTERVAL=2", "-v", f"{data}:/data", image)

        def base_url():
            port = docker("inspect", "--format",
                          '{{(index (index .NetworkSettings.Ports "8080/tcp") 0).HostPort}}', name)
            return "http://127.0.0.1:" + port

        base = base_url()

        def get(path):
            with urllib.request.urlopen(base + path, timeout=5) as response:
                return response.read().decode()

        def results(query):
            return json.loads(get("/json?" + urllib.parse.urlencode({"q": query})))["results"]

        eventually(lambda: len(results("initialunique")) == 1)
        assert len(results("桂枝汤")) == 1
        assert len(results("htmlunique")) == 1
        assert "example.md" in get("/browse")
        assert "用法" in get("/view?p=example.md")
        assert "<mark" in get("/preview?p=example.md&q=initialunique")
        assert "initialunique" in get("/download?p=example.md")
        print("PASS: initial index, Chinese/HTML search, browse, view, preview and download", flush=True)

        assert results("configsecretunique") == []
        assert results("draftnoteunpublishedunique") == []
        assert 'id="repo_url"' in get("/settings")
        for path in ("../config/private.md", "/data/config/private.md", "private-link.md"):
            for endpoint in ("view", "preview", "download"):
                try:
                    get("/" + endpoint + "?" + urllib.parse.urlencode({"p": path}))
                except urllib.error.HTTPError as error:
                    assert error.code in (400, 403, 404), error.code
                else:
                    raise AssertionError("configuration file was accessible")
        print("PASS: Draftnote settings enabled; private configuration and temporary notes excluded from search", flush=True)

        dictionary = get("/dictionary")
        assert 'id="lexicon-text"' in dictionary and "还没有词条" in dictionary
        assert not any('data-term-id=' in get(path) for path in ("/view?p=example.md", "/view?p=page.html"))
        request = urllib.request.Request(base + "/dictionary/save", data=urllib.parse.urlencode({"text": "htmlunique", "mode": "manual", "enabled": "1", "targets": "example.md"}).encode(), headers={"Content-Type": "application/x-www-form-urlencoded", "Origin": base})
        with urllib.request.urlopen(request, timeout=5) as response:
            term_id = urllib.parse.parse_qs(urllib.parse.urlparse(response.geturl()).query)["id"][0]
        assert 'class="wiki-link"' in get("/view?p=page.html")
        assert (data / "wiki.db").is_file()
        assert (data / "wiki.db").stat().st_mode & 0o777 == 0o600
        assert results("wiki.db") == []
        print("PASS: manually created dictionary word links documents; SQLite remains outside full-text search", flush=True)

        note.write_text("# Updated\n\nreplacementunique\n")
        eventually(lambda: len(results("replacementunique")) == 1 and results("initialunique") == [])
        added = docs / "added.md"
        added.write_text("# Added\n\naddedunique\n")
        eventually(lambda: len(results("addedunique")) == 1)
        added.unlink()
        eventually(lambda: results("addedunique") == [])
        print("PASS: periodic index reflects modified, added and deleted documents", flush=True)

        assert any((data / "recoll").rglob("iamglass")), "persistent Xapian index missing"
        config = (data / "recoll" / "recoll.conf").read_text()
        docker("stop", "--time", "15", name)
        assert docker("inspect", "--format", "{{.State.ExitCode}}", name) == "0"
        docker("rm", name)
        docker("run", "-d", "--name", name, "--user", user, "-p", "127.0.0.1::8080",
               "-e", "INDEX_INTERVAL=2", "-v", f"{data}:/data", image)
        base = base_url()
        eventually(lambda: len(results("replacementunique")) == 1)
        assert (data / "recoll" / "recoll.conf").read_text() == config
        assert (data / "config" / "private.md").read_text() == "configsecretunique"
        assert 'class="wiki-link"' in get("/view?p=page.html")
        assert len(json.loads(get("/links/targets?id=" + term_id))["targets"]) == 1
        print("PASS: graceful stop and container recreation preserve documents, config and index", flush=True)
    finally:
        subprocess.run(["docker", "logs", name], check=False)
        subprocess.run(["docker", "rm", "-f", name], check=False)
