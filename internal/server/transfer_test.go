package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"go_recoll_webui/internal/transfer"
)

func TestTransferWorkspaceBrowser(t *testing.T) {
	script := os.Getenv("TRANSFER_WORKSPACE_BROWSER_SCRIPT")
	if script == "" {
		t.Skip("requires Chromium and the browser integration script")
	}
	if _, err := exec.LookPath("recollindex"); err != nil {
		t.Fatal(err)
	}
	f := draftnoteWorkspace(t)
	conf := t.TempDir()
	configuration := "topdirs = " + f.server.topDir + "\ndbdir = " + filepath.Join(conf, "xapiandb") + "\ndefaultcharset = UTF-8\nfollowLinks = 0\nnoaspell = 1\n"
	if err := os.WriteFile(filepath.Join(conf, "recoll.conf"), []byte(configuration), 0600); err != nil {
		t.Fatal(err)
	}
	if err := f.server.transfers.Close(); err != nil {
		t.Fatal(err)
	}
	service, err := transfer.Open(transfer.Config{DataDir: f.server.cfg.DataDir, DocumentsDir: f.server.topDir, ConfDir: conf, Backend: f.server.draftnote, Refresh: f.server.lexicon.Refresh})
	if err != nil {
		t.Fatal(err)
	}
	f.server.transfers = service
	source := `<!doctype html><html><head><title>测试源</title></head><body><main id="rendered-md"><h1>测试源</h1><p>保留<strong>粗体</strong></p><table><tr><th>项目</th><th>值</th></tr><tr><td>A</td><td>B</td></tr></table><pre><code class="language-mermaid">flowchart LR
A[开始] --&gt; B[结束]
</code></pre></main></body></html>`
	if err := os.WriteFile(filepath.Join(f.server.topDir, "published", "source.html"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", script)
	cmd.Env = append(os.Environ(), "BASE_URL="+f.app.URL, "TRANSFER_DOCUMENTS="+f.server.topDir, "TRANSFER_GIT="+f.bare)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("transfer browser: %v\n%s", err, out)
	}
	t.Log(string(out))
	query := exec.Command("recollq", "-c", conf, "-b", "transferbrowseruniquetoken")
	results, err := query.CombinedOutput()
	if err != nil || !strings.Contains(string(results), "source.html") || strings.Contains(string(results), "browser.md") {
		t.Fatalf("real search missing published HTML: %v\n%s", err, results)
	}
	t.Logf("real Recoll query: %s", results)
}

type transferReply struct {
	OperationID                    string `json:"operation_id"`
	NoteID                         string `json:"note_id"`
	Kind, Status, Path, URL, Error string
	CanExecute                     bool `json:"can_execute"`
	NoteDeleted                    bool `json:"note_deleted"`
	Result                         *transferReply
}

func transferPost(t *testing.T, app, path string, values url.Values) (transferReply, int) {
	t.Helper()
	response, err := http.PostForm(app+path, values)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var result transferReply
	if err = json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result, response.StatusCode
}

func TestTransferActionsAndBoundaries(t *testing.T) {
	f := draftnoteWorkspace(t)
	for _, tc := range []struct{ path, kind string }{
		{"/view?p=published%2Fread-only.md", "copy"},
		{"/draftnote/note?id=tagged", "publish"},
	} {
		found := false
		for _, node := range uiElements(t, f.server.Routes(), tc.path) {
			if node.Data == "button" && uiAttr(node, "data-transfer-kind") == tc.kind {
				found = true
				if !strings.Contains(" "+uiAttr(node, "class")+" ", " primary ") {
					t.Errorf("%s: %s action must use the shared primary button style", tc.path, tc.kind)
				}
			}
		}
		if !found {
			t.Errorf("%s: missing %s action", tc.path, tc.kind)
		}
	}
	for _, tc := range []struct {
		method, path, origin string
		want                 int
	}{
		{"GET", "/transfer/execute", "", http.StatusMethodNotAllowed},
		{"POST", "/transfer/prepare", "https://attacker.test", http.StatusForbidden},
		{"POST", "/transfer/execute", "https://attacker.test", http.StatusForbidden},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader("kind=copy&path=published%2Fread-only.md"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		w := httptest.NewRecorder()
		f.server.Routes().ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s %s=%d want %d", tc.method, tc.path, w.Code, tc.want)
		}
	}
}

func TestFormalDocumentBodyTitleAndDeleteAction(t *testing.T) {
	f := draftnoteWorkspace(t)
	file := filepath.Join(f.server.topDir, "published", "read-only.md")
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	headings, deletion := 0, false
	for _, node := range uiElements(t, f.server.Routes(), "/view?p=published%2Fread-only.md") {
		if node.Data == "h1" {
			headings++
			insideBody := false
			for parent := node.Parent; parent != nil; parent = parent.Parent {
				if parent.Data == "article" && strings.Contains(" "+uiAttr(parent, "class")+" ", " wiki-body ") {
					insideBody = true
				}
			}
			if !insideBody {
				t.Error("formal view generated a second title outside the document body")
			}
		}
		if node.Data == "button" && uiAttr(node, "data-transfer-kind") == "delete" {
			deletion = true
			if uiAttr(node, "data-document-path") != "published/read-only.md" {
				t.Error("delete action does not bind the current file path")
			}
		}
	}
	if headings != 1 || !deletion {
		t.Fatalf("formal document: headings=%d delete=%v", headings, deletion)
	}
	after, err := os.ReadFile(file)
	if err != nil || string(after) != string(original) {
		t.Fatal("rendering changed the source document")
	}
}

func TestTransferCopyPublishAndRetryHTTP(t *testing.T) {
	var fail atomic.Bool
	var indexed atomic.Int64
	f := draftnoteWorkspace(t, func(ctx context.Context, path string) error {
		indexed.Add(1)
		if _, err := os.ReadFile(path); err != nil {
			return err
		}
		if fail.Load() {
			return errors.New("fixture index unavailable")
		}
		return nil
	})
	source := filepath.Join(f.server.topDir, "published", "source.html")
	original := `<html><head><title>测试源</title></head><body><div id="rendered-md"><h1>测试源</h1><p>保留<strong>粗体</strong></p><table><tr><th>项目</th><th>值</th></tr><tr><td>A</td><td>B</td></tr></table></div><script>window.pwned=1</script></body></html>`
	if err := os.WriteFile(source, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	preview, status := transferPost(t, f.app.URL, "/transfer/prepare", url.Values{"kind": {"copy"}, "path": {"published/source.html"}})
	if status != 200 || !preview.CanExecute {
		t.Fatalf("copy preview: %d %+v", status, preview)
	}
	copy, status := transferPost(t, f.app.URL, "/transfer/execute", url.Values{"operation_id": {preview.OperationID}})
	if status != 200 || copy.NoteID == "" || copy.Status != "complete" {
		t.Fatalf("copy: %d %+v", status, copy)
	}
	state, err := f.server.draftnote.Edit(t.Context(), copy.NoteID)
	if err != nil || !strings.Contains(state.Note.Body, "**粗体**") || strings.Contains(state.Note.Body, "window.pwned") {
		t.Fatalf("Markdown copy unavailable: %v", err)
	}
	before, err := os.ReadFile(source)
	if err != nil || string(before) != original {
		t.Fatal("copy modified the original")
	}
	commit := f.git(f.bare, "rev-parse", "refs/heads/draftnote")
	replay, status := transferPost(t, f.app.URL, "/transfer/execute", url.Values{"operation_id": {preview.OperationID}})
	if status != 200 || replay.NoteID != copy.NoteID || f.git(f.bare, "rev-parse", "refs/heads/draftnote") != commit {
		t.Fatal("copy replay duplicated its note")
	}
	publish, status := transferPost(t, f.app.URL, "/transfer/prepare", url.Values{"kind": {"publish"}, "id": {copy.NoteID}, "path": {"published/输出.md"}})
	if status != 200 || !publish.CanExecute {
		t.Fatalf("publish preview: %d %+v", status, publish)
	}
	result, status := transferPost(t, f.app.URL, "/transfer/execute", url.Values{"operation_id": {publish.OperationID}})
	if status != 200 || result.NoteDeleted {
		t.Fatalf("publish: %d %+v", status, result)
	}
	markdown, err := os.ReadFile(filepath.Join(f.server.topDir, "published", "输出.md"))
	if err != nil || string(markdown) != state.Note.Body || indexed.Load() != 1 {
		t.Fatal("publication did not write/index the expected Markdown")
	}
	_, err = f.server.draftnote.Edit(t.Context(), copy.NoteID)
	if err != nil {
		t.Fatal("unchecked delete removed source note")
	}
	blocked, status := transferPost(t, f.app.URL, "/transfer/prepare", url.Values{"kind": {"publish"}, "id": {copy.NoteID}, "path": {"published/输出.md"}})
	if status != 200 || blocked.CanExecute {
		t.Fatal("existing document was executable without overwrite consent")
	}
	cleanup, status := transferPost(t, f.app.URL, "/transfer/prepare", url.Values{"kind": {"publish"}, "id": {copy.NoteID}, "path": {"published/source.html"}, "overwrite": {"1"}, "delete_draftnote": {"1"}})
	if status != 200 || !cleanup.CanExecute {
		t.Fatalf("overwrite preview: %d %+v", status, cleanup)
	}
	fail.Store(true)
	partial, status := transferPost(t, f.app.URL, "/transfer/execute", url.Values{"operation_id": {cleanup.OperationID}})
	if status < 400 || partial.Result == nil || partial.Result.Status != "index_pending" {
		t.Fatalf("partial publication: %d %+v", status, partial)
	}
	if _, err = f.server.draftnote.Edit(t.Context(), copy.NoteID); err != nil {
		t.Fatal("index failure deleted the source note")
	}
	written, err := os.ReadFile(source)
	if err != nil || !strings.Contains(string(written), "<h1") || strings.Contains(string(written), "**粗体**") {
		t.Fatal("HTML target received raw Markdown")
	}
	fail.Store(false)
	complete, status := transferPost(t, f.app.URL, "/transfer/execute", url.Values{"operation_id": {cleanup.OperationID}})
	if status != 200 || !complete.NoteDeleted {
		t.Fatalf("cleanup retry: %d %+v", status, complete)
	}
	probe := exec.Command("git", "--git-dir="+f.bare, "cat-file", "-e", "refs/heads/draftnote:notes/"+copy.NoteID+".json")
	if err = probe.Run(); err == nil {
		t.Fatal("verified cleanup did not remove the Git source")
	}
	after, err := os.ReadFile(source)
	if err != nil || string(after) != string(written) {
		t.Fatal("retry rewrote the already-published file")
	}
	response, err := http.Get(f.app.URL + complete.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 200 || !strings.Contains(string(body), "测试源") {
		t.Fatal("published document not independently readable")
	}
}
