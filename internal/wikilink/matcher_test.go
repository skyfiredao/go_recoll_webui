package wikilink_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go_recoll_webui/internal/lexicon"
	"go_recoll_webui/internal/preview"
	"go_recoll_webui/internal/render"
	"go_recoll_webui/internal/wikilink"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func TestLinkUnique(t *testing.T) {
	m := wikilink.New([]lexicon.Rule{{ID: 123, Text: "桂枝汤", Targets: []lexicon.Document{{Path: "方剂/桂枝汤.md", Present: true}}}})
	got, err := m.Link("<p>桂枝汤。</p>", "current.md", true)
	want := `<p><a class="wiki-link" data-term-id="123" href="/view?p=%E6%96%B9%E5%89%82%2F%E6%A1%82%E6%9E%9D%E6%B1%A4.md" target="_blank" rel="noopener noreferrer">桂枝汤</a>。</p>`
	if err != nil || got != want {
		t.Fatalf("Link = %q, %v; want %q", got, err, want)
	}
}

func TestLinkInlineFormatting(t *testing.T) {
	m := wikilink.New([]lexicon.Rule{{ID: 1, Text: "桂枝汤", Targets: []lexicon.Document{{Path: "target.md", Present: true}}}})
	for _, tt := range []struct{ input, want string }{
		{`<p>桂枝<strong>汤</strong>。</p>`, `<p><a class="wiki-link" data-term-id="1" href="/view?p=target.md">桂枝<strong>汤</strong></a>。</p>`},
		{`<p><em>前桂</em><strong>枝<mark>汤</mark>后</strong></p>`, `<p><em>前</em><a class="wiki-link" data-term-id="1" href="/view?p=target.md"><em>桂</em><strong>枝<mark>汤</mark></strong></a><strong>后</strong></p>`},
		{`<p><strong>前桂枝汤后</strong></p>`, `<p><strong>前<a class="wiki-link" data-term-id="1" href="/view?p=target.md">桂枝汤</a>后</strong></p>`},
		{`<p>桂<em>枝</em>汤桂<strong>枝汤</strong></p>`, `<p><a class="wiki-link" data-term-id="1" href="/view?p=target.md">桂<em>枝</em>汤</a><a class="wiki-link" data-term-id="1" href="/view?p=target.md">桂<strong>枝汤</strong></a></p>`},
	} {
		t.Run(tt.input, func(t *testing.T) {
			got, err := m.Link(tt.input, "current.md", false)
			if err != nil || got != tt.want {
				t.Fatalf("Link = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestLinkSplitInlineWrappersKeepIDsUnique(t *testing.T) {
	m := wikilink.New([]lexicon.Rule{{ID: 1, Text: "桂枝汤", Targets: []lexicon.Document{{Path: "target.md", Present: true}}}})
	input := `<p><span id="start" class="tone">前桂</span>枝<em id="end" title="tail">汤后</em></p>`
	got, err := m.Link(input, "current.md", false)
	if err != nil {
		t.Fatal(err)
	}
	if textContent(t, got) != "前桂枝汤后" {
		t.Fatalf("visible text changed: %q", got)
	}
	for _, id := range []string{"start", "end"} {
		if count := strings.Count(got, `id="`+id+`"`); count != 1 {
			t.Errorf("id %q occurs %d times; want once: %s", id, count, got)
		}
	}
	want := `<p><span class="tone">前</span><a class="wiki-link" data-term-id="1" href="/view?p=target.md"><span id="start" class="tone">桂</span>枝<em id="end" title="tail">汤</em></a><em title="tail">后</em></p>`
	if got != want {
		t.Fatalf("formatting or original IDs changed: got %q; want %q", got, want)
	}
}

func TestLinkProtectedContentAndBoundaries(t *testing.T) {
	m := wikilink.New([]lexicon.Rule{
		{ID: 1, Text: "桂枝汤", Targets: []lexicon.Document{{Path: "target.md", Present: true}}},
		{ID: 2, Text: "桂汤", Targets: []lexicon.Document{{Path: "target.md", Present: true}}},
	})
	inputs := []string{
		`<a href="/old" title="桂枝汤">桂枝汤</a>`,
		`<button>桂枝汤</button><code>桂枝汤</code><pre>桂枝汤</pre>`,
		`<script>桂枝汤</script><style>桂枝汤</style><textarea>桂枝汤</textarea><title>桂枝汤</title>`,
		`<math><mi>桂枝汤</mi></math><svg><text>桂枝汤</text></svg>`,
		`<span title="桂枝汤" data-term="桂枝汤">普通文本</span>`,
		`<p>桂枝</p><p>汤</p><h2>桂枝</h2><p>汤</p>`,
		`<menu>桂枝</menu>汤`,
		`<search>桂枝</search>汤`,
		`<fieldset><legend>桂枝</legend>汤</fieldset>`,
		`<center>桂枝</center>汤`,
		`<dir>桂枝</dir>汤`,
		`桂<a href="/old">枝</a>汤`,
		`桂<code>枝</code>汤`,
		`桂<button>枝</button>汤`,
		`桂<br>枝汤`,
		`桂<img src="x" alt="枝">汤`,
		`桂<span class="math">枝</span>汤`,
		`<span class="katex">桂枝汤</span><span class="MathJax">桂枝汤</span>`,
	}
	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			got, err := m.Link(input, "current.md", false)
			if err != nil || got != input {
				t.Fatalf("protected input changed: %q, %v", got, err)
			}
		})
	}
}

func TestLinkASCIIWordBoundaries(t *testing.T) {
	m := wikilink.New([]lexicon.Rule{{ID: 1, Text: "aspirin", Targets: []lexicon.Document{{Path: "a.md", Present: true}}}})
	input := `aspirin aspirins preaspirin ASPIRIN Aspirin2 _aspirin aspirin_ (aSpIrIn) 药aspirin方`
	want := `<a class="wiki-link" data-term-id="1" href="/view?p=a.md">aspirin</a> aspirins preaspirin <a class="wiki-link" data-term-id="1" href="/view?p=a.md">ASPIRIN</a> Aspirin2 _aspirin aspirin_ (<a class="wiki-link" data-term-id="1" href="/view?p=a.md">aSpIrIn</a>) 药<a class="wiki-link" data-term-id="1" href="/view?p=a.md">aspirin</a>方`
	got, err := m.Link(input, "current.md", false)
	if err != nil || got != want {
		t.Fatalf("Link = %q, %v; want %q", got, err, want)
	}
	got, err = m.Link(`<p>pre<strong>aspirin</strong> aspirin<em>s</em></p>`, "current.md", false)
	if err != nil || strings.Contains(got, `wiki-link`) {
		t.Fatalf("inline formatting must not create word boundaries: %q, %v", got, err)
	}
}

func TestLinkTargetSelection(t *testing.T) {
	for _, tt := range []struct {
		name    string
		targets []lexicon.Document
		current string
		newTab  bool
		want    string
	}{
		{"self only", []lexicon.Document{{Path: "self.md", Present: true}}, "self.md", false, `<h2>桂枝汤</h2>`},
		{"absent", []lexicon.Document{{Path: "gone.md"}}, "self.md", false, `<h2>桂枝汤</h2>`},
		{"no targets", nil, "self.md", false, `<h2>桂枝汤</h2>`},
		{"dedup and self exclusion", []lexicon.Document{{Path: "self.md", Present: true}, {Path: "other.md", Present: true}, {Path: "other.md", Present: true}, {Path: "gone.md"}}, "self.md", false,
			`<h2><a class="wiki-link" data-term-id="123" href="/view?p=other.md">桂枝汤</a></h2>`},
		{"ambiguous", []lexicon.Document{{Path: "a.md", Present: true}, {Path: "b.md", Present: true}}, "self.md", false,
			`<h2><button type="button" class="wiki-link" data-term-id="123" data-source-path="self.md" data-new-tab="false" aria-haspopup="dialog">桂枝汤</button></h2>`},
		{"ambiguous new tab escaping", []lexicon.Document{{Path: "a.md", Present: true}, {Path: "b.md", Present: true}}, `folder/"<&'.md`, true,
			`<h2><button type="button" class="wiki-link" data-term-id="123" data-source-path="folder/&#34;&lt;&amp;&#39;.md" data-new-tab="true" aria-haspopup="dialog">桂枝汤</button></h2>`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := wikilink.New([]lexicon.Rule{{ID: 123, Text: "桂枝汤", Targets: tt.targets}})
			got, err := m.Link(`<h2>桂枝汤</h2>`, tt.current, tt.newTab)
			if err != nil || got != tt.want {
				t.Fatalf("Link = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestLinkLongestAliasesUnicodeAndDeterminism(t *testing.T) {
	m := wikilink.New([]lexicon.Rule{
		{ID: 1, Text: "桂枝", Targets: []lexicon.Document{{Path: "short.md", Present: true}}},
		{ID: 2, Text: "桂枝汤", Spellings: []string{"Gui Zhi Tang", "Σ", "K"}, Targets: []lexicon.Document{{Path: "long.md", Present: true}}},
		{ID: 3, Text: "桂枝汤", Targets: []lexicon.Document{{Path: "later.md", Present: true}}},
	})
	input := `<p>桂枝汤，桂枝；gUI zHI tANG；σ；ς；K；k。</p>`
	want := `<p><a class="wiki-link" data-term-id="2" href="/view?p=long.md">桂枝汤</a>，<a class="wiki-link" data-term-id="1" href="/view?p=short.md">桂枝</a>；<a class="wiki-link" data-term-id="2" href="/view?p=long.md">gUI zHI tANG</a>；<a class="wiki-link" data-term-id="2" href="/view?p=long.md">σ</a>；<a class="wiki-link" data-term-id="2" href="/view?p=long.md">ς</a>；<a class="wiki-link" data-term-id="2" href="/view?p=long.md">K</a>；<a class="wiki-link" data-term-id="2" href="/view?p=long.md">k</a>。</p>`
	for i := 0; i < 10; i++ {
		got, err := m.Link(input, "current.md", false)
		if err != nil || got != want {
			t.Fatalf("Link = %q, %v; want %q", got, err, want)
		}
		got, err = m.Link(got, "current.md", false)
		if err != nil || got != want {
			t.Fatalf("second Link must be idempotent: %q, %v", got, err)
		}
	}
}

func TestLinkEntitiesAndEscaping(t *testing.T) {
	m := wikilink.New([]lexicon.Rule{{ID: 7, Text: `A&B <C> "D"`, Targets: []lexicon.Document{{Path: `folder/a b"<&'.md`, Present: true}}}})
	got, err := m.Link(`<p>A&amp;B &lt;C&gt; &quot;D&quot;!</p>`, "current.md", false)
	want := `<p><a class="wiki-link" data-term-id="7" href="/view?p=folder%2Fa+b%22%3C%26%27.md">A&amp;B &lt;C&gt; &#34;D&#34;</a>!</p>`
	if err != nil || got != want {
		t.Fatalf("Link = %q, %v; want %q", got, err, want)
	}
}

func TestLinkSnapshotAndConcurrentUse(t *testing.T) {
	rules := []lexicon.Rule{{ID: 1, Text: "桂枝汤", Spellings: []string{"GZT"}, Targets: []lexicon.Document{{Path: "a.md", Present: true}}}}
	m := wikilink.New(rules)
	rules[0].Text, rules[0].Spellings[0], rules[0].Targets[0].Path = "changed", "changed", "changed"
	want := `<a class="wiki-link" data-term-id="1" href="/view?p=a.md">GZT</a>`
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				got, err := m.Link("GZT", "current.md", false)
				if err != nil || got != want {
					t.Errorf("Link = %q, %v; want %q", got, err, want)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestLinkEmptyIdentity(t *testing.T) {
	input := `<p title='unchanged'>&#x6842;<br>枝汤</p>`
	got, err := wikilink.New(nil).Link(input, "current.md", false)
	if err != nil || got != input {
		t.Fatalf("empty matcher changed fragment: %q, %v", got, err)
	}
}

func TestRenderedFragmentCanBeHighlighted(t *testing.T) {
	doc, err := render.RenderMarkdownString("# 桂枝汤\n\n桂枝**汤**。", "title")
	if err != nil {
		t.Fatal(err)
	}
	m := wikilink.New([]lexicon.Rule{{ID: 123, Text: "桂枝汤", Targets: []lexicon.Document{{Path: "a.md", Present: true}, {Path: "b.md", Present: true}}}})
	linked, err := m.Link(doc.HTML, "current.md", false)
	if err != nil {
		t.Fatal(err)
	}
	highlighted, err := preview.HighlightHTML(linked, []string{"桂枝", "汤"})
	want := "<h1 id=\"桂枝汤\"><button type=\"button\" class=\"wiki-link\" data-term-id=\"123\" data-source-path=\"current.md\" data-new-tab=\"false\" aria-haspopup=\"dialog\"><mark data-idx=\"0\">桂枝汤</mark></button></h1>\n<p><button type=\"button\" class=\"wiki-link\" data-term-id=\"123\" data-source-path=\"current.md\" data-new-tab=\"false\" aria-haspopup=\"dialog\"><mark data-idx=\"1\">桂枝</mark><strong><mark data-idx=\"2\">汤</mark></strong></button>。</p>\n"
	if err != nil || highlighted.HTML != want || highlighted.HitCount != 3 {
		t.Fatalf("HighlightHTML = %#v, %v; want %q and 3 hits", highlighted, err, want)
	}
}

func TestLinkInlineTextEqualToBlockTagName(t *testing.T) {
	m := wikilink.New([]lexicon.Rule{{ID: 1, Text: "p-53", Targets: []lexicon.Document{{Path: "a.md", Present: true}}}})
	got, err := m.Link(`<p><em>p</em>-53</p>`, "current.md", false)
	want := `<p><a class="wiki-link" data-term-id="1" href="/view?p=a.md"><em>p</em>-53</a></p>`
	if err != nil || got != want {
		t.Fatalf("Link = %q, %v; want %q", got, err, want)
	}
}

func TestRenderFileLinkLeavesSourceUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.md")
	source := "# 桂枝汤\n\n桂枝**汤**，桂枝汤。\n\n`桂枝汤`\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := render.RenderFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := wikilink.New([]lexicon.Rule{{ID: 1, Text: "桂枝汤", Targets: []lexicon.Document{{Path: "a.md", Present: true}}}})
	linked, err := m.Link(doc.HTML, "source.md", true)
	if err != nil || strings.Count(linked, `class="wiki-link"`) != 3 || !strings.Contains(linked, `<code>桂枝汤</code>`) {
		t.Fatalf("rendered linking = %q, %v; want three links and unchanged code", linked, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != source {
		t.Fatalf("source changed: %q, %v", after, err)
	}
}

func FuzzLinkPreservesText(f *testing.F) {
	for _, input := range []string{
		`<p>桂枝<strong>汤</strong>，GZT</p>`,
		`<em>桂</em><strong>枝汤桂</strong><em>枝汤</em>`,
		`<span><b>前桂</b>枝</span><em>汤后桂枝</em>汤`,
		`<p>桂<a href="/old">枝</a>汤</p>`,
		`<table><tr><td>桂枝汤</td><td>GZT</td></tr></table>`,
		`<p><mark>桂枝</mark>汤 &amp; 桂枝汤</p>`,
		`<a>桂枝汤<a>GZT</a>桂枝汤`,
	} {
		f.Add(input)
	}
	m := wikilink.New([]lexicon.Rule{{ID: 1, Text: "桂枝汤", Spellings: []string{"GZT"}, Targets: []lexicon.Document{{Path: "a.md", Present: true}}}})
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 16000 {
			t.Skip()
		}
		got, err := m.Link(input, "current.md", false)
		if err != nil {
			t.Fatal(err)
		}
		if textContent(t, got) != textContent(t, input) {
			t.Fatalf("text changed: input %q, output %q", input, got)
		}
		again, err := m.Link(got, "current.md", false)
		if err != nil || again != got {
			t.Fatalf("not idempotent: first %q, second %q, error %v", got, again, err)
		}
	})
}

func textContent(t *testing.T, fragment string) string {
	t.Helper()
	nodes, err := html.ParseFragment(strings.NewReader(fragment), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	return text.String()
}
