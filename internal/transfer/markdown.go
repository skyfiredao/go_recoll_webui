package transfer

import (
	"html"
	"net/url"
	"sort"
	"strings"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/parser"
	gmtext "github.com/yuin/goldmark/v2/text"
	"github.com/yuin/goldmark/v2/util"
)

type markdownLinkEdit struct {
	start, end int
	value      string
}

type copyLinkParser struct {
	parser.InlineParser
	edits map[ast.Node]markdownLinkEdit
	name  string
	warn  func(string)
}

func (p *copyLinkParser) CloseBlock(parent ast.Node, block gmtext.Reader, pc parser.Context) {
	if closer, ok := p.InlineParser.(parser.CloseBlocker); ok {
		closer.CloseBlock(parent, block, pc)
	}
}

func (p *copyLinkParser) Parse(parent ast.Node, block gmtext.Reader, pc parser.Context) ast.Node {
	n := p.InlineParser.Parse(parent, block, pc)
	var destination gmtext.SingleLineValue
	var title gmtext.MultiLineValue
	var reference *ast.ReferenceLink
	image := false
	switch link := n.(type) {
	case *ast.Link:
		destination, title, reference = link.Destination, link.Title, link.Reference
	case *ast.Image:
		destination, title, reference = link.Destination, link.Title, link.Reference
		image = true
	default:
		return n
	}
	value := destination.Value(block.Source())
	u, err := url.Parse(value)
	if err == nil && (u.Scheme != "" || u.Host != "" || u.Path == "") {
		return n
	}
	resolved := copyLink(value, p.name, image, p.warn)
	_, after := block.Position()
	edit := markdownLinkEdit{start: after.Start, end: after.Start}
	if reference != nil {
		if reference.ReferenceLinkKind != ast.ReferenceLinkKindShortcut {
			edit.start = reference.Value.Indices()[0].Start - 1
		}
		// A shared reference can be a link and an image, requiring different routes.
		edit.value = "(<" + resolved + ">"
		if titleText := title.Value(block.Source()); titleText != "" {
			edit.value += " \"" + strings.ReplaceAll(html.EscapeString(titleText), `\`, "&#92;") + "\""
		}
		edit.value += ")"
	} else {
		index := destination.Index()
		edit.start, edit.end, edit.value = index.Start, index.Stop, resolved
	}
	p.edits[n] = edit
	return n
}

func copyMarkdown(source []byte, name string, warn func(string)) string {
	links := &copyLinkParser{InlineParser: parser.NewLinkParser(), edits: map[ast.Node]markdownLinkEdit{}, name: name, warn: warn}
	// Link parsing mutates context even on failure, so it must not have a fallback copy.
	p := parser.New(
		parser.WithDefaultParsers(false),
		parser.WithBlockParsers(
			util.Prioritized(parser.NewSetextHeadingParser(), 100),
			util.Prioritized(parser.NewThematicBreakParser(), 200),
			util.Prioritized(parser.NewListParser(), 300),
			util.Prioritized(parser.NewListItemParser(), 400),
			util.Prioritized(parser.NewCodeBlockParser(), 500),
			util.Prioritized(parser.NewATXHeadingParser(), 600),
			util.Prioritized(parser.NewFencedCodeBlockParser(), 700),
			util.Prioritized(parser.NewBlockquoteParser(), 800),
			util.Prioritized(parser.NewHTMLBlockParser(), 900),
			util.Prioritized(parser.NewParagraphParser(), 1000),
		),
		parser.WithInlineParsers(
			util.Prioritized(parser.NewCodeSpanParser(), 100),
			util.Prioritized[parser.InlineParser](links, 200),
			util.Prioritized(parser.NewAutoLinkParser(), 300),
			util.Prioritized(parser.NewRawHTMLParser(), 400),
			util.Prioritized(parser.NewEmphasisParser(), 500),
		),
		parser.WithParagraphTransformers(util.Prioritized(parser.LinkReferenceParagraphTransformer, 100)),
	)
	doc := p.Parse(source)
	edits := []markdownLinkEdit{}
	var collect func(ast.Node)
	collect = func(n ast.Node) {
		if edit, ok := links.edits[n]; ok {
			edits = append(edits, edit)
		}
		for child := n.FirstChild(); child != nil; child = child.NextSibling() {
			collect(child)
		}
	}
	collect(doc)
	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var result strings.Builder
	start := 0
	for _, edit := range edits {
		result.Write(source[start:edit.start])
		result.WriteString(edit.value)
		start = edit.end
	}
	result.Write(source[start:])
	return result.String()
}
