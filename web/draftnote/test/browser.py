"""Run in an image with Python selenium, chromium and chromedriver after npm run build."""
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from urllib.parse import parse_qs

from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.common.keys import Keys
from selenium.webdriver.support.ui import WebDriverWait


ROOT = Path(__file__).resolve().parents[3]
ASSETS = ROOT / "internal/server/assets/draftnote"
state = {"mode": "failure", "requests": []}
HTML = b'''<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<link rel="stylesheet" href="/draftnote/assets/draftnote.css">
<script>window.savedNavigation=[];window.wikiWorkspaceNavigation={handles:()=>false,open:async(url)=>window.savedNavigation.push(url)};</script>
<main class="draftnote-page"><h1>Original</h1><a href="/elsewhere">Leave</a>
<form id="draftnote-edit" data-filetype="md">
<input name="id" value="test"><input name="base" value="base-1">
<label for="body">Body</label><textarea id="body" name="body"># Original</textarea>
<textarea id="tags" name="tags" hidden>first</textarea>
<div id="draftnote-editor"></div><button id="draftnote-preview-toggle" type="button">Preview</button>
<div id="draftnote-editor-preview"></div><div class="draftnote-edit-errors"></div>
<div id="draftnote-save-status"></div><button id="draftnote-save">Save</button></form>
<article class="wiki-body" data-draftnote-render data-filetype="md" data-safe-diagram><textarea class="draftnote-source" hidden>```mermaid
graph TD; A[Hello]-->B[World]
```
&lt;img src=x onerror=alert(1)&gt;
</textarea></article>
<article class="wiki-body" data-draftnote-render data-filetype="json"><textarea class="draftnote-source" hidden>{"key": "value"}</textarea></article>
<article class="wiki-body" data-draftnote-render data-filetype="md" data-blocked-diagrams><textarea class="draftnote-source" hidden>```mermaid
graph TD; A@{ img: "/forbidden-image.svg" }
```
```mermaid
graph TD; A-->B; classDef default fill:url(/forbidden-css.svg)
```
</textarea></article>
</main><script type="module" src="/draftnote/assets/draftnote.js" data-draftnote-module></script>'''


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_GET(self):
        if self.path.startswith('/draftnote/assets/'):
            path = ASSETS / self.path.removeprefix('/draftnote/assets/')
            if not path.is_file() or not path.resolve().is_relative_to(ASSETS.resolve()):
                self.send_error(404)
                return
            data = path.read_bytes()
            mime = 'text/javascript' if path.suffix == '.js' else 'text/css'
        else:
            data, mime = HTML, 'text/html; charset=utf-8'
        self.send_response(200)
        self.send_header('Content-Type', mime)
        self.end_headers()
        self.wfile.write(data)

    def do_POST(self):
        assert self.path == '/draftnote/save'
        fields = parse_qs(self.rfile.read(int(self.headers['Content-Length'])).decode(), keep_blank_values=True)
        state['requests'].append(fields)
        if state['mode'] == 'failure':
            code, result = 502, {'error': 'Remote push failed'}
        elif state['mode'] == 'conflict':
            code, result = 409, {'error': 'Conflict', 'remote': {
                'base': 'remote-base', 'note': {'body': '<img src=x onerror=alert(1)>Remote', 'tags': ['remote']}}}
        else:
            code, result = 200, {'base': 'pushed-base', 'note': {
                'body': fields['body'][0], 'tags': ['merged'], 'title': 'Saved title'}}
        self.send_response(code)
        self.send_header('Content-Type', 'application/json')
        self.end_headers()
        self.wfile.write(json.dumps(result).encode())


server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
thread = Thread(target=server.serve_forever)
thread.start()
options = webdriver.ChromeOptions()
for arg in ['--headless=new', '--no-sandbox', '--disable-dev-shm-usage', '--window-size=1200,900']:
    options.add_argument(arg)
