package server

const navigationTemplates = `
{{define "workspace-navigation"}}
<script>
(function(){
  'use strict';
  var workspace = document.querySelector('.workspace');
  var layout = workspace && workspace.querySelector(':scope > .layout');
  var sidebar = layout && layout.querySelector(':scope > .sidebar');
  if (!sidebar) return;
  var rendered = new URL(location.href);
  var index = history.state && history.state.wikiWorkspace ? history.state.wikiWorkspace.index : 0;
  var pending;
  var serial = 0;
  var restoring = false;
  function supported(url){
    return url.origin === location.origin && (url.pathname === '/' || url.pathname === '/view' || url.pathname === '/search' || /^\/draftnote(?:\/(?:note|edit|history|compare))?$/.test(url.pathname));
  }
  function handles(anchor){
    if (!anchor || !anchor.closest('.workspace') || anchor.hasAttribute('download') || (anchor.target && anchor.target !== '_self')) return false;
    var url = new URL(anchor.href, location.href);
    if (url.pathname === rendered.pathname && url.search === rendered.search && url.hash) return false;
    return supported(url);
  }
  window.wikiWorkspaceNavigation = {handles: handles, open:function(href){var url=new URL(href,location.href);if (!supported(url)) return false;return navigate(url,null,null);}};
  function selection(anchor){
    var link = anchor && anchor.matches('a[data-document]') ? anchor : sidebar.querySelector('a[aria-current="page"]');
    if (!link) return null;
    var tree = link.closest('[data-nav-tree]');
    var branch = link.closest('details[data-path]');
    return {kind:tree.dataset.navTree, document:link.dataset.document, branch:branch ? branch.dataset.path : ''};
  }
  function snapshot(){
    var state = Object.assign({}, history.state, {wikiWorkspace:{index:index, selection:selection(), scroll:scrollY}});
    history.replaceState(state, '', rendered.href);
  }
  snapshot();
  function allowed(detail){
    return window.dispatchEvent(new CustomEvent('wiki:before-navigate', {cancelable:true, detail:detail}));
  }
  function restore(){
    var target = history.state && history.state.wikiWorkspace;
    var delta = target ? index - target.index : 0;
    if (delta) { restoring = true; history.go(delta); }
    else snapshot();
  }
  function showError(){
    var message = workspace.querySelector(':scope > .wiki-navigation-error');
    if (!message) {
      message = document.createElement('p');
      message.className = 'notice error wiki-navigation-error';
      message.setAttribute('role','alert');
      workspace.insertBefore(message, layout);
    }
    message.textContent = '文章加载失败，当前内容和目录已保留，请重新点击重试。';
  }
  async function navigate(url, entry, preferred){
    var detail = {};
    if (!allowed(detail)) { if (entry) restore(); return; }
    var mine = ++serial;
    if (pending) pending.abort();
    if (!entry && url.href === rendered.href) {
      pending = null;
      layout.querySelector(':scope > .main').removeAttribute('aria-busy');
      window.dispatchEvent(new CustomEvent('wiki:navigated', {detail:{selection:preferred}}));
      return;
    }
    var controller = new AbortController();
    pending = controller;
    var main = layout.querySelector(':scope > .main');
    main.setAttribute('aria-busy','true');
    try {
      var response = await fetch(url.href, {credentials:'same-origin', headers:{'X-Wiki-Fragment':'1'}, signal:controller.signal});
      if (!response.ok || new URL(response.url).origin !== location.origin) throw new Error('Article request failed');
      var text = await response.text();
      if (mine !== serial) return;
      var page = new DOMParser().parseFromString(text, 'text/html');
      var next = page.querySelector('.workspace > .layout > .main');
      var header = page.querySelector('.site-header .header-inner');
      if (!next || !header) throw new Error('Invalid article response');
      if (!allowed(detail)) { if (entry) restore(); return; }
      if (!entry) snapshot();
      window.dispatchEvent(new Event('wiki:before-replace'));
      next.querySelectorAll('script').forEach(function(script){ script.remove(); });
      var imported = document.importNode(next, true);
      var leftScroll = sidebar.scrollTop;
      main.replaceWith(imported);
      sidebar.scrollTop = leftScroll;
      workspace.querySelectorAll(':scope > .toolbar, :scope > .wiki-navigation-error, :scope > script').forEach(function(node){ node.remove(); });
      var toolbar = page.querySelector('.workspace > .toolbar');
      if (toolbar) workspace.insertBefore(document.importNode(toolbar,true),layout);
      document.querySelector('.site-header .header-inner').replaceWith(document.importNode(header,true));
      document.title = page.title;
      if (entry) index = entry.index;
      else {
        index++;
        history.pushState({wikiWorkspace:{index:index, selection:preferred, scroll:0}}, '', url.href);
      }
      rendered = new URL(url.href);
      window.dispatchEvent(new CustomEvent('wiki:navigated', {detail:{selection:entry ? entry.selection : preferred, draftnoteTree:page.querySelector('body > .workspace > .layout > .sidebar > .sidebar-content > [data-nav-tree="draftnote"]')}}));
      {{if draftnoteAssetsEnabled}}
      if (imported.querySelector('[data-readonly-render], [data-transfer-kind="copy"]')) {
        if (!document.querySelector('link[href="/draftnote/assets/draftnote.css"]')) {
          var wikiCSS = document.createElement('link');
          wikiCSS.rel='stylesheet';wikiCSS.href='/draftnote/assets/draftnote.css';document.head.appendChild(wikiCSS);
        }
        try {
          await import('/draftnote/assets/wiki.js');
          if (mine !== serial) return;
          await window.wikiReadOnly.activate();
        } catch (error) {if (mine === serial) showError();}
      } else if (imported.querySelector('#draftnote-edit, [data-draftnote-render], [data-draftnote-history], [data-draftnote-compare]')) {
        if (!document.querySelector('link[href="/draftnote/assets/draftnote.css"]')) {
          var css = document.createElement('link');
          css.rel = 'stylesheet'; css.href = '/draftnote/assets/draftnote.css';
          document.head.appendChild(css);
        }
        try {
          await import('/draftnote/assets/draftnote.js');
          if (mine !== serial) return;
          await window.wikiDraftnote.activate();
        } catch (error) {
          if (mine !== serial) return;
          var failure = imported.querySelector('.draftnote-edit-errors');
          if (failure) failure.textContent = '编辑器加载失败，请刷新页面后重试；未进行保存。';
          else showError();
        }
      }
      {{end}}
      if (mine !== serial) return;
      if (entry) window.scrollTo(0, entry.scroll || 0);
      else if (url.hash) {
        var anchor;
        try { anchor = document.getElementById(decodeURIComponent(url.hash.slice(1))); }
        catch (error) { anchor = document.getElementById(url.hash.slice(1)); }
        if (anchor) anchor.scrollIntoView();
      } else window.scrollTo(0,0);
    } catch (error) {
      if (mine === serial && error.name !== 'AbortError') { showError(); if (entry) restore(); }
    } finally {
      if (mine === serial) { pending = null; layout.querySelector(':scope > .main').removeAttribute('aria-busy'); }
    }
  }
  window.addEventListener('click', function(event){
    if (event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return;
    var anchor = event.target.closest('a[href]');
    if (!handles(anchor)) return;
    event.preventDefault();
    void navigate(new URL(anchor.href,location.href), null, selection(anchor));
  });
  document.addEventListener('submit', function(event){
    if (event.defaultPrevented) return;
    var form = event.target.closest('form#wiki-search');
    if (!form || (form.method || 'get').toLowerCase() !== 'get') return;
    var url = new URL(form.action || location.href, location.href);
    if (!supported(url)) return;
    var params = new URLSearchParams();
    new FormData(form).forEach(function(value, key){
      if (typeof value === 'string') params.append(key, value);
    });
    url.search = params.toString();
    event.preventDefault();
    void navigate(url, null, null);
  });
  window.addEventListener('popstate', function(event){
    if (restoring) { restoring = false; return; }
    var url = new URL(location.href);
    if (url.pathname === rendered.pathname && url.search === rendered.search) { rendered = url; return; }
    var entry = event.state && event.state.wikiWorkspace;
    if (!entry) { location.reload(); return; }
    void navigate(url, entry, entry.selection);
  });
  window.addEventListener('hashchange', function(){
    var url = new URL(location.href);
    if (url.pathname === rendered.pathname && url.search === rendered.search) rendered = url;
  });
})();
</script>
{{end}}
`
