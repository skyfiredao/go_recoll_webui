function lineDiff(a, b) {
  const A = a === '' ? [] : a.split('\n');
  const B = b === '' ? [] : b.split('\n');
  const m = A.length, n = B.length;
  const lcs = Array.from({ length: m + 1 }, () => new Array(n + 1).fill(0));
  for (let i = m - 1; i >= 0; i--) {
    for (let j = n - 1; j >= 0; j--) {
      if (A[i] === B[j]) lcs[i][j] = lcs[i + 1][j + 1] + 1;
      else lcs[i][j] = Math.max(lcs[i + 1][j], lcs[i][j + 1]);
    }
  }
  const out = [];
  let i = 0, j = 0;
  while (i < m && j < n) {
    if (A[i] === B[j]) { out.push({ t: 'ctx', s: A[i] }); i++; j++; }
    else if (lcs[i + 1][j] >= lcs[i][j + 1]) { out.push({ t: 'del', s: A[i] }); i++; }
    else { out.push({ t: 'add', s: B[j] }); j++; }
  }
  while (i < m) out.push({ t: 'del', s: A[i++] });
  while (j < n) out.push({ t: 'add', s: B[j++] });
  return out;
}

export function renderBodyDiff(el, prev, cur, fallback = []) {
  const document = el.ownerDocument;
  el.replaceChildren();
  const row = (className, text) => {
    const item = document.createElement('div');
    item.className = className;
    item.textContent = text || '\u00a0';
    el.appendChild(item);
  };
  if (prev === cur) { row('rev-empty', 'No changes in this version.'); return; }
  // The App's quadratic LCS is bounded here; large notes use the existing Git diff.
  if ((prev.split('\n').length * cur.split('\n').length) > 2000000) {
    for (const line of fallback) {
      const kind = ['diff-add', 'diff-del', 'diff-context', 'diff-hunk'].includes(line.Class) ? line.Class : 'diff-context';
      row(`diff-line ${kind}`, line.Text);
    }
    return;
  }
  const lines = lineDiff(prev, cur);
  const changed = [];
  for (let i = 0; i < lines.length; i++) if (lines[i].t !== 'ctx') changed.push(i);
  if (changed.length === 0) {
    row('rev-empty', 'No changes in this version.');
    return;
  }
  const CTX = 3;
  const ranges = [];
  for (const idx of changed) {
    const lo = Math.max(0, idx - CTX);
    const hi = Math.min(lines.length - 1, idx + CTX);
    if (ranges.length && lo <= ranges[ranges.length - 1].hi + 1) ranges[ranges.length - 1].hi = Math.max(ranges[ranges.length - 1].hi, hi);
    else ranges.push({ lo, hi });
  }
  ranges.forEach((range, k) => {
    if (k > 0) row('diff-line diff-hunk', '⋯');
    for (let i = range.lo; i <= range.hi; i++) {
      const line = lines[i];
      const sign = line.t === 'add' ? '+' : line.t === 'del' ? '-' : ' ';
      row(`diff-line${line.t === 'ctx' ? '' : ` diff-${line.t}`}`, `${sign} ${line.s}`);
    }
  });
}

export function enhanceHistory(root, { request = (...args) => fetch(...args) } = {}) {
  const panel = root.querySelector('[data-draftnote-history]');
  if (!panel) return null;
  const list = panel.querySelector('#rev-list');
  const diff = panel.querySelector('#rev-diff');
  const items = [...list.querySelectorAll('.rev-item')];
  let selected = null, serial = 0, controller;
  for (const item of items) {
    if (item.dataset.date) item.textContent = `${new Date(item.dataset.date).toLocaleString()} ${item.dataset.sha.slice(0, 7)}`;
  }
  async function selectRevision(sha, item) {
    selected = sha;
    const open = panel.parentElement.querySelector('#rev-open');
    if (open) { open.href = `/draftnote/note?${new URLSearchParams({id:panel.dataset.id,rev:sha})}`; open.hidden = false; }
    const mine = ++serial;
    controller?.abort();
    controller = new AbortController();
    items.forEach((node) => {
      node.classList.toggle('selected', node === item);
      node.setAttribute('aria-selected', String(node === item));
    });
    diff.textContent = '正在加载…';
    try {
      const response = await request(`/draftnote/revision-diff?${new URLSearchParams({ id: panel.dataset.id, rev: sha })}`, { credentials: 'same-origin', signal: controller.signal });
      const result = await response.json();
      if (mine !== serial) return;
      if (!response.ok || typeof result.previous !== 'string' || typeof result.current !== 'string') throw new Error(result.error || '版本差异加载失败');
      renderBodyDiff(diff, result.previous, result.current, result.fallback);
    } catch (error) {
      if (mine === serial && error.name !== 'AbortError') diff.textContent = error.message;
    }
  }
  const click = (event) => {
    const item = event.target.closest('.rev-item');
    if (item) void selectRevision(item.dataset.sha, item);
  };
  const keyboard = (event) => {
    if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
    event.preventDefault();
    const delta = event.key === 'ArrowDown' ? 1 : -1;
    let idx = items.findIndex((item) => item.dataset.sha === selected);
    if (idx < 0) idx = delta > 0 ? -1 : items.length;
    const item = items[Math.max(0, Math.min(items.length - 1, idx + delta))];
    if (item && item.dataset.sha !== selected) {
      void selectRevision(item.dataset.sha, item);
      item.scrollIntoView({ block: 'nearest' });
    }
  };
  list.addEventListener('click', click);
  list.addEventListener('keydown', keyboard);
  items.forEach((item) => { item.disabled = false; });
  return { selectRevision, destroy() { serial++; controller?.abort(); items.forEach((item) => { item.disabled = true; }); list.removeEventListener('click', click); list.removeEventListener('keydown', keyboard); } };
}
