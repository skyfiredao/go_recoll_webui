import assert from 'node:assert/strict';
import { test } from 'node:test';
import { JSDOM } from 'jsdom';
import { enhanceEditor } from '../src/editor.js';

function fixture(request, options = {}) {
  const dom = new JSDOM(`<!doctype html><h1>Old title</h1>
    <form id="draftnote-edit" data-filetype="md">
      <input name="id" value="note-1"><input name="base" value="base-1">
      <textarea name="tags">one\ntwo</textarea>
      <div id="draftnote-editor-input"><textarea name="body">Original</textarea><div id="draftnote-editor"></div></div>
      <div id="draftnote-editor-preview" hidden></div>
      <button id="draftnote-preview-toggle" type="button">Preview</button>
      <div id="draftnote-save-status"></div><div class="draftnote-edit-errors"></div>
      <button id="draftnote-save">Save</button>
    </form>`, { url: 'https://notes.test/draftnote/edit?id=note-1' });
  const form = dom.window.document.querySelector('form');
  const navigated = [];
  dom.window.wikiWorkspaceNavigation = {
    handles: () => false,
    open: async (url) => {
      const event = new dom.window.CustomEvent('wiki:before-navigate', { cancelable: true, detail: {} });
      if (!dom.window.dispatchEvent(event)) throw new Error('Saved navigation was blocked');
      navigated.push(url);
    },
  };
  const controller = enhanceEditor(form, { request, renderPreview: async () => {}, ...options });
  const change = (name, value) => {
    const field = form.elements.namedItem(name);
    field.value = value;
    field.dispatchEvent(new dom.window.Event('input', { bubbles: true }));
  };
  return { dom, form, controller, change, navigated };
}

test('save is enabled only with safe handlers and disabled again when they are removed', () => {
  const dom = new JSDOM(`<form id="draftnote-edit"><input name="id" value="n"><input name="base" value="b"><fieldset id="draftnote-edit-fields" disabled><textarea name="body">body</textarea><textarea name="tags"></textarea><div id="draftnote-editor"></div><button id="draftnote-save" disabled>Save</button><button id="draftnote-preview-toggle" type="button">Preview</button></fieldset><div id="draftnote-save-status"></div><div class="draftnote-edit-errors"></div><div id="draftnote-editor-preview" hidden></div></form>`, { url: 'https://notes.test/draftnote/edit?id=n' });
  const form = dom.window.document.querySelector('form');
  const fields = dom.window.document.getElementById('draftnote-edit-fields');
  const button = dom.window.document.getElementById('draftnote-save');
  const controller = enhanceEditor(form);
  assert.equal(fields.disabled, false);
  assert.equal(button.disabled, false);
  assert.equal(dom.window.document.getElementById('draftnote-save-status').textContent, '');
  controller.destroy();
  assert.equal(fields.disabled, true);
  assert.equal(button.disabled, true);
});

test('save without changes sends a request and exits to the current note', async () => {
  const calls = [];
  const { dom, controller, navigated } = fixture(async (_, options) => {
    calls.push(options.body);
    return { ok: true, status: 200, json: async () => ({ base: `base-${calls.length + 1}`, note: { body: 'Original', title: 'Original', tags: ['one', 'two'] } }) };
  });
  const button = dom.window.document.getElementById('draftnote-save');
  assert.equal(button.disabled, false);
  button.click();
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(calls.length, 1);
  assert.equal(calls[0].get('body'), 'Original');
  assert.equal(button.disabled, false);
  assert.equal(controller.dirty, false);
  assert.deepEqual(navigated, ['/draftnote/note?id=note-1']);
  button.click();
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(calls.length, 2);
  assert.equal(calls[1].get('base'), 'base-2');
  assert.equal(button.disabled, false);
  assert.deepEqual(navigated, ['/draftnote/note?id=note-1', '/draftnote/note?id=note-1']);
  controller.destroy();
});

test('navigation failure after confirmed save is not reported as an unsaved note', async () => {
  const { dom, form, controller, change } = fixture(async () => ({ ok: true, status: 200, json: async () => ({ base: 'base-2', note: { body: 'Saved', title: 'Saved', tags: [] } }) }));
  dom.window.wikiWorkspaceNavigation.open = async () => { throw new Error('navigation failed'); };
  change('body', 'Saved');
  await controller.save();
  assert.equal(controller.dirty, false);
  assert.equal(form.elements.base.value, 'base-2');
  assert.equal(dom.window.document.getElementById('draftnote-save-status').textContent, '已保存');
  assert.match(form.querySelector('.draftnote-edit-errors').textContent, /已保存.*页面打开失败/);
  controller.destroy();
});

