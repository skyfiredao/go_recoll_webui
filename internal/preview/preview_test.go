package preview

import "testing"

func TestHighlightHTMLOnlyVisibleText(t *testing.T) {
	input := `<p title="桂枝汤">桂枝汤 &amp; <em>桂枝汤</em></p><style>.桂枝汤{}</style><script>let x='桂枝汤'</script><!--桂枝汤--><textarea>桂枝汤</textarea>`
	got, err := HighlightHTML(input, []string{"桂枝汤"})
	if err != nil {
		t.Fatal(err)
	}
	want := `<p title="桂枝汤"><mark data-idx="0">桂枝汤</mark> &amp; <em><mark data-idx="1">桂枝汤</mark></em></p><style>.桂枝汤{}</style><script>let x='桂枝汤'</script><!--桂枝汤--><textarea>桂枝汤</textarea>`
	if got.HitCount != 2 || got.HTML != want {
		t.Fatalf("highlighted HTML = %q (%d hits), want %q (2 hits)", got.HTML, got.HitCount, want)
	}
}

func TestHighlightBasic(t *testing.T) {
	r := Highlight("桂枝汤主之，桂枝证", []string{"桂枝"})
	if r.HitCount != 2 {
		t.Fatalf("HitCount = %d, want 2", r.HitCount)
	}
	want := `<mark data-idx="0">桂枝</mark>汤主之，<mark data-idx="1">桂枝</mark>证`
	if r.HTML != want {
		t.Errorf("HTML = %q\nwant %q", r.HTML, want)
	}
}

func TestHighlightEscapes(t *testing.T) {
	r := Highlight("a<b>&c foo", []string{"foo"})
	want := `a&lt;b&gt;&amp;c <mark data-idx="0">foo</mark>`
	if r.HTML != want {
		t.Errorf("HTML = %q\nwant %q", r.HTML, want)
	}
}

func TestHighlightCaseInsensitive(t *testing.T) {
	r := Highlight("Foo FOO foo", []string{"foo"})
	if r.HitCount != 3 {
		t.Errorf("HitCount = %d, want 3", r.HitCount)
	}
}

func TestHighlightOverlapMerge(t *testing.T) {
	// "abc" and "bcd" overlap on "bc" -> one merged span "abcd".
	r := Highlight("xabcdy", []string{"abc", "bcd"})
	if r.HitCount != 1 {
		t.Fatalf("HitCount = %d, want 1 (merged)", r.HitCount)
	}
	want := `x<mark data-idx="0">abcd</mark>y`
	if r.HTML != want {
		t.Errorf("HTML = %q\nwant %q", r.HTML, want)
	}
}

func TestHighlightNoTerms(t *testing.T) {
	r := Highlight("plain <text>", nil)
	if r.HitCount != 0 || r.HTML != "plain &lt;text&gt;" {
		t.Errorf("unexpected: %+v", r)
	}
}

func TestHighlightUnicodeCaseFoldOffsets(t *testing.T) {
	// Regression: ToLower can change byte length (U+212A -> "k"). Byte offsets
	// from the folded text must map back to original rune boundaries, never
	// splitting a multi-byte rune.
	r := Highlight("\u212A temp", []string{"temp"})
	for _, ru := range r.HTML {
		if ru == 0xFFFD {
			t.Fatalf("corrupt UTF-8 in highlight output: %q", r.HTML)
		}
	}
	if r.HitCount != 1 || r.HTML != "\u212A <mark data-idx=\"0\">temp</mark>" {
		t.Errorf("got %q (hits=%d)", r.HTML, r.HitCount)
	}
}
