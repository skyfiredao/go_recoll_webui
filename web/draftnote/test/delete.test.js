import assert from 'node:assert/strict';
import { test } from 'node:test';
import { JSDOM } from 'jsdom';
import { installNoteDeletion } from '../src/delete.js';

const tick = () => new Promise((resolve) => setTimeout(resolve, 0));

function fixture() {
  const { window } = new JSDOM('<main class="main"><button disabled data-note-delete="note1" data-note-base="v1:source:note1:blob">删除笔记</button><p hidden data-note-delete-status></p></main>', { url: 'https://wiki.test/draftnote/note?id=note1' });
  const calls = [];
  const events = [];
  const navigated = [];
  window.confirm = () => true;
  window.fetch = async (url, init) => { calls.push({ url, init }); return { ok: true, json: async () => ({ url: '/draftnote' }) }; };
  window.wikiWorkspaceNavigation = { open: async (url) => navigated.push(url) };
  window.addEventListener('wiki:directories-changed', (event) => events.push(event.detail));
  installNoteDeletion(window.document);
  return { window, calls, events, navigated, button: window.document.querySelector('button'), status: window.document.querySelector('[data-note-delete-status]') };
}

test('delete requires confirmation and only refreshes Draftnote after confirmed push', async () => {
  const f = fixture();
  installNoteDeletion(f.window.document);
  f.window.confirm = () => false;
  f.button.click();
  await tick();
  assert.equal(f.calls.length, 0);
  assert.equal(f.button.disabled, false);
  f.window.confirm = (message) => { assert.match(message, /删除.*Git/); return true; };
  f.button.click();
  f.button.click();
  await tick();
  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0].url, '/draftnote/delete');
  assert.equal(f.calls[0].init.method, 'POST');
  assert.equal(f.calls[0].init.body.get('id'), 'note1');
  assert.equal(f.calls[0].init.body.get('base'), 'v1:source:note1:blob');
  assert.deepEqual(f.events, [{ files: false, draftnote: true }]);
  assert.deepEqual(f.navigated, ['/draftnote']);
});

test('delete failures retain the version and offer a safe retry without false refresh', async () => {
  const f = fixture();
  f.window.fetch = async () => ({ ok: false, json: async () => ({ error: '<img> 请刷新' }) });
  f.button.click();
  await tick();
  assert.equal(f.status.hidden, false);
  assert.equal(f.status.textContent, '<img> 请刷新');
  assert.equal(f.status.querySelector('img'), null);
  assert.equal(f.button.disabled, false);
  assert.equal(f.button.textContent, '删除笔记');
  assert.deepEqual(f.events, []);
  f.window.fetch = async (_, init) => { f.calls.push(init.body.get('base')); throw new Error('offline'); };
  f.button.click();
  await tick();
  assert.deepEqual(f.calls, ['v1:source:note1:blob']);
  assert.match(f.status.textContent, /结果待确认.*重试/);
  assert.equal(f.button.disabled, false);
});

test('late deletion completion does not replace a different article', async () => {
  const f = fixture();
  let release;
  f.window.fetch = () => new Promise((resolve) => { release = resolve; });
  f.button.click();
  installNoteDeletion(f.window.document);
  assert.equal(f.button.disabled, true);
  f.button.closest('.main').remove();
  f.window.document.body.innerHTML = '<main class="main"><button disabled data-note-delete="note2" data-note-base="v1:source:note2:blob">删除笔记</button><p hidden data-note-delete-status></p></main>';
  const replacement = f.window.document.querySelector('button');
  installNoteDeletion(f.window.document);
  assert.equal(replacement.disabled, true);
  release({ ok: true, json: async () => ({ url: '/draftnote' }) });
  await tick();
  assert.deepEqual(f.events, [{ files: false, draftnote: true }]);
  assert.deepEqual(f.navigated, []);
  assert.equal(replacement.disabled, false);
});
