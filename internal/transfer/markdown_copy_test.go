package transfer_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"go_recoll_webui/internal/transfer"
)

func TestCopyMarkdownResolvesSourceLinksWithoutChangingCode(t *testing.T) {
	c, b := fixture(t)
	if err := os.Mkdir(filepath.Join(c.DocumentsDir, "articles"), 0700); err != nil {
		t.Fatal(err)
	}
	source := "#  Source\n\n" +
		"[link](next.md) ![image](images/pic.png)\n" +
		"[angle](<next page.md#part> 'title') [nested](sub/a(b).md)\n" +
		"[external](https://example.com/next.md) ![remote](//example.com/pic.png) [mail](mailto:a@example.com) [anchor](#part)\n" +
		"[reference][shared] ![reference image][shared] [short] [collapsed][]\n\n" +
		"[shared]: next.md \"Shared title\"\n[short]: ../top.md\n[collapsed]: images/c.png\n\n" +
		"`[link](next.md)` ``![image](images/pic.png) `[short]` ``\n\n" +
		"```markdown\n[link](next.md) ![image](images/pic.png)\n[shared]: code.md\n```\n\n" +
		"~~~\n[short] [link](next.md)\n~~~\n\n" +
		"    [link](next.md) ![image](images/pic.png)\n\n" +
		"> [quote](next.md)\n\n- [list](next.md)\n"
	want := "#  Source\n\n" +
		"[link](/view?p=articles%2Fnext.md) ![image](/download?p=articles%2Fimages%2Fpic.png)\n" +
		"[angle](</view?p=articles%2Fnext+page.md#part> 'title') [nested](/view?p=articles%2Fsub%2Fa%28b%29.md)\n" +
		"[external](https://example.com/next.md) ![remote](//example.com/pic.png) [mail](mailto:a@example.com) [anchor](#part)\n" +
		"[reference](</view?p=articles%2Fnext.md> \"Shared title\") ![reference image](</download?p=articles%2Fnext.md> \"Shared title\") [short](</view?p=top.md>) [collapsed](</view?p=articles%2Fimages%2Fc.png>)\n\n" +
		"[shared]: next.md \"Shared title\"\n[short]: ../top.md\n[collapsed]: images/c.png\n\n" +
		"`[link](next.md)` ``![image](images/pic.png) `[short]` ``\n\n" +
		"```markdown\n[link](next.md) ![image](images/pic.png)\n[shared]: code.md\n```\n\n" +
		"~~~\n[short] [link](next.md)\n~~~\n\n" +
		"    [link](next.md) ![image](images/pic.png)\n\n" +
		"> [quote](/view?p=articles%2Fnext.md)\n\n- [list](/view?p=articles%2Fnext.md)\n"
	name := filepath.Join(c.DocumentsDir, "articles/source.md")
	if err := os.WriteFile(name, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	s := open(t, c)
	p, err := s.Prepare(context.Background(), transfer.Request{Kind: "copy", Path: "articles/source.md"})
	if err != nil {
		t.Fatal(err)
	}
	if !p.CanExecute || p.Title != "source" || len(p.Warnings) != 0 {
		t.Fatalf("preview: %+v", p)
	}
	r, err := s.Execute(context.Background(), p.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "complete" || len(b.created) != 1 {
		t.Fatalf("result: %+v creates=%d", r, len(b.created))
	}
	if got := b.created[0].Body; got != want {
		t.Errorf("copied Markdown:\ngot:\n%s\nwant:\n%s", got, want)
	}
	if got, err := os.ReadFile(name); err != nil || string(got) != source {
		t.Fatalf("original changed: %q, %v", got, err)
	}
}

func TestCopyMarkdownLinkSyntax(t *testing.T) {
	for _, tc := range []struct {
		name, source, want string
	}{
		{"escaped destination", `[escaped](a\(b\).md) [entity](a&amp;b.md)`, `[escaped](/view?p=articles%2Fa%28b%29.md) [entity](/view?p=articles%2Fa%26b.md)`},
		{"nested image", `[![alt](pic.png)](next.md)`, `[![alt](/download?p=articles%2Fpic.png)](/view?p=articles%2Fnext.md)`},
		{"nested label", `[outer [inner] tail](next.md)`, `[outer [inner] tail](/view?p=articles%2Fnext.md)`},
		{"undefined nested reference", `[outer [inner][missing] tail](next.md)`, `[outer [inner][missing] tail](/view?p=articles%2Fnext.md)`},
		{"nested label between links", `[first](one.md) [outer [inner] tail](two.md) ![last](pic.png)`, `[first](/view?p=articles%2Fone.md) [outer [inner] tail](/view?p=articles%2Ftwo.md) ![last](/download?p=articles%2Fpic.png)`},
		{"multiline container", "> [link](\n>   next.md\n>   'title'\n> )\r\n", "> [link](\n>   /view?p=articles%2Fnext.md\n>   'title'\n> )\r\n"},
		{"code in label", "[a `](` label](next.md) \\[not a link](next.md)", "[a `](` label](/view?p=articles%2Fnext.md) \\[not a link](next.md)"},
		{"external reference", "[web][ext]\n\n[ext]: https://example.com/x \"title\"\n", "[web][ext]\n\n[ext]: https://example.com/x \"title\"\n"},
		{"reference title", "[local]\n\n[local]: next.md 'a \"quote\" &amp; title'\n", "[local](</view?p=articles%2Fnext.md> \"a &#34;quote&#34; &amp; title\")\n\n[local]: next.md 'a \"quote\" &amp; title'\n"},
		{"reference title backslash", "[local]\n\n[local]: next.md \"trailing \\\\\"\n", "[local](</view?p=articles%2Fnext.md> \"trailing &#92;\")\n\n[local]: next.md \"trailing \\\\\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, b := fixture(t)
			if err := os.Mkdir(filepath.Join(c.DocumentsDir, "articles"), 0700); err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(c.DocumentsDir, "articles/source.md")
			if err := os.WriteFile(name, []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			s := open(t, c)
			p, err := s.Prepare(context.Background(), transfer.Request{Kind: "copy", Path: "articles/source.md"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.Execute(context.Background(), p.OperationID); err != nil {
				t.Fatal(err)
			}
			if len(b.created) != 1 || b.created[0].Body != tc.want {
				t.Fatalf("creates: %+v; want body %q", b.created, tc.want)
			}
			if got, err := os.ReadFile(name); err != nil || string(got) != tc.source {
				t.Fatalf("original changed: %q, %v", got, err)
			}
		})
	}
}
