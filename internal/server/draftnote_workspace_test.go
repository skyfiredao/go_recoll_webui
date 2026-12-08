package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go_recoll_webui/internal/draftnote"
)

func TestDraftnoteDeleteCurrentVersionHTTP(t *testing.T) {
	f := draftnoteWorkspace(t)
	state, err := f.server.draftnote.Edit(t.Context(), "plain")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, node := range uiElements(t, f.server.Routes(), "/draftnote/note?id=plain") {
		if node.Data == "button" && uiAttr(node, "data-note-delete") == "plain" {
			found = true
			if uiAttr(node, "data-note-base") != state.Base {
				t.Fatal("delete action does not bind the displayed note version")
			}
		}
	}
	if !found {
		t.Fatal("current note has no independent delete action")
	}
	for _, path := range []string{"/draftnote/note?id=trashed", "/draftnote/note?id=plain&rev=" + f.git(f.work, "rev-parse", "HEAD")} {
		for _, node := range uiElements(t, f.server.Routes(), path) {
			if uiAttr(node, "data-note-delete") != "" {
				t.Fatalf("read-only note has delete action: %s", path)
			}
		}
	}
	before := f.git(f.bare, "rev-parse", "refs/heads/draftnote")
	for _, tc := range []struct {
		method, origin, id, base, revision string
		want                               int
	}{
		{"GET", "", "plain", state.Base, "", http.StatusMethodNotAllowed},
		{"POST", "https://attacker.test", "plain", state.Base, "", http.StatusForbidden},
		{"POST", "", "../plain", state.Base, "", http.StatusBadRequest},
		{"POST", "", "plain", "", "", http.StatusBadRequest},
		{"POST", "", "plain", state.Base, "HEAD", http.StatusForbidden},
	} {
		form := url.Values{"id": {tc.id}, "base": {tc.base}, "rev": {tc.revision}}
		r := httptest.NewRequest(tc.method, "/draftnote/delete", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		w := httptest.NewRecorder()
		f.server.Routes().ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("delete boundary %s/%s/%s: %d want %d", tc.method, tc.origin, tc.revision, w.Code, tc.want)
		}
	}
	if f.git(f.bare, "rev-parse", "refs/heads/draftnote") != before {
		t.Fatal("rejected deletion pushed Git")
	}
	updated, err := f.server.draftnote.Update(t.Context(), draftnote.EditRequest{ID: "plain", Base: state.Base, Body: "# 新版本\n\n不得删除"})
	if err != nil {
		t.Fatal(err)
	}
	stale, status := transferPost(t, f.app.URL, "/draftnote/delete", url.Values{"id": {"plain"}, "base": {state.Base}})
	if status != http.StatusConflict || stale.Error == "" {
		t.Fatalf("stale delete: %d %+v", status, stale)
	}
	current, err := f.server.draftnote.Edit(t.Context(), "plain")
	if err != nil || current.Base != updated.Base {
		t.Fatal("stale deletion modified current note")
	}
	deleted, status := transferPost(t, f.app.URL, "/draftnote/delete", url.Values{"id": {"plain"}, "base": {current.Base}})
	if status != http.StatusOK || deleted.URL != "/draftnote" {
		t.Fatalf("delete: %d %+v", status, deleted)
	}
	probe := exec.Command("git", "--git-dir="+f.bare, "cat-file", "-e", "refs/heads/draftnote:notes/plain.json")
	if err = probe.Run(); err == nil {
		t.Fatal("delete did not push removal")
	}
	commit := f.git(f.bare, "rev-parse", "refs/heads/draftnote")
	_, status = transferPost(t, f.app.URL, "/draftnote/delete", url.Values{"id": {"plain"}, "base": {current.Base}})
	if status != http.StatusOK || f.git(f.bare, "rev-parse", "refs/heads/draftnote") != commit {
		t.Fatal("delete replay was not idempotent")
	}
	if _, err = os.Stat(filepath.Join(f.server.topDir, "published", "read-only.md")); err != nil {
		t.Fatal("note deletion affected the formal document")
	}
}

type draftnoteWorkspaceFixture struct {
	server *Server
	app    *httptest.Server
	work   string
	bare   string
	git    func(string, ...string) string
}