test('preview replaces the editing area and returns without losing body or dirty state', async () => {
  const { dom, form, controller, change } = fixture(undefined, {
    renderPreview: async (target, source) => { target.textContent = source; },
  });
  change('body', 'Pending preview');
  const input = dom.window.document.getElementById('draftnote-editor-input');
  const preview = dom.window.document.getElementById('draftnote-editor-preview');
  const toggle = dom.window.document.getElementById('draftnote-preview-toggle');
  toggle.click();
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(input.hidden, true);
  assert.equal(preview.hidden, false);
  assert.equal(preview.textContent, 'Pending preview');
  assert.equal(toggle.textContent, '编辑');
  toggle.click();
  assert.equal(input.hidden, false);
  assert.equal(preview.hidden, true);
  assert.equal(toggle.textContent, '预览');
  assert.equal(form.elements.body.value, 'Pending preview');
  assert.equal(controller.dirty, true);
  controller.destroy();
});

test('partial navigation retains the dirty guard and removes it on teardown', () => {
  let accept = false;
  let prompts = 0;
  const { dom, controller, change } = fixture(undefined, { confirmDiscard: () => { prompts++; return accept; } });
  change('body', 'Pending');
  const detail = {};
  const before = () => {
    const event = new dom.window.CustomEvent('wiki:before-navigate', { cancelable: true, detail });
    dom.window.dispatchEvent(event);
    return event.defaultPrevented;
  };
  assert.equal(before(), true);
  accept = true;
  assert.equal(before(), false);
  assert.equal(before(), false);
  assert.equal(prompts, 2);
  change('body', 'Newer pending text');
  accept = false;
  assert.equal(before(), true);
  controller.destroy();
  assert.equal(before(), false);
});

test('a late successful save cannot rename the next article after editor teardown', async () => {
  let resolve;
  const { dom, controller, change } = fixture(() => new Promise((done) => { resolve = done; }));
  change('body', 'Submitted');
  const pending = controller.save();
  controller.destroy();
  dom.window.document.querySelector('h1').textContent = 'Next article';
  resolve({ ok: true, status: 200, json: async () => ({ base: 'new-base', note: { body: 'Submitted', title: 'Old note', tags: [] } }) });
  await pending;
  assert.equal(dom.window.document.querySelector('h1').textContent, 'Next article');
  assert.equal(dom.window.document.getElementById('draftnote-save').disabled, true);
});

test('save sends URL-encoded id/base/body and newline tags; failure keeps dirty content', async () => {
  let captured;
  const { dom, form, controller, change } = fixture(async (url, options) => {
    captured = { url, options };
    return { ok: false, status: 502, json: async () => ({ error: 'Push rejected' }) };
  });
  change('body', 'Pending & <text>');
  await controller.save();
  assert.equal(captured.url, '/draftnote/save');
  assert.equal(captured.options.method, 'POST');
  assert.equal(captured.options.credentials, 'same-origin');
  assert.equal(captured.options.body.toString(), 'id=note-1&base=base-1&body=Pending+%26+%3Ctext%3E&tags=one%0Atwo');
  assert.equal(form.elements.body.value, 'Pending & <text>');
  assert.equal(form.elements.base.value, 'base-1');
  assert.equal(controller.dirty, true);
  assert.equal(form.querySelector('.draftnote-edit-errors').textContent, 'Push rejected');
  assert.equal(form.querySelector('.draftnote-edit-errors').getAttribute('role'), 'alert');
  assert.equal(form.querySelector('#draftnote-save-status').getAttribute('role'), 'status');
  const leaving = new dom.window.Event('beforeunload', { cancelable: true });
  dom.window.dispatchEvent(leaving);
  assert.equal(leaving.defaultPrevented, true);
  controller.destroy();
});

test('conflict displays inert remote text and changes base only on explicit confirmed reconciliation', async () => {
  let accept = false;
  let calls = 0;
  const { dom, form, controller, change } = fixture(async () => {
    calls++;
    return { ok: false, status: 409, json: async () => ({ error: 'Conflict', remote: {
      base: 'remote-base', note: { body: '<img src=x onerror=alert(1)>Remote', tags: ['remote'] },
    } }) };
  }, { confirmDiscard: () => accept });
  change('body', 'Local edits');
  await controller.save();
  const panel = form.querySelector('.draftnote-conflict');
  assert.ok(panel);
  assert.equal(panel.querySelector('pre').textContent, '<img src=x onerror=alert(1)>Remote');
  assert.equal(panel.querySelector('img'), null);
  assert.equal(form.elements.base.value, 'base-1');
  assert.equal(form.elements.body.value, 'Local edits');
  await controller.save();
  assert.equal(calls, 1);
  panel.querySelector('[data-action="use-remote"]').click();
  assert.equal(form.elements.body.value, 'Local edits');
  assert.equal(form.elements.base.value, 'base-1');
  accept = true;
  change('body', 'Local edits plus remote reconciliation');
  panel.querySelector('[data-action="merge-remote"]').click();
  assert.equal(form.elements.body.value, 'Local edits plus remote reconciliation');
  assert.equal(form.elements.base.value, 'remote-base');
  assert.equal(form.elements.tags.value, 'remote', 'body-only conflict reconciliation must keep the remote tags');
  assert.equal(controller.dirty, true);
  assert.equal(form.querySelector('#draftnote-save').disabled, false);
  controller.destroy();
  dom.window.close();
});

