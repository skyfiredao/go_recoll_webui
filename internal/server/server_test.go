// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

package server

import (
	"database/sql"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go_recoll_webui/internal/joplin"
	"go_recoll_webui/internal/recoll"
)

func TestJoplinPreviewRendersMarkdown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database.sqlite")
	db, err := sql.Open("sqlite", path)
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
	notes, err := joplin.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer notes.Close()
	s, err := New(Config{TopDir: t.TempDir(), Joplin: notes})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/jpreview?"+url.Values{"id": {"n1"}, "q": {"桂枝汤"}}.Encode(), nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `<strong><mark data-idx="0">桂枝汤</mark></strong>`) {
		t.Fatal("Joplin preview did not render Markdown with text-node highlighting")
	}
	if strings.Contains(w.Body.String(), `/jnote?id=n1`) {
		t.Error("standalone preview must not contain a navigation-away reading link")
	}
}

func TestPreviewRendersDocumentBeforeHighlighting(t *testing.T) {
	root := t.TempDir()
	source := `<html><head><style>.桂枝汤 { color: red }</style></head><body><div id="rendered-md"><h2>用法</h2><p title="桂枝汤">桂枝汤 <strong>主之</strong></p><ul><li>桂枝汤</li></ul></div></body></html>`
	if err := os.WriteFile(filepath.Join(root, "医案.html"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: root})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/preview?"+url.Values{"p": {"医案.html"}, "q": {"桂枝汤"}}.Encode(), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("preview status = %d: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, want := range []string{`<p title="桂枝汤"><mark data-idx="0">桂枝汤</mark> <strong>主之</strong></p>`, `<li><mark data-idx="1">桂枝汤</mark></li>`} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered preview missing %s", want)
		}
	}
	if strings.Contains(body, "&lt;p") || strings.Contains(body, ".桂枝汤 { color: red }") {
		t.Error("preview leaked HTML source or document stylesheet")
	}
}

