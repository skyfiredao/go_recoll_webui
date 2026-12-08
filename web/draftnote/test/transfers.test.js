import assert from 'node:assert/strict';
import { test } from 'node:test';
import { JSDOM } from 'jsdom';
import { installTransfers } from '../src/transfers.js';

const tick = () => new Promise((resolve) => setTimeout(resolve, 0));
const response = (data, ok = true) => ({ ok, json: async () => data });

test('blurring an already prepared path does not disable the confirm click', async () => {
  const { window, calls, get, open, flushPreview } = fixture();
  await open();
  const input = get('[name=path]');
  input.value = 'docs/ready.md';
  input.dispatchEvent(new window.Event('input'));
  await flushPreview();
  const prepared = calls.length;
  input.dispatchEvent(new window.Event('change'));
  assert.equal(get('#transfer-confirm').disabled, false);
  assert.equal(calls.length, prepared);
});

test('typing batches preview requests and does not flash checking or partial-path errors', async () => {
  const { window, calls, get, open, flushPreview } = fixture();
  await open();
  const before = calls.length;
  const input = get('[name=path]');
  for (const value of ['新', '新目录/', '新目录/文章.md']) {
    input.value = value;
    input.dispatchEvent(new window.Event('input'));
    assert.equal(calls.length, before);
    assert.equal(get('#transfer-status').textContent, '');
    assert.equal(get('#transfer-confirm').disabled, true);
    assert.equal(input.disabled, false);
  }
  await flushPreview();
  assert.equal(calls.length, before + 1);
  assert.equal(calls.at(-1).body.get('path'), '新目录/文章.md');
  assert.equal(get('#transfer-confirm').disabled, false);
  input.value = 'cancelled.md';
  input.dispatchEvent(new window.Event('input'));
  get('#transfer-cancel').click();
  await flushPreview();
  assert.equal(calls.length, before + 1);
});

test('unconfirmed copy HTTP failure retries its prepared operation without creating a new note', async () => {
  const { window, calls, get, open } = fixture();
  await open('copy');
  const initialFetch = window.fetch;
  window.fetch = async (url, init) => {
    if (url !== '/transfer/execute') return initialFetch(url, init);
    calls.push({ url, body: init.body });
    return response({ error: 'verified fetch failed', result: { kind: 'copy', status: 'prepared', operation_id: 'op1', message: 'Copy is not confirmed' } }, false);
  };
  get('#transfer-confirm').click();
  await tick();
  assert.equal(get('#transfer-confirm').disabled, false);
  assert.equal(get('#transfer-confirm').textContent, '重试');
  const preparations = calls.filter((call) => call.url === '/transfer/prepare').length;
  get('#transfer-confirm').click();
  await tick();
  assert.deepEqual(calls.filter((call) => call.url === '/transfer/execute').map((call) => call.body.get('operation_id')), ['op1', 'op1']);
  assert.equal(calls.filter((call) => call.url === '/transfer/prepare').length, preparations);
});
function fixture() {
  const { window } = new JSDOM('<button disabled data-transfer-kind="publish" data-note-id="n">Publish</button><button disabled data-transfer-kind="copy" data-document-path="docs/a.html">Copy</button><button disabled data-transfer-kind="delete" data-document-path="docs/a.html">Delete</button>', { url: 'https://wiki.test/' });
  const calls = [];
  const timers = new Map();
  let nextTimer = 0;
  window.setTimeout = (callback) => { timers.set(++nextTimer, callback); return nextTimer; };
  window.clearTimeout = (id) => timers.delete(id);
  const flushPreview = async () => {
    const pending = [...timers.values()];
    timers.clear();
    for (const callback of pending) callback();
    await tick();
  };
  window.fetch = async (url, init) => {
    calls.push({ url, body: init?.body });
    return response(url.startsWith('/transfer/options') ? { path: 'docs/n.md', title: '<img src=x>', directories: ['docs'] } : { operation_id: 'op1', can_execute: true, warnings: [] });
  };
  installTransfers(window.document);
  const get = (selector) => window.document.querySelector(selector);
  const open = async (kind = 'publish') => { get(`[data-transfer-kind=${kind}]`).click(); await tick(); };
  return { window, calls, get, open, flushPreview };
}

