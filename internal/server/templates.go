// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

package server

// templates holds all HTML templates. Kept inline for a single self-contained
// binary.
const templates = `
{{define "html-head"}}<!DOCTYPE html>
<html lang="zh">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="search" type="application/opensearchdescription+xml" title="Wiki 搜索" href="/osd.xml">
<title>{{if .Title}}{{.Title}}{{else}}Wiki 搜索{{end}}</title>
<style>
 :root{color-scheme:light;--ink:#253246;--muted:#64748b;--accent:#2459bc;--line:#e2e8f0;--paper:#fff;--wash:#f5f7fb;--preview-pad:20px}
 *{box-sizing:border-box}
 body{margin:0;color:var(--ink);background:var(--wash);font:15px/1.7 -apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC','Microsoft YaHei',sans-serif}
 a{color:var(--accent);text-decoration:none}
 a:hover{text-decoration:underline}
 button,input,select{font:inherit}
 input,select,button{border:1px solid #cbd5e1;border-radius:7px;padding:7px 10px;background:var(--paper);color:var(--ink);max-width:100%}
 input:focus-visible,select:focus-visible,button:focus-visible,a:focus-visible,summary:focus-visible{outline:2px solid var(--accent);outline-offset:3px}
 button{cursor:pointer;font-weight:600}
 button:hover{background:#edf3ff;border-color:#90ace1}
 input[type=checkbox]{accent-color:var(--accent)}
 h1,h2,h3{line-height:1.4;letter-spacing:-.02em}
 h1{font-size:1.9rem;margin:0 0 22px;overflow-wrap:anywhere}
 .site-header{position:sticky;top:0;z-index:30;background:var(--paper);border-bottom:1px solid var(--line)}
 .header-inner{max-width:1600px;margin:auto;min-height:76px;padding:14px 28px;display:flex;align-items:center;gap:28px}
 .header-brand{display:flex;align-items:center;gap:8px;min-width:240px}
 .brand{display:flex;align-items:center;gap:10px;white-space:nowrap;color:var(--ink);font-size:1.1rem;font-weight:750}
 .brand-icon{display:grid;place-items:center;width:34px;height:34px;border-radius:9px;background:var(--accent);color:white;font:700 21px/1 Georgia,serif}
 .brand:hover{text-decoration:none}
 .global-search{display:flex;gap:8px;flex:1;max-width:720px}
 .global-search button,.primary{background:var(--accent);color:#fff;border-color:var(--accent)}
 .search-panel{max-width:860px;padding:12px;background:var(--wash);border:1px solid var(--line);border-radius:8px;margin-bottom:24px}
 .search-panel .filters{display:grid;grid-template-columns:minmax(100px,1fr) 84px 140px 140px max-content max-content;gap:10px;padding:0;background:none;border:0;border-radius:0;margin:0}
 .search-panel .filters select,.search-panel .filters input[type=date]{width:100%;max-width:none;min-width:0;height:32px;padding:4px 8px}
 .search-panel .filters .checkbox-label{height:32px;padding:0}
 .search-panel .filters>a{display:flex;align-items:center;height:32px}
 .search-query{display:flex;gap:8px;margin-bottom:10px}
 .global-search input,.search-query input{flex:1;min-width:0;height:36px;background:var(--paper);padding:6px 10px}
 .global-search button,.search-query button{flex:0 0 auto;min-width:96px;height:36px;padding:5px 16px}
 .global-search button:hover,.search-query button:hover{background:#1c4899;color:#fff;border-color:#1c4899}
 @media(max-width:1000px){.search-panel .filters{grid-template-columns:repeat(2,minmax(0,1fr))}}
 .header-nav{display:flex;gap:6px;margin-left:auto;white-space:nowrap;font-size:.9rem}
 .header-nav a{padding:5px 9px;border-radius:6px}
 .header-nav a[aria-current=page]{background:#eaf0ff;color:#204fad;font-weight:650}
 .workspace{max-width:1600px;margin:0 auto;padding:28px}
 .layout{--sidebar-width:272px;position:relative;display:grid;grid-template-columns:var(--sidebar-width) minmax(0,1fr);gap:28px;align-items:start}
 .sidebar{position:sticky;top:104px;width:var(--sidebar-width);max-height:calc(100vh - 132px);overflow-y:auto;overflow-x:hidden;overscroll-behavior:contain;scrollbar-width:thin;background:var(--paper);border:1px solid var(--line);border-radius:12px;padding:6px 12px;font-size:13px}
 .sidebar-toggle{display:inline-flex;align-items:center;justify-content:center;width:32px;height:32px;padding:6px;margin:0;border:1px solid var(--line);border-radius:7px;background:var(--paper);color:#64748b}
 .sidebar-toggle[aria-expanded=true]{color:#ea580c;border-color:#f97316;background:#fff7ed}
 .sidebar-toggle[aria-expanded=true]:hover{background:#ffedd5;border-color:#ea580c}
 .sidebar-toggle .sidebar-pane{fill:#334155}
 .sidebar-toggle[hidden]{display:none}
 .layout.sidebar-collapsed,html.sidebar-collapsed .layout{grid-template-columns:minmax(0,1fr);gap:0}
 .layout.sidebar-collapsed>.sidebar,html.sidebar-collapsed .layout>.sidebar{display:none}
 .sidebar h3{margin:0 8px 12px;font-size:.85rem;letter-spacing:.04em;color:var(--muted)}
 .main{min-width:0;background:var(--paper);border:1px solid var(--line);border-radius:14px;padding:32px}
 .document-heading{display:flex;flex-wrap:wrap;align-items:flex-start;justify-content:space-between;gap:8px 12px;margin-bottom:8px}
 .document-heading h1{flex:1 1 200px;min-width:0;margin:0}
 .document-heading button,.document-heading .button{flex:0 0 auto;min-height:36px;font-size:14px}
 .document-actions{display:flex;flex-wrap:wrap;justify-content:flex-end;gap:8px;max-width:100%;margin-left:auto}
 .document-actions .button{display:inline-flex;align-items:center;border:1px solid #cbd5e1;border-radius:7px;padding:7px 10px;font-weight:600}
 .document-actions .button:not(.primary){color:var(--ink);background:var(--paper)}
 .document-actions .button.primary{border-color:var(--accent)}
 .document-actions .button:hover{text-decoration:none}
 .document-heading .primary:hover{background:#1c4899;color:#fff;border-color:#1c4899}
 .document-actions .danger{color:#a12727;border-color:#d6a4a4}
 #draftnote-preview-toggle{background:#15803d;color:#fff;border-color:#15803d}
 #draftnote-preview-toggle:hover{background:#166534;border-color:#166534}
 #draftnote-cancel{background:#b91c1c;color:#fff;border-color:#b91c1c}
 #draftnote-cancel:hover{background:#991b1b;border-color:#991b1b}
 .draftnote-reading-header,.draftnote-edit-header,.document-reading-header{align-items:center}
 .document-reading-header{flex-wrap:nowrap}
 :is(.draftnote-edit-header,.document-reading-header) .breadcrumbs{flex:1;min-width:0;margin:0;line-height:20px}
 .draftnote-edit-header .breadcrumbs{flex-basis:300px;line-height:24px}
 .document-reading-header .breadcrumbs .directory-link{min-height:0;font:inherit}
 .draftnote-reading-context{display:flex;align-items:center;gap:12px;flex:1 1 300px;min-width:0}
 .draftnote-reading-header .breadcrumbs{flex:0 0 auto;margin:0;line-height:20px;white-space:nowrap}
 :is(.draftnote-reading-header,.draftnote-edit-header,.document-reading-header) .document-actions{flex-shrink:0;flex-wrap:nowrap;align-items:center;gap:6px}
 :is(.draftnote-reading-header,.draftnote-edit-header,.document-reading-header) .document-actions>:is(button,.button){min-height:0;height:26px;padding:2px 6px;font-size:12px;line-height:20px;white-space:nowrap}
 .draftnote-reading-header [data-note-delete]{margin-left:18px}
 .draftnote-edit-header #draftnote-cancel{margin-left:18px}
 .document-reading-header [data-transfer-kind="delete"]{margin-left:18px}
 .document-actions [data-transfer-kind="delete"],#transfer-confirm.danger{background:#b91c1c;color:#fff;border-color:#b91c1c}
 .document-actions [data-transfer-kind="delete"]:hover,#transfer-confirm.danger:hover{background:#991b1b;border-color:#991b1b}
 .tree ul{list-style:none;margin:0;padding-left:12px}
 .tree>ul{padding-left:0}
 .tree li{margin:2px 0}
 .tree details>summary{cursor:pointer;color:var(--ink);padding:6px;border-radius:6px;font-weight:600;overflow-wrap:anywhere}
 .tree a{display:block;padding:5px 8px;color:#52627b;border-radius:6px;overflow-wrap:anywhere;line-height:1.6}
 .tree a.meta{font-size:11px;margin-left:14px}
 .tree a:hover,.tree summary:hover{background:var(--wash);text-decoration:none}
 .tree a[aria-current=page]{background:#eaf0ff;color:#204fad;font-weight:650;box-shadow:inset 3px 0 var(--accent)}
 .tree .source-entry{padding-bottom:10px;margin-bottom:8px;border-bottom:1px solid var(--line)}
 .directory-link{padding:0;border:0;border-radius:0;background:none;color:var(--accent);font:inherit;cursor:pointer;text-align:left}
 .directory-link:hover{background:none;text-decoration:underline}
 .directory-current{background:#eaf0ff;color:#204fad}
 .reading-grid{display:grid;grid-template-columns:minmax(0,1fr) 170px;gap:28px;align-items:start}
 .reading-grid:not(:has(.toc)){grid-template-columns:minmax(0,1fr)}
 .toc{position:sticky;top:110px;max-height:calc(100vh - 140px);overflow:auto;border-left:1px solid var(--line);padding-left:16px;font-size:12px;color:var(--muted)}
 .toc strong{display:block;margin-bottom:10px;color:var(--ink)}
 .toc ul{list-style:none;margin:0;padding:0}
 .toc li{margin:8px 0;overflow-wrap:anywhere}
 .toc a{color:var(--muted)}
 .breadcrumbs{font-size:12px;margin:0 0 18px;color:var(--muted);overflow-wrap:anywhere}
 .listing{list-style:none;padding:0;margin:0}
 .listing li{border-bottom:1px solid #f0f3f8}
 .listing a{display:block;padding:11px 8px;color:var(--ink);overflow-wrap:anywhere}
 .listing a:hover{background:var(--wash);text-decoration:none}
 .listing .dir::before{content:'▸';margin-right:10px;color:var(--accent)}
 .listing .file::before{content:'▤';margin-right:10px;color:var(--muted)}
 .filters{display:flex;gap:12px;flex-wrap:wrap;align-items:end;font-size:12px;padding:16px;background:var(--wash);border:1px solid var(--line);border-radius:10px;margin:0 0 24px}
 .filters label{display:flex;gap:4px;flex-direction:column;color:var(--muted);min-width:0}
 .filters .checkbox-label{flex-direction:row;align-items:center;padding-bottom:8px}
 .filters select{max-width:220px}
 .search-fold{margin:0 0 12px}
 .search-fold>summary{cursor:pointer;display:inline-flex;align-items:center;gap:6px;padding:6px 10px;border:1px solid var(--line);border-radius:7px;background:var(--wash);color:var(--ink);font-size:13px;font-weight:600}
 .search-fold[open]>summary{margin-bottom:10px}
 .result{padding:12px 0;border-bottom:1px solid var(--line)}
 .result:first-of-type{padding-top:8px}
 .result .title{font-size:1.15rem;font-weight:650;margin-bottom:4px;overflow-wrap:anywhere}
 .result .title .meta{font-weight:400;font-size:12px;margin-right:8px}
 .result .abstract{color:#52627b;font-size:16px;line-height:1.6;margin-bottom:4px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
 .result .actions{display:flex;gap:10px;align-items:center;flex-wrap:nowrap;font-size:13px;margin-top:4px}
 .result .actions>.result-source{flex:0 1 auto;min-width:0;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
 .result .result-source .directory-link{max-width:100%;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;vertical-align:bottom}
 .result .actions>a{flex:0 0 auto;white-space:nowrap}
 .meta{color:var(--muted);font-size:12px;overflow-wrap:anywhere}
 .pager{margin:24px 0 0;display:flex;gap:20px;align-items:center;font-size:13px;flex-wrap:wrap}
 .toolbar{font-size:12px;margin:0 0 18px;color:var(--muted)}
 .hero-label{font-size:11px;letter-spacing:.14em;text-transform:uppercase;font-weight:700;color:var(--accent);margin-bottom:12px}
 .hero h1{font-size:2.2rem;margin-bottom:12px}
 .hero>p{color:var(--muted);max-width:50em;margin-bottom:28px}
 .welcome{border:1px dashed #cbd5e1;border-radius:10px;padding:24px;background:#fafbfe;margin-top:28px}
 .welcome h2{font-size:1rem;margin:0 0 8px}
 .wiki-body{font-size:16px;line-height:1.95;overflow-wrap:anywhere;min-width:0}
 .preview-body{font-size:18px}
 .wiki-body p{margin:0 0 1.2em}
 .wiki-body h1,.wiki-body h2,.wiki-body h3{margin:1.7em 0 .8em;scroll-margin-top:150px}
 .wiki-body>:first-child{margin-top:0}
 .wiki-body h2{font-size:1.35rem;border-bottom:1px solid var(--line);padding-bottom:10px}
 .wiki-body h3{font-size:1.12rem}
 .wiki-body img{max-width:100%;height:auto}
 .wiki-body pre{overflow:auto;background:var(--wash);border:1px solid var(--line);border-radius:8px;padding:16px;font-size:13px;line-height:1.6}
 .wiki-body code{font-size:.9em;background:var(--wash);border-radius:3px;padding:2px 4px}
 .wiki-body pre code{padding:0}
 .wiki-body blockquote{margin:20px 0;padding:8px 18px;background:var(--wash);border-left:3px solid #b5c7e9;color:#52627b}
 .wiki-body table{display:block;overflow-x:auto;border-collapse:collapse;max-width:100%;font-size:14px;margin-bottom:20px}
 .wiki-body th,.wiki-body td{border:1px solid var(--line);padding:8px 12px}
 .wiki-body th{background:var(--wash)}
 mark{background:#fff0a6;color:inherit;border-radius:2px;padding:0 2px;scroll-margin-top:180px}
 mark.current{outline:2px solid #d18b13;background:#ffe08a}
 .hitnav{position:sticky;top:86px;background:#f1f5ff;border:1px solid #d5e0fa;border-radius:9px;padding:10px 14px;display:flex;gap:12px;align-items:center;flex-wrap:wrap;z-index:20;font-size:12px;margin-bottom:24px}
 .hitnav button{padding:3px 8px}
 .preview-page{width:100%;max-width:none;margin:0;padding:80px var(--preview-pad) 32px var(--preview-pad)}
 .preview-page .hitnav{position:fixed;top:12px;right:20px;width:max-content;max-width:calc(100% - 40px);margin:0;box-shadow:0 3px 14px #25324614}
 .preview-page .toc{top:90px}
 .position-rail{position:fixed;top:72px;bottom:12px;right:2px;width:12px;background:#e8e8e8;border-left:1px solid var(--line);border-radius:3px;z-index:25}
 .position-rail .find-tick{position:absolute;right:1px;width:8px;height:3px;padding:0;border:0;border-radius:1px;background:#7a5a00;line-height:0}
 .position-rail .find-tick.current{background:#d17800;outline:1px solid #a35e00}
 .position-rail .find-tick:hover{background:var(--accent)}
 .settings-page{max-width:960px;margin:0 auto;font-size:15px;line-height:1.5}
 .settings-page>h1{font-size:26px;margin:0 0 12px}
 .settings-intro{color:var(--muted);margin:0 0 12px}
 .settings-nav{display:flex;flex-wrap:wrap;gap:8px 16px;margin-bottom:16px;font-size:14px}
 .settings-section{background:var(--paper);border:1px solid var(--line);border-radius:12px;padding:24px;margin-bottom:20px;scroll-margin-top:150px}
 .settings-section h2{font-size:1.1rem;margin:0 0 20px}
 .settings-section h3{font-size:.95rem;margin:8px 0}
 .settings-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:20px 28px}
 .setting-field{min-width:0;display:flex;flex-direction:column;align-items:flex-start;gap:6px;font-size:14px}
 .setting-field>label{font-weight:600;overflow-wrap:anywhere}
 .setting-field .meta{margin:0;line-height:1.6}
 .setting-field input[type=number]{width:120px}
 .setting-field input[type=text],.setting-field input[type=url],.setting-field input[type=password]{width:100%;max-width:520px}
 .setting-field select{max-width:100%}
 .setting-field .check-label{display:flex;align-items:center;gap:8px;min-height:40px}
 .setting-field input[type=checkbox]{margin:0}
 .settings-wide{grid-column:1/-1}
 .settings-actions{display:flex;gap:20px;align-items:center;margin:24px 0;font-size:14px}
 .settings-page .settings-section{padding:16px;margin-bottom:12px;border-radius:8px}
 .settings-page .settings-section h2{font-size:18px;margin-bottom:12px}
 .settings-page .settings-section h3{font-size:15px;margin:4px 0}
 .settings-page .settings-grid{gap:12px 24px}
 .settings-page .setting-field{gap:4px;font-size:15px}
 .settings-page .meta,.settings-page .source-status{font-size:14px;line-height:1.5;margin:4px 0}
 .settings-page .setting-field input:not([type=checkbox]),.settings-page .setting-field select{height:36px;padding:6px 10px;font-size:15px;line-height:1.4}
 .settings-page .setting-field .check-label{min-height:36px;font-weight:500}
 .settings-page .settings-actions{gap:16px;margin:12px 0;font-size:15px}
 .settings-page button{height:36px;padding:6px 14px;font-size:15px;line-height:1.4}
 .settings-page .primary:hover{background:#1c4899;color:#fff;border-color:#1c4899}
 .settings-page .notice{font-size:14px;padding:10px 12px;margin:8px 0}
 .notice{padding:12px 16px;background:#edf3ff;border:1px solid #d5e0fa;border-radius:8px;font-size:13px;overflow-wrap:anywhere}
 .notice.error{background:#fff3f1;border-color:#f1d2ca;color:#923c2e}
 .source-status{font-size:13px;overflow-wrap:anywhere}
 .source-status code{word-break:break-all}
 .source-error{display:block;color:#923c2e;font-size:inherit;line-height:1.5;margin-top:4px;overflow-wrap:anywhere}
 @media(max-width:760px){.settings-actions{flex-wrap:wrap;gap:12px}}
 @media(max-width:600px){:root{--preview-pad:8px}.settings-grid{grid-template-columns:minmax(0,1fr)}.settings-section{padding:18px}.preview-page{padding:76px var(--preview-pad) 12px var(--preview-pad)}.preview-page .main{padding:14px}}
 @media(min-width:1800px){.main{padding:40px}}
 @media(max-width:1200px){.reading-grid{grid-template-columns:minmax(0,1fr)}.toc{position:static;max-height:240px;border:1px solid var(--line);border-radius:8px;padding:14px;grid-row:1}.layout{grid-template-columns:230px minmax(0,1fr);gap:18px}.main{padding:24px}.header-brand{min-width:210px}}
 @media(max-width:760px){.header-inner{min-height:48px;gap:8px;padding:8px 12px;flex-wrap:wrap}.header-brand{min-width:0;gap:6px}.brand{font-size:1rem}.brand-icon{width:28px;height:28px;font-size:18px}.global-search{order:3;flex-basis:100%;max-width:none}.global-search button,.search-query button{min-width:64px;padding:5px 10px}.workspace{padding:0}.layout{grid-template-columns:minmax(0,1fr);gap:0}.sidebar{position:static;max-height:230px;padding:12px}.main{padding:10px 12px;border:0;border-radius:0}.main h1{font-size:1.35rem;margin:0 0 10px}.hero h1{font-size:1.8rem}.header-nav{font-size:12px}.search-panel{padding:8px;margin-bottom:10px}.search-query{margin-bottom:8px}.filters{padding:10px;gap:8px}.search-panel .filters{padding:0;gap:6px}.search-panel .filters select,.search-panel .filters input[type=date]{width:100%;max-width:100%;min-width:0;font-size:13px;padding:2px 4px}.filters label{flex:1 1 120px}.filters select{max-width:100%}.filters .checkbox-label{flex:0 0 auto}.wiki-body{font-size:15px}.preview-body{font-size:17px}.hitnav{top:124px;gap:8px;padding:8px}.result .abstract{white-space:normal;overflow:visible;text-overflow:clip;overflow-wrap:anywhere}.result .actions{gap:6px}}
 @media(max-width:480px){.search-panel .filters label:has(input[type=date]){grid-column:1/-1}}
 @media(min-width:761px) and (max-width:1200px){.layout{--sidebar-width:230px}}
 @media(max-width:760px){.layout,.layout.sidebar-collapsed{--sidebar-width:min(272px,calc(100vw - 32px));grid-template-columns:minmax(0,1fr);gap:0}.layout>.main{grid-column:1}.layout>.sidebar{position:fixed;top:var(--sidebar-top,104px);left:16px;max-height:calc(100dvh - var(--sidebar-top,104px) - 16px);z-index:20;box-shadow:0 8px 24px #0002}.layout.sidebar-collapsed>.sidebar,html.sidebar-collapsed .layout>.sidebar{display:none}}
</style>
{{template "lexicon-style" .}}
</head>
{{end}}

{{define "head"}}
{{template "page-head" true}}
{{end}}

{{define "page-head"}}
{{template "html-head" (dict "Title" "Wiki 搜索")}}
<body>
<script>(function(){try{var p=sessionStorage.getItem('wiki.sidebar.collapsed');if(p==='true'||(!p&&matchMedia('(max-width:760px)').matches))document.documentElement.classList.add('sidebar-collapsed');}catch(e){}})()</script>
<header class="site-header">
 <div class="header-inner">
  <div class="header-brand"><a class="brand" href="/"><span class="brand-icon" aria-hidden="true">W</span>文档 Wiki</a>{{template "sidebar-toggle" .}}</div>
  {{if .}}<form id="wiki-search" class="global-search" action="/search" method="get" role="search">
    <input type="search" name="q" placeholder="搜索正式文档、关键词…" aria-label="全文搜索" required>
   <button type="submit">搜索</button>
  </form>{{end}}
   <nav class="header-nav" aria-label="主导航"><a href="/">正式文档</a>{{if settingsEnabled}}<a href="/dictionary">关键字词典</a><a href="/settings">设置</a>{{end}}</nav>
 </div>
</header>
<div class="workspace">
{{end}}

{{define "foot"}}
</div>
<script>
(function(){
  var path;
  function updateChrome(){
  path = location.pathname;
  var activeNav = path.startsWith('/dictionary') ? '/dictionary' : path === '/settings' ? '/settings' : (path === '/draftnote' || path.startsWith('/draftnote/')) ? '/draftnote' : '/';
  document.querySelectorAll('.header-nav a').forEach(function(link){
    if (link.getAttribute('href') === activeNav) link.setAttribute('aria-current', 'page');
    else link.removeAttribute('aria-current');
  });
  var source = document.querySelector('[data-source="draftnote"]');
  if (source && (path === '/draftnote' || path.startsWith('/draftnote/'))) source.setAttribute('aria-current', 'page');
  else if (source) source.removeAttribute('aria-current');
  var search = document.querySelector('.global-search input[name=q]');
  if (search) search.value = new URLSearchParams(location.search).get('q') || '';
  }
  updateChrome();
  window.addEventListener('wiki:navigated', updateChrome);
  document.addEventListener('change', function(event){
    var filters = event.target.closest('#wiki-search .filters');
    if (!filters) return;
    var form = filters.closest('form');
    if (form.elements.q.value.trim()) form.requestSubmit();
  });
  var sidebar = document.querySelector('.sidebar');
  if (!sidebar) return;
  var sidebarContent = sidebar.querySelector('.sidebar-content');
  var layout = sidebar.parentElement;
  var mobileSidebar = matchMedia('(max-width:760px)');
  var sidebarPreference;
  try { sidebarPreference = sessionStorage.getItem('wiki.sidebar.collapsed'); }
  catch (error) { console.warn('Cannot restore sidebar state', error); }
  var collapsed = sidebarPreference ? sidebarPreference === 'true' : mobileSidebar.matches;
  sidebar.id = 'wiki-sidebar';
  sidebarContent.id = 'wiki-sidebar-content';
  function updateSidebar(){
    document.documentElement.classList.toggle('sidebar-collapsed', collapsed);
    layout.classList.toggle('sidebar-collapsed', collapsed);
    sidebarContent.inert = collapsed;
    var toggle = document.querySelector('[data-sidebar-toggle]');
    if (!toggle) return;
    toggle.hidden = false;
    toggle.setAttribute('aria-expanded', String(!collapsed));
    toggle.setAttribute('aria-label', collapsed ? '展开导航' : '收起导航');
    toggle.title = collapsed ? '展开导航' : '收起导航';
    var header = document.querySelector('.site-header');
    if (header) sidebar.style.setProperty('--sidebar-top', (header.getBoundingClientRect().bottom + 12) + 'px');
  }
  document.addEventListener('click', function(event){
    if (!event.target.closest('[data-sidebar-toggle]')) return;
    collapsed = !collapsed;
    sidebarPreference = String(collapsed);
    try { sessionStorage.setItem('wiki.sidebar.collapsed', sidebarPreference); }
    catch (error) { console.warn('Cannot save sidebar state', error); }
    updateSidebar();
  });
  mobileSidebar.addEventListener('change', function(){
    if (!sidebarPreference) collapsed = mobileSidebar.matches;
    updateSidebar();
  });
  window.addEventListener('resize', updateSidebar);
  window.addEventListener('wiki:navigated', updateSidebar);
  updateSidebar();
  function initializeTree(tree){
  var source = tree.querySelector('[data-source="draftnote"]');
  if (source && location.pathname.startsWith('/draftnote')) source.setAttribute('aria-current','page');
  var key = 'wiki.navigation.' + tree.dataset.navTree;
  var state = {open: [], scroll: 0};
  try {
    var saved = sessionStorage.getItem(key);
    if (saved) state = JSON.parse(saved);
  } catch (error) { console.warn('Cannot restore directory state', error); }
  function allBranches(){ return Array.from(tree.querySelectorAll('details[data-path]')); }
  async function loadDir(branch){
    if (!branch || branch.dataset.lazy !== '1' || branch.dataset.loading === '1') return;
    branch.dataset.loading = '1';
    var status = branch.querySelector(':scope > [data-dir-status]');
    try {
      var response = await fetch('/documents/children?d=' + encodeURIComponent(branch.dataset.path), {credentials:'same-origin'});
      if (!response.ok) throw new Error('Directory load failed');
      var fragment = document.createElement('template');
      fragment.innerHTML = await response.text();
      if (!branch.isConnected) return;
      if (status) status.replaceWith(fragment.content);
      else branch.appendChild(fragment.content);
      delete branch.dataset.lazy;
      Array.from(branch.querySelectorAll(':scope > ul > li > details[data-path]')).forEach(function(child){
        if (state.open.includes(child.dataset.path)) { child.open = true; void loadDir(child); }
      });
      selectCurrent();
    } catch (error) {
      if (status) status.textContent = '加载失败，请收起重试。';
    } finally {
      delete branch.dataset.loading;
    }
  }
  allBranches().forEach(function(branch){
    var open = state.open.includes(branch.dataset.path) || (!saved && branch.hasAttribute('open'));
    branch.open = open;
    if (open && branch.dataset.lazy === '1') void loadDir(branch);
  });
  var params;
  var selected;
  function selectCurrent(preferred){
  params = new URLSearchParams(location.search);
  var activeKind = location.pathname.startsWith('/draftnote') ? 'draftnote' : /^\/(?:jnote|jbrowse)$/.test(location.pathname) ? 'joplin' : 'files';
  var current = tree.dataset.navTree !== activeKind ? null : tree.dataset.navTree === 'files' ? params.get('p') : params.get('id');
  tree.querySelectorAll('a[aria-current]').forEach(function(link){ link.removeAttribute('aria-current'); });
  if (preferred && preferred.kind === tree.dataset.navTree) state.selection = preferred;
  var matches = Array.from(tree.querySelectorAll('a[data-document]')).filter(function(link){ return link.dataset.document === current; });
  selected = matches.find(function(link){
    var branch = link.closest('details[data-path]');
    return state.selection && state.selection.document === current && branch && branch.dataset.path === state.selection.branch;
  }) || matches[0];
  if (selected) {
    selected.setAttribute('aria-current', 'page');
    for (var parent = selected.parentElement; parent && parent !== tree; parent = parent.parentElement) {
      if (parent.tagName === 'DETAILS') parent.open = true;
    }
  }
  }
  selectCurrent();
  function save(){
    if (!tree.isConnected) return;
    var value = {open: allBranches().filter(function(branch){ return branch.open; }).map(function(branch){ return branch.dataset.path; }), scroll: sidebar.scrollTop, selection: state.selection};
    try { sessionStorage.setItem(key, JSON.stringify(value)); }
    catch (error) { console.warn('Cannot save directory state', error); }
  }
  function rememberSelection(event){
    if (event.defaultPrevented) return;
    var link = event.target.closest('a[data-document]');
    if (!link || link.closest('[data-nav-tree]') !== tree) return;
    if (window.wikiWorkspaceNavigation && window.wikiWorkspaceNavigation.handles(link) && event.button === 0 && !event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey) return;
    var branch = link.closest('details[data-path]');
    state.selection = {document: link.dataset.document, branch: branch ? branch.dataset.path : ''};
    save();
  }
  window.addEventListener('click', rememberSelection);
  async function focusDirectory(directory){
    var label;
    if (directory === '') {
      label = document.querySelector('[data-sidebar-toggle]');
    } else {
      var parts = directory.split('/').filter(Boolean);
      var acc = '';
      var branch = null;
      for (var i = 0; i < parts.length; i++) {
        acc = acc ? acc + '/' + parts[i] : parts[i];
        branch = allBranches().find(function(item){ return item.dataset.path === acc; });
        if (!branch) return;
        branch.open = true;
        if (branch.dataset.lazy === '1') await loadDir(branch);
      }
      if (!branch) return;
      label = branch.querySelector('summary');
    }
    if (!label) return;
    sidebar.querySelectorAll('.directory-current').forEach(function(item){ item.classList.remove('directory-current'); });
    label.classList.add('directory-current');
    label.focus({preventScroll:true});
    if (directory === '') sidebar.scrollTop = 0;
    else sidebar.scrollTop += label.getBoundingClientRect().top - sidebar.getBoundingClientRect().top - 16;
    if (!collapsed && mobileSidebar.matches) sidebar.scrollIntoView({block:'start', behavior:'smooth'});
    save();
  }
  function focusControl(event){
    var control = event.target.closest('[data-directory]');
    if (!control) return;
    if (collapsed) document.querySelector('[data-sidebar-toggle]').click();
    void focusDirectory(control.dataset.directory);
  }
  if (tree.dataset.navTree === 'files') document.addEventListener('click', focusControl);
  function onToggle(event){
    var branch = event.target;
    if (!branch || branch.tagName !== 'DETAILS' || !branch.dataset.path) return;
    if (branch.open && branch.dataset.lazy === '1') void loadDir(branch);
    save();
  }
  function reflectNavigation(event){ if (tree.isConnected) {selectCurrent(event.detail.selection); save();} }
  window.addEventListener('wiki:navigated', reflectNavigation);
  tree.wikiDispose = function(){
    window.removeEventListener('click', rememberSelection);
    window.removeEventListener('wiki:navigated', reflectNavigation);
    sidebar.removeEventListener('scroll', save);
    document.removeEventListener('click', focusControl);
    tree.removeEventListener('toggle', onToggle, true);
  };
  requestAnimationFrame(function(){
    if (!tree.isConnected) return;
    var activeTree = path.startsWith('/draftnote') ? 'draftnote' : 'files';
    if (tree.dataset.navTree === activeTree) sidebar.scrollTop = state.scroll;
    if (selected) {
      var rect = selected.getBoundingClientRect();
      var bounds = sidebar.getBoundingClientRect();
      if (rect.top < bounds.top || rect.bottom > bounds.bottom) selected.scrollIntoView({block:'nearest'});
    }
    tree.addEventListener('toggle', onToggle, true);
    sidebar.addEventListener('scroll', save, {passive:true});
    tree.addEventListener('click', save);
    if (path === '/browse' && tree.dataset.navTree === 'files') void focusDirectory(params.get('d') || '');
  });
  if (tree.dataset.draftnoteLoad) {
    var root = tree.querySelector('details[data-path="draftnote"]');
    var loading = false;
    async function loadNotes(){
      if (!root.open || loading) return;
      loading = true;
      var status = tree.querySelector('[data-draftnote-status]');
      status.textContent = '正在加载标签目录…';
      try {
        var response = await fetch(tree.dataset.draftnoteLoad, {credentials:'same-origin'});
        if (!response.ok) throw new Error('Directory request failed');
        var fragment = document.createElement('template');
        fragment.innerHTML = await response.text();
        var replacement = fragment.content.querySelector('[data-nav-tree="draftnote"]');
        if (!replacement) throw new Error('Invalid directory response');
        if (!tree.isConnected) return;
        var expanded = root.open;
        tree.wikiDispose();
        tree.replaceWith(replacement);
        initializeTree(replacement);
        replacement.querySelector('details[data-path="draftnote"]').open = expanded;
      } catch (error) {
        status.textContent = '标签目录加载失败，请收起后重新展开。';
      } finally { loading = false; }
    }
    root.addEventListener('toggle', loadNotes);
    if (root.open) void loadNotes();
  }
  }
  sidebar.querySelectorAll('[data-nav-tree]').forEach(initializeTree);
  var directorySerial = {files:0,draftnote:0};
  window.addEventListener('wiki:navigated', function(event){
    if (!event.detail || !('draftnoteTree' in event.detail)) return;
    var tree = sidebar.querySelector('[data-nav-tree="draftnote"]');
    if (Boolean(tree) === Boolean(event.detail.draftnoteTree)) return;
    directorySerial.draftnote++;
    if (tree) {
      tree.wikiDispose();
      tree.remove();
    } else {
      var replacement = document.importNode(event.detail.draftnoteTree, true);
      sidebarContent.insertBefore(replacement, sidebarContent.querySelector('[data-nav-tree="files"]'));
      initializeTree(replacement);
    }
  });
  window.addEventListener('wiki:directories-changed',function(event){
    ['files','draftnote'].forEach(async function(kind){
      if (!event.detail[kind]) return;
      var mine=++directorySerial[kind];
      try {
        var response=await fetch(kind==='files'?'/documents/navigation':'/draftnote/navigation',{credentials:'same-origin'});
        if (!response.ok) throw new Error('Directory refresh failed');
        var fragment=document.createElement('template');
        fragment.innerHTML=await response.text();
        if (mine!==directorySerial[kind]) return;
        var tree=sidebar.querySelector('[data-nav-tree="'+kind+'"]');
        var replacement=fragment.content.querySelector('[data-nav-tree="'+kind+'"]');
        if (!tree || !replacement) throw new Error('Invalid directory response');
        var expanded=kind==='draftnote'&&tree.querySelector('details[data-path="draftnote"]').open;
        var scroll=sidebar.scrollTop;
        tree.wikiDispose();tree.replaceWith(replacement);initializeTree(replacement);
        if (kind==='draftnote') replacement.querySelector('details[data-path="draftnote"]').open=expanded;
        sidebar.scrollTop=scroll;
      } catch (error) {
        if (mine!==directorySerial[kind]) return;
        var message=document.createElement('p');message.className='meta';message.setAttribute('role','status');
        message.textContent='文档已更新，目录刷新失败，请刷新页面。';sidebarContent.appendChild(message);
      }
    });
  });
  window.addEventListener('wiki:draftnote-saved', async function(event){
    var mine = ++directorySerial.draftnote;
    var note = event.detail;
    var tree = sidebar.querySelector('[data-nav-tree="draftnote"]');
    if (!tree || tree.dataset.draftnoteLoad) return;
    var links = Array.from(tree.querySelectorAll('a[data-document]')).filter(function(link){return link.dataset.document === note.id;});
    var tags = Array.from(tree.querySelectorAll('details[data-tag]')).filter(function(group){return Array.from(group.querySelectorAll('a[data-document]')).some(function(link){return link.dataset.document === note.id;});}).map(function(group){return group.dataset.tag;}).sort();
    if (links.length && links.every(function(link){return link.textContent === (note.title || note.id);}) && JSON.stringify(tags) === JSON.stringify(note.tags.slice().sort())) return;
    try {
      var response = await fetch('/draftnote/navigation', {credentials:'same-origin'});
      if (!response.ok) throw new Error('Directory refresh failed');
      var fragment = document.createElement('template');
      fragment.innerHTML = await response.text();
      if (mine !== directorySerial.draftnote) return;
      var replacement = fragment.content.querySelector('[data-nav-tree="draftnote"]');
      if (!replacement) throw new Error('Invalid directory response');
      var expanded = tree.querySelector('details[data-path="draftnote"]').open;
      var scroll = sidebar.scrollTop;
      tree.wikiDispose();
      tree.replaceWith(replacement);
      initializeTree(replacement);
      replacement.querySelector('details[data-path="draftnote"]').open = expanded;
      sidebar.scrollTop = scroll;
    } catch (error) {
      if (mine !== directorySerial.draftnote) return;
      var warning = document.createElement('p');
      warning.className = 'meta';
      warning.setAttribute('role','status');
      warning.textContent = '笔记已保存，但目录更新失败，请刷新页面。';
      tree.appendChild(warning);
    }
  });
})();
</script>
{{template "lexicon-script" .}}
{{template "workspace-navigation" .}}
</body>
</html>
{{end}}

{{define "treenode"}}
<ul>
 {{range .Children}}
  {{if .IsDir}}
   <li><details data-path="{{.RelPath}}"{{if not .Loaded}} data-lazy="1"{{end}}><summary>{{.Name}}</summary>
    {{if .Loaded}}{{template "treenode" .}}{{else}}<p class="meta" data-dir-status>加载中…</p>{{end}}
   </details></li>
  {{else}}
   <li><a data-document="{{.RelPath}}" href="/view?p={{.RelPath | urlquery}}">{{.Name}}</a></li>
  {{end}}
 {{end}}
</ul>
{{end}}

{{define "sidebar-toggle"}}
<button class="sidebar-toggle" type="button" data-sidebar-toggle aria-controls="wiki-sidebar-content" aria-expanded="true" aria-label="收起导航" title="收起导航" hidden><svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" focusable="false"><rect class="sidebar-pane" x="4" y="5" width="5" height="14"/><rect x="3" y="4" width="18" height="16" rx="2" fill="none" stroke="currentColor" stroke-width="2"/><path d="M9 4v16" fill="none" stroke="currentColor" stroke-width="2"/></svg></button>
{{end}}

{{define "sidebar"}}
<div class="sidebar">
  <div class="sidebar-content">
  {{template "draftnote-tree" (dict "Groups" false "Loaded" false)}}
  {{template "files-tree" .}}
  </div>
</div>
{{end}}

{{define "files-tree"}}
<div class="tree" data-nav-tree="files">{{if .}}{{template "treenode" .}}{{else}}<p class="meta">（空）</p>{{end}}</div>
{{end}}

{{define "searchform"}}
<form id="wiki-search" class="search-panel" action="/search" method="get" role="search">
 <div class="search-query">
  <input type="search" name="q" value="{{.Query}}" placeholder="搜索正式文档、关键词…" aria-label="全文搜索" required>
  <button class="primary" type="submit">搜索</button>
 </div>
<section class="filters" aria-label="搜索筛选">
 <label>目录：
  <select name="dir">
   <option value="">全部</option>
   {{$d := .Dir}}
   {{range .Dirs}}<option value="{{.Value}}"{{if eq .Value $d}} selected{{end}}>{{indent .Depth}}{{.Label}}</option>{{end}}
  </select>
 </label>
 <label>排序：
  <select name="sort">
   {{$s := .Sort}}
   {{range .Sorts}}<option value="{{.Value}}"{{if eq .Value $s}} selected{{end}}>{{.Label}}</option>{{end}}
  </select>
 </label>
 <label>起始 <input type="date" name="after" value="{{.After}}"></label>
 <label>结束 <input type="date" name="before" value="{{.Before}}"></label>
 <label class="checkbox-label"><input type="checkbox" name="desc" value="1"{{if .Desc}} checked{{end}}> 降序</label>
 <a href="/">重置</a>
 </section>
</form>
{{end}}

{{define "index"}}
{{template "page-head" false}}
<div class="layout">
 {{template "sidebar" .Tree}}
 <main class="main">
  <h1>搜索文档</h1>
  {{template "searchform" (dict "Query" "" "Dir" "" "Sort" "relevancyrating" "Desc" false "After" "" "Before" "" "Dirs" .Dirs "Sorts" .Sorts)}}
  {{if .Joplin}}<p class="toolbar"><a href="/jbrowse">浏览笔记本</a></p>{{end}}
 </main>
</div>
{{template "foot" .}}
{{end}}

{{define "results"}}
{{template "page-head" false}}
<div class="layout">
 {{template "sidebar" .Tree}}
 <main class="main">
{{if gt .Page 1}}
<details class="search-fold"><summary>搜索：{{.Query}}（展开修改条件）</summary>{{template "searchform" .}}</details>
{{else}}
<h1>搜索结果</h1>
{{template "searchform" .}}
{{end}}
<p class="meta">找到约 {{.Total}} 条结果，第 {{.Page}} / {{.Pages}} 页（用时 {{.Elapsed}}）
 {{if not .NoJSONCSV}}· <a href="/csv?q={{.Query | urlquery}}&dir={{.Dir | urlquery}}&sort={{.Sort}}{{if .Desc}}&desc=1{{end}}&after={{.After}}&before={{.Before}}">CSV</a>
 · <a href="/json?q={{.Query | urlquery}}&dir={{.Dir | urlquery}}&sort={{.Sort}}{{if .Desc}}&desc=1{{end}}&after={{.After}}&before={{.Before}}">JSON</a>{{end}}
</p>
{{range .Results}}
 <div class="result">
  <div class="title">
   <span class="meta">#{{.Number}}</span>
   {{if .TitleHref}}<a href="{{.TitleHref}}" title="{{.Title}}"{{if .TitleNewTab}} target="_blank" rel="noopener noreferrer"{{end}}>{{.Title}}</a>{{else}}{{.Title}}{{end}}
   {{if gt .Collapse 0}}<span class="meta">（重复 {{.Collapse}} 项）</span>{{end}}
  </div>
  {{if .Ipath}}<div class="meta">[{{.Ipath}}]</div>{{end}}
  <div class="abstract">{{.Summary}}</div>
  <div class="actions">
  {{if .JNoteID}}
   {{if .Unavailable}}
    <span class="meta result-source">Joplin 笔记（未挂载数据库，无法打开——请用 -joplindb 启动）</span>
   {{else}}
    <span class="meta result-source">Joplin 笔记</span>
    {{if $.ShowLinks}}
     <a href="/jnote?id={{.JNoteID | urlquery}}">查看笔记</a>
     · <a href="/jpreview?id={{.JNoteID | urlquery}}&q={{$.Query | urlquery}}#hit-0" target="_blank" rel="noopener noreferrer">高亮预览</a>
    {{end}}
   {{end}}
  {{else}}
    <span class="meta result-source">{{if .DirRel}}<button class="directory-link" type="button" data-directory="{{.DirRel}}">{{.DirLabel}}</button>{{else}}{{.DirLabel}}{{end}}</span>
    {{if $.ShowLinks}}
    <a href="/preview?p={{.RelPath | urlquery}}&q={{$.Query | urlquery}}#hit-0" target="_blank" rel="noopener noreferrer">高亮预览</a>
    {{if .OpenURL}}<a href="{{.OpenURL}}" target="_blank" rel="noopener noreferrer">外部打开</a>{{end}}
   {{end}}
  {{end}}
  </div>
 </div>
{{else}}
 <p>没有找到匹配的结果。</p>
{{end}}
<div class="pager">
 {{if .HasPrev}}<a href="/search?q={{.Query | urlquery}}&dir={{.Dir | urlquery}}&sort={{.Sort}}{{if .Desc}}&desc=1{{end}}&after={{.After}}&before={{.Before}}&page={{sub .Page 1}}">← 上一页</a>{{end}}
 <span class="meta">第 {{.Page}} / {{.Pages}} 页</span>
 {{if .HasNext}}<a href="/search?q={{.Query | urlquery}}&dir={{.Dir | urlquery}}&sort={{.Sort}}{{if .Desc}}&desc=1{{end}}&after={{.After}}&before={{.Before}}&page={{add .Page 1}}">下一页 →</a>{{end}}
</div>
 </main>
</div>
{{template "foot" .}}
{{end}}

{{define "view"}}
{{template "head" .}}
<p class="toolbar"><a href="/">首页</a> · <button class="directory-link" type="button" data-directory="">根目录</button>{{if .Parent}} · <button class="directory-link" type="button" data-directory="{{.Parent}}">上级目录</button>{{end}} · <a href="javascript:history.back()">返回</a></p>
<div class="layout">
 {{template "sidebar" .Tree}}
 <div class="main">
  <div class="document-heading document-reading-header"><div class="breadcrumbs">
   <button class="directory-link" type="button" data-directory="">根目录</button>
   {{range .Breadcrumbs}} / <button class="directory-link" type="button" data-directory="{{.RelPath}}">{{.Name}}</button>{{end}} / <span>{{.Title}}</span>
   </div><div class="document-actions">{{if .CanTransfer}}<button type="button" class="primary" data-transfer-kind="copy" data-document-path="{{.DocumentPath}}" disabled>转入 Draftnote 编辑</button>{{end}}{{if .CanDelete}}<button type="button" class="danger" data-transfer-kind="delete" data-document-path="{{.DocumentPath}}" disabled>删除文档</button>{{end}}</div></div>
  <div class="reading-grid">
    <article class="wiki-body" data-readonly-render{{if .FontSize}} style="font-size:{{.FontSize}}px"{{end}}>{{.Body}}</article>
   {{template "toc" .TOC}}
  </div>
 </div>
</div>
{{template "wiki-assets" .}}
{{template "foot" .}}
{{end}}

{{define "preview"}}
{{template "html-head" .}}
<body>
<div class="preview-page">
 <main class="main">
<div class="hitnav">
 <span>匹配 <b id="hit-cur">{{if gt .HitCount 0}}1{{else}}0{{end}}</b> / {{.HitCount}}</span>
 {{if gt .HitCount 0}}
 <button type="button" id="hit-prev">↑ 上一个</button>
 <button type="button" id="hit-next">↓ 下一个</button>
 {{end}}
</div>
<h1>{{.Title}}</h1>
<div class="reading-grid">
 <article class="wiki-body preview-body" id="preview-body"{{if .FontSize}} style="font-size:{{.FontSize}}px"{{end}}>{{.Body}}</article>
 {{template "toc" .TOC}}
</div>
  </main>
</div>
<nav class="position-rail" id="find-scrollbar" aria-label="匹配位置" hidden></nav>
<script>
(function(){
 var body = document.getElementById('preview-body');
 var marks = Array.from(body.querySelectorAll('mark[data-idx]'));
 var rail = document.getElementById('find-scrollbar');
 if(!marks.length) return;
 marks.forEach(function(m){ m.id = 'hit-' + m.getAttribute('data-idx'); });
 var cur = 0;
 var curLabel = document.getElementById('hit-cur');
 var ticks = marks.map(function(mark, index){
  var tick = document.createElement('button');
  tick.type = 'button';
  tick.className = 'find-tick';
  tick.title = '第 ' + (index + 1) + ' 个匹配';
  tick.setAttribute('aria-label', tick.title);
  tick.addEventListener('click', function(){ show(index); });
  rail.appendChild(tick);
  return tick;
 });
 rail.hidden = false;
 function show(i){
  if(i<0) i=0; if(i>=marks.length) i=marks.length-1;
  marks[cur].classList.remove('current');
  cur = i;
  marks[cur].classList.add('current');
  ticks.forEach(function(tick, index){
   tick.classList.toggle('current', index === cur);
   tick.setAttribute('aria-current', index === cur ? 'true' : 'false');
  });
  if(curLabel) curLabel.textContent = (cur+1);
  marks[cur].scrollIntoView({behavior:'smooth', block:'center'});
 }
 var layoutPending = false;
 function scheduleLayout(){
  if (layoutPending) return;
  layoutPending = true;
  requestAnimationFrame(function(){
   layoutPending = false;
   var height = document.documentElement.scrollHeight || 1;
   var available = Math.max(0, rail.clientHeight - 3);
   marks.forEach(function(mark, index){
    var rect = mark.getBoundingClientRect();
    var ratio = (rect.top + scrollY + rect.height / 2) / height;
    ticks[index].style.top = Math.max(0, Math.min(1, ratio)) * available + 'px';
   });
  });
 }
 addEventListener('resize', scheduleLayout);
 addEventListener('load', scheduleLayout);
 if (window.ResizeObserver) new ResizeObserver(scheduleLayout).observe(body);
 if (document.fonts) document.fonts.ready.then(scheduleLayout);
 var m = location.hash.match(/^#hit-(\d+)$/);
 var start = m ? parseInt(m[1],10) : 0;
 scheduleLayout();
 show(start);
 var prev = document.getElementById('hit-prev');
 var next = document.getElementById('hit-next');
 if(prev) prev.addEventListener('click', function(){ show(cur-1); });
  if(next) next.addEventListener('click', function(){ show(cur+1); });
 })();
</script>
{{template "lexicon-script" .}}
</body>
</html>
{{end}}

{{define "toc"}}
{{if .}}<nav class="toc" aria-label="页内目录">
 <strong>本页内容</strong>
 <ul>{{range .}}<li style="margin-left:{{mul (sub .Level 1) 8}}px"><a href="#{{.ID}}">{{.Text}}</a></li>{{end}}</ul>
</nav>{{end}}
{{end}}

{{define "settings"}}
{{template "head" .}}
<main class="settings-page">
<h1>设置</h1>
<p class="settings-intro">搜索与阅读偏好保存在当前浏览器；Draftnote 接入配置保存在服务端。</p>
<nav class="settings-nav" aria-label="设置分区">
 <a href="#search-preferences">搜索偏好</a>
 <a href="#reading-display">阅读与显示</a>
 <a href="#advanced-settings">高级设置</a>
  <a href="#draftnote-config">Draftnote 配置</a>
</nav>
<form action="/set" method="post">
<section class="settings-section" id="search-preferences" aria-labelledby="search-preferences-title">
 <h2 id="search-preferences-title">搜索偏好</h2>
 <div class="settings-grid">
  <div class="setting-field">
   <label for="perpage">每页结果数</label>
   <input id="perpage" type="number" name="perpage" min="0" value="{{.Cfg.PerPage}}" aria-describedby="perpage-help">
   <p class="meta" id="perpage-help">0 表示不分页。</p>
  </div>
  <div class="setting-field">
   <label for="maxresults">最大结果数</label>
   <input id="maxresults" type="number" name="maxresults" min="0" value="{{.Cfg.MaxResults}}" aria-describedby="maxresults-help">
   <p class="meta" id="maxresults-help">0 表示不限。</p>
  </div>
  <div class="setting-field">
   <label for="sort">默认排序</label>
   <select id="sort" name="sort">
   {{$s := .Cfg.Sort}}
   {{range .Sorts}}<option value="{{.Value}}"{{if eq .Value $s}} selected{{end}}>{{.Label}}</option>{{end}}
   </select>
  </div>
  <div class="setting-field">
   <label class="check-label" for="desc"><input id="desc" type="checkbox" name="desc" value="1"{{if .Cfg.Desc}} checked{{end}}> 默认降序</label>
  </div>
  <div class="setting-field">
   <label class="check-label" for="nostem"><input id="nostem" type="checkbox" name="nostem" value="1"{{if .Cfg.NoStem}} checked{{end}}> 禁用词干扩展</label>
  </div>
  <div class="setting-field">
   <label class="check-label" for="collapse"><input id="collapse" type="checkbox" name="collapse" value="1"{{if .Cfg.Collapse}} checked{{end}}> 折叠重复文档</label>
  </div>
 </div>
</section>
<section class="settings-section" id="reading-display" aria-labelledby="reading-display-title">
 <h2 id="reading-display-title">阅读与显示</h2>
 <div class="settings-grid">
  <div class="setting-field">
   <label for="title_link">点击标题动作</label>
   <select id="title_link" name="title_link">
   {{$t := .Cfg.TitleLink}}
   <option value="view"{{if eq $t "view"}} selected{{end}}>阅读</option>
   <option value="preview"{{if eq $t "preview"}} selected{{end}}>高亮预览（新标签页）</option>
   <option value="download"{{if eq $t "download"}} selected{{end}}>下载</option>
   <option value="open"{{if eq $t "open"}} selected{{end}}>外部打开（无有效映射时阅读）</option>
   </select>
  </div>
  <div class="setting-field">
   <label for="dirdepth">文件夹下拉层数</label>
   <input id="dirdepth" type="number" name="dirdepth" min="1" value="{{.Cfg.DirDepth}}">
  </div>
  <div class="setting-field">
   <label for="fontsize">内容字号（px）</label>
   <input id="fontsize" type="number" name="fontsize" min="0" max="32" value="{{.Cfg.FontSize}}" aria-describedby="fontsize-help">
   <p class="meta" id="fontsize-help">0 为默认（正文 16px，高亮预览 18px），可填 12–32。</p>
  </div>
  <div class="setting-field settings-wide">
   <label for="timefmt">时间格式</label>
   <input id="timefmt" type="text" name="timefmt" value="{{.Cfg.TimeFmt}}">
  </div>
 </div>
</section>
<section class="settings-section" id="advanced-settings" aria-labelledby="advanced-settings-title">
 <h2 id="advanced-settings-title">高级设置</h2>
 <div class="settings-grid">
  <div class="setting-field settings-wide">
   <label for="csvfields">CSV 字段</label>
   <input id="csvfields" type="text" name="csvfields" value="{{.Cfg.CSVFields}}" aria-describedby="csvfields-help">
   <p class="meta" id="csvfields-help">{{.Fields}}</p>
  </div>
  <div class="settings-wide">
   <h3>路径重写（mounts）</h3>
   <p class="meta" id="mounts-help">把本地路径（<code>file://</code>）映射成可浏览的 URL，用于“外部打开”链接。</p>
  </div>
  {{range .Mounts}}
   <div class="setting-field settings-wide">
    <label for="mount_{{.CookieID}}">{{.Dir}}</label>
    <input id="mount_{{.CookieID}}" type="text" name="mount_{{.CookieID}}" value="{{.Value}}" placeholder="file://{{.Dir}}" aria-describedby="mounts-help">
   </div>
  {{else}}
   <p class="meta settings-wide">（无 topdirs）</p>
  {{end}}
 </div>
</section>
<div class="settings-actions"><button class="primary" type="submit">保存偏好</button><a href="/">返回文档</a></div>
</form>
{{template "draftnote-settings" .}}
</main>
{{template "foot" .}}
{{end}}

{{define "jtreenode"}}
<ul>
 {{range .Children}}
  {{if .IsNote}}
   <li><a data-document="{{.ID}}" href="/jnote?id={{.ID | urlquery}}">{{.Name}}</a></li>
  {{else}}
   <li><details data-path="{{.ID}}"><summary>{{.Name}}</summary>
    <a class="meta" href="/jbrowse?f={{.ID | urlquery}}">（打开笔记本）</a>
    {{template "jtreenode" .}}
   </details></li>
  {{end}}
 {{end}}
</ul>
{{end}}

{{define "jsidebar"}}
<div class="sidebar">
  <div class="sidebar-content">
 <h3><a href="/jbrowse">笔记本</a></h3>
  <div class="tree" data-nav-tree="joplin">
  {{if .}}{{template "jtreenode" .}}{{else}}<p class="meta">（空）</p>{{end}}
  </div>
  </div>
</div>
{{end}}

{{define "jnote"}}
{{template "head" .}}
<p class="toolbar"><a href="/">首页</a> · <a href="/jbrowse">笔记本</a> · <a href="javascript:history.back()">返回</a></p>
<div class="layout">
 {{template "jsidebar" .Tree}}
 <div class="main">
  <div class="breadcrumbs">
   <a href="/jbrowse">笔记本</a>
   {{range .Crumbs}} / <a href="/jbrowse?f={{.ID | urlquery}}">{{.Name}}</a>{{end}}
  </div>
  <h1>{{.Title}}</h1>
  {{if .Author}}<p class="meta">{{.Author}}</p>{{end}}
  <div class="reading-grid">
   <article class="wiki-body"{{if .FontSize}} style="font-size:{{.FontSize}}px"{{end}}>{{.Body}}</article>
   {{template "toc" .TOC}}
  </div>
 </div>
</div>
{{template "foot" .}}
{{end}}

{{define "jbrowse"}}
{{template "head" .}}
<p class="toolbar"><a href="/">首页</a> · <a href="/jbrowse">笔记本</a></p>
<div class="layout">
 {{template "jsidebar" .Tree}}
 <div class="main">
  <div class="breadcrumbs">
   <a href="/jbrowse">笔记本</a>
   {{range .Crumbs}} / <a href="/jbrowse?f={{.ID | urlquery}}">{{.Name}}</a>{{end}}
  </div>
  <h1>{{.Title}}</h1>
  <ul class="listing">
   {{range .Rows}}
    {{if .IsNotebook}}
     <li class="dir"><a href="/jbrowse?f={{.ID | urlquery}}">{{.Name}}</a></li>
    {{else}}
     <li class="file"><a href="/jnote?id={{.ID | urlquery}}">{{.Name}}</a></li>
    {{end}}
   {{else}}
    <li class="meta">（空）</li>
   {{end}}
  </ul>
 </div>
</div>
{{template "foot" .}}
{{end}}

{{define "osd"}}<?xml version="1.0" encoding="UTF-8"?>
<OpenSearchDescription xmlns="http://a9.com/-/spec/opensearch/1.1/">
 <ShortName>Wiki 搜索</ShortName>
 <Description>Recoll wiki full-text search</Description>
 <InputEncoding>UTF-8</InputEncoding>
 <Url type="text/html" method="get" template="{{.Base}}/search?q={searchTerms}"/>
</OpenSearchDescription>
{{end}}
`