func TestDraftnoteCompactEditorBrowser(t *testing.T) {
	script := os.Getenv("DRAFTNOTE_EDITOR_UI_BROWSER_SCRIPT")
	if script == "" {
		t.Skip("requires Chromium and the editor layout browser script")
	}
	f := draftnoteWorkspace(t)
	before := f.git(f.bare, "rev-parse", "refs/heads/draftnote")
	for i := 0; i < 60; i++ {
		name := filepath.Join(f.server.topDir, "published", "sidebar-"+strconv.Itoa(i)+".md")
		if err := os.WriteFile(name, []byte("# Sidebar fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(f.server.topDir, "published", "navigation-example.html"), []byte(`<html><body><main id="rendered-md"><h1>Example</h1><div data-nav-tree="draftnote">Embedded navigation example</div></main></body></html>`), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", script)
	cmd.Env = append(os.Environ(), "BASE_URL="+f.app.URL)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("editor layout browser: %v\n%s", err, out)
	}
	t.Log(string(out))
	if after := f.git(f.bare, "rev-parse", "refs/heads/draftnote"); after != before {
		t.Fatal("preview/cancel/layout checks pushed Git")
	}
}

func TestDraftnoteReadingTagsBrowser(t *testing.T) {
	script := os.Getenv("DRAFTNOTE_TAGS_BROWSER_SCRIPT")
	if script == "" {
		t.Skip("requires Chromium and the reading tags browser script")
	}
	f := draftnoteWorkspace(t)
	before := f.git(f.bare, "show", "refs/heads/draftnote:notes/tagged.json")
	cmd := exec.Command("python3", script)
	cmd.Env = append(os.Environ(), "BASE_URL="+f.app.URL)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("reading tags browser: %v\n%s", err, out)
	}
	t.Log(string(out))
	after := f.git(f.bare, "show", "refs/heads/draftnote:notes/tagged.json")
	var original, updated map[string]json.RawMessage
	if err = json.Unmarshal([]byte(before), &original); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal([]byte(after), &updated); err != nil {
		t.Fatal(err)
	}
	for key, value := range original {
		if key != "tags" && key != "updated" && string(value) != string(updated[key]) {
			t.Errorf("tag edit changed note field %s", key)
		}
	}
	var tags []string
	if err = json.Unmarshal(updated["tags"], &tags); err != nil {
		t.Fatal(err)
	}
	if strings.Join(tags, "\n") != "医案/温病\n快捷标签" {
		t.Fatalf("reading tag edits not pushed: %v", tags)
	}
}