test('formal deletion confirms an immutable file path and cancellation never executes', async () => {
  const { calls, get, open } = fixture();
  await open('delete');
  assert.equal(get('#document-transfer-dialog').open, true);
  assert.equal(get('#transfer-confirm').textContent, '删除文档');
  assert.equal(get('#transfer-confirm').classList.contains('danger'), true);
  assert.equal(get('[name=path]').value, 'docs/a.html');
  assert.equal(get('[name=path]').readOnly, true);
  assert.equal(get('[data-publish-option]').hidden, true);
  assert.match(get('[data-transfer-description]').textContent, /不影响 Draftnote/);
  get('#transfer-cancel').click();
  assert.equal(calls.some(({ url }) => url === '/transfer/execute'), false);
  await open('publish');
  assert.equal(get('#transfer-confirm').classList.contains('primary'), true);
  assert.equal(get('#transfer-confirm').classList.contains('danger'), false);
});

test('deleted files with pending index cleanup retry the same operation without touching Draftnote', async () => {
  const { window, calls, get, open } = fixture();
  await open('delete');
  const events = [];
  let destination;
  window.addEventListener('wiki:directories-changed', (event) => events.push(event.detail));
  window.wikiWorkspaceNavigation = { open: async (url) => { destination = url; } };
  let attempts = 0;
  window.fetch = async (url, init) => {
    calls.push({ url, body: init.body });
    attempts++;
    return attempts === 1 ? response({ error: '索引暂不可用', result: { kind: 'delete', status: 'delete_pending', path: 'docs/a.html' } }, false)
      : response({ kind: 'delete', status: 'complete', path: 'docs/a.html', note_deleted: false, url: '/' });
  };
  get('#transfer-confirm').click();
  await tick();
  assert.match(get('#transfer-status').textContent, /文档已删除/);
  assert.doesNotMatch(get('#transfer-status').textContent, /原笔记清理/);
  assert.equal(get('#transfer-confirm').textContent, '重试');
  get('#transfer-confirm').click();
  await tick();
  assert.deepEqual(calls.filter(({ url }) => url === '/transfer/execute').map(({ body }) => body.get('operation_id')), ['op1', 'op1']);
  assert.deepEqual(events, [{ files: true, draftnote: false }, { files: true, draftnote: false }]);
  assert.equal(destination, '/');
});

test('delegated activation opens fresh safe publish options and cancel never executes', async () => {
  const { window, calls, get, open } = fixture();
  installTransfers(window.document);
  await open();
  assert.equal(calls.length, 2);
  assert.equal(get('#document-transfer-dialog').open, true);
  assert.match(get('#transfer-dialog-title').textContent, /<img src=x>/);
  assert.equal(get('#document-transfer-dialog img'), null);
  assert.equal(get('[name=path]').value, 'docs/n.md');
  assert.equal(get('[name=overwrite]').checked, false);
  assert.equal(get('[name=delete_draftnote]').checked, false);
  assert.equal(get('#transfer-confirm').textContent, '发布');
  assert.equal(get('#transfer-cancel').textContent, '取消');
  assert.equal(calls[1].body.has('overwrite'), false);
  assert.equal(calls[1].body.has('delete_draftnote'), false);
  get('[name=overwrite]').checked = true;
  get('[name=overwrite]').dispatchEvent(new window.Event('change', { bubbles: true }));
  await tick();
  assert.equal(calls.at(-1).body.get('overwrite'), '1');
  get('[name=delete_draftnote]').checked = true;
  get('[name=delete_draftnote]').dispatchEvent(new window.Event('change', { bubbles: true }));
  await tick();
  assert.equal(calls.at(-1).body.get('delete_draftnote'), '1');
  get('#transfer-cancel').click();
  assert.equal(get('#document-transfer-dialog').open, false);
  assert.equal(window.document.activeElement, get('[data-transfer-kind=publish]'));
  assert.equal(calls.some(({ url }) => url === '/transfer/execute'), false);
  await open();
  assert.equal(get('[name=overwrite]').checked, false);
  const button = window.document.createElement('button');
  button.dataset.transferKind = 'publish'; button.disabled = true;
  window.document.body.append(button);
  installTransfers(window.document);
  assert.equal(button.disabled, false);
});

