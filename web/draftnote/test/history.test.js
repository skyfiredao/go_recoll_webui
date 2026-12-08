import assert from 'node:assert/strict';
import { test } from 'node:test';
import { JSDOM } from 'jsdom';
import { renderBodyDiff, enhanceHistory } from '../src/history.js';

test('App history diff uses signed added/deleted rows, three context lines and separated hunks', () => {
  const { window } = new JSDOM('<div id="rev-diff"></div>');
  const target = window.document.getElementById('rev-diff');
  renderBodyDiff(target, '旧行\n共同\n<img onerror=x>', '新行\n共同\n<script>x</script>');
  assert.deepEqual([...target.querySelectorAll('.diff-del')].map((row) => row.textContent), ['- 旧行', '- <img onerror=x>']);
  assert.deepEqual([...target.querySelectorAll('.diff-add')].map((row) => row.textContent), ['+ 新行', '+ <script>x</script>']);
  assert.equal(target.querySelector('img,script'), null);
  const middle = Array.from({ length: 20 }, (_, i) => `共同 ${i}`).join('\n');
  renderBodyDiff(target, `旧头\n${middle}\n旧尾`, `新头\n${middle}\n新尾`);
  assert.equal(target.querySelectorAll('.diff-hunk').length, 1);
  assert.equal(target.textContent.includes('共同 10'), false);
  renderBodyDiff(target, 'same', 'same');
  assert.equal(target.querySelector('.rev-empty').textContent, 'No changes in this version.');
  renderBodyDiff(target, '', '第一版');
  assert.equal(target.querySelector('.diff-add').textContent, '+ 第一版');
});

test('history version selection renders only the latest chosen response', async () => {
  const { window } = new JSDOM('<section data-draftnote-history data-id="note"><div id="rev-list"><button class="rev-item" data-sha="a">a</button><button class="rev-item" data-sha="b">b</button></div><div id="rev-diff"></div></section>');
  let release;
  const history = enhanceHistory(window.document, { request: async (url) => {
    if (url.endsWith('rev=a')) return new Promise((resolve) => { release = resolve; });
    return { ok: true, json: async () => ({ previous: 'old', current: 'selected b' }) };
  } });
  const buttons = window.document.querySelectorAll('.rev-item');
  const first = history.selectRevision('a', buttons[0]);
  await history.selectRevision('b', buttons[1]);
  release({ ok: true, json: async () => ({ previous: '', current: 'stale a' }) });
  await first;
  assert.equal(buttons[1].classList.contains('selected'), true);
  assert.equal(window.document.querySelector('.diff-add').textContent, '+ selected b');
  history.destroy();
});

test('large histories use bounded server hunks instead of allocating the App LCS matrix', () => {
  const { window } = new JSDOM('<div></div>');
  const target = window.document.querySelector('div');
  const before = Array(1500).fill('old').join('\n');
  const after = Array(1500).fill('new').join('\n');
  renderBodyDiff(target, before, after, [{ Class: 'diff-del', Text: '- old' }, { Class: 'diff-add', Text: '+ new' }]);
  assert.equal(target.querySelectorAll('.diff-line').length, 2);
  renderBodyDiff(target, before, before);
  assert.equal(target.querySelector('.rev-empty').textContent, 'No changes in this version.');
});
