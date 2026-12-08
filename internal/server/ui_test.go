package server

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_recoll_webui/internal/joplin"

	"golang.org/x/net/html"
)

func uiElements(t *testing.T, handler http.Handler, target string) []*html.Node {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", target, w.Code, w.Body.String())
	}
	doc, err := html.Parse(strings.NewReader(w.Body.String()))
	if err != nil {
		t.Fatal(err)
	}
	var elements []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			elements = append(elements, n)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	return elements
}

func uiAttr(n *html.Node, name string) string {
	for _, attr := range n.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

func TestUIHomeSearchIsOneFormInMain(t *testing.T) {
	s, err := New(Config{TopDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	forms, inputs := 0, 0
	fields := map[string]bool{}
	for _, node := range uiElements(t, s.Routes(), "/") {
		if node.Data == "form" && uiAttr(node, "id") == "wiki-search" {
			forms++
			inMain := false
			for parent := node.Parent; parent != nil; parent = parent.Parent {
				if parent.Data == "main" {
					inMain = true
				}
			}
			if !inMain || uiAttr(node, "action") != "/search" || uiAttr(node, "method") != "get" {
				t.Error("search form must be in main and submit GET /search")
			}
		}
		if node.Data == "input" || node.Data == "select" {
			name := uiAttr(node, "name")
			if name == "q" {
				inputs++
			}
			if name == "q" || name == "dir" || name == "sort" || name == "after" || name == "before" || name == "desc" {
				inForm := false
				for parent := node.Parent; parent != nil; parent = parent.Parent {
					if parent.Data == "form" && uiAttr(parent, "id") == "wiki-search" {
						inForm = true
					}
				}
				if !inForm {
					t.Errorf("search field %s is detached from the search form", name)
				}
				fields[name] = true
			}
		}
		if node.Data == "h1" || node.Data == "h2" || node.Data == "p" {
			if node.FirstChild != nil && (strings.Contains(node.FirstChild.Data, "文档知识库") || strings.Contains(node.FirstChild.Data, "从一篇文档开始") || strings.Contains(node.FirstChild.Data, "按目录浏览文档")) {
				t.Error("home retains introductory copy instead of a search workspace")
			}
		}
	}
	if forms != 1 || inputs != 1 || len(fields) != 6 {
		t.Errorf("search forms=%d inputs=%d fields=%v", forms, inputs, fields)
	}
}

func TestUIMainNavigationRespectsDisabledSettings(t *testing.T) {
	conf := t.TempDir()
	if err := os.WriteFile(filepath.Join(conf, "recoll.conf"), []byte("webui_nosettings = 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: t.TempDir(), ConfDir: conf})
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range uiElements(t, s.Routes(), "/") {
		if node.Data == "a" && strings.HasPrefix(uiAttr(node, "href"), "/settings") {
			t.Fatal("disabled settings must not appear in navigation")
		}
	}
}

func TestUIStandalonePreview(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "医案.md"), []byte("# 用法\n\n**桂枝汤** 主之\n\n桂枝汤"), 0o600); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(t.TempDir(), "database.sqlite")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`CREATE TABLE notes (id TEXT PRIMARY KEY, title TEXT, body TEXT, parent_id TEXT, created_time INTEGER, updated_time INTEGER, author TEXT)`,
		`CREATE TABLE folders (id TEXT PRIMARY KEY, title TEXT, parent_id TEXT)`,
		`INSERT INTO notes VALUES ('n1', '医案', '# 用法' || char(10) || char(10) || '**桂枝汤** 主之', '', 0, 0, '')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	notes, err := joplin.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer notes.Close()
	s, err := New(Config{TopDir: root, Joplin: notes})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"/preview?" + url.Values{"p": {"医案.md"}, "q": {"桂枝汤"}}.Encode(),
		"/jpreview?" + url.Values{"id": {"n1"}, "q": {"桂枝汤"}}.Encode(),
	} {
		t.Run(target, func(t *testing.T) {
			seen := map[string]bool{}
			for _, n := range uiElements(t, s.Routes(), target) {
				seen[uiAttr(n, "id")] = true
				for _, class := range strings.Fields(uiAttr(n, "class")) {
					switch class {
					case "site-header", "sidebar", "global-search", "header-nav", "read-link", "breadcrumbs", "toolbar":
						t.Errorf("standalone preview contains application UI: %s", class)
					}
				}
				if n.Data == "a" && !strings.HasPrefix(uiAttr(n, "href"), "#") {
					t.Errorf("preview chrome navigates away: %s", uiAttr(n, "href"))
				}
				if n.Data == "script" && n.FirstChild != nil && strings.Contains(n.FirstChild.Data, "sessionStorage") {
					t.Error("standalone preview includes application navigation script")
				}
				if n.Data == "mark" && uiAttr(n, "data-idx") == "0" {
					seen["highlight"] = true
				}
				if n.Data == "h1" && n.FirstChild != nil && strings.Contains(n.FirstChild.Data, "医案") {
					seen["title"] = true
				}
			}
			for _, required := range []string{"preview-body", "hit-cur", "hit-prev", "hit-next", "highlight", "title"} {
				if !seen[required] {
					t.Errorf("preview missing %s", required)
				}
			}
		})
	}
}

func TestUISettingsGroupedForm(t *testing.T) {
	root := t.TempDir()
	s, err := New(Config{TopDir: root})
	if err != nil {
		t.Fatal(err)
	}
	labels, ids, fields, anchors := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	formFound := false
	for _, n := range uiElements(t, s.Routes(), "/settings") {
		ids[uiAttr(n, "id")] = true
		if n.Data == "table" {
			t.Error("settings still uses a full-width table")
		}
		if n.Data == "form" && uiAttr(n, "action") == "/set" && uiAttr(n, "method") == "post" {
			formFound = true
		}
		if n.Data == "label" {
			labels[uiAttr(n, "for")] = true
		}
		if n.Data == "a" {
			anchors[uiAttr(n, "href")] = true
		}
		if n.Data == "input" || n.Data == "select" {
			name := uiAttr(n, "name")
			if name == "q" {
				continue
			}
			fields[name] = true
			if uiAttr(n, "id") == "" {
				t.Errorf("settings control %s has no label target", name)
			}
		}
	}
	if !formFound {
		t.Error("settings POST /set form missing")
	}
	for _, id := range []string{"search-preferences", "reading-display", "advanced-settings"} {
		if !ids[id] || !anchors["#"+id] {
			t.Errorf("settings section or navigation missing: %s", id)
		}
	}
	if !anchors["#draftnote-config"] {
		t.Error("future Draftnote settings navigation missing")
	}
	if ids["lexicon-config"] || anchors["#lexicon-config"] {
		t.Error("keyword dictionary must not be a settings section")
	}
	for _, name := range []string{"perpage", "maxresults", "dirdepth", "sort", "desc", "title_link", "nostem", "collapse", "timefmt", "csvfields", "mount_" + url.QueryEscape(root)} {
		if !fields[name] || !labels[name] {
			t.Errorf("saved setting or associated label missing: %s", name)
		}
	}
}

func TestUIOnlyGlobalSettingsAndNoOpenDirectoryShortcut(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "topic"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "topic", "note.md"), []byte("# Example"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: root})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/", "/browse", "/view?p=topic%2Fnote.md", "/draftnote", "/settings"} {
		t.Run(target, func(t *testing.T) {
			count := 0
			for _, node := range uiElements(t, s.Routes(), target) {
				if node.Data != "a" {
					continue
				}
				if node.FirstChild != nil && strings.Contains(node.FirstChild.Data, "打开目录") {
					t.Error("open-directory shortcut must be removed")
				}
				if strings.HasPrefix(uiAttr(node, "href"), "/settings") {
					count++
					if node.Parent == nil || uiAttr(node.Parent, "class") != "header-nav" {
						t.Error("settings link exists outside the global header")
					}
				}
			}
			if count != 1 {
				t.Errorf("settings entry count = %d, want 1", count)
			}
		})
	}
}

func TestUIMainNavigation(t *testing.T) {
	s, err := New(Config{TopDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/", "/settings", "/browse", "/draftnote"} {
		t.Run(target, func(t *testing.T) {
			links := map[string]string{}
			draftnoteInSidebar := false
			for _, n := range uiElements(t, s.Routes(), target) {
				if n.FirstChild != nil && n.FirstChild.Type == html.TextNode && strings.TrimSpace(n.FirstChild.Data) == "文档目录" {
					for parent := n.Parent; parent != nil; parent = parent.Parent {
						if uiAttr(parent, "class") == "sidebar" {
							t.Error("sidebar must not contain the redundant directory label")
						}
					}
				}
				if n.Data == "summary" && uiAttr(n, "data-source") == "draftnote" {
					draftnoteInSidebar = true
				}
				if n.Data != "a" || n.Parent == nil || uiAttr(n.Parent, "class") != "header-nav" {
					continue
				}
				if n.FirstChild != nil {
					links[uiAttr(n, "href")] = n.FirstChild.Data
				}
			}
			for href, label := range map[string]string{"/": "正式文档", "/dictionary": "关键字词典", "/settings": "设置"} {
				if links[href] != label {
					t.Errorf("main navigation %s = %q, want %q", href, links[href], label)
				}
			}
			if len(links) != 3 {
				t.Errorf("main navigation = %v, want exactly three destinations", links)
			}
			if draftnoteInSidebar {
				t.Error("unconfigured Draftnote must not appear in the sidebar")
			}
		})
	}
}

func TestUIDirectoryNavigationDoesNotDisplayDirectoryPages(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "topic"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "topic", "note.md"), []byte("# Example\n\nBody"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: root})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/", "/view?p=topic%2Fnote.md", "/browse?d=topic"} {
		t.Run(target, func(t *testing.T) {
			parentNavigation := false
			for _, node := range uiElements(t, s.Routes(), target) {
				if node.Data == "a" && strings.HasPrefix(uiAttr(node, "href"), "/browse") {
					t.Error("directory navigation must not open a directory page")
				}
				if uiAttr(node, "class") == "listing" {
					t.Error("directory listing page must no longer be rendered")
				}
				if node.Data == "button" && uiAttr(node, "data-directory") == "topic" {
					parentNavigation = true
				}
			}
			if strings.HasPrefix(target, "/view") && !parentNavigation {
				t.Error("parent navigation must target the sidebar directory")
			}
		})
	}
}

func TestSidebarToggleInHeaderAndNoCollapsedStrip(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("# Hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: root})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/view?p=note.md", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /view = %d", w.Code)
	}
	body := w.Body.String()
	inHeader := false
	inSidebar := false
	for _, node := range uiElements(t, s.Routes(), "/view?p=note.md") {
		if node.Data == "button" && uiAttr(node, "class") == "sidebar-toggle" {
			for p := node.Parent; p != nil; p = p.Parent {
				cls := uiAttr(p, "class")
				if cls == "site-header" {
					inHeader = true
				}
				if cls == "sidebar" {
					inSidebar = true
				}
			}
		}
	}
	if !inHeader {
		t.Error("sidebar toggle button must be inside site-header")
	}
	if inSidebar {
		t.Error("sidebar toggle button must not remain inside sidebar")
	}
	if strings.Contains(body, "grid-template-columns:36px") {
		t.Error("collapsed sidebar must not reserve a 36px left strip")
	}
	if !strings.Contains(body, "html.sidebar-collapsed .layout>.sidebar{display:none}") {
		t.Error("collapsed sidebar must be hidden with display:none before first paint")
	}
}

func TestContentFontSizeSettingAndPreviewDefault(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("# Hi\n\nhello world"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: root})
	if err != nil {
		t.Fatal(err)
	}
	routes := s.Routes()

	wSettings := httptest.NewRecorder()
	routes.ServeHTTP(wSettings, httptest.NewRequest("GET", "/settings", nil))
	if !strings.Contains(wSettings.Body.String(), `name="fontsize"`) {
		t.Error("settings page missing fontsize input")
	}

	wPreviewDefault := httptest.NewRecorder()
	routes.ServeHTTP(wPreviewDefault, httptest.NewRequest("GET", "/preview?p=note.md&q=hello", nil))
	if !strings.Contains(wPreviewDefault.Body.String(), ".preview-body{font-size:18px}") {
		t.Error("default preview body font size should be 18px")
	}

	for _, target := range []string{"/view?p=note.md", "/preview?p=note.md&q=hello"} {
		req := httptest.NewRequest("GET", target, nil)
		req.AddCookie(&http.Cookie{Name: "fontsize", Value: "20"})
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, req)
		body := w.Body.String()
		if !strings.Contains(body, `style="font-size:20px"`) {
			t.Errorf("GET %s with fontsize=20 missing inline font-size:20px", target)
		}
		if strings.Contains(body, "ZgotmplZ") {
			t.Errorf("GET %s produced ZgotmplZ", target)
		}
	}

	reqClamp := httptest.NewRequest("GET", "/", nil)
	reqClamp.AddCookie(&http.Cookie{Name: "fontsize", Value: "99"})
	if got := s.settingsFromRequest(reqClamp).FontSize; got != maxFontSize {
		t.Errorf("clamped FontSize = %d, want %d", got, maxFontSize)
	}
}

func TestSearchResultsLayoutAndPaginationFold(t *testing.T) {
	s, err := New(Config{TopDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	w1 := httptest.NewRecorder()
	s.execTmpl(w1, "results", searchView{Query: "桂枝", Page: 1, Pages: 2, Total: 30, PerPage: 25})
	b1 := w1.Body.String()
	if strings.Contains(b1, `class="search-fold"`) {
		t.Error("page 1 must show search form expanded, not folded")
	}
	if !strings.Contains(b1, ".result{padding:12px 0") || !strings.Contains(b1, ".result .abstract{color:#52627b;font-size:16px") {
		t.Error("results CSS must use tighter spacing and 16px abstract")
	}
	if !strings.Contains(b1, ".result .abstract{white-space:normal") {
		t.Error("narrow screen CSS must wrap search result abstract")
	}

	w2 := httptest.NewRecorder()
	s.execTmpl(w2, "results", searchView{Query: "桂枝", Page: 2, Pages: 2, Total: 30, PerPage: 25})
	b2 := w2.Body.String()
	if !strings.Contains(b2, `<details class="search-fold">`) {
		t.Error("page 2+ must fold search form inside details.search-fold")
	}
	if strings.Contains(b2, "<h1>搜索结果</h1>") {
		t.Error("page 2+ must omit redundant results h1")
	}
}
