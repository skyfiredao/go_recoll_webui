package server

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go_recoll_webui/internal/draftnote"
)

func TestDraftnoteEntryRequiresConfiguration(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("# Note"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: root, DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	check := func(want bool) {
		t.Helper()
		for _, path := range []string{"/", "/browse", "/view?p=note.md", "/draftnote"} {
			found := false
			for _, node := range uiElements(t, s.Routes(), path) {
				if uiAttr(node, "data-nav-tree") == "draftnote" {
					found = true
				}
			}
			if found != want {
				t.Errorf("%s: Draftnote entry=%t, want %t", path, found, want)
			}
		}
	}
	check(false)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer remote.Close()
	if err := s.draftnote.Save(draftnote.Config{RepoURL: remote.URL + "/source.git"}, false, false); err != nil {
		t.Fatal(err)
	}
	check(true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.draftnote.Sync(ctx); err == nil {
		t.Fatal("unavailable repository unexpectedly synchronized")
	}
	check(true)
	if err := s.draftnote.Save(draftnote.Config{}, false, false); err != nil {
		t.Fatal(err)
	}
	check(false)
}

func TestDraftnoteSyncErrorIsShownOnce(t *testing.T) {
	data := t.TempDir()
	docs := filepath.Join(data, "documents")
	if err := os.Mkdir(docs, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: docs, DataDir: data})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	app := httptest.NewServer(s.Routes())
	defer app.Close()
	for _, path := range []string{"/draftnote/sync", "/settings", "/draftnote"} {
		var response *http.Response
		if path == "/draftnote/sync" {
			response, err = http.PostForm(app.URL+path, url.Values{})
		} else {
			response, err = http.Get(app.URL + path)
		}
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		wantStatus := http.StatusOK
		if path == "/draftnote/sync" {
			wantStatus = http.StatusBadGateway
		}
		count := strings.Count(string(body), "no Draftnote repository configured")
		separate := strings.Contains(string(body), `class="source-error" role="alert"`)
		if response.StatusCode != wantStatus || count != 1 || !separate {
			t.Errorf("%s: status=%d error count=%d separate error=%t", path, response.StatusCode, count, separate)
		}
	}
	if script := os.Getenv("DRAFTNOTE_STATUS_BROWSER_SCRIPT"); script != "" {
		cmd := exec.Command("python3", script, "WikiBrowserTest.test_draftnote_error_is_separate_compact_line")
		cmd.Env = append(os.Environ(), "BASE_URL="+app.URL)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("Draftnote status browser: %v\n%s", err, out)
		}
		t.Log(string(out))
	}
}

