package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLexiconHTTPWorkflow(t *testing.T) {
	data := t.TempDir()
	docs := filepath.Join(data, "documents")
	write := func(path, body string) {
		t.Helper()
		full := filepath.Join(docs, path)
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("reader.html", `<html><title>读本</title><body><div id="rendered-md"><p>桂枝<strong>汤</strong>主之。桂枝方、独有词、关联词。</p><pre>桂枝汤</pre><a href="https://example.test">桂枝汤</a></div></body></html>`)
	write("a/桂枝汤.md", "# 桂枝汤\n\n正文")
	write("b/002桂枝汤（《本经》）.html", "<html><title> 002桂枝汤（《本经》） </title><body>另一个医案</body></html>")
	write("独有词.md", "# 独有词")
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
		if err != nil || response.StatusCode != 200 {
			t.Fatalf("GET %s = %d: %v %s", path, response.StatusCode, err, body)
		}
		return string(body)
	}
	post := func(path string, fields url.Values, origin string, want int) string {
		t.Helper()
		r, err := http.NewRequest("POST", app.URL+path, strings.NewReader(fields.Encode()))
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
		return response.Header.Get("Location")
	}
	get("/dictionary")
	post("/dictionary/refresh", url.Values{}, app.URL, 303)
	if body := get("/view?p=reader.html"); strings.Contains(body, `data-term-id=`) {
		t.Fatal("document scan must not create dictionary words")
	}
	fields := url.Values{"text": {"桂枝汤"}, "aliases": {"桂枝方"}, "enabled": {"1"}, "mode": {"auto"}}
	post("/dictionary/save", fields, "https://attacker.test", 403)
	location := post("/dictionary/save", fields, app.URL, 303)
	parsed, err := url.Parse(location)
	if err != nil || parsed.Query().Get("id") == "" {
		t.Fatalf("missing saved term ID: %q %v", location, err)
	}
	id := parsed.Query().Get("id")
	fields.Set("text", "独有词")
	fields.Set("aliases", "")
	post("/dictionary/save", fields, app.URL, 303)
	if body := get("/view?p=reader.html"); !strings.Contains(body, `data-term-id="`+id+`"`) || !strings.Contains(body, "桂枝<strong>汤</strong>") || !strings.Contains(body, `<pre>桂枝汤</pre>`) || !strings.Contains(body, `href="https://example.test"`) {
		t.Fatal("linked reading did not preserve inline formatting and protected elements")
	}
	if body := get("/preview?p=reader.html&q=" + url.QueryEscape("桂枝汤")); !strings.Contains(body, `data-new-tab="true"`) || !strings.Contains(body, `target="_blank"`) {
		t.Fatal("preview dictionary targets must not replace the standalone preview")
	}
	var candidates struct {
		Targets []struct {
			Path, Title, URL string
		}
	}
	if err := json.Unmarshal([]byte(get("/links/targets?id="+id+"&source=reader.html")), &candidates); err != nil || len(candidates.Targets) != 2 {
		t.Fatalf("ambiguous targets: %+v %v", candidates, err)
	}
	for _, target := range candidates.Targets {
		if !strings.HasPrefix(target.URL, "/view?p=") || target.Path == "" || target.Title == "" {
			t.Fatal("incomplete target identity")
		}
	}
	manualLocation := post("/dictionary/save", url.Values{"text": {"关联词"}, "enabled": {"1"}, "mode": {"manual"}, "targets": {"a/桂枝汤.md"}}, app.URL, 303)
	manualURL, err := url.Parse(manualLocation)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(docs, "a/桂枝汤.md")); err != nil {
		t.Fatal(err)
	}
	post("/dictionary/refresh", url.Values{}, app.URL, 303)
	if body := get(manualURL.String()); !strings.Contains(body, "a/桂枝汤.md") {
		t.Fatal("scan discarded a missing manual binding")
	}
	if err := json.Unmarshal([]byte(get("/links/targets?id="+id)), &candidates); err != nil || len(candidates.Targets) != 1 {
		t.Fatal("catalog refresh did not remove missing automatic candidate")
	}
	post("/dictionary/save", url.Values{"text": {"其他词"}, "aliases": {"桂枝方"}, "enabled": {"1"}, "mode": {"auto"}}, app.URL, 400)
	post("/dictionary/delete", url.Values{"id": {manualURL.Query().Get("id")}}, app.URL, 303)
	if _, err := os.Stat(filepath.Join(docs, "reader.html")); err != nil {
		t.Fatal("deleting a dictionary word changed source documents")
	}
	if script := os.Getenv("LEXICON_BROWSER_SCRIPT"); script != "" {
		write("a/桂枝汤.md", "# 桂枝汤\n\n正文")
		post("/dictionary/refresh", url.Values{}, app.URL, 303)
		cmd := exec.Command("python3", script)
		cmd.Env = append(os.Environ(), "BASE_URL="+app.URL, "LEXICON_TERM_ID="+id)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("lexicon browser: %v\n%s", err, out)
		} else {
			t.Log(string(out))
		}
	}
}

func TestLexiconRefreshesOnlyOnManualRefresh(t *testing.T) {
	data := t.TempDir()
	docs := filepath.Join(data, "documents")
	if err := os.Mkdir(docs, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: docs, DataDir: data, CatalogInterval: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	r := httptest.NewRequest("POST", "/dictionary/save", strings.NewReader(url.Values{"text": {"后增词"}, "enabled": {"1"}, "mode": {"auto"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther {
		t.Fatal(w.Code, w.Body.String())
	}
	location, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "后增词.md"), []byte("# 文档"), 0600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(60 * time.Millisecond)
	w = httptest.NewRecorder()
	s.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/links/targets?id="+location.Query().Get("id"), nil))
	var result struct{ Targets []struct{ Path string } }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if len(result.Targets) != 0 {
		t.Fatalf("catalog should not auto-scan without manual refresh: %+v", result.Targets)
	}
	refreshReq := httptest.NewRequest("POST", "/dictionary/refresh", nil)
	w = httptest.NewRecorder()
	s.Routes().ServeHTTP(w, refreshReq)
	if w.Code != http.StatusSeeOther {
		t.Fatal(w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	s.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/links/targets?id="+location.Query().Get("id"), nil))
	result.Targets = nil
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if len(result.Targets) != 1 || result.Targets[0].Path != "后增词.md" {
		t.Fatalf("manual refresh did not discover the new document: %+v", result.Targets)
	}
}

func TestLexiconCanBeDisabledForImplicitFilesystemRoot(t *testing.T) {
	implicitRoot := t.TempDir()
	data := t.TempDir()
	if err := os.WriteFile(filepath.Join(implicitRoot, "temporary.md"), []byte("not a published document"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{TopDir: implicitRoot, DataDir: data, DisableFileCatalog: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/dictionary", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), `id="lexicon-text"`) {
		t.Fatal("implicit filesystem root enabled dictionary editing")
	}
	if _, err := os.Stat(filepath.Join(data, "wiki.db")); !os.IsNotExist(err) {
		t.Fatal("implicit filesystem root was cataloged")
	}
}
