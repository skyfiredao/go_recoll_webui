import { enhanceTags } from './tags.js';

export function enhanceEditor(form, {
  request = (...args) => fetch(...args),
  renderPreview = async () => {},
  mountEditor,
  confirmDiscard = (message) => form.ownerDocument.defaultView.confirm(message),
} = {}) {
  const document = form.ownerDocument;
  const window = document.defaultView;
  const body = form.elements.namedItem('body');
  const tags = form.elements.namedItem('tags');
  const base = form.elements.namedItem('base');
  const status = document.getElementById('draftnote-save-status');
  const errors = form.querySelector('.draftnote-edit-errors');
  const saveButton = document.getElementById('draftnote-save');
  const fields = document.getElementById('draftnote-edit-fields');
  const editorInput = document.getElementById('draftnote-editor-input');
  const preview = document.getElementById('draftnote-editor-preview');
  const toggle = document.getElementById('draftnote-preview-toggle');
  status.setAttribute('role', 'status');
  status.setAttribute('aria-live', 'polite');
  errors.setAttribute('role', 'alert');
  let revision = 0;
  let dirty = false;
  let saving = false;
  let previewRevision = 0;
  let pendingConflict = null;
  let conflictPanel = null;
  let active = true;

  async function updatePreview() {
    const current = ++previewRevision;
    if (preview.hidden) return;
    const staging = document.createElement('div');
    try {
      await renderPreview(staging, body.value, form.dataset.filetype || 'md');
      if (current === previewRevision) preview.replaceChildren(...staging.childNodes);
    } catch (error) {
      if (current === previewRevision) preview.textContent = `Preview failed: ${error.message}`;
    }
  }

  function changed() {
    revision++;
    dirty = true;
    status.textContent = '未保存';
    void updatePreview();
  }
  let view;
  try {
    view = mountEditor?.(document.getElementById('draftnote-editor'), body.value, (value) => {
      body.value = value;
      changed();
    }, form.dataset.filetype || 'md');
  } catch (error) {
    errors.textContent = `Editor could not start: ${error.message}. Use the original text field below.`;
    body.hidden = false;
    body.removeAttribute('aria-hidden');
  }
  if (view) {
    body.hidden = true;
    body.setAttribute('aria-hidden', 'true');
  }
  body.addEventListener('input', changed);
  tags.addEventListener('input', changed);
  const tagEditor = enhanceTags(form, changed);

  function showConflict(remote) {
    if (typeof remote?.base !== 'string' || !remote.base || typeof remote.note?.body !== 'string' ||
        !Array.isArray(remote.note.tags) || !remote.note.tags.every((tag) => typeof tag === 'string')) {
      throw new Error('Invalid conflict response; your edits have been retained.');
    }
    pendingConflict = remote;
    conflictPanel?.remove();
    conflictPanel = document.createElement('section');
    conflictPanel.className = 'draftnote-conflict';
    conflictPanel.setAttribute('aria-label', 'Remote version conflict');
    const heading = document.createElement('h2');
    heading.textContent = 'Remote version (not saved over your edits)';
    const instructions = document.createElement('p');
    instructions.textContent = 'Compare the remote text below with your editor. Merge it manually, then accept your reconciliation, or explicitly use the remote version. Either choice still requires Save.';
    const remoteBody = document.createElement('pre');
    remoteBody.textContent = remote.note.body;
    const remoteTags = document.createElement('p');
    remoteTags.textContent = `Remote tags: ${remote.note.tags.join(', ')}`;
    const useRemote = document.createElement('button');
    useRemote.type = 'button';
    useRemote.dataset.action = 'use-remote';
    useRemote.textContent = 'Use remote';
    const mergeRemote = document.createElement('button');
    mergeRemote.type = 'button';
    mergeRemote.dataset.action = 'merge-remote';
    mergeRemote.textContent = 'Merge against remote';
    function reconcile(replace) {
      const message = replace ? 'Discard your current body and tags and use the remote version?' :
        'Accept the current editor text and tags as your reconciliation against this remote version? Review and save to push it.';
      if (!confirmDiscard(message)) return;
      if (!tagEditor) tags.value = remote.note.tags.join('\n');
      if (replace) {
        body.value = remote.note.body;
        tags.value = remote.note.tags.join('\n');
        tagEditor?.setTags(remote.note.tags);
        view?.setValue(body.value);
      }
      base.value = remote.base;
      pendingConflict = null;
      conflictPanel.remove();
      conflictPanel = null;
      changed();
      errors.textContent = '';
      status.textContent = '冲突已处理，请保存';
      saveButton.disabled = false;
    }
    useRemote.addEventListener('click', () => reconcile(true));
    mergeRemote.addEventListener('click', () => reconcile(false));
    conflictPanel.append(heading, instructions, remoteBody, remoteTags, useRemote, mergeRemote);
    errors.after(conflictPanel);
  }

  async function save() {
    if (!active || saving || pendingConflict || saveButton.disabled) return;
    tagEditor?.commit();
    saving = true;
    saveButton.disabled = true;
    errors.textContent = '';
    status.textContent = '正在保存…';
    const capturedRevision = revision;
    const payload = new URLSearchParams({
      id: form.elements.namedItem('id').value,
      base: base.value,
      body: body.value,
      tags: tags.value,
    });
    try {
      const response = await request('/draftnote/save', {
        method: 'POST', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8', Accept: 'application/json' },
        body: payload,
      });
      const result = await response.json();
      if (!active) return;
      if (response.status === 409) {
        showConflict(result.remote);
        throw new Error(result.error || 'Remote version changed; reconcile before saving.');
      }
      if (!response.ok) throw new Error(result.error || `Save failed (${response.status})`);
      if (typeof result.base !== 'string' || !result.base || typeof result.note?.body !== 'string' ||
          !Array.isArray(result.note.tags) || !result.note.tags.every((tag) => typeof tag === 'string')) {
        throw new Error('Invalid save response; your edits have been retained.');
      }
      base.value = result.base;
      window.dispatchEvent(new window.CustomEvent('wiki:draftnote-saved', { detail: {
        id: form.elements.namedItem('id').value, title: result.note.title, tags: result.note.tags,
      } }));
      if (revision === capturedRevision) {
        dirty = false;
        status.textContent = '已保存';
        const title = document.querySelector('.draftnote-page h1, h1');
        if (title && typeof result.note.title === 'string') title.textContent = result.note.title;
        if (Array.isArray(result.note.tags)) tags.value = result.note.tags.join('\n');
        tagEditor?.setTags(result.note.tags);
        saving = false;
        const url = '/draftnote/note?' + new URLSearchParams({ id: payload.get('id') });
        try {
          if (window.wikiWorkspaceNavigation?.open) await window.wikiWorkspaceNavigation.open(url);
          else window.location.assign(url);
        } catch (error) {
          if (active) errors.textContent = `笔记已保存，但页面打开失败：${error.message}`;
        }
      } else {
        status.textContent = '已保存，仍有新修改未保存';
      }
    } catch (error) {
      if (!active) return;
      dirty = true;
      errors.textContent = error.message || 'Save failed; your edits have been retained.';
      status.textContent = '未保存';
    } finally {
      saving = false;
      saveButton.disabled = !active || Boolean(pendingConflict);
    }
  }
  const submit = (event) => { event.preventDefault(); void save(); };
  const shortcut = (event) => {
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
      event.preventDefault();
      void save();
    }
  };
  const beforeUnload = (event) => {
    if (dirty || saving) { event.preventDefault(); event.returnValue = ''; }
  };
  const navigate = (event) => {
    const anchor = event.target.closest?.('a[href]');
    if (!anchor || (!dirty && !saving) || anchor.target === '_blank' || anchor.hasAttribute('download')) return;
    if (window.wikiWorkspaceNavigation?.handles(anchor) || anchor.getAttribute('href') === 'javascript:history.back()') return;
    const destination = new URL(anchor.href, window.location.href);
    if (destination.origin === window.location.origin && destination.pathname === window.location.pathname &&
        destination.search === window.location.search && destination.hash) return;
    if (!confirmDiscard('Leave this page and discard unsaved changes?')) event.preventDefault();
  };
  const beforeNavigate = (event) => {
    if ((!dirty && !saving) || (event.detail.confirmedRevision === revision && event.detail.confirmedSaving === saving)) return;
    if (!confirmDiscard('离开此笔记并放弃未保存的编辑？')) { event.preventDefault(); return; }
    event.detail.confirmedRevision = revision;
    event.detail.confirmedSaving = saving;
  };
  const togglePreview = () => {
    preview.hidden = !preview.hidden;
    if (editorInput) editorInput.hidden = !preview.hidden;
    toggle.textContent = preview.hidden ? '预览' : '编辑';
    toggle.setAttribute('aria-expanded', String(!preview.hidden));
    void updatePreview();
  };
  toggle.setAttribute('aria-controls', preview.id);
  toggle.setAttribute('aria-expanded', String(!preview.hidden));
  form.addEventListener('submit', submit);
  document.addEventListener('keydown', shortcut);
  document.addEventListener('click', navigate);
  window.addEventListener('beforeunload', beforeUnload);
  window.addEventListener('wiki:before-navigate', beforeNavigate);
  toggle.addEventListener('click', togglePreview);
  if (fields) fields.disabled = false;
  saveButton.disabled = false;
  toggle.disabled = false;
  form.setAttribute('aria-busy', 'false');
  status.textContent = '';
  void updatePreview();
  return {
    save,
    get dirty() { return dirty; },
    destroy() {
      active = false;
      tagEditor?.destroy();
      if (fields) fields.disabled = true;
      saveButton.disabled = true;
      toggle.disabled = true;
      previewRevision++;
      view?.destroy();
      body.hidden = false;
      body.removeAttribute('aria-hidden');
      body.removeEventListener('input', changed);
      tags.removeEventListener('input', changed);
      form.removeEventListener('submit', submit);
      document.removeEventListener('keydown', shortcut);
      document.removeEventListener('click', navigate);
      window.removeEventListener('beforeunload', beforeUnload);
      window.removeEventListener('wiki:before-navigate', beforeNavigate);
      toggle.removeEventListener('click', togglePreview);
      conflictPanel?.remove();
    },
  };
}
