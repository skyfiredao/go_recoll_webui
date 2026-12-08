package transfer

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/strikethrough"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
	"go_recoll_webui/internal/render"
	"golang.org/x/net/html"
)

func copyTitle(data []byte, name string) (string, error) {
	if !utf8.Valid(data) {
		return "", fmt.Errorf("%w: source is not UTF-8", ErrInvalid)
	}
	title := strings.TrimSuffix(path.Base(name), path.Ext(name))
	if strings.EqualFold(path.Ext(name), ".md") {
		return title, nil
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	if t := render.ExtractHTMLTitle(doc); t != "" {
		title = t
	}
	return title, nil
}

func copyContent(data []byte, name string) (string, string, []string, error) {
	if !utf8.Valid(data) {
		return "", "", nil, fmt.Errorf("%w: source is not UTF-8", ErrInvalid)
	}
	title := strings.TrimSuffix(path.Base(name), path.Ext(name))
	warnings := []string{}
	warn := func(message string) {
		for _, w := range warnings {
			if w == message {
				return
			}
		}
		warnings = append(warnings, message)
	}
	if strings.EqualFold(path.Ext(name), ".md") {
		md := copyMarkdown(data, name, warn)
		return md, title, warnings, nil
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return "", "", nil, err
	}
	var body, rendered *html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "title" {
				if t := strings.TrimSpace(render.TextContent(n)); t != "" {
					title = t
				}
			}
			if n.Data == "body" {
				body = n
			}
			for _, a := range n.Attr {
				if a.Key == "id" && a.Val == "rendered-md" {
					rendered = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(doc)
	if rendered != nil {
		body = rendered
	}
	if body == nil {
		body = doc
	}
	var scrub func(*html.Node)
	scrub = func(n *html.Node) {
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == html.ElementNode {
				switch c.Data {
				case "script", "style", "noscript":
					n.RemoveChild(c)
					c = next
					continue
				case "svg", "math", "iframe", "object", "video", "canvas":
					warn("SVG、公式及嵌入内容无法完整转换，请检查新笔记。")
					n.RemoveChild(c)
					c = next
					continue
				case "span", "div":
					for _, a := range c.Attr {
						if a.Key == "class" && (strings.Contains(a.Val, "math") || strings.Contains(a.Val, "katex") || strings.Contains(a.Val, "mermaid")) {
							warn("部分公式或图表格式可能丢失，请检查新笔记。")
						}
					}
				}
				for i, a := range c.Attr {
					if a.Key == "style" {
						warn("Markdown 不保留自定义 HTML 样式。")
					}
					if a.Key != "href" && a.Key != "src" {
						continue
					}
					c.Attr[i].Val = copyLink(a.Val, name, a.Key == "src", warn)
				}
			}
			scrub(c)
			c = next
		}
	}
	scrub(body)
	conv := converter.NewConverter(converter.WithPlugins(base.NewBasePlugin(), commonmark.NewCommonmarkPlugin(), strikethrough.NewStrikethroughPlugin(), table.NewTablePlugin()))
	md, err := conv.ConvertNode(body)
	return string(md), title, warnings, err
}

func copyLink(value, name string, image bool, warn func(string)) string {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		warn("已移除不安全或无效的链接。")
		return ""
	}
	if u.Scheme != "" {
		if u.Scheme != "http" && u.Scheme != "https" && !(u.Scheme == "mailto" && !image) {
			warn("已移除不安全或无效的链接。")
			return ""
		}
		return value
	}
	if u.Host != "" {
		u.Scheme = "https"
		return u.String()
	}
	if u.Path == "" {
		return value
	}
	if strings.HasPrefix(u.Path, "/") {
		warn("已移除无法解析的本地绝对路径链接。")
		return ""
	}
	target := path.Clean(path.Join(path.Dir(name), u.Path))
	if _, err = cleanPath(target); err != nil {
		warn("已移除指向文档区之外的本地链接。")
		return ""
	}
	route := "/view?p="
	if image {
		route = "/download?p="
	}
	result := route + url.QueryEscape(target)
	if u.Fragment != "" {
		result += "#" + url.PathEscape(u.Fragment)
	}
	return result
}
