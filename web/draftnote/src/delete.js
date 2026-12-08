const controllers = new WeakMap();
const selector = 'button[data-note-delete]';

export function installNoteDeletion(document) {
  if (!controllers.has(document)) {
    const state = { busy: false };
    controllers.set(document, state);
    const window = document.defaultView;
    document.addEventListener('click', async (event) => {
      const button = event.target.closest?.(selector);
      if (!button || button.disabled || state.busy) return;
      event.preventDefault();
      if (!window.confirm('确定删除此笔记？确认后将删除并提交、推送 Git。')) return;
      const status = button.closest('.main').querySelector('[data-note-delete-status]');
      const label = button.textContent;
      state.busy = true;
      button.disabled = true;
      button.textContent = '正在删除…';
      status.hidden = true;
      let deleted = false;
      try {
        const response = await window.fetch('/draftnote/delete', {
          method: 'POST', credentials: 'same-origin',
          body: new URLSearchParams({ id: button.dataset.noteDelete, base: button.dataset.noteBase }),
        });
        const data = await response.json();
        if (!response.ok) {
          status.hidden = false;
          status.textContent = data.error || '删除结果待确认，请重试。';
          return;
        }
        deleted = true;
        window.dispatchEvent(new window.CustomEvent('wiki:directories-changed', { detail: { files: false, draftnote: true } }));
        if (button.isConnected) {
          if (window.wikiWorkspaceNavigation?.open) await window.wikiWorkspaceNavigation.open(data.url);
          else window.location.assign(data.url);
        }
      } catch (error) {
        if (button.isConnected) {
          status.hidden = false;
          status.textContent = deleted ? `笔记已删除，但页面打开失败：${error.message}` : `删除结果待确认，请重试：${error.message}`;
        }
      } finally {
        state.busy = false;
        button.textContent = label;
        button.disabled = deleted;
        for (const current of document.querySelectorAll(selector)) current.disabled = current === button && deleted;
      }
    });
  }
  for (const button of document.querySelectorAll(selector)) button.disabled = controllers.get(document).busy;
}
