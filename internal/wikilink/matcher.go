package wikilink

import (
	"bytes"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go_recoll_webui/internal/lexicon"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type Matcher struct {
	root trie
}

type trie struct {
	next  map[rune]*trie
	rules []compiledRule
}

type compiledRule struct {
	id    string
	paths []string
}

func New(rules []lexicon.Rule) *Matcher {
	m := &Matcher{}
	for _, rule := range rules {
		compiled := compiledRule{id: strconv.FormatInt(rule.ID, 10)}
		seen := make(map[string]bool)
		for _, target := range rule.Targets {
			if target.Present && target.Path != "" && !seen[target.Path] {
				compiled.paths = append(compiled.paths, target.Path)
				seen[target.Path] = true
			}
		}
		if len(compiled.paths) == 0 {
			continue
		}
		for _, spelling := range append([]string{rule.Text}, rule.Spellings...) {
			if spelling == "" {
				continue
			}
			n := &m.root
			for _, r := range spelling {
				r = fold(r)
				if n.next == nil {
					n.next = make(map[rune]*trie)
				}
				if n.next[r] == nil {
					n.next[r] = &trie{}
				}
				n = n.next[r]
			}
			n.rules = append(n.rules, compiled)
		}
	}
	return m
}

func fold(r rune) rune {
	min := r
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		if next < min {
			min = next
		}
	}
	return min
}

type point struct {
	node   *html.Node
	offset int
}

type occurrence struct {
	start, end point
	rule       compiledRule
}

