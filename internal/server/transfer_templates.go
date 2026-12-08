package server

const transferTemplates = `
{{define "wiki-assets"}}{{if draftnoteAssetsEnabled}}
<link rel="stylesheet" href="/draftnote/assets/draftnote.css">
<script type="module" src="/draftnote/assets/wiki.js" data-wiki-module></script>
{{end}}{{end}}
`