func TestSearchActionsOnlyOfferUsableLinks(t *testing.T) {
	root := t.TempDir()
	directory := strings.Repeat("很长目录", 12)
	if err := os.Mkdir(filepath.Join(root, directory), 0700); err != nil {
		t.Fatal(err)
	}
	summary := "正文🙂" + strings.Repeat("中", 97)
	path := filepath.Join(root, directory, "医案.html")
	article := `<html><head><title>医案</title></head><body><main id="rendered-md"><style>不要显示的样式</style><script>不要显示的脚本</script><p>` + summary + `尾部桂枝汤</p></main></body></html>`
	if err := os.WriteFile(path, []byte(article), 0600); err != nil {
		t.Fatal(err)
	}
	fields := []string{"医案.html", "医案", "file://" + path, "text/html", "20", "测试作者", "1700000000", "", "0", "桂枝汤命中片段，不是正文开头"}
	for i, value := range fields {
		fields[i] = base64.StdEncoding.EncodeToString([]byte(value))
	}
	bin := filepath.Join(t.TempDir(), "recollq")
	output := "#!/bin/sh\ncat <<'RESULT'\nRecoll query: test\n1 results\n" + strings.Join(fields, " ") + " \nRESULT\n"
	if err := os.WriteFile(bin, []byte(output), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, mount := range []string{"", "https://example.test/docs"} {
		t.Run(mount, func(t *testing.T) {
			conf := t.TempDir()
			config := "topdirs = " + root + "\n"
			if mount != "" {
				config += "webui_mount_" + root + " = " + mount + "\n"
			}
			if err := os.WriteFile(filepath.Join(conf, "recoll.conf"), []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
			s, err := New(Config{TopDir: root, ConfDir: conf, Recoll: &recoll.Client{Bin: bin}})
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("GET", "/search?q=test", nil)
			r.AddCookie(&http.Cookie{Name: "title_link", Value: "open"})
			w := httptest.NewRecorder()
			s.Routes().ServeHTTP(w, r)
			body := w.Body.String()
			if w.Code != http.StatusOK || strings.Contains(body, "#ZgotmplZ") {
				t.Fatalf("invalid search response: %d %s", w.Code, body)
			}
			if strings.Contains(body, "外部打开") != (mount != "") {
				t.Error("external action does not reflect mount availability")
			}
			if !strings.Contains(body, `target="_blank" rel="noopener noreferrer"`) || !strings.Contains(body, ">高亮预览</a>") {
				t.Error("new-tab preview missing")
			}
			if strings.Contains(body, ">阅读</a>") {
				t.Error("search results must not duplicate the title link with a reading action")
			}
			if strings.Contains(body, `href="/download?`) {
				t.Error("search results must not offer a download action")
			}
			if strings.Count(body, `href="/settings"`) != 1 {
				t.Error("search results must only retain the global settings entry")
			}
			abstracts := 0
			for _, node := range uiElements(t, s.Routes(), "/search?q=test") {
				if uiAttr(node, "class") == "abstract" {
					abstracts++
					if uiAttr(node.Parent, "class") != "result" {
						t.Error("search summary must be its own block, outside directory and actions")
					}
					if node.FirstChild == nil || node.FirstChild.Data != summary || node.FirstChild.NextSibling != nil {
						t.Errorf("search summary must be the first 100 body characters without highlighting: %+v", node.FirstChild)
					}
				}
			}
			if abstracts != 1 {
				t.Errorf("search summaries = %d, want 1", abstracts)
			}
			if script := os.Getenv("SEARCH_LAYOUT_BROWSER_SCRIPT"); script != "" && mount == "" {
				app := httptest.NewServer(s.Routes())
				defer app.Close()
				cmd := exec.Command("python3", script, "WikiBrowserTest.test_search_results_separate_summary_from_actions")
				cmd.Env = append(os.Environ(), "BASE_URL="+app.URL, "SEARCH_LAYOUT_EXPECTED_SUMMARY="+summary)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("search layout browser: %v\n%s", err, out)
				}
				t.Log(string(out))
			}
		})
	}
}

func TestJoplinSearchUsesBodyPrefix(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	summary := "正文🙂" + strings.Repeat("中", 97)
	for _, statement := range []string{
		`CREATE TABLE notes (id TEXT PRIMARY KEY, title TEXT, body TEXT, parent_id TEXT, created_time INTEGER, updated_time INTEGER, author TEXT)`,
		`CREATE TABLE folders (id TEXT PRIMARY KEY, title TEXT, parent_id TEXT)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO notes VALUES ('n1', 'Note', ?, '', 0, 0, '')`, summary+"尾部桂枝汤"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	notes, err := joplin.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer notes.Close()
	fields := []string{"note.md", "Note", "joplin://x-callback-url/openNote?id=n1", "text/markdown", "20", "", "0", "", "0", "查询命中片段"}
	for i, value := range fields {
		fields[i] = base64.StdEncoding.EncodeToString([]byte(value))
	}
	bin := filepath.Join(t.TempDir(), "recollq")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\ncat <<'RESULT'\nRecoll query: test\n1 results\n"+strings.Join(fields, " ")+" \nRESULT\n"), 0700); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: t.TempDir(), Joplin: notes, Recoll: &recoll.Client{Bin: bin}})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, node := range uiElements(t, s.Routes(), "/search?q=桂枝汤") {
		if uiAttr(node, "class") == "abstract" {
			found = true
			if node.FirstChild == nil || node.FirstChild.Data != summary || node.FirstChild.NextSibling != nil {
				t.Errorf("Joplin search did not use the first 100 body characters: %+v", node.FirstChild)
			}
		}
	}
	if !found {
		t.Fatal("Joplin search summary missing")
	}
}

func TestExportSlug(t *testing.T) {
	cases := map[string]string{
		"":          "query",
		"abc":       "abc",
		"a/b c":     "a_b_c",
		"桂枝汤":       "___", // 3 multi-byte chars -> but slug is per-byte; check separately
		"foo-bar_1": "foo-bar_1",
	}
	for in, want := range cases {
		if in == "桂枝汤" {
			// 3 UTF-8 chars = 9 bytes, each non-ASCII byte -> "_"
			got := exportSlug(in)
			if len(got) != 9 {
				t.Errorf("exportSlug(%q) = %q (len %d), want 9 underscores", in, got, len(got))
			}
			continue
		}
		if got := exportSlug(in); got != want {
			t.Errorf("exportSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestQueryObject(t *testing.T) {
	p := queryParams{Q: "桂枝汤", Dir: "", Sort: "mtime", Desc: false}
	obj := queryObject(p)
	if obj["dir"] != "<all>" {
		t.Errorf("dir = %v, want <all>", obj["dir"])
	}
	if obj["ascending"] != 1 {
		t.Errorf("ascending = %v, want 1 (Desc=false)", obj["ascending"])
	}
	if obj["query"] != "桂枝汤" || obj["sort"] != "mtime" {
		t.Errorf("query/sort wrong: %+v", obj)
	}
	// Desc=true -> ascending 0, dir preserved.
	obj2 := queryObject(queryParams{Q: "x", Dir: "sub", Desc: true})
	if obj2["ascending"] != 0 || obj2["dir"] != "sub" {
		t.Errorf("desc case wrong: %+v", obj2)
	}
	// webui.py query object keys must all be present.
	for _, k := range []string{"query", "before", "after", "dir", "sort", "ascending", "page", "highlight", "snippets"} {
		if _, ok := obj[k]; !ok {
			t.Errorf("missing query key %q", k)
		}
	}
}

func TestQueryTermsDropsExcludedAndFields(t *testing.T) {
	got := queryTerms(`桂枝汤 -麻黄 AND 附子 NOT 大黄`)
	set := map[string]bool{}
	for _, term := range got {
		set[term] = true
	}
	// Excluded term (#6 fix) must never be highlighted.
	if set["麻黄"] {
		t.Errorf("excluded term 麻黄 should not be highlighted; got %v", got)
	}
	// Boolean operators dropped; real terms kept.
	if set["AND"] || set["NOT"] {
		t.Errorf("boolean operator leaked into terms: %v", got)
	}
	if !set["桂枝汤"] || !set["附子"] || !set["大黄"] {
		t.Errorf("expected bare terms missing: %v", got)
	}
}

func TestResolveBlocksSymlinkEscape(t *testing.T) {
	// A served-extension symlink inside topDir pointing OUTSIDE must not be
	// servable (lexical guard alone would let it through; symlink resolution
	// closes it).
	root := t.TempDir()
	wiki := filepath.Join(root, "wiki")
	secret := filepath.Join(root, "secret")
	if err := os.MkdirAll(wiki, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(secret, 0o755); err != nil {
		t.Fatal(err)
	}
	secretFile := filepath.Join(secret, "passwd.md")
	os.WriteFile(secretFile, []byte("SECRET"), 0o644)
	os.WriteFile(filepath.Join(wiki, "normal.md"), []byte("ok"), 0o644)
	if err := os.Symlink(secretFile, filepath.Join(wiki, "leak.md")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	s, err := New(Config{TopDir: wiki})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.resolve("leak.md"); ok {
		t.Error("symlink escape not blocked: leak.md resolved")
	}
	if _, ok := s.resolve("normal.md"); !ok {
		t.Error("normal.md wrongly rejected")
	}
}

func TestCSVSafeNeutralizesFormulas(t *testing.T) {
	cases := map[string]string{
		"=1+1":              "'=1+1",
		"+HYPERLINK":        "'+HYPERLINK",
		"-2":                "'-2",
		"@SUM":              "'@SUM",
		"\tstart-tab":       "'\tstart-tab",
		"normal title":      "normal title",
		"":                  "",
		"a=b (not leading)": "a=b (not leading)",
	}
	for in, want := range cases {
		if got := csvSafe(in); got != want {
			t.Errorf("csvSafe(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSettingsHardCeilings(t *testing.T) {
	// A malicious cookie must be clamped to the built-in ceilings regardless of
	// whether the admin cap is configured.
	s, err := New(Config{TopDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/", nil)
	for _, c := range []struct{ name, val string }{
		{"perpage", "2000000000"},
		{"maxresults", "2000000000"},
		{"dirdepth", "2000000000"},
	} {
		r.AddCookie(&http.Cookie{Name: c.name, Value: c.val})
	}
	cfg := s.settingsFromRequest(r)
	if cfg.PerPage > hardMaxPerPage {
		t.Errorf("PerPage %d exceeds ceiling %d", cfg.PerPage, hardMaxPerPage)
	}
	if cfg.MaxResults > hardMaxResults {
		t.Errorf("MaxResults %d exceeds ceiling", cfg.MaxResults)
	}
	if cfg.DirDepth > hardMaxDirDepth {
		t.Errorf("DirDepth %d exceeds ceiling", cfg.DirDepth)
	}
}

func TestSetRequiresPOST(t *testing.T) {
	// CSRF hardening: GET /set must be rejected so a cross-site image/link
	// cannot silently change a victim's settings.
	s, err := New(Config{TopDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	get := httptest.NewRequest("GET", "/set?perpage=1", nil)
	w := httptest.NewRecorder()
	s.handleSet(w, get)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /set = %d, want 405", w.Code)
	}
	post := httptest.NewRequest("POST", "/set", nil)
	post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w2 := httptest.NewRecorder()
	s.handleSet(w2, post)
	if w2.Code != http.StatusSeeOther {
		t.Errorf("POST /set = %d, want 303", w2.Code)
	}
}

func TestClientErrorHidesCause(t *testing.T) {
	// Error responses must not leak internal details (versions, paths) to the
	// client; only the generic public message.
	s, _ := New(Config{TopDir: t.TempDir()})
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/search", nil)
	s.clientError(w, r, "search failed", http.StatusBadGateway, fmt.Errorf("recollq: /secret/path Xapian 1.4.31"))
	body := w.Body.String()
	if strings.Contains(body, "Xapian") || strings.Contains(body, "/secret/path") {
		t.Errorf("error body leaked internals: %q", body)
	}
	if !strings.Contains(body, "search failed") {
		t.Errorf("error body missing public message: %q", body)
	}
}

func TestHTMLImagesRewrittenAndServedByRaw(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "_resources"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	pngBytes := []byte("\x89PNG\r\n\x1a\n")
	if err := os.WriteFile(filepath.Join(root, "_resources", "pic.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	htmlDoc := `<html><body><div id="rendered-md"><p><img src="../_resources/pic.png" alt="p"></p></div></body></html>`
	if err := os.WriteFile(filepath.Join(root, "sub", "note.html"), []byte(htmlDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: root})
	if err != nil {
		t.Fatal(err)
	}
	routes := s.Routes()

	for _, target := range []string{"/view?p=sub/note.html", "/preview?p=sub/note.html&q=test"} {
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, httptest.NewRequest("GET", target, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", target, w.Code)
		}
		if !strings.Contains(w.Body.String(), `src="/raw?p=_resources%2Fpic.png"`) {
			t.Errorf("GET %s did not rewrite image src: %s", target, w.Body.String())
		}
	}

	wRaw := httptest.NewRecorder()
	routes.ServeHTTP(wRaw, httptest.NewRequest("GET", "/raw?p=_resources%2Fpic.png", nil))
	if wRaw.Code != http.StatusOK {
		t.Fatalf("GET /raw = %d", wRaw.Code)
	}
	if string(wRaw.Body.Bytes()) != string(pngBytes) {
		t.Errorf("GET /raw body mismatch")
	}
	if wRaw.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("missing nosniff header")
	}
	if !strings.Contains(wRaw.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("missing sandbox CSP header")
	}

	wEscape := httptest.NewRecorder()
	routes.ServeHTTP(wEscape, httptest.NewRequest("GET", "/raw?p=../etc/passwd", nil))
	if wEscape.Code != http.StatusBadRequest {
		t.Errorf("GET /raw escape = %d, want 400", wEscape.Code)
	}
}

func TestLazyDirectoryTreeAndFragmentView(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "deep", "nested.md"), []byte("# Nested"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: root})
	if err != nil {
		t.Fatal(err)
	}
	routes := s.Routes()

	wHome := httptest.NewRecorder()
	routes.ServeHTTP(wHome, httptest.NewRequest("GET", "/", nil))
	home := wHome.Body.String()
	if !strings.Contains(home, `data-path="sub" data-lazy="1"`) {
		t.Errorf("home must render sub as lazy directory")
	}
	if strings.Contains(home, "nested.md") {
		t.Errorf("home must not embed deep nested files")
	}

	wChild := httptest.NewRecorder()
	routes.ServeHTTP(wChild, httptest.NewRequest("GET", "/documents/children?d=sub%2Fdeep", nil))
	if wChild.Code != http.StatusOK || !strings.Contains(wChild.Body.String(), "nested.md") {
		t.Errorf("GET /documents/children failed: code=%d body=%s", wChild.Code, wChild.Body.String())
	}

	wBad := httptest.NewRecorder()
	routes.ServeHTTP(wBad, httptest.NewRequest("GET", "/documents/children?d=..", nil))
	if wBad.Code != http.StatusBadRequest {
		t.Errorf("GET /documents/children?d=.. = %d, want 400", wBad.Code)
	}

	reqFrag := httptest.NewRequest("GET", "/view?p=sub/deep/nested.md", nil)
	reqFrag.Header.Set("X-Wiki-Fragment", "1")
	wFrag := httptest.NewRecorder()
	routes.ServeHTTP(wFrag, reqFrag)
	frag := wFrag.Body.String()
	if wFrag.Code != http.StatusOK || !strings.Contains(frag, "Nested") {
		t.Fatalf("fragment /view failed: code=%d", wFrag.Code)
	}
	if strings.Contains(frag, `data-path="sub"`) {
		t.Errorf("fragment /view must skip rendering sidebar tree")
	}
}