for (const state of ['written', 'cleanup_pending']) {
  test(`${state} retries do not prepare a new operation after pane activation`, async () => {
    const { window, calls, get, open } = fixture();
    await open();
    window.fetch = async (url, init) => {
      calls.push({ url, body: init.body });
      return response({ error: 'Retry needed', result: { status: state, path: 'docs/n.md', message: 'Partial work retained' } }, false);
    };
    get('#transfer-confirm').click(); await tick();
    installTransfers(window.document);
    get('[name=path]').dispatchEvent(new window.Event('change'));
    get('[name=overwrite]').dispatchEvent(new window.Event('change'));
    get('#transfer-confirm').click(); await tick();
    assert.match(get('#transfer-status').textContent, /文档已写入|文档已发布/);
    assert.equal(calls.filter(({ url }) => url === '/transfer/prepare').length, 1);
    assert.deepEqual(calls.filter(({ url }) => url === '/transfer/execute').map(({ body }) => body.get('operation_id')), ['op1', 'op1']);
  });
}

test('latest preparation wins and loading errors cannot enable confirmation', async () => {
  const { window, get, open, flushPreview } = fixture();
  await open();
  const pending = [];
  window.fetch = () => new Promise((resolve) => pending.push(resolve));
  const input = get('[name=path]');
  input.value = 'old.md'; input.dispatchEvent(new window.Event('input'));
  assert.equal(input.disabled, false, 'path typing must not be disabled by asynchronous preview requests');
  await flushPreview();
  input.value = 'new.md'; input.dispatchEvent(new window.Event('input'));
  assert.equal(get('#transfer-confirm').disabled, true);
  await flushPreview();
  pending[1](response({ operation_id: 'new', can_execute: true, warnings: ['<script>warning</script>'] }));
  await tick();
  pending[0](response({ operation_id: 'old', can_execute: false, warnings: ['stale'] }));
  await tick();
  assert.equal(get('#transfer-confirm').disabled, false);
  assert.equal(get('#transfer-status').textContent, '<script>warning</script>');
  assert.equal(get('#transfer-status script'), null);
  get('#transfer-cancel').click();
  window.fetch = async () => response({ error: 'Options unavailable' }, false);
  await open();
  assert.equal(get('#transfer-confirm').disabled, true);
  assert.equal(get('#transfer-status').textContent, 'Options unavailable');
  get('#document-transfer-dialog').dispatchEvent(new window.Event('cancel', { cancelable: true }));
  assert.equal(get('#document-transfer-dialog').open, false);
});

test('copy keeps source immutable and retries partial/network failures with the same operation', async () => {
  const { window, calls, get, open } = fixture();
  await open('copy');
  assert.equal(get('[name=path]').value, 'docs/a.html');
  assert.equal(get('[name=path]').readOnly, true);
  assert.equal(get('[data-publish-option]').hidden, true);
  assert.match(get('[data-transfer-description]').textContent, /原文保留/);
  let release;
  window.fetch = async (url, init) => {
    calls.push({ url, body: init.body });
    return new Promise((resolve) => { release = resolve; });
  };
  get('#transfer-confirm').click();
  get('#transfer-confirm').click();
  assert.equal(calls.filter(({ url }) => url === '/transfer/execute').length, 1);
  assert.equal(get('#transfer-cancel').disabled, true);
  get('#document-transfer-dialog').dispatchEvent(new window.Event('cancel', { cancelable: true }));
  assert.equal(get('#document-transfer-dialog').open, true);
  release(response({ error: '<img> index failed', result: { status: 'index_pending', path: 'docs/a.html', message: 'Written; index pending' } }, false));
  await tick();
  assert.match(get('#transfer-status').textContent, /索引更新待完成\ndocs\/a.html\nWritten; index pending/);
  assert.equal(get('#transfer-status img'), null);
  assert.equal(get('[name=path]').disabled, true);
  assert.equal(get('#transfer-confirm').disabled, false);
  window.fetch = async (url, init) => { calls.push({ url, body: init.body }); throw new Error('offline'); };
  get('#transfer-confirm').click(); await tick();
  assert.match(get('#transfer-status').textContent, /结果待确认/);
  assert.equal(get('#transfer-confirm').disabled, false);
  let navigated;
  let event;
  window.wikiWorkspaceNavigation = { open: async (url) => { navigated = url; } };
  window.addEventListener('wiki:directories-changed', (next) => { event = next.detail; });
  window.fetch = async (url, init) => { calls.push({ url, body: init.body }); return response({ status: 'complete', url: '/draftnote/edit?id=copy', message: 'Complete' }); };
  get('#transfer-confirm').click(); await tick();
  assert.equal(navigated, '/draftnote/edit?id=copy');
  assert.deepEqual(event, { files: false, draftnote: true });
  assert.deepEqual(calls.filter(({ url }) => url === '/transfer/execute').map(({ body }) => body.get('operation_id')), ['op1', 'op1', 'op1']);
  assert.equal(calls.filter(({ url }) => url === '/transfer/prepare').length, 1);
});

