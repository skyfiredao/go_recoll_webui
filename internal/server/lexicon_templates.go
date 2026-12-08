package server

const lexiconTemplates = `
{{define "dictionary"}}
{{template "head" .}}
<main class="lexicon-page">
 <h1>关键字词典</h1>
 <p class="meta">词条和别名由你手动维护，以 SQLite 为唯一数据源，不从文件名自动生成词条。文档目录自动收集标题和路径，正文仍来自原文件，不存入词典数据库。</p>
 {{if .Error}}<p class="notice error" role="alert">{{.Error}}</p>{{end}}
 {{if .Available}}
 <section class="settings-section" aria-labelledby="lexicon-catalog-title">
  <h2 id="lexicon-catalog-title">文档目录</h2>
  <p class="meta lexicon-stats">词条 {{.Stats.Terms}} · 已启用 {{.Stats.Enabled}} · 文档 {{.Stats.Documents}}{{if not .Stats.LastScan.IsZero}} · 上次扫描 {{.Stats.LastScan.Format "2006-01-02 15:04:05"}}{{else}} · 尚未扫描{{end}}</p>
  {{if .Stats.ScanError}}<p class="notice error" role="alert">扫描失败：{{.Stats.ScanError}}</p>{{end}}
  <form action="/dictionary/refresh" method="post"><button type="submit">重新扫描文档目录</button><p class="meta">只更新文档目录，不新增、修改或删除人工词条，也不修改原文件。</p></form>
 </section>
 <section class="settings-section lexicon-batch" id="batch-import" aria-labelledby="batch-import-title">
  <h2 id="batch-import-title">批量导入关键词</h2>
  <p class="meta">粘贴多行文本，每行一个关键词。空行忽略、两端空白去除；新词默认启用并自动匹配。别名和绑定关系仍在词条中手工修改。</p>
  <form action="/dictionary/import" method="post">
   <label for="batch-words">关键词（每行一个）</label>
   <textarea id="batch-words" name="words" rows="6" placeholder="桂枝&#10;白芍&#10;甘草" required>{{if .Import}}{{.Import.Text}}{{end}}</textarea>
   <button type="submit" name="action" value="preview">预览导入</button>
  </form>
  {{if .Import}}
   {{if .Import.Done}}<p class="notice" role="status">已导入 {{.Import.Result.Imported}} 个新词条，跳过 {{len .Import.Result.Skipped}} 行重复项。原有词条配置未改变。</p>
   {{else}}
   <div id="import-preview">
    <h3>导入预览</h3>
    <p class="meta">新增 {{len .Import.Result.New}} · 重复跳过 {{len .Import.Result.Skipped}} · 别名冲突 {{len .Import.Result.Conflicts}} · 无效 {{len .Import.Result.Invalid}}</p>
    <p class="meta">重复项不会覆盖原有别名、启用状态或人工绑定；别名冲突或无效行需要修正后再导入。</p>
    <ul class="import-lines">
     {{range .Import.Result.New}}<li>第 {{.Line}} 行：{{.Text}} <span class="meta">新增</span></li>{{end}}
     {{range .Import.Result.Skipped}}<li>第 {{.Line}} 行：{{.Text}} <span class="meta">{{.Reason}}</span></li>{{end}}
     {{range .Import.Result.Conflicts}}<li class="lexicon-missing">第 {{.Line}} 行：{{.Text}} · {{.Reason}}</li>{{end}}
     {{range .Import.Result.Invalid}}<li class="lexicon-missing">第 {{.Line}} 行：{{.Text}} · {{.Reason}}</li>{{end}}
    </ul>
    {{if .Import.Result.CanImport}}<form action="/dictionary/import" method="post" id="confirm-import">
     <textarea name="words" hidden>{{.Import.Text}}</textarea>
     <button class="primary" type="submit" name="action" value="confirm">确认导入 {{len .Import.Result.New}} 个新词条</button>
    </form>{{else}}<p class="meta">没有可确认导入的新词条，请修改上方文本后重新预览。</p>{{end}}
   </div>
   {{end}}
  {{end}}
 </section>
 <div class="lexicon-columns">
  <section class="settings-section" aria-labelledby="lexicon-terms-title">
    <div class="lexicon-section-heading"><h2 id="lexicon-terms-title">人工词条</h2><a href="/dictionary">新增词条</a></div>
    <label for="lexicon-term-search" class="meta">过滤词条或别名</label>
    <input id="lexicon-term-search" type="search" placeholder="输入关键词…" aria-controls="lexicon-terms" autocomplete="off">
    <ul class="lexicon-terms" id="lexicon-terms">
    {{range .Terms}}<li data-term-words="{{.Text}}{{range .Aliases}}&#10;{{.}}{{end}}"><a href="/dictionary?id={{.ID}}"{{if eq .ID $.Edit.ID}} aria-current="page"{{end}}><strong>{{.Text}}</strong><span class="meta">{{if .Enabled}}已启用{{else}}已停用{{end}} · {{if eq .Mode "manual"}}手动绑定{{else}}自动匹配{{end}}</span>{{if .Aliases}}<span class="meta">别名：{{range $i, $alias := .Aliases}}{{if $i}}、{{end}}{{$alias}}{{end}}</span>{{end}}</a></li>{{else}}<li class="meta">还没有词条，请在右侧新增。</li>{{end}}
    </ul>
    <p id="lexicon-term-empty" class="meta" role="status" hidden>没有匹配的词条。</p>
  </section>
  <section class="settings-section" aria-labelledby="lexicon-edit-title">
   <h2 id="lexicon-edit-title">{{if .Edit.ID}}编辑词条{{else}}新增词条{{end}}</h2>
   <form action="/dictionary/save" method="post" class="lexicon-edit">
    <input type="hidden" name="id" value="{{.Edit.ID}}">
    <div class="settings-grid">
     <div class="setting-field settings-wide"><label for="lexicon-text">词条</label><input id="lexicon-text" type="text" name="text" value="{{.Edit.Text}}" required></div>
     <div class="setting-field settings-wide"><label for="lexicon-aliases">别名（每行一个）</label><textarea id="lexicon-aliases" name="aliases" rows="3" aria-describedby="lexicon-alias-help">{{.AliasesText}}</textarea><p id="lexicon-alias-help" class="meta">只保存你填写的别名，不自动生成。</p></div>
     <div class="setting-field"><label class="check-label"><input type="checkbox" name="enabled" value="1"{{if .Edit.Enabled}} checked{{end}}>启用词条链接</label></div>
     <div class="setting-field"><label for="lexicon-mode">目标选择方式</label><select id="lexicon-mode" name="mode" aria-describedby="lexicon-mode-help"><option value="auto"{{if eq .Edit.Mode "auto"}} selected{{end}}>自动匹配</option><option value="manual"{{if eq .Edit.Mode "manual"}} selected{{end}}>仅手动绑定</option></select></div>
      <p id="lexicon-mode-help" class="meta settings-wide">自动模式按词条及别名匹配标题或文件名，忽略两端空白和数字前缀（可无空格）；词条后接标点、符号或括注也能命中，不匹配直接相连的文字后缀。原名和路径保留。手动模式只使用勾选的文档，不合并自动结果；自动模式不使用手动绑定。</p>
      <fieldset id="lexicon-manual-targets" class="lexicon-target-field settings-wide"{{if ne .Edit.Mode "manual"}} hidden{{end}}>
      <legend>手动绑定文档</legend>
      <label for="lexicon-target-search" class="meta">筛选标题或完整相对路径</label>
      <input id="lexicon-target-search" type="search" placeholder="搜索文档…" aria-controls="lexicon-document-choices" autocomplete="off">
      <p class="meta">筛选只隐藏选项，不取消勾选。缺失绑定会保留，可取消勾选后保存，再选择正确文档修复。</p>
      <div id="lexicon-document-choices" class="lexicon-document-choices">
      {{range .Documents}}<label class="lexicon-document-choice"><input type="checkbox" name="targets" value="{{.Path}}"{{if .Selected}} checked{{end}}><span><span class="lexicon-document-title">{{.Title}}</span><span class="meta lexicon-path">{{.Path}}</span>{{if not .Present}}<span class="lexicon-missing">文档缺失（保留的绑定）</span>{{end}}</span></label>{{else}}<p class="meta">目录中还没有文档，请先扫描。</p>{{end}}
      </div>
      <p id="lexicon-filter-empty" class="meta" role="status" hidden>没有匹配的文档。已勾选的隐藏选项仍会保存。</p>
     </fieldset>
    </div>
    <div class="settings-actions"><button class="primary" type="submit">保存词条</button>{{if .Edit.ID}}<a href="/dictionary">新增词条</a>{{end}}</div>
   </form>
   {{if .Edit.ID}}
   <section class="lexicon-effective" aria-labelledby="lexicon-effective-title"><h3 id="lexicon-effective-title">当前保存的目标</h3><p class="meta">根据已保存的选择方式显示；表单修改保存后生效。缺失文档不会成为可访问的链接目标。</p><ul class="lexicon-effective-targets">{{range .Edit.Targets}}<li><span>{{.Title}}</span><span class="meta lexicon-path">{{.Path}}</span>{{if not .Present}}<span class="lexicon-missing">文档缺失</span>{{end}}</li>{{else}}<li class="meta">没有可用目标。</li>{{end}}</ul></section>
   <form class="lexicon-delete" action="/dictionary/delete" method="post" data-confirm="确定删除此词条及其手动绑定关系？不会删除任何文档。"><input type="hidden" name="id" value="{{.Edit.ID}}"><button type="submit">删除词条</button><p class="meta">仅删除词条、别名及手动绑定关系，不删除原文档。</p></form>
   {{end}}
  </section>
 </div>
 {{else}}<p class="notice">词典未启用。启动时指定 -data-dir 应用数据目录后，才可保存词条并维护文档目录。</p>{{end}}
</main>
{{template "foot" .}}
{{end}}

{{define "lexicon-style"}}
<style>
 .lexicon-page{max-width:1180px;margin:0 auto;min-width:0}
 .lexicon-page h1{margin-bottom:12px}
 .lexicon-page>.meta{max-width:72em;margin-bottom:20px}
 .lexicon-columns{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,2fr);gap:20px;align-items:start}
 .lexicon-columns>*{min-width:0}
 .lexicon-page .settings-section{padding:20px}
 .lexicon-page .settings-section h2{margin-bottom:12px}
 .lexicon-batch form{display:flex;flex-direction:column;align-items:flex-start;gap:10px}
 .lexicon-batch textarea{width:100%;max-width:680px;min-width:0;box-sizing:border-box;font:inherit;line-height:1.6;border:1px solid #cbd5e1;border-radius:7px;padding:10px;background:var(--paper);color:var(--ink);resize:vertical}
 .import-lines{max-height:260px;overflow:auto;padding-left:22px;font-size:13px;overflow-wrap:anywhere}
 .lexicon-section-heading{display:flex;align-items:baseline;justify-content:space-between;gap:12px;flex-wrap:wrap;font-size:13px}
 .lexicon-terms,.lexicon-effective-targets{list-style:none;padding:0;margin:0}
  .lexicon-terms{max-height:70vh;overflow:auto}
  #lexicon-term-search{display:block;width:100%;min-width:0;box-sizing:border-box;margin:6px 0 10px}
 .lexicon-terms li{border-bottom:1px solid var(--line);overflow-wrap:anywhere}
 .lexicon-terms a{display:block;padding:10px 8px;border-radius:6px}
 .lexicon-terms a[aria-current=page]{background:#eaf0ff;box-shadow:inset 3px 0 var(--accent)}
 .lexicon-terms .meta{display:block}
 .lexicon-stats{font-variant-numeric:tabular-nums}
 .lexicon-edit .settings-grid{gap:14px 20px}
 .lexicon-edit textarea{font:inherit;line-height:1.6;border:1px solid #cbd5e1;border-radius:7px;padding:7px 10px;background:var(--paper);color:var(--ink);width:100%;max-width:520px;min-width:0;resize:vertical}
 .lexicon-edit textarea:focus-visible{outline:2px solid var(--accent);outline-offset:3px}
 .lexicon-edit input[type=text]{max-width:520px}
 .lexicon-edit .settings-actions{margin:18px 0}
 .lexicon-target-field{min-width:0;margin:0;padding:12px;border:1px solid var(--line);border-radius:8px}
 .lexicon-target-field legend{font-size:14px;font-weight:600;padding:0 4px}
 .lexicon-target-field>label{display:block}
 .lexicon-target-field input[type=search]{width:100%;max-width:520px;min-width:0}
 .lexicon-document-choices{max-height:290px;overflow:auto;overscroll-behavior:contain}
 .lexicon-document-choice{display:flex;align-items:flex-start;gap:9px;padding:8px 4px;border-top:1px solid var(--line);font-size:13px;cursor:pointer}
 .lexicon-document-choice[hidden]{display:none}
 .lexicon-document-choice input{flex:0 0 auto;margin:5px 0 0}
 .lexicon-document-choice>span{min-width:0}
 .lexicon-document-title,.lexicon-path{display:block;overflow-wrap:anywhere;white-space:normal}
 .lexicon-missing{display:block;color:#923c2e;font-size:12px;overflow-wrap:anywhere}
 .lexicon-effective{border-top:1px solid var(--line);padding-top:12px}
 .lexicon-effective-targets li{padding:6px 0;font-size:13px;overflow-wrap:anywhere}
 .lexicon-delete{margin-top:20px;padding-top:16px;border-top:1px solid #f1d2ca}
 .lexicon-delete button{color:#923c2e;background:#fff3f1;border-color:#d89b90}
 .lexicon-delete button:hover{background:#ffe5df;border-color:#923c2e}
 .wiki-link{color:var(--accent);font:inherit;letter-spacing:inherit;text-transform:inherit}
 button.wiki-link{display:inline;padding:0;margin:0;border:0;border-radius:0;background:none;font:inherit;letter-spacing:inherit;text-align:inherit;vertical-align:baseline;white-space:normal;text-decoration:underline dotted;text-underline-offset:.18em;cursor:pointer}
 button.wiki-link:hover,button.wiki-link[aria-expanded=true]{background:none;color:var(--accent);text-decoration-style:solid}
 .wiki-link-popover{position:fixed;z-index:60;width:26rem;max-width:calc(100vw - 24px);max-height:calc(100vh - 24px);overflow:auto;padding:12px;background:var(--paper);color:var(--ink);border:1px solid #b5c7e9;border-radius:10px;box-shadow:0 8px 28px #25324626;font-size:14px;line-height:1.6;overflow-wrap:anywhere}
 .wiki-link-popover-heading{display:flex;align-items:center;justify-content:space-between;gap:12px;margin-bottom:8px}
 .wiki-link-popover-heading strong{min-width:0}
 .wiki-link-popover-heading button{flex:0 0 auto;padding:3px 9px;font-size:12px}
 .wiki-link-popover-status{margin:8px 0;font-size:13px}
 .wiki-link-popover-list{list-style:none;padding:0;margin:0;max-height:min(280px,50vh);overflow:auto;overscroll-behavior:contain}
 .wiki-link-popover-list a{display:block;padding:9px 6px;border-top:1px solid var(--line);border-radius:4px}
 .wiki-link-popover-list a:hover{background:var(--wash);text-decoration:none}
 .wiki-link-popover-list .lexicon-path{font-size:12px;color:var(--muted)}
 @media(max-width:760px){.lexicon-columns{grid-template-columns:minmax(0,1fr)}.lexicon-terms{max-height:260px}.lexicon-page .settings-section{padding:16px}.lexicon-edit .settings-grid{grid-template-columns:minmax(0,1fr)}}
</style>
{{end}}

{{define "lexicon-script"}}
<script>
(function(){
 'use strict';
 var mode = document.getElementById('lexicon-mode');
 var manualTargets = document.getElementById('lexicon-manual-targets');
  if (mode && manualTargets) mode.addEventListener('change', function(){ manualTargets.hidden = mode.value !== 'manual'; });
  var termSearch = document.getElementById('lexicon-term-search');
  if (termSearch) {
   var terms = Array.from(document.querySelectorAll('#lexicon-terms li[data-term-words]'));
   var termEmpty = document.getElementById('lexicon-term-empty');
   termSearch.addEventListener('input', function(){
    var query = termSearch.value.trim().toLocaleLowerCase();
    var visible = 0;
    terms.forEach(function(term){
     term.hidden = term.dataset.termWords.toLocaleLowerCase().indexOf(query) === -1;
     if (!term.hidden) visible++;
    });
    termEmpty.hidden = visible !== 0 || query === '';
   });
  }
 var search = document.getElementById('lexicon-target-search');
 if (search) {
  var choices = Array.from(document.querySelectorAll('#lexicon-document-choices .lexicon-document-choice'));
  var empty = document.getElementById('lexicon-filter-empty');
  search.addEventListener('input', function(){
   var query = search.value.trim().toLocaleLowerCase();
   var visible = 0;
   choices.forEach(function(choice){
    choice.hidden = choice.textContent.toLocaleLowerCase().indexOf(query) === -1;
    if (!choice.hidden) visible++;
   });
   if (empty) empty.hidden = visible !== 0 || query === '';
  });
 }
 document.addEventListener('submit', function(event){
  var form = event.target;
  if (form instanceof HTMLFormElement && form.matches('.lexicon-delete[data-confirm]') && !window.confirm(form.dataset.confirm)) event.preventDefault();
 });
  var active = null;
  window.addEventListener('wiki:before-replace', function(){ closeChooser(false); });
 var frame = 0;
 function closeChooser(restoreFocus){
  if (!active) return;
  var trigger = active.trigger;
  active.popup.remove();
  active = null;
  trigger.setAttribute('aria-expanded', 'false');
  trigger.removeAttribute('aria-controls');
  if (restoreFocus && trigger.isConnected) trigger.focus({preventScroll:true});
 }
 function positionChooser(){
  if (!active) return;
  if (!active.trigger.isConnected) { closeChooser(false); return; }
  var popup = active.popup;
  var rect = active.trigger.getBoundingClientRect();
  var width = document.documentElement.clientWidth;
  var height = window.innerHeight;
  var leftEdge = 12;
  var rightEdge = width - 12;
  var article = active.trigger.closest('.wiki-body');
  if (article) {
   var bounds = article.getBoundingClientRect();
   var articleLeft = Math.max(leftEdge, bounds.left);
   var articleRight = Math.min(rightEdge, bounds.right);
   if (articleRight - articleLeft >= 240) { leftEdge = articleLeft; rightEdge = articleRight; }
  }
  popup.style.maxWidth = Math.max(0, rightEdge - leftEdge) + 'px';
  var popupRect = popup.getBoundingClientRect();
  var left = Math.max(leftEdge, Math.min(rect.left, rightEdge - popupRect.width));
  var top = rect.bottom + 8;
  if (top + popupRect.height > height - 12 && rect.top - popupRect.height - 8 >= 12) top = rect.top - popupRect.height - 8;
  top = Math.max(12, Math.min(top, height - popupRect.height - 12));
  popup.style.left = left + 'px';
  popup.style.top = top + 'px';
 }
 function schedulePosition(){
  if (!active || frame) return;
  frame = window.requestAnimationFrame(function(){ frame = 0; positionChooser(); });
 }
 function showChooser(trigger){
  closeChooser(false);
  var popup = document.createElement('div');
  popup.className = 'wiki-link-popover';
  popup.id = 'wiki-link-chooser';
  popup.setAttribute('role', 'dialog');
  popup.setAttribute('aria-labelledby', 'wiki-link-chooser-title');
  popup.tabIndex = -1;
  var heading = document.createElement('div');
  heading.className = 'wiki-link-popover-heading';
  var title = document.createElement('strong');
  title.id = 'wiki-link-chooser-title';
  title.textContent = '选择目标：' + trigger.textContent;
  var close = document.createElement('button');
  close.type = 'button';
  close.textContent = '关闭';
  close.setAttribute('aria-label', '关闭目标选择');
  close.addEventListener('click', function(){ closeChooser(false); });
  heading.append(title, close);
  var status = document.createElement('p');
  status.className = 'wiki-link-popover-status';
  status.setAttribute('role', 'status');
  status.textContent = '正在加载目标…';
  var list = document.createElement('ul');
  list.className = 'wiki-link-popover-list';
  popup.append(heading, status, list);
  document.body.appendChild(popup);
  var state = {trigger:trigger, popup:popup};
  active = state;
  trigger.setAttribute('aria-expanded', 'true');
  trigger.setAttribute('aria-controls', popup.id);
  positionChooser();
  popup.focus({preventScroll:true});
  popup.addEventListener('keydown', function(event){
   if (['ArrowDown','ArrowUp','Home','End'].indexOf(event.key) === -1) return;
   var links = Array.from(list.querySelectorAll('a'));
   if (!links.length) return;
   event.preventDefault();
   var index = links.indexOf(document.activeElement);
   if (event.key === 'Home') index = 0;
   else if (event.key === 'End') index = links.length - 1;
   else if (event.key === 'ArrowDown') index = (index + 1) % links.length;
   else index = index <= 0 ? links.length - 1 : index - 1;
   links[index].focus();
  });
  var params = new URLSearchParams({id:trigger.dataset.termId, source:trigger.dataset.sourcePath || ''});
  fetch('/links/targets?' + params.toString(), {headers:{Accept:'application/json'}})
   .then(function(response){
    if (!response.ok) throw new Error('Target request failed');
    return response.json();
   })
   .then(function(data){
    if (active !== state) return;
    if (!data || !Array.isArray(data.targets)) throw new Error('Invalid target response');
    var fragment = document.createDocumentFragment();
    data.targets.forEach(function(target){
     if (!target || typeof target.path !== 'string' || typeof target.title !== 'string' || typeof target.url !== 'string') throw new Error('Invalid target');
     var url = new URL(target.url, window.location.href);
     if (url.origin !== window.location.origin || (url.protocol !== 'http:' && url.protocol !== 'https:')) throw new Error('Invalid target URL');
     var item = document.createElement('li');
     var link = document.createElement('a');
     link.href = url.href;
     if (trigger.dataset.newTab === 'true') { link.target = '_blank'; link.rel = 'noopener noreferrer'; }
     var label = document.createElement('span');
     label.textContent = target.title;
     var path = document.createElement('span');
     path.className = 'lexicon-path';
     path.textContent = target.path;
     link.append(label, path);
     link.addEventListener('click', function(){ closeChooser(false); });
     item.appendChild(link);
     fragment.appendChild(item);
    });
    list.appendChild(fragment);
    status.textContent = data.targets.length ? '请选择文档' : '没有可用目标。';
    positionChooser();
    var first = list.querySelector('a');
    if (first && document.activeElement === popup) first.focus({preventScroll:true});
   })
   .catch(function(){
    if (active !== state) return;
    status.setAttribute('role', 'alert');
    status.textContent = '无法加载目标，请关闭后重新点击词条重试。';
    positionChooser();
   });
 }
 document.addEventListener('click', function(event){
  var target = event.target instanceof Element ? event.target : null;
  var trigger = target ? target.closest('button.wiki-link[data-term-id]') : null;
  if (trigger) {
   event.preventDefault();
   if (active && active.trigger === trigger) closeChooser(false);
   else showChooser(trigger);
   return;
  }
  if (active && !active.popup.contains(event.target)) closeChooser(false);
 });
 document.addEventListener('keydown', function(event){
  if (event.key === 'Escape' && active) { event.preventDefault(); closeChooser(true); }
 });
 window.addEventListener('resize', schedulePosition);
 window.addEventListener('scroll', schedulePosition, true);
})();
</script>
{{end}}
`
