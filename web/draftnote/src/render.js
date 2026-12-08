import createDOMPurify from 'dompurify';
import { Marked, Renderer } from 'marked';
import Prism from 'prismjs';
import 'prismjs/components/prism-bash.js';
import 'prismjs/components/prism-json.js';

let diagramID = 0;

async function localMermaid(id, source) {
  const { default: mermaid } = await import('mermaid');
  mermaid.initialize({
    startOnLoad: false,
    layout: 'elk',
    look: 'classic',
    theme: document.documentElement.getAttribute('data-theme') === 'dark' ? 'dark' : 'default',
    securityLevel: 'strict',
    suppressErrorRendering: true,
    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif',
    secure: ['secure', 'securityLevel', 'startOnLoad', 'maxTextSize', 'suppressErrorRendering',
      'themeCSS', 'fontFamily'],
  });
  return mermaid.render(id, source);
}

export function createRenderer(window, { renderDiagram = localMermaid } = {}) {
  const purify = createDOMPurify(window);
  const marked = new Marked();
  const renderer = new Renderer();
  const codeRenderer = renderer.code.bind(renderer);
  renderer.code = (token) => {
    const { text: code, lang: language } = token;
    const lang = (language || '').split(/\s+/)[0];
    if (lang === 'mermaid') {
      const pre = window.document.createElement('pre');
      pre.dataset.draftnoteDiagram = '';
      pre.textContent = code;
      return pre.outerHTML;
    }
    const grammar = Prism.languages[lang === 'sh' || lang === 'shell' ? 'bash' : lang];
    if (grammar) return `<pre><code>${Prism.highlight(code, grammar, lang)}</code></pre>`;
    return codeRenderer(token);
  };
  marked.use({ renderer });
  return async function renderBody(target, source, filetype = 'md') {
    const headingIDs = new Map();
    for (const heading of target.querySelectorAll('h1[id], h2[id], h3[id], h4[id], h5[id], h6[id]')) {
      const key = `${heading.tagName}:${heading.textContent.trim().replace(/\s+/g, ' ')}`;
      const ids = headingIDs.get(key) || [];
      ids.push(heading.id);
      headingIDs.set(key, ids);
    }
    if (filetype === 'mermaid') {
      const pre = window.document.createElement('pre');
      pre.dataset.draftnoteDiagram = '';
      pre.textContent = source;
      target.replaceChildren(pre);
    } else {
      const language = filetype === 'json' ? 'json' : ['sh', 'shell'].includes(filetype) ? 'bash' : '';
      const html = language ? `<pre class="draftnote-code"><code>${Prism.highlight(source, Prism.languages[language], language)}</code></pre>` : marked.parse(source);
      target.innerHTML = purify.sanitize(html, {
        FORBID_TAGS: ['style', 'iframe', 'object', 'embed', 'form', 'input', 'textarea', 'button', 'img', 'svg', 'math'],
        FORBID_ATTR: ['style'],
      });
      for (const heading of target.querySelectorAll('h1, h2, h3, h4, h5, h6')) {
        const key = `${heading.tagName}:${heading.textContent.trim().replace(/\s+/g, ' ')}`;
        const id = headingIDs.get(key)?.shift();
        if (id) heading.id = id;
      }
    }
    for (const pre of target.querySelectorAll('pre[data-draftnote-diagram]')) {
      const source = pre.textContent;
      const figure = window.document.createElement('figure');
      figure.className = 'draftnote-mermaid';
      try {
        if (/<\s*(?:[\w-]+:)?(?:img|iframe|video|audio|source|object|embed|link|meta|base|script|style)\b|<[^>]*\bon\w+\s*=|\b(?:securityLevel|themeCSS|fontFamily|secure|startOnLoad)\b|\b(?:img|image|src|href)["']?\s*[:=]|\b(?:style|classDef|linkStyle)\b[^;]*\\|@import|image-set\s*\(|url\s*\(|\\(?:u|x)|(?:https?|ftp|data|javascript|file)\s*:|\/\//i.test(source)) {
          throw new Error('Mermaid external resources and security overrides are disabled.');
        }
        const { svg } = await renderDiagram(`draftnote-diagram-${++diagramID}`, source);
        const fragment = purify.sanitize(svg, {
          USE_PROFILES: { svg: true, svgFilters: true, html: true }, RETURN_DOM_FRAGMENT: true,
          ADD_TAGS: ['style', 'foreignObject', 'use'],
          HTML_INTEGRATION_POINTS: { foreignobject: true },
          FORBID_TAGS: ['script', 'iframe', 'object', 'embed', 'form', 'input', 'textarea', 'button', 'image', 'img', 'a', 'link', 'meta', 'base', 'animate', 'animateMotion', 'animateTransform', 'set'],
        });
        const unsafeCSS = (value) => /@import|expression\s*\(|image-set\s*\(|(?:https?|ftp|data|javascript|file)\s*:|\\/i.test(value) || [...value.matchAll(/url\s*\(([^)]*)\)/gi)].some((match) => !/^['"]?#[\w:.-]+['"]?$/.test(match[1].trim()));
        for (const style of fragment.querySelectorAll('style')) {
          if (unsafeCSS(style.textContent)) style.remove();
        }
        for (const element of fragment.querySelectorAll('*')) {
          for (const attribute of [...element.attributes]) {
            if ((/href$/i.test(attribute.name) && !attribute.value.startsWith('#')) ||
                (attribute.name === 'style' && unsafeCSS(attribute.value)) ||
                (/url\s*\(/i.test(attribute.value) && unsafeCSS(attribute.value))) {
              element.removeAttribute(attribute.name);
            }
          }
        }
        const svgElement = fragment.querySelector('svg');
        if (!svgElement) throw new Error('Invalid Mermaid SVG');
        const box = (svgElement.getAttribute('viewBox') || '').trim().split(/[\s,]+/).map(Number);
        const width = box.length === 4 && box[2] > 0 ? box[2] : parseFloat(svgElement.getAttribute('width')) || 640;
        const height = box.length === 4 && box[3] > 0 ? box[3] : parseFloat(svgElement.getAttribute('height')) || 240;
        const frame = window.document.createElement('iframe');
        // Isolation preserves Mermaid's native styles without exposing the wiki to them.
        frame.title = '框图预览';
        frame.setAttribute('sandbox', '');
        frame.setAttribute('referrerpolicy', 'no-referrer');
        frame.style.width = `min(100%, ${width}px)`;
        frame.style.aspectRatio = `${width} / ${height}`;
        frame.srcdoc = `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'"><style>html,body{margin:0;padding:0}svg{display:block;width:100%;height:auto;max-width:100%}</style></head><body>${svgElement.outerHTML}</body></html>`;
        figure.append(frame);
      } catch (error) {
        const message = window.document.createElement('figcaption');
        message.setAttribute('role', 'alert');
        message.textContent = `Mermaid preview failed: ${error.message}`;
        const fallback = window.document.createElement('pre');
        fallback.textContent = source;
        figure.append(message, fallback);
      }
      pre.replaceWith(figure);
    }
  };
}
