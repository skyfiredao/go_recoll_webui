package render

import (
	"os"
	"strings"
	"testing"
)

func TestRenderMarkdown(t *testing.T) {
	doc, err := renderMarkdown([]byte("# Hi\n\nsome **bold** text"), "/wiki/foo.md")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "foo" {
		t.Errorf("Title = %q, want foo", doc.Title)
	}
	if !strings.Contains(doc.HTML, "<strong>bold</strong>") {
		t.Errorf("markdown not rendered: %q", doc.HTML)
	}
}

func TestDocumentSummary(t *testing.T) {
	long := "正文🙂" + strings.Repeat("中", 97)
	for _, tc := range []struct{ name, body, want string }{
		{"inline formatting", `<p>中<strong>文</strong>&amp;🙂</p><p>第二段<br>第三段</p>`, "中文&🙂 第二段 第三段"},
		{"semantic blocks", `<article>首段</article><section>次段</section><dl><dt>名称</dt><dd>说明</dd></dl>`, "首段 次段 名称 说明"},
		{"hidden text", `<style>不要显示</style><script>不要显示</script><p>正文</p>`, "正文"},
		{"unicode limit", "<p>" + long + "尾部</p>", long},
		{"short body", "<p>短文</p>", "短文"},
		{"escaped text", "<p>&lt;img src=x&gt; &amp; 正文</p>", "<img src=x> & 正文"},
		{"empty body", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := &Document{HTML: tc.body}
			if got := doc.Summary(); got != tc.want {
				t.Errorf("summary = %q, want %q", got, tc.want)
			}
		})
	}
	doc, err := RenderMarkdownString("# 标题\n\n正文 **加粗** 与 [链接](https://example.test)", "metadata title")
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.Summary(); got != "标题 正文 加粗 与 链接" {
		t.Errorf("Markdown summary = %q", got)
	}
}

func TestConvertedMarkdownTablesRemainTables(t *testing.T) {
	doc,err:=RenderMarkdownString("| 项目 | 值 |\n| --- | --- |\n| A | B |\n\n~~删除线~~","转换文档")
	if err!=nil {t.Fatal(err)}
	if !strings.Contains(doc.HTML,"<table>") || !strings.Contains(doc.HTML,"<del>删除线</del>") {t.Fatalf("converted Markdown lost its structure: %s",doc.HTML)}
}

func TestRenderJoplinHTML(t *testing.T) {
	src := `<!DOCTYPE html><html><head><title>012 大柴胡汤</title>
<style>body{color:red}</style></head><body>
<div class="exported-note"><div class="exported-note-title">012 大柴胡汤</div>
<div id="rendered-md"><p>大柴胡汤加减</p><p>正文内容</p></div></div>
</body></html>`
	doc, err := renderJoplinHTML([]byte(src), "/wiki/012 大柴胡汤.html")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "012 大柴胡汤" {
		t.Errorf("Title = %q", doc.Title)
	}
	if !strings.Contains(doc.HTML, "大柴胡汤加减") || !strings.Contains(doc.HTML, "正文内容") {
		t.Errorf("body not extracted: %q", doc.HTML)
	}
	// The <style> boilerplate must NOT leak into the extracted fragment.
	if strings.Contains(doc.HTML, "color:red") {
		t.Errorf("boilerplate leaked into fragment: %q", doc.HTML)
	}
}

func TestRenderJoplinFallbackBody(t *testing.T) {
	src := `<html><head><title>T</title></head><body><p>no marker here</p></body></html>`
	doc, err := renderJoplinHTML([]byte(src), "/wiki/x.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc.HTML, "no marker here") {
		t.Errorf("fallback body extraction failed: %q", doc.HTML)
	}
}

func TestAddHeadingAnchorsAndTOC(t *testing.T) {
	frag := `<h1>顶级</h1><p>x</p><h2>小节 A</h2><h2>小节 A</h2>`
	out, toc := addHeadingAnchors(frag)
	if len(toc) != 3 {
		t.Fatalf("TOC len = %d, want 3", len(toc))
	}
	if toc[0].Level != 1 || toc[0].Text != "顶级" {
		t.Errorf("toc[0] = %+v", toc[0])
	}
	// duplicate heading text must get distinct ids
	if toc[1].ID == toc[2].ID {
		t.Errorf("duplicate headings share id %q", toc[1].ID)
	}
	// ids must appear in the output HTML
	if !strings.Contains(out, `id="`+toc[0].ID+`"`) {
		t.Errorf("h1 id not injected: %q", out)
	}
}

func TestRenderFileMarkdownTOC(t *testing.T) {
	dir := t.TempDir()
	p := dir + "/doc.md"
	if err := os.WriteFile(p, []byte("# Title\n\n## Section\n\ntext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := RenderFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.TOC) != 2 {
		t.Fatalf("TOC = %+v", doc.TOC)
	}
	if !strings.Contains(doc.HTML, "id=") {
		t.Errorf("headings not anchored: %q", doc.HTML)
	}
}

func TestHeadingIDNoCollisionWithExisting(t *testing.T) {
	// Regression: generated ids must not collide with a slug that another
	// heading's text naturally produces. Headings "Intro", "Intro 1", "Intro".
	out, toc := addHeadingAnchors(`<h1>Intro</h1><h1>Intro 1</h1><h1>Intro</h1>`)
	seen := map[string]int{}
	for _, e := range toc {
		seen[e.ID]++
	}
	for id, n := range seen {
		if n > 1 {
			t.Errorf("duplicate id %q (x%d): %+v", id, n, toc)
		}
	}
	if strings.Count(out, `id="intro-1"`) > 1 {
		t.Errorf("HTML has duplicate id=intro-1: %s", out)
	}
}

func TestRewriteLocalImages(t *testing.T) {
	in := `<p><img src="../_resources/a%20b.png"><img src="img/c.jpg"><img src="https://example.com/d.png"><img src="data:image/png;base64,AA=="><img src="../../../outside.png"></p>`
	got := RewriteLocalImages(in, "notes/sub/doc.html")
	for _, want := range []string{
		`src="/raw?p=notes%2F_resources%2Fa+b.png"`,
		`src="/raw?p=notes%2Fsub%2Fimg%2Fc.jpg"`,
		`src="https://example.com/d.png"`,
		`src="data:image/png;base64,AA=="`,
		`src="../../../outside.png"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("RewriteLocalImages missing %s in %s", want, got)
		}
	}
}
