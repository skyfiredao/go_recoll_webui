import { EditorState } from '@codemirror/state';
import { EditorView, keymap, lineNumbers, drawSelection, highlightActiveLine } from '@codemirror/view';
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands';
import { defaultHighlightStyle, syntaxHighlighting, StreamLanguage } from '@codemirror/language';
import { markdown } from '@codemirror/lang-markdown';
import { json } from '@codemirror/lang-json';
import { shell } from '@codemirror/legacy-modes/mode/shell';
import { enhanceEditor } from './editor.js';
import { createRenderer } from './render.js';
import { enhanceHistory } from './history.js';
import { installTransfers } from './transfers.js';
import { installNoteDeletion } from './delete.js';
import { enhanceReadingTags } from './reading-tags.js';
import './style.css';

function mountEditor(parent, value, onChange, filetype) {
  const language = filetype === 'json' ? json() : ['sh', 'shell'].includes(filetype) ? StreamLanguage.define(shell) : markdown();
  const view = new EditorView({
    parent,
    state: EditorState.create({
      doc: value,
      extensions: [
        lineNumbers(), history(), drawSelection(), highlightActiveLine(), EditorView.lineWrapping,
        keymap.of([...defaultKeymap, ...historyKeymap]), language, syntaxHighlighting(defaultHighlightStyle),
        EditorView.contentAttributes.of({ 'aria-label': 'Note body', spellcheck: 'true' }),
        EditorView.updateListener.of((update) => { if (update.docChanged) onChange(update.state.doc.toString()); }),
      ],
    }),
  });
  return {
    setValue(next) { view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: next } }); },
    destroy() { view.destroy(); },
  };
}

let controller;
let historyController;
let readingTagsController;

function cleanup() {
  controller?.destroy();
  controller = null;
  historyController?.destroy();
  historyController = null;
  readingTagsController?.destroy();
  readingTagsController = null;
}
window.addEventListener('wiki:before-replace', cleanup);

export function activateDraftnote() {
  cleanup();
  installTransfers(document).close();
  installNoteDeletion(document);
  const tagsForm = document.getElementById('draftnote-tags');
  if (tagsForm) readingTagsController = enhanceReadingTags(tagsForm);
  const render = createRenderer(window);
  const pending = [];
  historyController = enhanceHistory(document);
  const form = document.getElementById('draftnote-edit');
  if (form) {
    try {
      controller = enhanceEditor(form, { mountEditor, renderPreview: render });
    } catch (error) {
      const message = form.querySelector('.draftnote-edit-errors');
      message.setAttribute('role', 'alert');
      message.textContent = `Editor could not start: ${error.message}. Your original text is available below.`;
      form.elements.namedItem('body').hidden = false;
      form.elements.namedItem('body').removeAttribute('aria-hidden');
    }
  }
  for (const article of document.querySelectorAll('.wiki-body[data-draftnote-render]')) {
    const source = article.querySelector('textarea.draftnote-source');
    if (!source) continue;
    const body = source.value;
    pending.push(render(article, body, article.dataset.filetype || 'md').catch((error) => {
      const message = document.createElement('p');
      message.setAttribute('role', 'alert');
      message.textContent = `Preview failed: ${error.message}`;
      const fallback = document.createElement('pre');
      fallback.textContent = body;
      article.replaceChildren(message, fallback);
    }));
  }
  return Promise.all(pending);
}

window.wikiDraftnote = { activate: activateDraftnote };

if (document.querySelector('[data-draftnote-module]')) {
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', activateDraftnote, { once: true });
  else void activateDraftnote();
}
