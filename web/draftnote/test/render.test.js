import assert from 'node:assert/strict';
import { test } from 'node:test';
import { JSDOM } from 'jsdom';
import { createRenderer } from '../src/render.js';

test('Markdown and highlighted JSON/shell render without executable HTML or unsafe URLs', async () => {
  const { window } = new JSDOM('<!doctype html><article></article>');
  const target = window.document.querySelector('article');
  const render = createRenderer(window);
  await render(target, '# Hello\n<script>alert(1)</script><img src=x onerror=alert(1)>\n[bad](javascript:alert(1))\n<iframe src="https://bad.test"></iframe><div style="background:url(https://bad.test)">safe</div>', 'md');
  assert.equal(target.querySelector('h1').textContent, 'Hello');
  assert.equal(target.querySelector('script, iframe, img, [style], [onerror]'), null);
  assert.equal(target.querySelector('a').hasAttribute('href'), false);
  await render(target, '{"key":"<script>"}', 'json');
  assert.ok(target.querySelector('code .token.property'));
  assert.equal(target.querySelector('code').textContent, '{"key":"<script>"}');
  assert.equal(target.querySelector('script'), null);
  for (const filetype of ['sh', 'shell']) {
    await render(target, 'echo "<img src=x>"', filetype);
    assert.ok(target.querySelector('code .token'));
    assert.equal(target.querySelector('code').textContent, 'echo "<img src=x>"');
    assert.equal(target.querySelector('img'), null);
  }
});

test('Markdown fences preserve highlighted, unknown, and unlabelled code as inert text', async () => {
  const { window } = new JSDOM('<article></article>');
  const target = window.document.querySelector('article');
  await createRenderer(window)(target, '```json metadata\n{"中文":"<script>"}\n```\n\n```shell\necho "<img src=x>"\n```\n\n```unknown\n<div>& value</div>\n```\n\n```\n<script>plain</script>\n```');
  const blocks = [...target.querySelectorAll('pre code')];
  assert.equal(blocks.length, 4);
  assert.equal(blocks[0].textContent.trimEnd(), '{"中文":"<script>"}');
  assert.ok(blocks[0].querySelector('.token.property'));
  assert.equal(blocks[1].textContent.trimEnd(), 'echo "<img src=x>"');
  assert.ok(blocks[1].querySelector('.token'));
  assert.equal(blocks[2].textContent, '<div>& value</div>\n');
  assert.equal(blocks[2].className, 'language-unknown');
  assert.equal(blocks[3].textContent, '<script>plain</script>\n');
  assert.equal(target.querySelector('script, img, div'), null);
});

test('reading enhancement preserves server heading IDs used by the existing table of contents', async () => {
  const { window } = new JSDOM(`<!doctype html>
    <article><textarea class="draftnote-source" hidden># 中文标题\n\n## Repeat\n\n## Repeat</textarea>
      <h1 id="中文标题">中文标题</h1><h2 id="repeat">Repeat</h2><h2 id="repeat-1">Repeat</h2>
    </article>
    <nav class="toc"><a href="#%E4%B8%AD%E6%96%87%E6%A0%87%E9%A2%98">中文标题</a><a href="#repeat">Repeat</a><a href="#repeat-1">Repeat</a></nav>`);
  const article = window.document.querySelector('article');
  const source = article.querySelector('textarea').value;
  await createRenderer(window)(article, source, 'md');
  for (const link of window.document.querySelectorAll('.toc a')) {
    const heading = window.document.getElementById(decodeURIComponent(link.hash.slice(1)));
    assert.ok(heading, `missing preserved anchor ${link.hash}`);
    assert.equal(heading.textContent, link.textContent);
  }
  assert.deepEqual([...article.querySelectorAll('h1, h2')].map((heading) => heading.id), ['中文标题', 'repeat', 'repeat-1']);
});

