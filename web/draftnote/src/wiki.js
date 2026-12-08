import { createRenderer } from './render.js';
import { installTransfers } from './transfers.js';

const enhanced = new WeakSet();

export async function activateReadOnly(document = window.document, { render = createRenderer(document.defaultView) } = {}) {
  installTransfers(document);
  const pending = [];
  for (const pre of document.querySelectorAll('.wiki-body:not([data-draftnote-render]) pre')) {
    if (enhanced.has(pre)) continue;
    const code = pre.querySelector('code');
    const language = pre.classList.contains('mermaid') ? 'mermaid' : [...(code?.classList || [])].find((name) => /^language-(mermaid|json|sh|shell|bash)$/.test(name))?.slice(9);
    if (!language) continue;
    enhanced.add(pre);
    const source = code?.textContent ?? pre.textContent;
    const container = document.createElement('div');
    const fence = '`'.repeat(Math.max(3, ...[...source.matchAll(/`+/g)].map((match) => match[0].length + 1)));
    pending.push(render(container, language === 'mermaid' ? `${fence}mermaid\n${source}\n${fence}` : source, language === 'mermaid' ? 'md' : language === 'bash' ? 'shell' : language).then(() => {
      if (!pre.isConnected) return;
      const replacement = container.firstElementChild;
      if (!replacement) return;
      if (pre.id) replacement.id = pre.id;
      for (const name of pre.classList) replacement.classList.add(name);
      if (replacement.tagName === 'PRE') enhanced.add(replacement);
      pre.replaceWith(replacement);
    }).catch((error) => {
      enhanced.delete(pre);
      pre.setAttribute('aria-label', `Preview failed: ${error.message}`);
    }));
  }
  await Promise.all(pending);
}

if (typeof window !== 'undefined') {
  window.wikiReadOnly = { activate: () => activateReadOnly(window.document) };
  if (window.document.querySelector('script[data-wiki-module]')) {
    if (window.document.readyState === 'loading') window.document.addEventListener('DOMContentLoaded', () => void activateReadOnly(window.document), { once: true });
    else void activateReadOnly(window.document);
  }
}
