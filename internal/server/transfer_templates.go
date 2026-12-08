package server

const transferTemplates = `
{{define "wiki-assets"}}
<link rel="stylesheet" href="/draftnote/assets/wiki.css">
<script type="module" src="/draftnote/assets/wiki.js" data-wiki-module></script>
{{end}}
`
