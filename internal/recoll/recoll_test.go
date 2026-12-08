package recoll

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestParseFOutput(t *testing.T) {
	// Build a line in fieldOrder: filename title url mtype fbytes author mtime abstract
	line := strings.Join([]string{
		b64("012 大柴胡汤.html"),
		b64("012 大柴胡汤"),
		b64("file:///wiki/012 大柴胡汤.html"),
		b64("text/html"),
		b64("20904"),
		b64("胡希恕"),
		b64("1788176833"),
		b64(""),  // ipath
		b64("3"), // collapsecount
		b64("摘要片段..."),
	}, " ") + " " // trailing space per spec

	// Second line has an empty abstract (consecutive spaces).
	line2 := strings.Join([]string{
		b64("x.md"),
		b64("X"),
		b64("file:///wiki/x.md"),
		b64("text/plain"),
		b64("10"),
		"", // empty author
		b64("0"),
		b64(""), // ipath
		b64(""), // collapsecount
		"",      // empty abstract
	}, " ") + " "

	in := bytes.NewBufferString(
		"Recoll query: Query(foo)\n" +
			"2 results\n" +
			line + "\n" +
			line2 + "\n")

	resp, err := parseFOutput(in)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Total != 2 {
		t.Errorf("Total = %d, want 2", resp.Total)
	}
	if len(resp.Results) != 2 {
		t.Fatalf("got %d results, want 2", len(resp.Results))
	}
	r0 := resp.Results[0]
	if r0.Filename != "012 大柴胡汤.html" || r0.Title != "012 大柴胡汤" {
		t.Errorf("r0 filename/title wrong: %+v", r0)
	}
	if r0.Mtype != "text/html" || r0.Size != 20904 || r0.Abstract != "摘要片段..." {
		t.Errorf("r0 fields wrong: %+v", r0)
	}
	if r0.Author != "胡希恕" || r0.Mtime != 1788176833 {
		t.Errorf("r0 author/mtime wrong: author=%q mtime=%d", r0.Author, r0.Mtime)
	}
	if r0.Collapse != 3 {
		t.Errorf("r0 collapsecount = %d, want 3", r0.Collapse)
	}
	if got := r0.Path(); got != "/wiki/012 大柴胡汤.html" {
		t.Errorf("Path() = %q", got)
	}
	if resp.Results[1].Abstract != "" {
		t.Errorf("r1 abstract should be empty, got %q", resp.Results[1].Abstract)
	}
}

func TestParseFOutputSkipsDiagnostics(t *testing.T) {
	line := strings.Join([]string{
		b64("a.md"), b64("A"), b64("file:///a.md"), b64("text/plain"), b64("5"), b64(""), b64("0"), b64(""), b64(""), b64(""),
	}, " ") + " "
	in := bytes.NewBufferString(
		":3:some diagnostic\n" +
			"Recoll query: Query(x)\n" +
			":3:another\n" +
			"1 results\n" +
			line + "\n")
	resp, err := parseFOutput(in)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Total != 1 || len(resp.Results) != 1 {
		t.Fatalf("diagnostics not skipped: total=%d results=%d", resp.Total, len(resp.Results))
	}
}

func TestBuildQueryString(t *testing.T) {
	cases := []struct {
		q    string
		opt  Options
		want string
	}{
		{"桂枝汤", Options{}, "桂枝汤"},
		{"桂枝汤", Options{Dir: "名家医案"}, `桂枝汤 dir:"名家医案"`},
		{"桂枝汤", Options{Dir: "<all>"}, "桂枝汤"},
		{"桂枝汤", Options{After: "2020-01-01", Before: "2030-01-01"}, "桂枝汤 date:2020-01-01/2030-01-01"},
		{"x", Options{After: "2020-01-01"}, "x date:2020-01-01/"},
		{"x", Options{Dir: "d", After: "2020-01-01", Before: "2021-01-01"}, `x date:2020-01-01/2021-01-01 dir:"d"`},
	}
	for _, c := range cases {
		if got := buildQueryString(c.q, c.opt); got != c.want {
			t.Errorf("buildQueryString(%q,%+v) = %q, want %q", c.q, c.opt, got, c.want)
		}
	}
}

func TestParseTotalLine(t *testing.T) {
	// First-page / -Q format carries the grand total.
	if n, ok := parseTotalLine("204 results (printing  25 max):"); !ok || n != 204 {
		t.Errorf("first-page format: got %d,%v want 204,true", n, ok)
	}
	if n, ok := parseTotalLine("204 results"); !ok || n != 204 {
		t.Errorf("-Q format: got %d,%v want 204,true", n, ok)
	}
	// Offset-page format does NOT carry the total -> must report ok=false so the
	// caller falls back to a count query (fixes the "page 2 shows 0" bug).
	if _, ok := parseTotalLine("Printing at most 154 results from first 25"); ok {
		t.Errorf("offset format should return ok=false (total not recoverable)")
	}
}
