"""Synthetic Mermaid layout verification using the production Wiki/Draftnote bundles."""
import json
import base64
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread

from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.support.ui import WebDriverWait

ASSETS = Path(__file__).resolve().parents[3] / 'internal/server/assets/draftnote'
GRAPH = '''flowchart TB
S[开始] --> A[步骤一]
S --> B[步骤二]
A --> C[汇合]
B --> C
C --> D[结束]
B --> D
classDef warm fill:#ffeecc,stroke:#995500,color:#222222;
class A warm
S --> M["$$x^2 + y^2 = z^2$$"]
'''


def page(entry):
    blocks = []
    for kind in ['default', 'elk', 'dagre', 'info']:
        source = 'info' if kind == 'info' else GRAPH
        if kind in ['elk', 'dagre']:
            source = f'---\nconfig:\n  layout: {kind}\n---\n' + source
        if entry == 'wiki':
            import html
            blocks.append(f'<article class="wiki-body" data-chart="{kind}"><pre><code class="language-mermaid">{html.escape(source)}</code></pre></article>')
        else:
            blocks.append(f'<article class="wiki-body" data-draftnote-render data-filetype="md" data-chart="{kind}"><textarea class="draftnote-source" hidden>```mermaid\n{source}\n```</textarea></article>')
    marker = 'data-wiki-module' if entry == 'wiki' else 'data-draftnote-module'
    return ('<!doctype html><meta charset="utf-8"><link rel="stylesheet" href="/draftnote/assets/draftnote.css">' + ''.join(blocks) + f'<script type="module" src="/draftnote/assets/{entry}.js" {marker}></script>').encode()


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_GET(self):
        if self.path.startswith('/draftnote/assets/'):
            file = ASSETS / self.path.removeprefix('/draftnote/assets/')
            if not file.is_file() or not file.resolve().is_relative_to(ASSETS.resolve()):
                self.send_error(404)
                return
            data = file.read_bytes()
            mime = 'text/css' if file.suffix == '.css' else 'text/javascript'
        else:
            data = page('wiki' if self.path == '/wiki' else 'draftnote')
            mime = 'text/html; charset=utf-8'
        self.send_response(200)
        self.send_header('Content-Type', mime)
        self.end_headers()
        self.wfile.write(data)


server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
thread = Thread(target=server.serve_forever)
thread.start()
options = webdriver.ChromeOptions()
for arg in ['--headless=new', '--no-sandbox', '--disable-dev-shm-usage', '--window-size=1440,1000']:
    options.add_argument(arg)
browser = webdriver.Chrome(options=options)
wait = WebDriverWait(browser, 30)
try:
    summaries = []
    for entry in ['draftnote', 'wiki']:
        browser.get(f'http://127.0.0.1:{server.server_port}/{entry}')
        diagrams = {}
        for kind in ['default', 'elk', 'dagre', 'info']:
            selector = f'[data-chart={kind}]'
            wait.until(lambda _: browser.find_elements(By.CSS_SELECTOR, selector + ' iframe, ' + selector + ' [role=alert]'))
            errors = browser.find_elements(By.CSS_SELECTOR, selector + ' [role=alert]')
            assert not errors, [error.text for error in errors]
            frame = browser.find_element(By.CSS_SELECTOR, selector + ' iframe')
            assert frame.get_attribute('sandbox') == ''
            browser.switch_to.frame(frame)
            wait.until(lambda _: browser.find_elements(By.TAG_NAME, 'svg'))
            if kind == 'info':
                assert '12.2.0' in browser.find_element(By.TAG_NAME, 'body').text
            else:
                diagrams[kind] = browser.execute_script('return {nodes:[...document.querySelectorAll("g.node")].map(n=>({label:n.textContent.trim(),transform:n.getAttribute("transform")})).sort((a,b)=>a.label.localeCompare(b.label)),paths:[...document.querySelectorAll("path.flowchart-link")].map(p=>p.getAttribute("d")),points:[...document.querySelectorAll("path.flowchart-link")].map(p=>p.getAttribute("data-points"))}')
                assert '开始' in browser.find_element(By.TAG_NAME, 'body').text
                assert browser.find_elements(By.CSS_SELECTOR, 'svg style')
                assert browser.find_elements(By.CSS_SELECTOR, '.katex'), 'Mermaid math label did not render with the KaTeX override'
                warm = browser.find_element(By.CSS_SELECTOR, '.node.warm rect')
                assert browser.execute_script('return getComputedStyle(arguments[0]).fill', warm) == 'rgb(255, 238, 204)'
            browser.switch_to.default_content()
        assert diagrams['default']['nodes'] and diagrams['default']['paths']
        assert diagrams['default'] == diagrams['elk'], 'default rendering must use actual ELK, not a Dagre fallback'
        assert diagrams['default'] != diagrams['dagre'], 'layout override must distinguish Dagre from ELK'
        assert all(diagrams['default']['points']), 'ELK routing points must remain available'
        segments, bends = 0, 0
        for encoded in diagrams['default']['points']:
            points = json.loads(base64.b64decode(encoded))
            for start, end in zip(points, points[1:]):
                assert abs(start['x'] - end['x']) < 0.01 or abs(start['y'] - end['y']) < 0.01, f'Non-orthogonal route: {start} -> {end}'
                segments += 1
            bends += max(0, len(points) - 2)
        assert bends > 0, 'synthetic diagram must exercise actual routing bends'
        summaries.append({'entry': entry, 'nodes': len(diagrams['default']['nodes']), 'edges': len(diagrams['default']['paths']), 'orthogonal_segments': segments, 'bends': bends, 'default_matches_elk': True, 'differs_from_dagre': True})
    print('PASS Mermaid 12.2.0, ELK routing, Chinese labels, native CSS, sandbox isolation:', json.dumps(summaries, ensure_ascii=False))
finally:
    browser.quit()
    server.shutdown()
    thread.join()