test('directory refresh flags reflect only completed or verified partial data changes', async () => {
  const cases = [
    { kind: 'copy', status: 'complete', expected: { files: false, draftnote: true } },
    { kind: 'publish', status: 'complete', expected: { files: true, draftnote: false } },
    { kind: 'publish', status: 'complete', deleted: true, expected: { files: true, draftnote: true } },
    { kind: 'publish', status: 'complete', deleted: 'true', expected: { files: true, draftnote: false } },
    ...['written', 'index_pending', 'cleanup_pending'].flatMap((status) => [
      { kind: 'publish', status, deleted: false, expected: { files: true, draftnote: false } },
      { kind: 'publish', status, deleted: true, expected: { files: true, draftnote: true } },
      { kind: 'publish', status, deleted: 'true', expected: { files: true, draftnote: false } },
    ]),
    { kind: 'publish', status: 'conflict', expected: null },
  ];
  for (const { kind, status, deleted, expected } of cases) {
    const { window, get, open } = fixture();
    await open(kind);
    const events = [];
    window.addEventListener('wiki:directories-changed', (event) => events.push(event.detail));
    window.wikiWorkspaceNavigation = { open: async () => {} };
    const result = { kind, status, note_deleted: deleted, url: '/done' };
    window.fetch = async () => status === 'complete' ? response(result) : response({ error: 'Incomplete', result }, false);
    get('#transfer-confirm').click();
    await tick();
    assert.deepEqual(events, expected ? [expected] : [], `${kind}/${status}/note_deleted=${deleted}`);
  }
});

test('completed work is never described as unknown when workspace navigation fails', async () => {
  const { window, get, open } = fixture();
  await open();
  window.fetch = async () => response({ status: 'complete', url: '/view?p=done.md', message: 'Published' });
  window.wikiWorkspaceNavigation = { open: async () => { throw new Error('pane unavailable'); } };
  get('#transfer-confirm').click();
  await tick();
  assert.equal(get('#document-transfer-dialog').open, true);
  assert.match(get('#transfer-status').textContent, /操作已完成，但页面打开失败：pane unavailable/);
  assert.equal(get('#transfer-confirm').disabled, true);
});

test('cancel invalidates delayed options and prepare failures remain non-executable', async () => {
  const { window, calls, get, open } = fixture();
  let release;
  window.fetch = () => new Promise((resolve) => { release = resolve; });
  await open();
  get('#transfer-cancel').click();
  release(response({ path: 'late.md', title: 'stale', directories: [] }));
  await tick();
  assert.equal(get('#document-transfer-dialog').open, false);
  assert.equal(calls.length, 0);
  window.fetch = async (url) => url.startsWith('/transfer/options')
    ? response({ path: 'current.md', title: 'Current', directories: [] })
    : response({ error: 'Destination conflict' }, false);
  await open();
  assert.equal(get('[name=path]').value, 'current.md');
  assert.equal(get('#transfer-status').textContent, 'Destination conflict');
  assert.equal(get('#transfer-confirm').disabled, true);
  window.dispatchEvent(new window.Event('wiki:before-replace'));
  assert.equal(get('#document-transfer-dialog').open, false);
});
