// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

// Package render turns wiki source files (.md and Joplin-exported .html) into
// HTML fragments for display in the web UI.
package render

import (
	"bytes"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	gmhtml "github.com/yuin/goldmark/v2/renderer/html"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var mdParser = parser.New(parser.WithExtensions(extension.GFMParser))
var mdRenderer = gmhtml.New(gmhtml.WithExtensions(extension.GFMHTMLRenderer))

// Document is a rendered wiki page.
type Document struct {
	Title string
	HTML  string     // safe-to-embed HTML fragment (body only)
	TOC   []TOCEntry // in-page table of contents from h1..h6
}

func (d *Document) Summary() string {
	return summarizeHTML(strings.NewReader(d.HTML))
}

func summarizeHTML(r io.Reader) string {
	tokens := html.NewTokenizer(r)
	var out strings.Builder
	runeCount := 0
	pendingSpace := false
	excluded := ""
	addText := func(s string) bool {
		for _, ch := range s {
			if unicode.IsSpace(ch) {
				if runeCount > 0 {
					pendingSpace = true
				}
				continue
			}
			if pendingSpace {
				if runeCount >= 100 {
					return true
				}
				out.WriteByte(' ')
				runeCount++
				pendingSpace = false
			}
			if runeCount >= 100 {
				return true
			}
			out.WriteRune(ch)
			runeCount++
			if runeCount >= 100 {
				return true
			}
		}
		return false
	}
	for kind := tokens.Next(); kind != html.ErrorToken; kind = tokens.Next() {
		switch kind {
		case html.TextToken:
			if excluded == "" && addText(tokens.Token().Data) {
				return out.String()
			}
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			tag := tokens.Token().Data
			if kind == html.StartTagToken && (tag == "script" || tag == "style" || tag == "head") {
				excluded = tag
			} else if kind == html.EndTagToken && tag == excluded {
				excluded = ""
			}
			if excluded == "" {
				switch tag {
				case "address", "article", "aside", "blockquote", "br", "dd", "details", "dialog", "div", "dl", "dt",
					"fieldset", "figcaption", "figure", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6",
					"header", "hgroup", "hr", "li", "main", "nav", "ol", "p", "pre", "section", "summary",
					"table", "tbody", "td", "tfoot", "th", "thead", "tr", "ul":
					if runeCount > 0 {
						pendingSpace = true
					}
				}
			}
		}
	}
	return out.String()
}

func SummarizeFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
		prefix, err := io.ReadAll(io.LimitReader(f, 128<<10))
		if err != nil {
			return "", err
		}
		r := io.MultiReader(bytes.NewReader(prefix), io.LimitReader(f, 128<<10))
		for _, marker := range [][]byte{[]byte(`id="rendered-md"`), []byte(`id='rendered-md'`)} {
			if idx := bytes.Index(prefix, marker); idx >= 0 {
				if end := bytes.IndexByte(prefix[idx:], '>'); end >= 0 {
					r = io.MultiReader(bytes.NewReader(prefix[idx+end+1:]), io.LimitReader(f, 128<<10))
					break
				}
			}
		}
		return summarizeHTML(r), nil
	default:
		prefix, err := io.ReadAll(io.LimitReader(f, 16<<10))
		if err != nil {
			return "", err
		}
		htmlStr, err := RenderMarkdownFragment(prefix)
		if err != nil {
			return "", err
		}
		return summarizeHTML(strings.NewReader(htmlStr)), nil
	}
}

func ExtractHTMLTitleFromReader(r io.Reader) string {
	tokens := html.NewTokenizer(io.LimitReader(r, 64<<10))
	var title strings.Builder
	inTitle := false
	for kind := tokens.Next(); kind != html.ErrorToken; kind = tokens.Next() {
		switch kind {
		case html.StartTagToken:
			tag, _ := tokens.TagName()
			switch string(tag) {
			case "title":
				inTitle = true
			case "body":
				return strings.TrimSpace(title.String())
			}
		case html.EndTagToken:
			tag, _ := tokens.TagName()
			switch string(tag) {
			case "title", "head":
				return strings.TrimSpace(title.String())
			}
		case html.TextToken:
			if inTitle {
				title.Write(tokens.Text())
			}
		}
	}
	return strings.TrimSpace(title.String())
}

// TOCEntry is one heading in the page table of contents.
type TOCEntry struct {
	Level int    // 1..6
	Text  string // heading text
	ID    string // anchor id (matches the id injected into the heading)
}

// RenderFile reads path and renders it based on its extension.
//   - .md            -> goldmark (CommonMark)
//   - .html / .htm   -> extract the Joplin "#rendered-md" body fragment
//
// The original file is never modified. Headings gain stable id anchors and a
// table of contents is extracted.
func RenderFile(path string) (*Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc *Document
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
		doc, err = renderJoplinHTML(data, path)
	default:
		doc, err = renderMarkdown(data, path)
	}
	if err != nil {
		return nil, err
	}
	doc.HTML, doc.TOC = addHeadingAnchors(doc.HTML)
	return doc, nil
}

