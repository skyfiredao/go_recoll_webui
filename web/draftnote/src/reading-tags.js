import { enhanceTags } from './tags.js';

export function enhanceReadingTags(form, { request = (...args) => fetch(...args) } = {}) {
  const document = form.ownerDocument;
  const window = document.defaultView;
  const field = form.elements.namedItem('tags');
  const base = form.elements.namedItem('base');
  const id = form.elements.namedItem('id').value;
  const input = form.querySelector('#tag-input');
  const fields = form.querySelector('fieldset');
  const status = document.getElementById('draftnote-tags-status');
  const errorText = status.querySelector('[data-tags-error]');
  let savedTags = field.value;
  let currentTags = field.value;
  let saving = false;
  let active = true;
  let revision = 0;
  const tags = enhanceTags(form, () => {
    revision++;
    if (field.value === currentTags) return;
    currentTags = field.value;
    void save();
  });
  function showError(message) {
    errorText.textContent = message;
    status.hidden = false;
  }
  async function save() {
    if (!active || saving || field.value === savedTags) return;
    const sentTags = field.value;
    saving = true;
    let completed = false;
    status.hidden = true;
    form.setAttribute('aria-busy', 'true');
    try {
      const response = await request('/draftnote/tags', {
        method: 'POST', credentials: 'same-origin',
        body: new URLSearchParams({ id, base: base.value, tags: sentTags }),
      });
      const result = await response.json();
      if (!response.ok) {
        if (active) showError(result.error || '标签保存失败，请重试。');
        return;
      }
      if (typeof result.base !== 'string' || !result.base || result.note?.id !== id ||
          typeof result.note.title !== 'string' || !Array.isArray(result.note.tags) ||
          !result.note.tags.every((tag) => typeof tag === 'string')) {
        throw new Error('标签保存响应无效');
      }
      window.dispatchEvent(new window.CustomEvent('wiki:draftnote-saved', { detail: {
        id, title: result.note.title, tags: result.note.tags,
      } }));
      if (!active) return;
      base.value = result.base;
      const remove = form.closest('.main')?.querySelector('[data-note-delete]');
      if (remove?.dataset.noteDelete === id) remove.dataset.noteBase = result.base;
      savedTags = result.note.tags.join('\n');
      if (field.value === sentTags && field.value !== savedTags) {
        const draft = input.value;
        tags.setTags(result.note.tags);
        input.value = draft;
        currentTags = field.value;
      }
      completed = true;
    } catch (error) {
      if (active) showError(`标签保存结果待确认，请重试：${error.message}`);
    } finally {
      saving = false;
      form.setAttribute('aria-busy', 'false');
      if (active && completed && field.value !== savedTags) void save();
    }
  }
  const submit = (event) => { event.preventDefault(); tags.commit(); void save(); };
  const pending = () => saving || field.value !== savedTags || input.value.trim() !== '';
  const beforeNavigate = (event) => {
    if (!pending() || (event.detail.confirmedTagsRevision === revision && event.detail.confirmedTagsSaving === saving)) return;
    if (!window.confirm('标签尚未保存，仍要离开？')) { event.preventDefault(); return; }
    event.detail.confirmedTagsRevision = revision;
    event.detail.confirmedTagsSaving = saving;
  };
  const beforeUnload = (event) => {
    if (pending()) { event.preventDefault(); event.returnValue = ''; }
  };
  form.addEventListener('submit', submit);
  window.addEventListener('wiki:before-navigate', beforeNavigate);
  window.addEventListener('beforeunload', beforeUnload);
  fields.disabled = false;
  return {
    destroy() {
      active = false;
      tags.destroy();
      fields.disabled = true;
      form.removeEventListener('submit', submit);
      window.removeEventListener('wiki:before-navigate', beforeNavigate);
      window.removeEventListener('beforeunload', beforeUnload);
    },
  };
}
