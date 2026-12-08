package server

const draftnoteTemplates = `
{{define "draftnote-sidebar"}}
<div class="sidebar">
 <div class="sidebar-content">
 {{template "draftnote-tree" (dict "Groups" . "Loaded" true)}}
  {{template "files-tree" formalTree}}
 </div>
</div>
{{end}}

{{define "draftnote-tree"}}
 {{if draftnoteConfigured}}
 <div class="tree" data-nav-tree="draftnote"{{if not .Loaded}} data-draftnote-load="/draftnote/navigation"{{end}}>
   <ul><li class="source-entry"><details data-path="draftnote"{{if .Loaded}} open{{end}}><summary data-source="draftnote">Draftnote</summary>
   {{if .Loaded}}<ul>{{range .Groups}}<li><details data-path="{{.Key}}"{{if .Tag}} data-tag="{{.Tag}}"{{end}}><summary>{{.Label}} <span class="meta">{{len .Notes}}</span></summary>
   <ul>{{range .Notes}}<li><a href="/draftnote/note?id={{.ID | urlquery}}" data-document="{{.ID}}">{{if .Title}}{{.Title}}{{else}}{{.ID}}{{end}}</a></li>{{else}}<li class="meta">暂无笔记</li>{{end}}</ul>
   </details></li>{{end}}</ul>{{else}}<p class="meta" data-draftnote-status>展开后加载标签目录。</p>{{end}}
   </details></li></ul>
  </div>
 {{end}}
{{end}}

{{define "draftnote-settings"}}
<section class="settings-section" id="draftnote-config" aria-labelledby="draftnote-title">
 <h2 id="draftnote-title">Draftnote 接入</h2>
 <p class="meta">临时笔记独立保存，不加入正式文档目录或 Recoll 搜索。接入配置保存在服务端，不保存在浏览器 Cookie。</p>
 <p class="source-status">{{template "draftnote-status" (dict "State" .Draftnote "Error" (or .DraftnoteError .Draftnote.Error))}}</p>
 <p class="meta">兼容格式：<code>{{.Draftnote.SupportedFormat}}</code>。格式自动识别，不修改远端加密协议。</p>
 {{if .DraftnoteNotice}}<p class="notice">{{.DraftnoteNotice}}</p>{{end}}
 {{if .DraftnoteEnabled}}
 <form action="/draftnote/config" method="post" autocomplete="off">
  <div class="settings-grid">
   <div class="setting-field settings-wide"><label for="repo_url">Git 仓库地址</label><input id="repo_url" type="url" name="repo_url" value="{{.Draftnote.RepoURL}}" placeholder="https://github.com/owner/repository.git"><p class="meta">支持 HTTP/HTTPS；认证信息请填在下方，不要写进地址。</p></div>
   <div class="setting-field"><label for="branch">分支</label><input id="branch" type="text" name="branch" value="{{.Draftnote.Branch}}" required><p class="meta">Draftnote 默认分支为 draftnote。</p></div>
   <div class="setting-field"><label for="username">Git 用户名</label><input id="username" type="text" name="username" value="{{.Draftnote.Username}}" autocomplete="off"></div>
   <div class="setting-field"><label for="token">Git Token / 密码</label><input id="token" type="password" name="token" autocomplete="new-password"><p class="meta">{{if .Draftnote.HasToken}}已配置，留空保留。{{else}}尚未配置。{{end}}</p><label class="check-label"><input type="checkbox" name="clear_token" value="1">清除已保存凭证</label></div>
   <div class="setting-field"><label for="pin">解密 PIN</label><input id="pin" type="password" name="pin" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="new-password"><p class="meta">6 位数字。{{if .Draftnote.HasPIN}}已配置，留空保留。{{else}}加密笔记需要配置；明文笔记无需 PIN。{{end}}</p><label class="check-label"><input type="checkbox" name="clear_pin" value="1">清除已保存 PIN</label></div>
  </div>
  <div class="settings-actions"><button class="primary" type="submit">保存并连接</button><a href="/draftnote">进入临时笔记区</a></div>
 </form>
 {{else}}<p class="notice">启动时指定应用数据根目录（Docker 默认已启用），即可配置接入。</p>{{end}}
</section>
{{end}}

{{define "draftnote-status"}}
<span class="source-status-label">{{if eq .State.Status "ready"}}已同步 · {{.State.NoteCount}} 篇笔记{{else if eq .State.Status "error"}}同步失败{{else if eq .State.Status "not_synced"}}已配置，尚未同步{{else}}尚未配置{{end}}
{{if .State.Commit}}<span class="meta"> · 快照 <code>{{.State.Commit}}</code></span>{{end}}</span>
{{if .Error}}<span class="source-error" role="alert">{{.Error}}{{if .State.Commit}}；当前仍展示上次成功同步的快照。{{end}}</span>{{end}}
{{end}}

{{define "draftnote-list"}}
{{template "head" .}}
<div class="layout">{{template "draftnote-sidebar" .Nav}}
<main class="draftnote-page main">
 <div class="hero-label">Temporary notebook</div><h1>Draftnote 临时笔记</h1>
  <p class="meta">按左侧标签展开笔记。临时笔记独立保存，不参与正式文档全文搜索。</p>
 <p class="source-status">{{template "draftnote-status" (dict "State" .Draftnote "Error" (or .Error .Draftnote.Error))}}</p>
 {{if .CanSync}}<div class="settings-actions"><form action="/draftnote/sync" method="post"><button type="submit">立即同步</button></form></div>{{end}}
 {{range .Notes}}<article class="result">
  <div class="title"><a href="/draftnote/note?id={{.ID | urlquery}}">{{if .Title}}{{.Title}}{{else}}{{.ID}}{{end}}</a></div>
  <div class="meta">{{.Updated}} · {{.Format}}{{if .Trashed}} · 已在 Draftnote 回收站{{end}}{{range .Tags}} · #{{.}}{{end}}</div>
  {{if .Error}}<p class="notice error">{{.Error}}</p>{{end}}
  <div class="actions"><a href="/draftnote/note?id={{.ID | urlquery}}">阅读</a><a href="/draftnote/history?id={{.ID | urlquery}}">历史版本</a></div>
 </article>{{else}}<div class="welcome"><h2>还没有可展示的临时笔记</h2><p class="meta">在设置中连接 Draftnote Git 仓库，保存后会拉取一次；后续可手动同步。</p></div>{{end}}
</main>
</div>
{{template "foot" .}}
{{end}}

{{define "draftnote-note"}}
{{template "head" .}}
<div class="layout">{{template "draftnote-sidebar" .Nav}}
<main class="draftnote-page main">
  <div class="document-heading draftnote-reading-header"><div class="draftnote-reading-context"><p class="breadcrumbs"><a href="/draftnote">Draftnote 临时笔记</a>{{if .Note.ID}} / <a href="/draftnote/history?id={{.Note.ID | urlquery}}">历史版本</a>{{end}}</p>
   {{if .DeleteBase}}<form id="draftnote-tags" action="/draftnote/tags" method="post" aria-label="笔记标签"><input type="hidden" name="id" value="{{.Note.ID}}"><input type="hidden" name="base" value="{{.DeleteBase}}"><fieldset disabled><textarea name="tags" hidden>{{.TagsText}}</textarea><div id="tag-chips" class="tag-chips">{{range .Note.Tags}}<span class="tag-pill">{{.}}</span>{{end}}<input id="tag-input" type="text" placeholder="添加标签" autocomplete="off" aria-label="添加标签"></div></fieldset></form>{{else if .Note.Tags}}<div class="tag-chips draftnote-readonly-tags">{{range .Note.Tags}}<span class="tag-pill">{{.}}</span>{{end}}</div>{{end}}</div>
   {{if or .CanEdit .CanPublish .DeleteBase}}<div class="document-actions">{{if .CanEdit}}<a class="button primary" href="/draftnote/edit?id={{.Note.ID | urlquery}}">编辑笔记</a>{{end}}{{if .CanPublish}}<button type="button" class="primary" data-transfer-kind="publish" data-note-id="{{.Note.ID}}" disabled>发布</button>{{end}}{{if .DeleteBase}}<button type="button" class="danger" data-note-delete="{{.Note.ID}}" data-note-base="{{.DeleteBase}}" disabled>删除笔记</button>{{end}}</div>{{end}}</div>
   {{if .DeleteBase}}<p class="error" data-note-delete-status role="status" hidden></p>{{end}}
   {{if .DeleteBase}}<p id="draftnote-tags-status" class="error" role="status" hidden><span data-tags-error></span> <button type="submit" form="draftnote-tags">重试</button></p>{{end}}
 {{if .Revision}}<p class="notice">正在查看历史版本 <code>{{.Revision}}</code>，不会覆盖当前笔记。</p>{{end}}
 {{if .Error}}<p class="notice error" role="alert">{{.Error}}</p>{{else}}
   <div class="reading-grid"><article class="wiki-body" data-draftnote-render data-filetype="{{.Note.Filetype}}"{{if .FontSize}} style="font-size:{{.FontSize}}px"{{end}}><textarea class="draftnote-source" hidden>
{{.Note.Body}}</textarea>{{.Body}}</article>{{template "toc" .TOC}}</div>
 {{end}}
</main>
</div>
{{template "draftnote-assets" .}}
{{template "foot" .}}
{{end}}

{{define "draftnote-edit"}}
{{template "head" .}}
<div class="layout">{{template "draftnote-sidebar" .Nav}}
 <main class="draftnote-page main">
   <form id="draftnote-edit" action="/draftnote/save" method="post" data-filetype="{{.State.Note.Filetype}}" data-id="{{.State.Note.ID}}" aria-label="编辑笔记" aria-busy="true">
    <div class="document-heading draftnote-edit-header"><p class="breadcrumbs"><a href="/draftnote">Draftnote 临时笔记</a> / <a href="/draftnote/note?id={{.State.Note.ID | urlquery}}">阅读当前笔记</a></p><div class="document-actions"><button id="draftnote-preview-toggle" type="button" disabled>预览</button><button id="draftnote-save" class="primary" type="submit" disabled>保存</button><a id="draftnote-cancel" class="button" href="/draftnote/note?id={{.State.Note.ID | urlquery}}">取消</a></div></div>
   <input type="hidden" name="id" value="{{.State.Note.ID}}"><input type="hidden" name="base" value="{{.State.Base}}">
   <fieldset id="draftnote-edit-fields" disabled>
    <textarea name="tags" hidden>{{.TagsText}}</textarea>
     <div id="draftnote-editor-input"><textarea id="draftnote-body" name="body" rows="18" aria-label="笔记正文">
{{.State.Note.Body}}</textarea>
    <div id="draftnote-editor"></div></div>
    <article id="draftnote-editor-preview" class="wiki-body" hidden></article>
    </fieldset>
    <p id="draftnote-save-status" role="status">正在加载…</p>
   <div class="draftnote-edit-errors" role="alert"></div>
   <noscript><p class="source-error">编辑笔记需要启用 JavaScript；当前不能保存。</p></noscript>
  </form>
 </main>
</div>
{{template "draftnote-assets" .}}
{{template "foot" .}}
{{end}}

{{define "draftnote-assets"}}{{if draftnoteAssetsEnabled}}
<link rel="stylesheet" href="/draftnote/assets/draftnote.css">
<script type="module" src="/draftnote/assets/draftnote.js" data-draftnote-module></script>
{{end}}{{end}}

{{define "draftnote-history"}}
{{template "head" .}}
<div class="layout">{{template "draftnote-sidebar" .Nav}}
<main class="draftnote-page main">
 <p class="breadcrumbs"><a href="/draftnote">Draftnote 临时笔记</a> / <a href="/draftnote/note?id={{.ID | urlquery}}">当前笔记</a></p>
  <h1>笔记历史版本</h1>
 {{if .Error}}<p class="notice error" role="alert">{{.Error}}</p>{{else}}
  <section class="revision-body" data-draftnote-history data-id="{{.ID}}">
   <div id="rev-list" class="rev-list" role="listbox" aria-label="历史版本" tabindex="0">{{range .Revisions}}<button type="button" class="rev-item" role="option" aria-selected="false" data-sha="{{.SHA}}" data-date="{{.Date}}" title="{{.Subject}}" disabled>{{.Date}} {{printf "%.7s" .SHA}}</button>{{else}}<p class="rev-empty">没有历史记录。</p>{{end}}</div>
   <div id="rev-diff" class="rev-diff" aria-live="polite"></div>
  </section>
  <p class="toolbar"><a id="rev-open" hidden>查看此版本</a></p>
 {{end}}
</main>
</div>
{{template "draftnote-assets" .}}
{{template "foot" .}}
{{end}}

{{define "draftnote-compare"}}
{{template "head" .}}
<div class="layout">{{template "draftnote-sidebar" .Nav}}
<main class="draftnote-page main">
 <p class="breadcrumbs"><a href="/draftnote">Draftnote 临时笔记</a> / <a href="/draftnote/history?id={{.ID | urlquery}}">历史版本</a></p>
  <h1>历史版本比较</h1>
 {{if .Error}}<p class="notice error" role="alert">{{.Error}}</p>{{else}}
  <div class="rev-diff" data-draftnote-compare>{{if .Comparison.Diff}}{{range .DiffLines}}<div class="diff-line {{.Class}}">{{.Text}}</div>{{end}}{{else}}<p class="rev-empty">No changes in this version.</p>{{end}}</div>
 {{end}}
</main>
</div>
{{template "draftnote-assets" .}}
{{template "foot" .}}
{{end}}
`