func RenderMarkdownFragment(src []byte) (string, error) {
	var buf bytes.Buffer
	if err := mdRenderer.Render(&buf, src, mdParser.Parse(src)); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func renderMarkdown(src []byte, path string) (*Document, error) {
	htmlStr, err := RenderMarkdownFragment(src)
	if err != nil {
		return nil, err
	}
	return &Document{
		Title: titleFromFilename(path),
		HTML:  htmlStr,
	}, nil
}

func RenderMarkdownString(src, title string) (*Document, error) {
	htmlStr, err := RenderMarkdownFragment([]byte(src))
	if err != nil {
		return nil, err
	}
	htmlStr, toc := addHeadingAnchors(htmlStr)
	return &Document{Title: title, HTML: htmlStr, TOC: toc}, nil
}

// renderJoplinHTML extracts the content that Joplin puts inside
// <div id="rendered-md">...</div> and the <title>, discarding the surrounding
// boilerplate (styles, scripts). If the marker is absent it falls back to the
// <body> contents.
func renderJoplinHTML(src []byte, path string) (*Document, error) {
	doc, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}

	title := ExtractHTMLTitle(doc)
	if title == "" {
		title = titleFromFilename(path)
	}

	if node := findByID(doc, "rendered-md"); node != nil {
		return &Document{Title: title, HTML: renderChildren(node)}, nil
	}
	if body := findElement(doc, "body"); body != nil {
		return &Document{Title: title, HTML: renderChildren(body)}, nil
	}
	return &Document{Title: title, HTML: ""}, nil
}

func titleFromFilename(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func ExtractHTMLTitle(n *html.Node) string {
	if t := findElement(n, "title"); t != nil {
		return strings.TrimSpace(TextContent(t))
	}
	return ""
}

func findByID(n *html.Node, id string) *html.Node {
	if n.Type == html.ElementNode {
		for _, a := range n.Attr {
			if a.Key == "id" && a.Val == id {
				return n
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if r := findByID(c, id); r != nil {
			return r
		}
	}
	return nil
}

func findElement(n *html.Node, tag string) *html.Node {
	if n.Type == html.ElementNode && n.Data == tag {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if r := findElement(c, tag); r != nil {
			return r
		}
	}
	return nil
}

func renderChildren(n *html.Node) string {
	var buf bytes.Buffer
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		_ = html.Render(&buf, c)
	}
	return buf.String()
}

func TextContent(n *html.Node) string {
	var buf bytes.Buffer
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			buf.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return buf.String()
}

// addHeadingAnchors parses an HTML fragment, ensures every h1..h6 has a unique
// id, and returns the modified fragment together with the extracted TOC.
// If the fragment cannot be parsed it is returned unchanged with a nil TOC.
func addHeadingAnchors(fragment string) (string, []TOCEntry) {
	nodes, err := html.ParseFragment(strings.NewReader(fragment), &html.Node{
		Type:     html.ElementNode,
		Data:     "div",
		DataAtom: atom.Div,
	})
	if err != nil || len(nodes) == 0 {
		return fragment, nil
	}

	var toc []TOCEntry
	// used tracks every id already present on the page (both pre-existing ids and
	// ids we generate), so generated ids never collide with anything.
	used := map[string]bool{}
	// uniqueID returns base, or base-1, base-2, ... whichever is first unused.
	uniqueID := func(base string) string {
		if base == "" {
			base = "section"
		}
		id := base
		for k := 1; used[id]; k++ {
			id = base + "-" + strconv.Itoa(k)
		}
		used[id] = true
		return id
	}
	// First pass: reserve all pre-existing ids so generated ids avoid them.
	var reserve func(*html.Node)
	reserve = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if id := existingID(n); id != "" {
				used[id] = true
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			reserve(c)
		}
	}
	for _, n := range nodes {
		reserve(n)
	}

	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if lvl := headingLevel(n.Data); lvl > 0 {
				text := strings.TrimSpace(TextContent(n))
				id := existingID(n)
				if id == "" {
					id = uniqueID(slugify(text))
					n.Attr = append(n.Attr, html.Attribute{Key: "id", Val: id})
				}
				toc = append(toc, TOCEntry{Level: lvl, Text: text, ID: id})
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}

	var buf bytes.Buffer
	for _, n := range nodes {
		walk(n)
		_ = html.Render(&buf, n)
	}
	return buf.String(), toc
}

func headingLevel(tag string) int {
	if len(tag) == 2 && tag[0] == 'h' && tag[1] >= '1' && tag[1] <= '6' {
		return int(tag[1] - '0')
	}
	return 0
}

func existingID(n *html.Node) string {
	for _, a := range n.Attr {
		if a.Key == "id" {
			return a.Val
		}
	}
	return ""
}

// slugify produces an anchor-safe id from heading text. It keeps unicode
// letters/digits (so Chinese headings keep their characters) and turns runs of
// other characters into single hyphens.
func slugify(s string) string {
	var b strings.Builder
	lastHyphen := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
			lastHyphen = false
		default:
			if !lastHyphen && b.Len() > 0 {
				b.WriteByte('-')
				lastHyphen = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func RewriteLocalImages(fragment, docRel string) string {
	nodes, err := html.ParseFragment(strings.NewReader(fragment), &html.Node{
		Type:     html.ElementNode,
		Data:     "div",
		DataAtom: atom.Div,
	})
	if err != nil || len(nodes) == 0 {
		return fragment
	}
	baseDir := path.Dir(filepath.ToSlash(docRel))
	if baseDir == "." {
		baseDir = ""
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "img" {
			for i, a := range n.Attr {
				if a.Key != "src" {
					continue
				}
				raw := strings.TrimSpace(a.Val)
				if raw == "" || strings.HasPrefix(raw, "//") {
					continue
				}
				u, err := url.Parse(raw)
				if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
					continue
				}
				var joined string
				if strings.HasPrefix(u.Path, "/") {
					joined = strings.TrimPrefix(path.Clean(u.Path), "/")
				} else {
					joined = path.Clean(path.Join(baseDir, u.Path))
				}
				if joined == "" || joined == "." || joined == ".." || strings.HasPrefix(joined, "../") {
					continue
				}
				n.Attr[i].Val = "/raw?p=" + url.QueryEscape(joined)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	var buf bytes.Buffer
	for _, n := range nodes {
		walk(n)
		_ = html.Render(&buf, n)
	}
	return buf.String()
}