test('a successful in-flight save advances base without losing newer body or tags and blocks duplicate saves', async () => {
  let finish;
  let calls = 0;
  const { form, controller, change, navigated } = fixture(() => {
    calls++;
    return new Promise((resolve) => { finish = resolve; });
  });
  change('body', 'Sent revision');
  const saving = controller.save();
  await controller.save();
  assert.equal(calls, 1);
  assert.equal(form.querySelector('#draftnote-save').disabled, true);
  change('body', 'Newer text');
  change('tags', 'newer\ntags');
  finish({ ok: true, status: 200, json: async () => ({ base: 'base-2', note: {
    body: 'Sent revision', title: 'Sent revision', tags: ['old'],
  } }) });
  await saving;
  assert.equal(form.elements.base.value, 'base-2');
  assert.equal(form.elements.body.value, 'Newer text');
  assert.equal(form.elements.tags.value, 'newer\ntags');
  assert.equal(controller.dirty, true);
  assert.deepEqual(navigated, []);
  assert.equal(form.querySelector('#draftnote-save-status').textContent, '已保存，仍有新修改未保存');
  controller.destroy();
});

test('confirmed use remote replaces body and tags but remains dirty until another successful push', async () => {
  let calls = 0;
  const { form, controller, change } = fixture(async () => {
    calls++;
    return calls === 1 ? { ok: false, status: 409, json: async () => ({ remote: {
      base: 'remote-base', note: { body: 'Remote', tags: ['remote'] },
    } }) } : { ok: true, status: 200, json: async () => ({
      base: 'pushed-base', note: { body: 'Remote', tags: ['remote'], title: 'Remote' },
    }) };
  }, { confirmDiscard: () => true });
  change('body', 'Local');
  await controller.save();
  form.querySelector('[data-action="use-remote"]').click();
  assert.equal(form.elements.body.value, 'Remote');
  assert.equal(form.elements.tags.value, 'remote');
  assert.equal(form.elements.base.value, 'remote-base');
  assert.equal(controller.dirty, true);
  await controller.save();
  assert.equal(controller.dirty, false);
  assert.equal(form.elements.base.value, 'pushed-base');
  assert.equal(form.ownerDocument.querySelector('h1').textContent, 'Remote');
  assert.equal(form.querySelector('#draftnote-save-status').textContent, '已保存');
  controller.destroy();
});

test('network and malformed JSON failures retain edits and surface errors', async () => {
  for (const request of [
    async () => { throw new Error('Offline'); },
    async () => ({ json: async () => { throw new Error('Invalid JSON'); } }),
    async () => ({ ok: true, status: 200, json: async () => ({}) }),
    async () => ({ ok: true, status: 200, json: async () => ({ base: 'bad-base', note: {} }) }),
  ]) {
    const { form, controller, change } = fixture(request);
    change('body', 'Keep this');
    await controller.save();
    assert.equal(form.elements.body.value, 'Keep this');
    assert.equal(form.elements.base.value, 'base-1');
    assert.equal(controller.dirty, true);
    assert.notEqual(form.querySelector('.draftnote-edit-errors').textContent, '');
    assert.equal(form.querySelector('#draftnote-save').disabled, false);
    controller.destroy();
  }
});

test('keyboard save, preview toggle and cancelled in-app navigation preserve editing state without storage', async () => {
  let calls = 0;
  const { dom, form, controller, change } = fixture(async () => {
    calls++;
    throw new Error('Offline');
  }, { confirmDiscard: () => false });
  for (const name of ['localStorage', 'sessionStorage']) {
    Object.defineProperty(dom.window, name, { get() { throw new Error('No body storage permitted'); } });
  }
  change('body', 'Unsaved');
  const link = dom.window.document.createElement('a');
  link.href = '/draftnote';
  dom.window.document.body.append(link);
  const click = new dom.window.MouseEvent('click', { bubbles: true, cancelable: true });
  link.dispatchEvent(click);
  assert.equal(click.defaultPrevented, true);
  const keyboard = new dom.window.KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true });
  form.dispatchEvent(keyboard);
  assert.equal(keyboard.defaultPrevented, true);
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(calls, 1);
  form.querySelector('#draftnote-preview-toggle').click();
  assert.equal(form.querySelector('#draftnote-editor-preview').hidden, false);
  assert.equal(form.querySelector('#draftnote-preview-toggle').getAttribute('aria-expanded'), 'true');
  assert.equal(form.elements.body.value, 'Unsaved');
  controller.destroy();
});

test('editor enhancement failure reports an alert and keeps the original textarea with safe save handling', async () => {
  const { form, controller, change } = fixture(async () => {
    throw new Error('Push offline');
  }, { mountEditor: () => { throw new Error('Editor unavailable'); } });
  assert.equal(form.elements.body.hidden, false);
  assert.match(form.querySelector('.draftnote-edit-errors').textContent, /Editor unavailable/);
  change('body', 'Textarea edit');
  await controller.save();
  assert.equal(form.elements.body.value, 'Textarea edit');
  assert.equal(controller.dirty, true);
  assert.match(form.querySelector('.draftnote-edit-errors').textContent, /Push offline/);
  controller.destroy();
});
