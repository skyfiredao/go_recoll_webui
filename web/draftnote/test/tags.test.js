import assert from 'node:assert/strict';
import { test } from 'node:test';
import { JSDOM } from 'jsdom';
import { enhanceTags } from '../src/tags.js';

test('App tag chips: Enter/comma/Tab/blur commit, duplicates skip, Backspace and x remove', () => {
  const { window } = new JSDOM('<form><textarea name="tags" hidden>已有</textarea><div id="tag-chips" class="tag-chips"><input id="tag-input"></div></form>');
  const form = window.document.querySelector('form');
  let changes = 0;
  const tags = enhanceTags(form, () => { changes++; });
  const input = window.document.getElementById('tag-input');
  const type = (value, key) => {
    input.value = value;
    const event = new window.KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
    input.dispatchEvent(event);
    return event.defaultPrevented;
  };
  assert.equal(type(' 第一项 ', 'Enter'), true);
  assert.equal(type('第二项', ','), true);
  assert.equal(type('第三项', 'Tab'), true);
  assert.equal(type('第一项', 'Enter'), true);
  input.value = '第四项,';
  input.dispatchEvent(new window.Event('blur'));
  assert.equal(form.elements.tags.value, '已有\n第一项\n第二项\n第三项\n第四项');
  assert.equal(window.document.querySelectorAll('.tag-pill').length, 5);
  type('', 'Backspace');
  window.document.querySelector('.tag-pill .tag-x').click();
  assert.equal(form.elements.tags.value, '第一项\n第二项\n第三项');
  assert.equal(type('', 'Tab'), false);
  tags.setTags(['远端标签']);
  assert.equal(window.document.querySelector('.tag-pill').textContent, '远端标签×');
  assert.equal(form.elements.tags.value, '远端标签');
  assert.ok(changes > 0);
  tags.destroy();
});
