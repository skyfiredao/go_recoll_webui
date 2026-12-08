const controllers = new WeakMap();
const selector = 'button[data-transfer-kind]';

export function installTransfers(document) {
  let controller = controllers.get(document);
  if (!controller) {
    controller = createTransfers(document);
    controllers.set(document, controller);
  }
  for (const button of document.querySelectorAll(selector)) button.disabled = false;
  return controller;
}

function createTransfers(document) {
  const window = document.defaultView;
  const dialog = document.createElement('dialog');
  dialog.id = 'document-transfer-dialog';
  dialog.setAttribute('aria-labelledby', 'transfer-dialog-title');
  dialog.innerHTML = `<h2 id="transfer-dialog-title"></h2>
    <p data-transfer-description></p>
    <label><span data-path-label>发布路径</span> <input name="path" list="transfer-directories" autocomplete="off"></label>
    <datalist id="transfer-directories"></datalist>
    <label data-publish-option><input type="checkbox" name="overwrite"> 覆盖已有文档</label>
    <label data-publish-option><input type="checkbox" name="delete_draftnote"> 发布成功后删除 Draftnote 原笔记</label>
    <p id="transfer-status" role="status" aria-live="polite"></p>
    <div class="transfer-actions"><button type="button" id="transfer-cancel">取消</button>
    <button type="button" class="primary" id="transfer-confirm" disabled>发布</button></div>`;
  document.body.append(dialog);
  const find = (query) => dialog.querySelector(query);
  const path = find('[name=path]');
  const overwrite = find('[name=overwrite]');
  const remove = find('[name=delete_draftnote]');
  const confirm = find('#transfer-confirm');
  const cancel = find('#transfer-cancel');
  const status = find('#transfer-status');
  let sequence = 0;
  let source = null;
  let opener = null;
  let operation = null;
  let executing = false;
  let retry = false;
  let loading = false;
  let optionsLoading = false;
  let previewTimer;

  function controls() {
    path.disabled = executing || retry || optionsLoading;
    overwrite.disabled = remove.disabled = executing || retry || optionsLoading;
    cancel.disabled = executing;
    confirm.disabled = executing || loading || !operation;
    confirm.textContent = retry ? '重试' : source?.kind === 'copy' ? '确认转入' : source?.kind === 'delete' ? '删除文档' : '发布';
    dialog.setAttribute('aria-busy', String(executing || loading));
  }
  function close() {
    if (executing) return;
    window.clearTimeout(previewTimer);
    ++sequence;
    if (typeof dialog.close === 'function') dialog.close();
    else dialog.removeAttribute('open');
    if (opener?.isConnected) opener.focus();
    opener = null;
    source = null;
    operation = null;
    retry = false;
  }
  async function request(url, body) {
    const response = await window.fetch(url, body ? { method: 'POST', body, credentials: 'same-origin' } : { credentials: 'same-origin' });
    const data = await response.json();
    return { ok: response.ok, data };
  }
  async function prepare() {
    if (!source || executing || retry) return;
    window.clearTimeout(previewTimer);
    const version = ++sequence;
    operation = null;
    loading = true;
    controls();
    const body = new URLSearchParams({ kind: source.kind, id: source.id, path: path.value });
    if (source.kind === 'publish' && overwrite.checked) body.set('overwrite', '1');
    if (source.kind === 'publish' && remove.checked) body.set('delete_draftnote', '1');
    try {
      const { ok, data } = await request('/transfer/prepare', body);
      if (version !== sequence) return;
      if (!ok) throw new Error(data.error || '无法准备此操作');
      operation = data.can_execute && data.operation_id ? data.operation_id : null;
      status.textContent = (data.warnings || []).join('\n') || (operation ? '' : data.exists && !overwrite.checked ? '目标文档已存在，请修改路径或勾选覆盖。' : '当前操作不可执行。');
    } catch (error) {
      if (version === sequence) status.textContent = error.message;
    } finally {
      if (version === sequence) { loading = false; controls(); }
    }
  }
  function schedulePrepare() {
    if (!source || executing || retry || optionsLoading) return;
    ++sequence;
    operation = null;
    loading = true;
    if (status.textContent) status.textContent = '';
    controls();
    window.clearTimeout(previewTimer);
    previewTimer = window.setTimeout(() => void prepare(), 300);
  }
  async function open(button) {
    if (executing || dialog.open) return;
    source = { kind: button.dataset.transferKind, id: button.dataset.noteId || '', path: button.dataset.documentPath || '' };
    if (!['publish', 'copy', 'delete'].includes(source.kind)) return;
    opener = button;
    operation = null;
    retry = false;
    loading = true;
    optionsLoading = true;
    overwrite.checked = remove.checked = false;
    path.value = source.path;
    path.readOnly = source.kind !== 'publish';
    confirm.classList.toggle('danger', source.kind === 'delete');
    confirm.classList.toggle('primary', source.kind !== 'delete');
    for (const label of dialog.querySelectorAll('[data-publish-option]')) label.hidden = source.kind !== 'publish';
    find('#transfer-dialog-title').textContent = source.kind === 'publish' ? '发布文档' : source.kind === 'delete' ? '删除文档' : '转入 Draftnote 编辑';
    find('[data-path-label]').textContent = source.kind === 'copy' ? '原文路径' : source.kind === 'delete' ? '文档路径' : '发布路径';
    find('[data-transfer-description]').textContent = source.kind === 'delete' ? '确认删除正式文档？不影响 Draftnote 笔记。' : source.kind === 'copy' ? '转换为 Markdown 并复制到 Draftnote，原文保留。' : '选择主文档区中的目标路径。';
    find('datalist').replaceChildren();
    status.textContent = '正在加载…';
    controls();
    if (typeof dialog.showModal === 'function') dialog.showModal();
    else dialog.setAttribute('open', '');
    const version = ++sequence;
    const query = new URLSearchParams(source.kind === 'publish' ? { kind: source.kind, id: source.id } : { kind: source.kind, path: source.path });
    try {
      const { ok, data } = await request(`/transfer/options?${query}`);
      if (version !== sequence) return;
      if (!ok) throw new Error(data.error || '无法加载操作选项');
      path.value = source.kind !== 'publish' ? source.path : data.path;
      find('#transfer-dialog-title').textContent = `${source.kind === 'publish' ? '发布' : source.kind === 'delete' ? '删除文档' : '转入 Draftnote 编辑'}：${data.title || path.value}`;
      for (const directory of data.directories || []) {
        const option = document.createElement('option');
        option.value = directory;
        find('datalist').append(option);
      }
      optionsLoading = false;
      await prepare();
    } catch (error) {
      if (version === sequence) { loading = false; optionsLoading = false; status.textContent = error.message; controls(); }
    }
  }
  async function execute() {
    if (executing || loading || !operation) return;
    executing = true;
    status.textContent = source.kind === 'copy' ? '正在转入…' : source.kind === 'delete' ? '正在删除…' : '正在发布…';
    controls();
    try {
      const { ok, data } = await request('/transfer/execute', new URLSearchParams({ operation_id: operation }));
      const result = ok ? data : data.result;
      if (ok && result.status === 'complete') {
        status.textContent = result.message || '操作已完成';
        const copy = source.kind === 'copy';
        window.dispatchEvent(new window.CustomEvent('wiki:directories-changed', { detail: { files: !copy, draftnote: copy || result.note_deleted === true } }));
        operation = null;
        retry = false;
        try {
          if (window.wikiWorkspaceNavigation?.open) await window.wikiWorkspaceNavigation.open(result.url);
          else window.location.assign(result.url);
          executing = false;
          close();
        } catch (error) {
          status.textContent = `操作已完成，但页面打开失败：${error.message}`;
        }
        return;
      }
      const filesPending = ['index_pending', 'cleanup_pending', 'written', 'delete_pending'].includes(result?.status);
      const copyPending = source.kind === 'copy' && result?.status === 'prepared' && result.operation_id === operation;
      retry = filesPending || copyPending;
      if (filesPending) window.dispatchEvent(new window.CustomEvent('wiki:directories-changed', { detail: { files: true, draftnote: result.note_deleted === true } }));
      const phase = copyPending ? '副本创建结果待确认，请重试当前操作' : {written:'文档已写入',index_pending:'文档已写入，索引更新待完成',cleanup_pending:'文档已发布，原笔记清理待完成',delete_pending:'文档已删除，目录和搜索结果更新待完成'}[result?.status] || '操作未完成';
      status.textContent = [phase, result?.path, ...new Set([result?.message, data.error].filter(Boolean))].filter(Boolean).join('\n');
      if (!retry) operation = null;
    } catch (error) {
      retry = true;
      status.textContent = `结果待确认，请重试当前操作：${error.message}`;
    } finally {
      executing = false;
      controls();
    }
  }
  document.addEventListener('click', (event) => {
    const button = event.target.closest?.(selector);
    if (!button || button.disabled) return;
    event.preventDefault();
    void open(button);
  });
  path.addEventListener('input', schedulePrepare);
  overwrite.addEventListener('change', () => void prepare());
  remove.addEventListener('change', () => void prepare());
  confirm.addEventListener('click', () => void execute());
  cancel.addEventListener('click', close);
  dialog.addEventListener('cancel', (event) => { event.preventDefault(); close(); });
  window.addEventListener('wiki:before-replace', close);
  return { close };
}