func draftnoteWorkspace(t *testing.T, index ...func(context.Context, string) error) draftnoteWorkspaceFixture {
	t.Helper()
	root := t.TempDir()
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.test", "GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.test")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("fixture git: %v %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	bare, work := filepath.Join(root, "source.git"), filepath.Join(root, "work")
	git(root, "init", "--bare", bare)
	git(root, "init", "-b", "draftnote", work)
	git(bare, "config", "http.receivepack", "true")
	if err := os.Mkdir(filepath.Join(work, "notes"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, note := range []map[string]any{
		{"id": "tagged", "title": "第一条", "tags": []string{"医案/温病", "常用"}, "body": "\n# 第一条\n\n正文", "pinned": true},
		{"id": "plain", "title": "未分类笔记", "tags": []string{}, "body": "# 未分类笔记\n\n正文"},
		{"id": "trashed", "title": "回收站笔记", "tags": []string{"隐藏标签"}, "body": "回收站", "trashed": true},
		{"id": "diagram", "title": "框图笔记", "tags": []string{"图表"}, "body": "# 框图笔记\n\n```mermaid\nflowchart LR\nA[开始] --> B[结束]\n```\n"},
	} {
		note["created"], note["updated"] = "2026-09-01T00:00:00Z", "2026-09-01T00:00:00Z"
		data, err := json.Marshal(note)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(work, "notes", note["id"].(string)+".json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	git(work, "add", "notes")
	git(work, "commit", "-m", "workspace fixture")
	git(work, "push", bare, "draftnote")
	backend := &cgi.Handler{Path: filepath.Join(git(root, "--exec-path"), "git-http-backend"), Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}}
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, token, ok := r.BasicAuth()
		if !ok || user != "fixture" || token != "workspace-secret" {
			w.Header().Set("WWW-Authenticate", `Basic realm="fixture"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(remote.Close)
	data := t.TempDir()
	docs := filepath.Join(data, "documents")
	if err := os.Mkdir(docs, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(docs, "published"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "published", "read-only.md"), []byte("# 正式文档\n\n只读正文"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := Config{TopDir: docs, DataDir: data}
	if len(index) > 0 {
		cfg.TransferIndex = index[0]
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	app := httptest.NewServer(s.Routes())
	t.Cleanup(app.Close)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.PostForm(app.URL+"/draftnote/config", url.Values{"repo_url": {remote.URL + "/source.git"}, "branch": {"draftnote"}, "username": {"fixture"}, "token": {"workspace-secret"}})
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != http.StatusSeeOther {
		t.Fatalf("configure fixture: %d %v %s", response.StatusCode, err, body)
	}
	return draftnoteWorkspaceFixture{server: s, app: app, work: work, bare: bare, git: git}
}

func TestDraftnoteTagSidebarHTTP(t *testing.T) {
	f := draftnoteWorkspace(t)
	for _, path := range []string{"/draftnote", "/draftnote/note?id=tagged", "/draftnote/history?id=tagged", "/draftnote/edit?id=tagged", "/draftnote/compare?id=tagged&from=" + f.git(f.work, "rev-parse", "HEAD")} {
		t.Run(path, func(t *testing.T) {
			groups := map[string]int{}
			for _, n := range uiElements(t, f.server.Routes(), path) {
				owner := ""
				for p := n.Parent; p != nil; p = p.Parent {
					if uiAttr(p, "data-nav-tree") != "" {
						owner = uiAttr(p, "data-nav-tree")
						break
					}
				}
				if n.Data == "details" && owner == "draftnote" && uiAttr(n, "data-path") != "draftnote" {
					underDraftnote := false
					for p := n.Parent; p != nil; p = p.Parent {
						if p.Data == "details" && uiAttr(p, "data-path") == "draftnote" {
							underDraftnote = true
							break
						}
					}
					if !underDraftnote {
						t.Errorf("Draftnote category %q is outside its root", uiAttr(n, "data-path"))
					}
				}
				if n.Data == "details" && uiAttr(n, "data-tag") != "" {
					groups[uiAttr(n, "data-tag")] = 0
				}
				if n.Data == "a" && uiAttr(n, "data-document") == "tagged" {
					for p := n.Parent; p != nil; p = p.Parent {
						if p.Data == "details" {
							groups[uiAttr(p, "data-tag")]++
							break
						}
					}
				}
			}
			if groups["医案/温病"] != 1 || groups["常用"] != 1 {
				t.Errorf("multi-tag sidebar=%v", groups)
			}
			if _, ok := groups["隐藏标签"]; ok {
				t.Error("trashed-only tag leaked into active categories")
			}
		})
	}
	for _, n := range uiElements(t, f.server.Routes(), "/") {
		if uiAttr(n, "data-tag") != "" || strings.HasPrefix(uiAttr(n, "href"), "/draftnote/note?") {
			t.Error("Draftnote tag or note leaked into the formal document directory")
		}
	}
}

func TestDraftnoteReadingUsesOnlyBodyTitle(t *testing.T) {
	f := draftnoteWorkspace(t)
	before := f.git(f.bare, "rev-parse", "refs/heads/draftnote")
	for _, path := range []string{"/draftnote/note?id=plain", "/draftnote/note?id=plain&rev=" + before} {
		headings := 0
		for _, node := range uiElements(t, f.server.Routes(), path) {
			if node.Data != "h1" {
				continue
			}
			headings++
			insideBody := false
			for parent := node.Parent; parent != nil; parent = parent.Parent {
				if parent.Data == "article" && strings.Contains(" "+uiAttr(parent, "class")+" ", " wiki-body ") {
					insideBody = true
				}
			}
			if !insideBody {
				t.Errorf("%s: generated a standalone note title outside the body", path)
			}
		}
		if headings != 1 {
			t.Errorf("%s: got %d titles, want the single body title", path, headings)
		}
	}
	if f.git(f.bare, "rev-parse", "refs/heads/draftnote") != before {
		t.Fatal("reading layout modified the notes repository")
	}
}

func TestDraftnoteDirectorySectionsHTTP(t *testing.T) {
	f := draftnoteWorkspace(t)
	for _, path := range []string{"/", "/view?p=published%2Fread-only.md", "/draftnote", "/draftnote/note?id=tagged", "/draftnote/edit?id=tagged"} {
		sections := map[string]int{}
		roots := 0
		formalDocument := false
		for _, n := range uiElements(t, f.server.Routes(), path) {
			if key := uiAttr(n, "data-nav-tree"); key != "" {
				sections[key]++
			}
			if n.Data == "details" && uiAttr(n, "data-path") == "draftnote" {
				roots++
			}
			if n.Data == "details" && uiAttr(n, "data-path") == "published" {
				formalDocument = true
				for p := n.Parent; p != nil; p = p.Parent {
					if uiAttr(p, "data-nav-tree") == "draftnote" {
						t.Error("formal directory is inside Draftnote")
					}
				}
			}
		}
		if sections["files"] != 1 || sections["draftnote"] != 1 || roots != 1 || !formalDocument {
			t.Errorf("%s: expected two independent directory sections and one Draftnote folder, got %v roots=%d", path, sections, roots)
		}
	}
	groups := 0
	for _, n := range uiElements(t, f.server.Routes(), "/draftnote/navigation") {
		if n.Data == "details" && uiAttr(n, "data-tag") != "" {
			groups++
		}
	}
	if groups != 3 {
		t.Errorf("read-only directory fragment has %d tag groups, want 3", groups)
	}
}

func TestDraftnoteHistoryHighlightsEscapedChanges(t *testing.T) {
	f := draftnoteWorkspace(t)
	before := f.git(f.work, "rev-parse", "HEAD")
	path := filepath.Join(f.work, "notes", "tagged.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var note map[string]any
	if err = json.Unmarshal(data, &note); err != nil {
		t.Fatal(err)
	}
	note["body"] = "# 第一条\n\n更新 <img src=x onerror=alert(1)>"
	data, err = json.Marshal(note)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	f.git(f.work, "add", "notes")
	f.git(f.work, "commit", "-m", "change body")
	f.git(f.work, "push", f.bare, "draftnote")
	if err = f.server.draftnote.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	f.server.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/draftnote/compare?"+url.Values{"id": {"tagged"}, "from": {before}}.Encode(), nil))
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, `class="diff-line diff-add"`) || !strings.Contains(body, `class="diff-line diff-del"`) {
		t.Fatalf("highlighted diff absent, status=%d", w.Code)
	}
	if strings.Contains(body, "<img") || !strings.Contains(body, "&lt;img") {
		t.Fatal("diff content was not escaped")
	}
}

func TestDraftnoteAppHistoryPairsPreviousRevision(t *testing.T) {
	f := draftnoteWorkspace(t)
	previous := f.git(f.work, "rev-parse", "HEAD")
	path := filepath.Join(f.work, "notes", "tagged.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var note map[string]any
	if err = json.Unmarshal(data, &note); err != nil {
		t.Fatal(err)
	}
	note["body"] = "# 第二版\n\n新增正文"
	data, err = json.Marshal(note)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	f.git(f.work, "add", "notes")
	f.git(f.work, "commit", "-m", "second revision")
	f.git(f.work, "push", f.bare, "draftnote")
	current := f.git(f.work, "rev-parse", "HEAD")
	if err = f.server.draftnote.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	f.server.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/draftnote/history?id=tagged", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `id="rev-list"`) || strings.Contains(w.Body.String(), `class="revision-select"`) {
		t.Fatal("history must use App revision list and diff panel")
	}
	for _, sha := range []string{current, previous} {
		response, err := http.Get(f.app.URL + "/draftnote/revision-diff?" + url.Values{"id": {"tagged"}, "rev": {sha}}.Encode())
		if err != nil {
			t.Fatal(err)
		}
		var result struct{ Previous, Current string }
		err = json.NewDecoder(response.Body).Decode(&result)
		response.Body.Close()
		if err != nil || response.StatusCode != 200 {
			t.Fatalf("revision diff status=%d err=%v", response.StatusCode, err)
		}
		if sha == current && (result.Previous != "\n# 第一条\n\n正文" || result.Current != "# 第二版\n\n新增正文") {
			t.Fatal("selected revision must be compared with its predecessor, not itself")
		}
		if sha == previous && result.Previous != "" {
			t.Fatal("first revision must be compared with empty body")
		}
	}
}

func TestDraftnoteEditorHTTPBoundaries(t *testing.T) {
	f := draftnoteWorkspace(t)
	w := httptest.NewRecorder()
	f.server.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/draftnote/edit?id=tagged", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `id="draftnote-edit"`) || !strings.Contains(w.Body.String(), `name="base"`) {
		t.Fatalf("editor unavailable: status=%d", w.Code)
	}
	for _, tc := range []struct {
		method, path, origin string
		want                 int
	}{
		{"GET", "/draftnote/save", "", http.StatusMethodNotAllowed},
		{"POST", "/draftnote/save", "https://attacker.test", http.StatusForbidden},
		{"GET", "/draftnote/edit?id=trashed", "", http.StatusForbidden},
		{"GET", "/draftnote/edit?id=../documents/wiki.md", "", http.StatusBadRequest},
		{"GET", "/draftnote/edit?id=tagged&rev=" + f.git(f.work, "rev-parse", "HEAD"), "", http.StatusForbidden},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader("id=tagged&body=unsafe"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		w := httptest.NewRecorder()
		f.server.Routes().ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s %s=%d, want %d", tc.method, tc.path, w.Code, tc.want)
		}
	}
	if script := os.Getenv("DRAFTNOTE_WORKSPACE_BROWSER_SCRIPT"); script != "" {
		cmd := exec.Command("python3", script)
		cmd.Env = append(os.Environ(), "BASE_URL="+f.app.URL)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("workspace browser: %v\n%s", err, out)
		}
		t.Log(string(out))
		wire := f.git(f.bare, "show", "refs/heads/draftnote:notes/tagged.json")
		var note map[string]any
		if err = json.Unmarshal([]byte(wire), &note); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(wire, "Web edited") || note["pinned"] != true {
			t.Fatal("browser save did not push body or preserve App metadata")
		}
	}
}

func TestDraftnoteSavePushesAndRejectsStaleEditor(t *testing.T) {
	f := draftnoteWorkspace(t)
	var base string
	for _, n := range uiElements(t, f.server.Routes(), "/draftnote/edit?id=tagged") {
		if n.Data == "input" && uiAttr(n, "name") == "base" {
			base = uiAttr(n, "value")
		}
	}
	if base == "" {
		t.Fatal("editor version missing")
	}
	post := func(base, body string, want int) map[string]any {
		t.Helper()
		response, err := http.PostForm(f.app.URL+"/draftnote/save", url.Values{"id": {"tagged"}, "base": {base}, "body": {body}, "tags": {"常用\n新标签"}})
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var result map[string]any
		if err = json.NewDecoder(response.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != want {
			t.Fatalf("save status=%d want=%d result=%v", response.StatusCode, want, result)
		}
		return result
	}
	result := post(base, "# HTTP edited\n\n已推送", http.StatusOK)
	newBase, ok := result["base"].(string)
	if !ok || newBase == "" || newBase == base {
		t.Fatal("successful save did not return updated version")
	}
	remote := f.git(f.bare, "show", "refs/heads/draftnote:notes/tagged.json")
	if !strings.Contains(remote, "HTTP edited") || !strings.Contains(remote, `"pinned": true`) && !strings.Contains(remote, `"pinned":true`) {
		t.Fatal("save failed to push compatible note metadata")
	}
	commit := f.git(f.bare, "rev-parse", "refs/heads/draftnote")
	post(base, "stale editor must not overwrite", http.StatusConflict)
	if f.git(f.bare, "rev-parse", "refs/heads/draftnote") != commit {
		t.Fatal("stale editor changed remote history")
	}
	f.git(f.bare, "config", "http.receivepack", "false")
	post(newBase, "failed push must not publish", http.StatusBadGateway)
	if f.git(f.bare, "rev-parse", "refs/heads/draftnote") != commit {
		t.Fatal("failed save changed remote history")
	}
	response, err := http.Get(f.app.URL + "/draftnote/note?id=tagged")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || strings.Contains(string(body), "failed push must not publish") {
		t.Fatal("failed push appeared as saved state")
	}
}
