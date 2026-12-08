import assert from 'node:assert/strict';
import { test } from 'node:test';
import { JSDOM } from 'jsdom';
import { enhanceReadingTags } from '../src/reading-tags.js';

const tick = () => new Promise((resolve) => setTimeout(resolve, 0));
function fixture(request) {
  const { window } = new JSDOM(`<main class="main"><form id="draftnote-tags"><input name="id" value="n"><input name="base" value="base-1"><fieldset disabled><textarea name="tags" hidden>已有</textarea><div id="tag-chips" class="tag-chips"><input id="tag-input"></div></fieldset></form><button data-note-delete="n" data-note-base="base-1">删除笔记</button><p id="draftnote-tags-status" hidden><span data-tags-error></span><button type="submit" form="draftnote-tags">重试</button></p></main>`, { url: 'https://wiki.test/draftnote/note?id=n' });
  const form = window.document.querySelector('form');
  const calls = [];
  const events = [];
  window.addEventListener('wiki:draftnote-saved', (event) => events.push(event.detail));
  const controller = enhanceReadingTags(form, { request: request || (async (url, init) => {
    calls.push({ url, init });
    return { ok: true, json: async () => ({ base: `base-${calls.length + 1}`, note: { id: 'n', title: 'Title', tags: init.body.get('tags').split('\n').filter(Boolean) } }) };
  }) });
  const input = form.querySelector('#tag-input');
  const add = (value) => { input.value = value; input.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })); };
  return { window, form, calls, events, controller, input, add, status: window.document.getElementById('draftnote-tags-status') };
}

test('reading tags save directly without a body field and update the delete version', async () => {
  const f = fixture();
  assert.equal(f.form.querySelector('fieldset').disabled, false);
  assert.equal(f.calls.length, 0);
  f.input.value = 'typing';
  f.input.dispatchEvent(new f.window.Event('input'));
  assert.equal(f.calls.length, 0);
  f.add('新增');
  await tick();
  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0].url, '/draftnote/tags');
  assert.equal(f.calls[0].init.body.get('tags'), '已有\n新增');
  assert.equal(f.calls[0].init.body.has('body'), false);
  assert.equal(f.form.elements.base.value, 'base-2');
  assert.equal(f.window.document.querySelector('[data-note-delete]').dataset.noteBase, 'base-2');
  assert.deepEqual(f.events, [{ id: 'n', title: 'Title', tags: ['已有', '新增'] }]);
  assert.equal(f.status.hidden, true);
  f.add('新增');
  await tick();
  assert.equal(f.calls.length, 1, 'duplicate tags must not push another save');
  f.form.querySelector('.tag-x').click();
  await tick();
  assert.equal(f.calls[1].init.body.get('base'), 'base-2');
  assert.equal(f.calls[1].init.body.get('tags'), '新增');
  f.controller.destroy();
});

test('in-flight tag saves retain newer tags and uncommitted typing', async () => {
  const pending = [];
  const f = fixture((url, init) => new Promise((resolve) => pending.push({ init, resolve })));
  f.add('First');
  f.add('Second');
  assert.equal(pending.length, 1);
  f.input.value = 'still typing';
  pending[0].resolve({ ok: true, json: async () => ({ base: 'base-2', note: { id: 'n', title: 'Title', tags: ['已有', 'First'] } }) });
  await tick();
  assert.equal(pending.length, 2);
  assert.equal(pending[1].init.body.get('base'), 'base-2');
  assert.equal(pending[1].init.body.get('tags'), '已有\nFirst\nSecond');
  pending[1].resolve({ ok: true, json: async () => ({ base: 'base-3', note: { id: 'n', title: 'Title', tags: ['已有', 'First', 'Second'] } }) });
  await tick();
  assert.equal(f.input.value, 'still typing');
  assert.equal(f.form.elements.base.value, 'base-3');
  f.controller.destroy();
});

test('failed tag save retains local tags, shows inert error and retries the same base', async () => {
  const calls = [];
  const f = fixture(async (_, init) => {
    calls.push(init.body);
    return { ok: false, json: async () => ({ error: '<img> 标签版本冲突' }) };
  });
  f.add('Pending');
  await tick();
  assert.equal(f.status.hidden, false);
  assert.equal(f.status.querySelector('[data-tags-error]').textContent, '<img> 标签版本冲突');
  assert.equal(f.status.querySelector('img'), null);
  assert.equal(f.form.elements.tags.value, '已有\nPending');
  assert.equal(f.form.elements.base.value, 'base-1');
  f.status.querySelector('button').click();
  await tick();
  assert.deepEqual(calls.map((body) => body.get('base')), ['base-1', 'base-1']);
  assert.equal(f.events.length, 0);
  f.controller.destroy();
});

test('navigation warns about pending tags and teardown prevents late response mutations', async () => {
  let release;
  const f = fixture(() => new Promise((resolve) => { release = resolve; }));
  f.window.confirm = () => false;
  f.add('Pending');
  const event = new f.window.CustomEvent('wiki:before-navigate', { cancelable: true, detail: {} });
  f.window.dispatchEvent(event);
  assert.equal(event.defaultPrevented, true);
  f.controller.destroy();
  release({ ok: true, json: async () => ({ base: 'base-2', note: { id: 'n', title: 'Old note', tags: ['已有', 'Pending'] } }) });
  await tick();
  assert.equal(f.form.elements.base.value, 'base-1');
  assert.equal(f.form.querySelector('fieldset').disabled, true);
  const next = new f.window.CustomEvent('wiki:before-navigate', { cancelable: true, detail: {} });
  f.window.dispatchEvent(next);
  assert.equal(next.defaultPrevented, false);
});

test('network and malformed tag responses retain input without an automatic retry loop', async () => {
  for (const request of [
    async () => { throw new Error('offline'); },
    async () => ({ json: async () => { throw new Error('invalid JSON'); } }),
    async () => ({ ok: true, json: async () => ({ base: 'base-2', note: { id: 'other', title: 'Wrong note', tags: [] } }) }),
  ]) {
    let attempts = 0;
    const f = fixture((...args) => { attempts++; return request(...args); });
    f.add('Keep');
    await tick();
    assert.equal(attempts, 1);
    assert.equal(f.status.hidden, false);
    assert.match(f.status.textContent, /结果待确认.*重试/);
    assert.equal(f.form.elements.tags.value, '已有\nKeep');
    assert.equal(f.form.elements.base.value, 'base-1');
    assert.equal(f.events.length, 0);
    f.controller.destroy();
  }
});
