package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDictionaryMultilineImportHTTP(t *testing.T) {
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
	post := func(path, action, words, origin string, want int) string {
		t.Helper()
		values := url.Values{"action": {action}, "words": {words}}
		r, err := http.NewRequest("POST", app.URL+path, strings.NewReader(values.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != want {
			t.Fatalf("POST import = %d, want %d: %v %s", response.StatusCode, want, err, body)
		}
		return string(body)
	}
	count := func() int {
		t.Helper()
		n := 0
		for _, node := range uiElements(t, s.Routes(), "/dictionary") {
			if node.Data == "strong" && node.Parent != nil && node.Parent.Parent != nil && node.Parent.Parent.Parent != nil && uiAttr(node.Parent.Parent.Parent, "class") == "lexicon-terms" {
				n++
			}
		}
		return n
	}
	words := "新词甲\r\n 新词乙 \n新词甲\n\n"
	post("/dictionary/import", "confirm", words, "https://attacker.test", 403)
	preview := post("/dictionary/import", "preview", words, app.URL, 200)
	if !strings.Contains(preview, `id="import-preview"`) || count() != 0 {
		t.Fatal("preview missing or mutated the dictionary")
	}
	done := post("/dictionary/import", "confirm", words, app.URL, 200)
	if !strings.Contains(done, "已导入 2 个新词条") || count() != 2 {
		t.Fatal("batch import did not commit new terms")
	}
	post("/dictionary/import", "confirm", words, app.URL, 200)
	if count() != 2 {
		t.Fatal("repeat submission created duplicates")
	}
	post("/dictionary/import", "confirm", "合法新词\n无效\x00词", app.URL, 400)
	if count() != 2 {
		t.Fatal("invalid batch was partially committed")
	}
	if script := os.Getenv("LEXICON_IMPORT_BROWSER_SCRIPT"); script != "" {
		cmd := exec.Command("python3", script)
		cmd.Env = append(os.Environ(), "BASE_URL="+app.URL)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("import browser: %v\n%s", err, out)
		} else {
			t.Log(string(out))
		}
	}
}