func TestDraftnoteHTTPWorkflow(t *testing.T) {
	root := t.TempDir()
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.test", "GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.test")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("fixture git failed: %v %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	work := filepath.Join(root, "work")
	bare := filepath.Join(root, "source.git")
	git(root, "init", "--bare", bare)
	git(root, "init", "-b", "draftnote", work)
	if err := os.Mkdir(filepath.Join(work, "notes"), 0700); err != nil {
		t.Fatal(err)
	}
	note := `{"id":"note-a","title":"fixture","created":"2026-09-01T00:00:00Z","updated":"2026-09-01T00:00:00Z","body":"old body\n"}`
	if err := os.WriteFile(filepath.Join(work, "notes", "note-a.json"), []byte(note), 0600); err != nil {
		t.Fatal(err)
	}
	scriptNote := `{"id":"z-script","title":"shell fixture","created":"2026-09-01T00:00:00Z","updated":"2026-09-01T00:00:00Z","filetype":"sh","body":"# keep this comment\necho hello > result.txt\n"}`
	if err := os.WriteFile(filepath.Join(work, "notes", "z-script.json"), []byte(scriptNote), 0600); err != nil {
		t.Fatal(err)
	}
	git(work, "add", "notes")
	git(work, "commit", "-m", "plain revision")
	first := git(work, "rev-parse", "HEAD")
	encrypted := `{"id":"note-a","title":"fixture","tags":[],"created":"2026-09-01T00:00:00Z","updated":"2026-09-01T00:00:00Z","body":["yk39X/92i/+plwU75MsTy2ib1vawraWryiCYNtPzAVeA","BDcZQ9fJiMtJiEHAdMKVcaEUOFY6Ysw="],"body_encryption_version":1,"body_key_check":"SxBUFVOEQQjcZilAe0AStP7nNiVsl2njkS4/RBihNNHDInXvRbw="}`
	if err := os.WriteFile(filepath.Join(work, "notes", "note-a.json"), []byte(encrypted), 0600); err != nil {
		t.Fatal(err)
	}
	git(work, "add", "notes")
	git(work, "commit", "-m", "encrypted revision")
	git(work, "push", bare, "draftnote")
	backend := &cgi.Handler{Path: filepath.Join(git(root, "--exec-path"), "git-http-backend"), Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}}
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, token, ok := r.BasicAuth()
		if !ok || user != "fixture" || token != "http-test-secret" {
			w.Header().Set("WWW-Authenticate", `Basic realm="fixture"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	defer remote.Close()
	data := t.TempDir()
	docs := filepath.Join(data, "documents")
	if err := os.Mkdir(docs, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: docs, DataDir: data})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	app := httptest.NewServer(s.Routes())
	defer app.Close()
	client := &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string) string {
		t.Helper()
		response, err := client.Get(app.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d %v %s", path, response.StatusCode, err, body)
		}
		if path != "/" && response.Header.Get("Cache-Control") != "no-store" {
			t.Error("private response must not be cached")
		}
		return string(body)
	}
	post := func(path string, fields url.Values, origin string, want int) {
		t.Helper()
		r, err := http.NewRequest(http.MethodPost, app.URL+path, strings.NewReader(fields.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != want {
			t.Fatalf("POST %s = %d, want %d: %v %s", path, response.StatusCode, want, err, body)
		}
		if len(response.Cookies()) != 0 {
			t.Error("Draftnote configuration must not use cookies")
		}
	}
	fields := url.Values{"repo_url": {remote.URL + "/source.git"}, "username": {"fixture"}, "token": {"http-test-secret"}, "pin": {"012345"}, "branch": {"draftnote"}}
	post("/draftnote/config", fields, "https://attacker.test", http.StatusForbidden)
	post("/draftnote/config", fields, app.URL, http.StatusSeeOther)
	settings := get("/settings")
	if strings.Contains(settings, "http-test-secret") || strings.Contains(settings, `value="012345"`) {
		t.Fatal("settings reflected a saved secret")
	}
	if !strings.Contains(settings, remote.URL) || !strings.Contains(settings, "aes-gcm-siv-v1") {
		t.Fatal("saved source or compatibility status missing")
	}
	if body := get("/draftnote"); !strings.Contains(body, "fixture") {
		t.Fatal("temporary note missing from Draftnote area")
	}
	if body := get("/draftnote/note?id=note-a"); !strings.Contains(body, "first paragraph") || !strings.Contains(body, "正文") || strings.Contains(body, "yk39X/") {
		t.Fatal("note did not render decrypted content")
	}
	if body := html.UnescapeString(get("/draftnote/note?id=z-script")); !strings.Contains(body, "<pre><code># keep this comment\necho hello > result.txt\n</code></pre>") {
		t.Fatal("shell note must preserve literal source formatting")
	}
	if body := get("/draftnote/history?id=note-a"); !strings.Contains(body, "plain revision") || !strings.Contains(body, "encrypted revision") {
		t.Fatal("history missing revisions")
	}
	if body := get("/draftnote/note?id=note-a&rev=" + first); !strings.Contains(body, "old body") {
		t.Fatal("historical plaintext note was not readable with PIN configured")
	}
	if body := html.UnescapeString(get("/draftnote/compare?id=note-a&from=" + first)); !strings.Contains(body, "- old body") || !strings.Contains(body, "+ first paragraph") || strings.Contains(body, "yk39X/") {
		t.Fatal("comparison was not based on decrypted bodies")
	}
	if body := get("/"); strings.Contains(body, "note-a") {
		t.Fatal("Draftnote note leaked into formal document tree")
	}
	fields.Set("pin", "999999")
	fields.Set("token", "")
	post("/draftnote/config", fields, app.URL, http.StatusSeeOther)
	if body := get("/draftnote/note?id=note-a"); !strings.Contains(body, "incorrect PIN") || strings.Contains(body, "yk39X/") {
		t.Fatal("incorrect PIN must produce an explicit error without ciphertext")
	}
	fields.Set("pin", "012345")
	post("/draftnote/config", fields, app.URL, http.StatusSeeOther)
	if script := os.Getenv("DRAFTNOTE_BROWSER_SCRIPT"); script != "" {
		cmd := exec.Command("python3", script, "DraftnoteBrowserTest.test_workflow")
		cmd.Env = append(os.Environ(), "BASE_URL="+app.URL, "DRAFTNOTE_FIRST="+first)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("browser workflow: %v\n%s", err, out)
		} else {
			t.Log(string(out))
		}
	}
}

func TestDraftnoteSettingsAcceptHTTPSProxyOrigin(t *testing.T) {
	s, err := New(Config{TopDir: t.TempDir(), DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, test := range []struct {
		origin string
		want   int
	}{{"https://wiki.example.test", http.StatusSeeOther}, {"https://attacker.test", http.StatusForbidden}, {"null", http.StatusForbidden}} {
		r := httptest.NewRequest("POST", "http://wiki.example.test/draftnote/config", strings.NewReader("branch=draftnote"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", test.origin)
		w := httptest.NewRecorder()
		s.Routes().ServeHTTP(w, r)
		if w.Code != test.want {
			t.Errorf("origin %s: status %d, want %d", test.origin, w.Code, test.want)
		}
	}
}

func TestDraftnoteDataMustStayOutsidePublishedDocuments(t *testing.T) {
	documents := t.TempDir()
	s, err := New(Config{TopDir: documents, DataDir: documents})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != http.StatusOK {
		t.Fatal("invalid Draftnote configuration must not disable the wiki")
	}
	if _, err := os.Stat(filepath.Join(documents, "config")); !os.IsNotExist(err) {
		t.Fatal("private configuration directory was created in the published document tree")
	}
	w = httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/draftnote/config", strings.NewReader("branch=draftnote"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	s.Routes().ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatal("Draftnote writes must be disabled for an overlapping data directory")
	}
}
