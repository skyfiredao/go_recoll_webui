"""Isolated native-dialog/read-only browser flow; no user documents are written."""
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from urllib.parse import parse_qs

from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.common.keys import Keys
from selenium.webdriver.support.ui import WebDriverWait

ASSETS = Path(__file__).resolve().parents[3] / 'internal/server/assets/draftnote'
calls = []
HTML = b'''<!doctype html><meta charset="utf-8">
<link rel="stylesheet" href="/draftnote/assets/draftnote.css">
<button disabled data-transfer-kind="publish" data-note-id="n">Publish</button>
<button disabled data-transfer-kind="copy" data-document-path="docs/original.html">Copy</button>
<article class="wiki-body"><h1 id="kept">Original heading</h1><p style="color:red"><a href="#kept">Original link</a></p>
<pre><code class="language-json">{"x":true}</code></pre>
<pre><code class="language-shell">echo hello</code></pre>
<pre class="mermaid">graph TD; A[Hello]-->B[World]</pre></article>
<script>window.completed=[];window.wikiWorkspaceNavigation={open:async(url)=>window.completed.push(url)};
window.addEventListener('wiki:directories-changed',e=>window.directoryDetail=e.detail);</script>
<script type="module" src="/draftnote/assets/wiki.js" data-wiki-module></script>'''


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def send(self, code, data, mime='application/json'):
        self.send_response(code)
        self.send_header('Content-Type', mime)
        self.end_headers()
        self.wfile.write(data if isinstance(data, bytes) else json.dumps(data).encode())

    def do_GET(self):
        if self.path.startswith('/transfer/options?'):
            calls.append(('options', self.path))
            self.send(200, {'path': 'docs/published.md', 'title': '<img> safe title', 'directories': ['docs']})
        elif self.path.startswith(('/assets/', '/draftnote/assets/')):
            path = ASSETS / self.path.split('/assets/', 1)[1]
            if not path.is_file() or not path.resolve().is_relative_to(ASSETS.resolve()):
                self.send_error(404)
                return
            self.send(200, path.read_bytes(), 'text/css' if path.suffix == '.css' else 'text/javascript')
        else:
            self.send(200, HTML, 'text/html; charset=utf-8')

    def do_POST(self):
        fields = parse_qs(self.rfile.read(int(self.headers['Content-Length'])).decode(), keep_blank_values=True)
        calls.append((self.path, fields))
        if self.path == '/transfer/prepare':
            self.send(200, {'operation_id': 'fixed-op', 'can_execute': True, 'warnings': []})
        elif self.path == '/transfer/execute':
            executions = sum(path == '/transfer/execute' for path, _ in calls)
            if executions == 1:
                self.send(502, {'error': 'Index unavailable', 'result': {'status': 'index_pending', 'path': 'docs/published.md', 'message': 'Document written; indexing pending'}})
            else:
                self.send(200, {'status': 'complete', 'message': 'Published', 'url': '/view?p=docs/published.md'})
        else:
            self.send_error(404)


server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
thread = Thread(target=server.serve_forever)
thread.start()
options = webdriver.ChromeOptions()
for arg in ['--headless=new', '--no-sandbox', '--disable-dev-shm-usage']:
    options.add_argument(arg)
driver = webdriver.Chrome(options=options)
wait = WebDriverWait(driver, 30)
try:
    driver.get(f'http://127.0.0.1:{server.server_port}/')
    wait.until(lambda d: d.find_element(By.CSS_SELECTOR, '[data-transfer-kind=publish]').is_enabled())
    frame = wait.until(lambda d: d.find_element(By.CSS_SELECTOR, '.wiki-body iframe'))
    driver.switch_to.frame(frame)
    wait.until(lambda d: d.find_elements(By.TAG_NAME, 'svg'))
    assert 'Hello' in driver.find_element(By.TAG_NAME, 'body').text
    driver.switch_to.default_content()
    assert driver.find_element(By.CSS_SELECTOR, 'h1#kept').text == 'Original heading'
    assert driver.find_element(By.CSS_SELECTOR, '.wiki-body p').get_attribute('style') == 'color: red;'
    assert driver.find_elements(By.CSS_SELECTOR, '.wiki-body code .token')
    assert not driver.find_elements(By.CSS_SELECTOR, '.cm-editor,textarea,.wiki-body img')
    driver.find_element(By.CSS_SELECTOR, '[data-transfer-kind=publish]').click()
    wait.until(lambda d: d.find_element(By.ID, 'transfer-confirm').is_enabled())
    assert driver.execute_script('return document.querySelector("dialog").matches(":modal")')
    assert '<img>' in driver.find_element(By.ID, 'transfer-dialog-title').text
    assert not driver.find_elements(By.CSS_SELECTOR, 'dialog img')
    driver.find_element(By.NAME, 'overwrite').click()
    wait.until(lambda d: d.find_element(By.ID, 'transfer-confirm').is_enabled())
    driver.find_element(By.NAME, 'delete_draftnote').click()
    wait.until(lambda d: d.find_element(By.ID, 'transfer-confirm').is_enabled())
    assert calls[-1][1]['overwrite'] == ['1']
    assert calls[-1][1]['delete_draftnote'] == ['1']
    driver.find_element(By.ID, 'transfer-cancel').click()
    assert not any(path == '/transfer/execute' for path, _ in calls)
    assert driver.execute_script('return document.activeElement.dataset.transferKind') == 'publish'
    driver.find_element(By.CSS_SELECTOR, '[data-transfer-kind=publish]').click()
    wait.until(lambda d: d.find_element(By.ID, 'transfer-confirm').is_enabled())
    assert not driver.find_element(By.NAME, 'overwrite').is_selected()
    assert not driver.find_element(By.NAME, 'delete_draftnote').is_selected()
    driver.find_element(By.ID, 'transfer-confirm').click()
    wait.until(lambda d: '索引更新待完成' in d.find_element(By.ID, 'transfer-status').text)
    assert driver.execute_script('return window.directoryDetail') == {'files': True, 'draftnote': False}
    preparations = sum(path == '/transfer/prepare' for path, _ in calls)
    driver.find_element(By.ID, 'transfer-confirm').click()
    wait.until(lambda d: d.execute_script('return window.completed.length') == 1)
    assert sum(path == '/transfer/prepare' for path, _ in calls) == preparations
    assert [fields['operation_id'] for path, fields in calls if path == '/transfer/execute'] == [['fixed-op'], ['fixed-op']]
    assert driver.execute_script('return window.directoryDetail') == {'files': True, 'draftnote': False}
    assert driver.execute_script('return window.completed[0]') == '/view?p=docs/published.md'
    driver.find_element(By.CSS_SELECTOR, '[data-transfer-kind=copy]').click()
    wait.until(lambda d: d.find_element(By.ID, 'transfer-confirm').is_enabled())
    assert driver.find_element(By.NAME, 'path').get_attribute('value') == 'docs/original.html'
    assert driver.find_element(By.NAME, 'path').get_attribute('readonly')
    assert not driver.find_element(By.NAME, 'overwrite').is_displayed()
    driver.switch_to.active_element.send_keys(Keys.ESCAPE)
    wait.until(lambda d: not d.execute_script('return document.querySelector("dialog").open'))
    print('PASS native modal, escaped titles, fresh flags, cancel/focus/Escape, same-op partial retry, directory event/navigation, immutable copy source, real Mermaid/JSON/shell, no editor')
finally:
    driver.quit()
    server.shutdown()
    thread.join()
