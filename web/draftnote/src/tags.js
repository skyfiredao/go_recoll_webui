export function enhanceTags(form, changed) {
  const document = form.ownerDocument;
  const container = form.querySelector('#tag-chips');
  if (!container) return null;
  const input = form.querySelector('#tag-input');
  const field = form.elements.namedItem('tags');
  let currentTags = field.value.split('\n').filter(Boolean);
  function renderTagChips() {
    container.querySelectorAll('.tag-pill').forEach((el) => el.remove());
    currentTags.forEach((tag, idx) => {
      const pill = document.createElement('span');
      pill.className = 'tag-pill';
      pill.textContent = tag;
      const x = document.createElement('button');
      x.type = 'button';
      x.className = 'tag-x';
      x.textContent = '×';
      x.title = 'Remove';
      x.setAttribute('aria-label', `删除标签 ${tag}`);
      x.addEventListener('click', (event) => {
        event.preventDefault();
        currentTags.splice(idx, 1);
        renderTagChips();
        changed();
      });
      pill.appendChild(x);
      container.insertBefore(pill, input);
    });
    field.value = currentTags.join('\n');
  }
  function commitTagInput() {
    const raw = input.value.trim().replace(/,+$/, '').trim();
    if (!raw) { input.value = ''; return false; }
    if (!currentTags.includes(raw)) currentTags.push(raw);
    input.value = '';
    renderTagChips();
    changed();
    return true;
  }
  const keydown = (event) => {
    if (event.key === 'Enter' || event.key === ',' || event.key === 'Tab') {
      if (event.target.value.trim().length > 0) {
        event.preventDefault();
        commitTagInput();
      }
    } else if (event.key === 'Backspace' && event.target.value === '' && currentTags.length > 0) {
      currentTags.pop();
      renderTagChips();
      changed();
    }
  };
  const blur = () => { commitTagInput(); };
  const focus = (event) => { if (event.target.id === 'tag-chips') input.focus(); };
  const sync = () => { currentTags = field.value.split('\n').filter(Boolean); renderTagChips(); };
  input.addEventListener('keydown', keydown);
  input.addEventListener('blur', blur);
  input.addEventListener('input', changed);
  container.addEventListener('click', focus);
  field.addEventListener('input', sync);
  renderTagChips();
  return {
    commit: commitTagInput,
    setTags(tags) { currentTags = tags.slice(); input.value = ''; renderTagChips(); },
    destroy() {
      input.removeEventListener('keydown', keydown);
      input.removeEventListener('blur', blur);
      input.removeEventListener('input', changed);
      container.removeEventListener('click', focus);
      field.removeEventListener('input', sync);
    },
  };
}