test('App Mermaid styles and HTML labels survive without simplified substitute colors', async () => {
  const { window } = new JSDOM('<article></article>');
  const target = window.document.querySelector('article');
  const render = createRenderer(window, { renderDiagram: async () => ({svg: '<svg id="native" viewBox="0 0 220 140" xmlns="http://www.w3.org/2000/svg"><style>#native .warm { fill:#ffeecc;stroke:#995500 }</style><g class="node warm"><rect width="120" height="50"/><foreignObject width="120" height="50"><div xmlns="http://www.w3.org/1999/xhtml"><span>开始<br/>节点</span></div></foreignObject></g></svg>'}) });
  await render(target, '```mermaid\nflowchart LR\nA[开始] --> B[结束]\nclassDef warm fill:#ffeecc,stroke:#995500;\nclass A warm\n```');
  const frame = target.querySelector('iframe');
  assert.ok(frame);
  assert.equal(frame.getAttribute('sandbox'), '');
  const diagram = new JSDOM(frame.srcdoc).window.document;
  assert.match(diagram.querySelector('svg style').textContent, /#ffeecc/);
  assert.equal(diagram.querySelector('foreignObject span').textContent, '开始节点');
  assert.match(diagram.querySelector('meta[http-equiv="Content-Security-Policy"]').content, /default-src 'none'/);
});

test('Mermaid sandbox blocks resources while scripts and unsafe SVG attributes are removed', async () => {
  const { window } = new JSDOM('<!doctype html><article></article>');
  const target = window.document.querySelector('article');
  let diagrams = 0;
  const render = createRenderer(window, { renderDiagram: async () => {
    diagrams++;
    return { svg: `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)">
      <style>@import url(https://evil.test/font)</style><script>alert(1)</script>
      <foreignObject><iframe src="https://evil.test"></iframe></foreignObject>
      <image href="https://evil.test/image"/><a href="javascript:alert(1)"><text>Safe diagram</text></a>
      <path style="fill:url(https://evil.test/image)" fill="url(https://evil.test/image)"/>
      <use href="https://evil.test/ref"/><use href="#local"/>
    </svg>` };
  } });
  await render(target, '```mermaid\ngraph TD; A-->B\n```', 'md');
  assert.equal(diagrams, 1);
  const frame = target.querySelector('iframe');
  assert.ok(frame);
  assert.equal(frame.getAttribute('sandbox'), '');
  const diagram = new JSDOM(frame.srcdoc).window.document;
  assert.equal(diagram.querySelector('svg text').textContent, 'Safe diagram');
  assert.equal(diagram.querySelector('svg script, svg style, svg image, svg iframe, svg [onload]'), null);
  assert.equal(diagram.querySelector('[fill]'), null);
  assert.equal(diagram.querySelector('[href^="https:"], [href^="javascript:"]'), null);
  for (const source of [
    'graph TD; A@{ img: "/remote.png" }',
    '%%{init: {"securityLevel":"loose"}}%%\ngraph TD; A-->B',
    '---\nconfig:\n  securityLevel: loose\n---\ngraph TD; A-->B',
    'graph TD; A["https://evil.test"]',
    'graph TD; A-->B; classDef default fill:url(/private)',
    'graph TD; A["<img src=\'/private\'>"]',
    'graph TD; A["<video poster=\'/private\'>"]',
    'graph TD; A["<b onclick=alert(1)>label</b>"]',
    'graph TD; A-->B; classDef default background-image:image-set("/private" 1x)',
    'graph TD; A@{ "\\u0069mg": "/private" }',
  ]) {
    await render(target, '```mermaid\n' + source + '\n```', 'md');
    assert.ok(target.querySelector('[role="alert"]'));
    assert.match(target.textContent, /Mermaid/);
  }
  assert.equal(diagrams, 1);
  const broken = createRenderer(window, { renderDiagram: async () => { throw new Error('Bad diagram'); } });
  await broken(target, '```mermaid\ninvalid\n```', 'md');
  assert.match(target.querySelector('[role="alert"]').textContent, /Bad diagram/);
  assert.match(target.querySelector('pre').textContent, /invalid/);
});