func (m *Matcher) Link(fragment, currentPath string, newTab bool) (string, error) {
	if m == nil || len(m.root.next) == 0 {
		return fragment, nil
	}
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(fragment), root)
	if err != nil {
		return "", err
	}
	for _, node := range nodes {
		root.AppendChild(node)
	}
	var matches []occurrence
	var run []*html.Node
	flush := func() {
		matches = append(matches, m.find(run, currentPath)...)
		run = nil
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && protected(n) {
			flush()
			return
		}
		block := n.Type == html.ElementNode && isBlock(n.Data)
		if block {
			flush()
		}
		if n.Type == html.TextNode {
			run = append(run, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if block {
			flush()
		}
	}
	walk(root)
	flush()
	if len(matches) == 0 {
		return fragment, nil
	}
	for i := len(matches) - 1; i >= 0; i-- {
		match := matches[i]
		wrap(match, linkNode(match.rule, currentPath, newTab))
	}
	var out bytes.Buffer
	for n := root.FirstChild; n != nil; n = n.NextSibling {
		if err := html.Render(&out, n); err != nil {
			return "", err
		}
	}
	return out.String(), nil
}

func (m *Matcher) find(nodes []*html.Node, currentPath string) []occurrence {
	var text []rune
	var points []point
	for _, node := range nodes {
		for offset, r := range node.Data {
			text = append(text, r)
			points = append(points, point{node, offset})
		}
	}
	var matches []occurrence
	for i := 0; i < len(text); {
		n := &m.root
		end := i
		var selected compiledRule
		for j := i; j < len(text); j++ {
			n = n.next[fold(text[j])]
			if n == nil {
				break
			}
			if i > 0 && asciiWord(text[i]) && asciiWord(text[i-1]) ||
				j+1 < len(text) && asciiWord(text[j]) && asciiWord(text[j+1]) {
				continue
			}
			for _, rule := range n.rules {
				valid := false
				for _, path := range rule.paths {
					if path != currentPath {
						valid = true
						break
					}
				}
				if valid {
					end, selected = j+1, rule
					break
				}
			}
		}
		if end == i {
			i++
			continue
		}
		last := points[end-1]
		last.offset += utf8.RuneLen(text[end-1])
		matches = append(matches, occurrence{points[i], last, selected})
		i = end
	}
	return matches
}

func asciiWord(r rune) bool {
	r = fold(r)
	return r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_'
}

func linkNode(rule compiledRule, currentPath string, newTab bool) *html.Node {
	var paths []string
	for _, path := range rule.paths {
		if path != currentPath {
			paths = append(paths, path)
			if len(paths) == 2 {
				break
			}
		}
	}
	n := &html.Node{Type: html.ElementNode, Data: "a", DataAtom: atom.A,
		Attr: []html.Attribute{{Key: "class", Val: "wiki-link"}, {Key: "data-term-id", Val: rule.id}}}
	if len(paths) == 1 {
		n.Attr = append(n.Attr, html.Attribute{Key: "href", Val: "/view?p=" + url.QueryEscape(paths[0])})
		if newTab {
			n.Attr = append(n.Attr, html.Attribute{Key: "target", Val: "_blank"}, html.Attribute{Key: "rel", Val: "noopener noreferrer"})
		}
	} else {
		n.Data, n.DataAtom = "button", atom.Button
		n.Attr = append([]html.Attribute{{Key: "type", Val: "button"}}, n.Attr...)
		n.Attr = append(n.Attr, html.Attribute{Key: "data-source-path", Val: currentPath},
			html.Attribute{Key: "data-new-tab", Val: strconv.FormatBool(newTab)}, html.Attribute{Key: "aria-haspopup", Val: "dialog"})
	}
	return n
}

func wrap(match occurrence, link *html.Node) {
	start, end := match.start.node, match.end.node
	ancestors := make(map[*html.Node]bool)
	for n := start.Parent; n != nil; n = n.Parent {
		ancestors[n] = true
	}
	parent := end.Parent
	for !ancestors[parent] {
		parent = parent.Parent
	}
	if match.end.offset < len(end.Data) {
		tail := &html.Node{Type: html.TextNode, Data: end.Data[match.end.offset:]}
		end.Parent.InsertBefore(tail, end.NextSibling)
		end.Data = end.Data[:match.end.offset]
	}
	if match.start.offset > 0 {
		selected := &html.Node{Type: html.TextNode, Data: start.Data[match.start.offset:]}
		start.Parent.InsertBefore(selected, start.NextSibling)
		start.Data = start.Data[:match.start.offset]
		if start == end {
			end = selected
		}
		start = selected
	}
	for start.Parent != parent {
		p := start.Parent
		if start.PrevSibling != nil {
			before := cloneElement(p)
			p.Parent.InsertBefore(before, p)
			for p.FirstChild != start {
				child := p.FirstChild
				p.RemoveChild(child)
				before.AppendChild(child)
			}
		}
		start = p
	}
	for end.Parent != parent {
		p := end.Parent
		if end.NextSibling != nil {
			after := cloneElement(p)
			p.Parent.InsertBefore(after, p.NextSibling)
			for end.NextSibling != nil {
				child := end.NextSibling
				p.RemoveChild(child)
				after.AppendChild(child)
			}
		}
		end = p
	}
	parent.InsertBefore(link, start)
	for n := start; ; {
		next := n.NextSibling
		parent.RemoveChild(n)
		link.AppendChild(n)
		if n == end {
			break
		}
		n = next
	}
}

func cloneElement(n *html.Node) *html.Node {
	clone := &html.Node{Type: n.Type, Data: n.Data, DataAtom: n.DataAtom, Namespace: n.Namespace}
	for _, attr := range n.Attr {
		if attr.Key != "id" {
			clone.Attr = append(clone.Attr, attr)
		}
	}
	return clone
}

func isBlock(tag string) bool {
	switch tag {
	case "address", "article", "aside", "blockquote", "body", "caption", "center", "dd", "details", "dialog", "dir", "div", "dl", "dt",
		"fieldset", "figcaption", "figure", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hgroup",
		"hr", "legend", "li", "main", "menu", "nav", "ol", "p", "search", "section", "summary", "table", "tbody", "td", "tfoot", "th", "thead", "tr", "ul":
		return true
	}
	return false
}

func protected(n *html.Node) bool {
	if n.Namespace != "" {
		return true
	}
	switch n.Data {
	case "a", "button", "code", "pre", "script", "style", "textarea", "title", "math", "svg",
		"br", "wbr", "img", "input", "select", "option", "iframe", "object", "embed", "audio", "video", "canvas", "mjx-container":
		return true
	}
	for _, attr := range n.Attr {
		if attr.Key != "class" {
			continue
		}
		for _, class := range strings.Fields(attr.Val) {
			switch strings.ToLower(class) {
			case "math", "math-inline", "math-display", "katex", "katex-display", "mathjax":
				return true
			}
		}
	}
	return false
}