options.set_capability('goog:loggingPrefs', {'browser': 'ALL', 'performance': 'ALL'})
driver = webdriver.Chrome(options=options)
wait = WebDriverWait(driver, 30)
try:
    driver.get(f'http://127.0.0.1:{server.server_port}/')
    wait.until(lambda d: d.find_elements(By.CSS_SELECTOR, '#draftnote-editor .cm-content'))
    frame = wait.until(lambda d: d.find_element(By.CSS_SELECTOR, '[data-safe-diagram] iframe'))
    driver.switch_to.frame(frame)
    wait.until(lambda d: d.find_elements(By.TAG_NAME, 'svg'))
    assert 'Hello' in driver.find_element(By.TAG_NAME, 'body').text
    driver.switch_to.default_content()
    assert not driver.find_elements(By.CSS_SELECTOR, '.wiki-body img, [data-safe-diagram] [role=alert]')
    wait.until(lambda d: len(d.find_elements(By.CSS_SELECTOR, '[data-blocked-diagrams] [role=alert]')) == 2)
    assert driver.find_elements(By.CSS_SELECTOR, '.wiki-body code .token.property')
    assert driver.execute_script('return document.querySelector("textarea[name=body]").hidden')
    editor = driver.find_element(By.CSS_SELECTOR, '.cm-content')
    editor.click()
    editor.send_keys(Keys.CONTROL, 'a')
    editor.send_keys('# Edited', Keys.ENTER, 'Pending body')
    wait.until(lambda d: '# Edited' in d.execute_script('return document.querySelector("textarea[name=body]").value'))
    editor.send_keys(Keys.CONTROL, 's')
    wait.until(lambda d: 'Remote push failed' in d.find_element(By.CSS_SELECTOR, '.draftnote-edit-errors').text)
    assert state['requests'][-1]['body'] == ['# Edited\nPending body']
    assert state['requests'][-1]['tags'] == ['first']
    assert driver.execute_script('return document.querySelector("[name=base]").value') == 'base-1'
    driver.find_element(By.LINK_TEXT, 'Leave').click()
    driver.switch_to.alert.dismiss()
    assert driver.current_url.endswith('/')
    state['mode'] = 'conflict'
    driver.find_element(By.ID, 'draftnote-save').click()
    wait.until(lambda d: d.find_elements(By.CSS_SELECTOR, '.draftnote-conflict'))
    assert not driver.find_elements(By.CSS_SELECTOR, '.draftnote-conflict img')
    assert '<img src=x onerror=alert(1)>Remote' in driver.find_element(By.CSS_SELECTOR, '.draftnote-conflict pre').text
    assert driver.execute_script('return document.querySelector("[name=base]").value') == 'base-1'
    driver.find_element(By.CSS_SELECTOR, '[data-action=merge-remote]').click()
    driver.switch_to.alert.accept()
    assert driver.execute_script('return document.querySelector("[name=base]").value') == 'remote-base'
    state['mode'] = 'success'
    driver.find_element(By.ID, 'draftnote-save').click()
    wait.until(lambda d: d.find_element(By.ID, 'draftnote-save-status').text == '已保存')
    assert driver.execute_script('return document.querySelector("[name=base]").value') == 'pushed-base'
    assert driver.find_element(By.TAG_NAME, 'h1').text == 'Saved title'
    assert driver.find_element(By.ID, 'tags').get_attribute('value') == 'merged'
    assert driver.execute_script('return window.savedNavigation') == ['/draftnote/note?id=test']
    assert not driver.execute_script('return localStorage.length || sessionStorage.length')
    driver.set_window_size(390, 844)
    assert driver.execute_script('return document.documentElement.scrollWidth <= innerWidth')
    network = [json.loads(entry['message'])['message'] for entry in driver.get_log('performance')]
    external = [item['params']['request']['url'] for item in network if item['method'] == 'Network.requestWillBeSent'
                and not item['params']['request']['url'].startswith(f'http://127.0.0.1:{server.server_port}/')
                and item['params']['request']['url'] != 'about:srcdoc']
    assert not external, external
    assert not [item for item in network if item['method'] == 'Network.requestWillBeSent'
                and '/forbidden-' in item['params']['request']['url']]
    errors = [entry for entry in driver.get_log('browser') if entry['level'] == 'SEVERE'
              and not (entry['source'] == 'network' and '/draftnote/save - Failed to load resource:' in entry['message']
                       and ('status of 502' in entry['message'] or 'status of 409' in entry['message']))]
    assert not errors, errors
    print('PASS: real CodeMirror edits sync, keyboard save, failure retention, navigation warning, conflict reconciliation, pushed base/title/tags, sanitized Mermaid/JSON, mobile width, no external requests or body storage')
finally:
    driver.quit()
    server.shutdown()
    thread.join()
