package transfer_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go_recoll_webui/internal/draftnote"
	"go_recoll_webui/internal/transfer"
)

func TestOpenRejectsMissingDocuments(t *testing.T) {
	s, err := transfer.Open(transfer.Config{DataDir: t.TempDir(), DocumentsDir: t.TempDir() + "/missing"})
	if s != nil || !errors.Is(err, transfer.ErrInvalid) {
		t.Fatalf("Open missing documents = %v, %v", s, err)
	}
}

type backend struct {
	source               string
	state                draftnote.EditState
	created              []draftnote.CreateRequest
	deleted              []draftnote.DeleteRequest
	createErr, deleteErr error
	deleteHook           func()
	createHook           func()
}

func (b *backend) Source(context.Context) (string, error)                    { return b.source, nil }
func (b *backend) Edit(context.Context, string) (draftnote.EditState, error) { return b.state, nil }
func (b *backend) Check(_ context.Context, id, base string) (draftnote.EditState, error) {
	if b.state.Note.ID != id || b.state.Base != base {
		return draftnote.EditState{}, draftnote.ErrConflict
	}
	return b.state, nil
}
func (b *backend) Create(_ context.Context, r draftnote.CreateRequest) (draftnote.EditState, error) {
	b.created = append(b.created, r)
	if b.createHook != nil {
		b.createHook()
	}
	if b.createErr != nil {
		return draftnote.EditState{}, b.createErr
	}
	return draftnote.EditState{Note: draftnote.Note{ID: r.ID, Title: r.Title, Body: r.Body, Created: r.Created, Source: r.Source}}, nil
}
func (b *backend) Delete(_ context.Context, r draftnote.DeleteRequest) error {
	b.deleted = append(b.deleted, r)
	if b.deleteHook != nil {
		b.deleteHook()
	}
	return b.deleteErr
}

func fixture(t *testing.T) (transfer.Config, *backend) {
	t.Helper()
	b := &backend{source: "repo-v1", state: draftnote.EditState{Note: draftnote.Note{ID: "note1", Title: "A title", Body: "# Heading\n\n**bold**\n", Filetype: "markdown", Source: "repo-v1"}, Base: "base-v1"}}
	c := transfer.Config{DataDir: t.TempDir(), DocumentsDir: t.TempDir(), Backend: b, Refresh: func(context.Context) error { return nil }, Index: func(context.Context, string) error { return nil }}
	return c, b
}

func open(t *testing.T, c transfer.Config) *transfer.Service {
	t.Helper()
	s, e := transfer.Open(c)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := s.Close(); e != nil {
			t.Error(e)
		}
	})
	return s
}

func TestCopyConvertsLocalBodyAndKeepsOriginal(t *testing.T) {
	c, b := fixture(t)
	if err := os.Mkdir(filepath.Join(c.DocumentsDir, "articles"), 0700); err != nil {
		t.Fatal(err)
	}
	source := `<html><head><title>Local article</title></head><body><nav>NOT CONTENT</nav><div id="rendered-md"><h1>Heading</h1><p><s>old</s> <a href="next.html">Next</a></p><table><tr><th>A</th><th>B</th></tr><tr><td>one</td><td>two</td></tr></table><svg><text>diagram</text></svg></div></body></html>`
	name := filepath.Join(c.DocumentsDir, "articles/source.html")
	if err := os.WriteFile(name, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	s := open(t, c)
	p, e := s.Prepare(context.Background(), transfer.Request{Kind: "copy", Path: "articles/source.html"})
	if e != nil {
		t.Fatal(e)
	}
	if !p.CanExecute || p.Title != "Local article" || len(p.Warnings) == 0 {
		t.Fatalf("preview: %+v", p)
	}
	r, e := s.Execute(context.Background(), p.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	if r.Status != "complete" || r.NoteID == "" || len(b.created) != 1 {
		t.Fatalf("result: %+v creates=%d", r, len(b.created))
	}
	n := b.created[0]
	for _, want := range []string{"# Heading", "~~old~~", "/view?p=articles%2Fnext.html", "| one | two |"} {
		if !strings.Contains(n.Body, want) {
			t.Errorf("missing %q in %q", want, n.Body)
		}
	}
	if !strings.Contains(strings.ReplaceAll(n.Body, " ", ""), "|A|B|") {
		t.Errorf("table header missing in %q", n.Body)
	}
	if strings.Contains(n.Body, "NOT CONTENT") || len(n.Tags) != 0 || n.ID != r.NoteID || n.Created == "" {
		t.Fatalf("create: %+v", n)
	}
	again, e := s.Execute(context.Background(), p.OperationID)
	if e != nil || again != r || len(b.created) != 1 {
		t.Fatalf("replay: %+v %v", again, e)
	}
	got, e := os.ReadFile(name)
	if e != nil || string(got) != source {
		t.Fatalf("original changed: %v", e)
	}
	info, e := os.Stat(filepath.Join(c.DataDir, "transfers.db"))
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("journal mode: %v %v", info, e)
	}
	data, e := os.ReadFile(filepath.Join(c.DataDir, "transfers.db"))
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(data), "NOT CONTENT") || strings.Contains(string(data), "<h1>") {
		t.Fatal("body leaked into metadata")
	}
}

func TestPublishIndexesBeforeCleanupAndRetriesWithoutWriting(t *testing.T) {
	c, b := fixture(t)
	failed := true
	indexes, refreshes := 0, 0
	c.Refresh = func(context.Context) error { refreshes++; return nil }
	c.Index = func(_ context.Context, name string) error {
		indexes++
		if name != filepath.Join(c.DocumentsDir, "published.html") {
			t.Errorf("index path %q", name)
		}
		if len(b.deleted) != 0 {
			t.Error("deleted before index")
		}
		if failed {
			return errors.New("index unavailable")
		}
		return nil
	}
	s := open(t, c)
	p, e := s.Prepare(context.Background(), transfer.Request{Kind: "publish", ID: "note1", Path: "published.html", DeleteDraftnote: true})
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.Execute(context.Background(), p.OperationID)
	if !errors.Is(e, transfer.ErrUnavailable) || r.Status != "index_pending" || r.NoteDeleted || len(b.deleted) != 0 {
		t.Fatalf("partial %+v %v deletes=%d", r, e, len(b.deleted))
	}
	name := filepath.Join(c.DocumentsDir, "published.html")
	data, e := os.ReadFile(name)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(data), "<h1>Heading</h1>") || !strings.Contains(string(data), "<strong>bold</strong>") || strings.Contains(string(data), "**bold**") {
		t.Fatalf("not rendered HTML: %s", data)
	}
	info, e := os.Stat(name)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	failed = false
	s = open(t, c)
	r, e = s.Execute(context.Background(), p.OperationID)
	if e != nil || r.Status != "complete" || !r.NoteDeleted || len(b.deleted) != 1 || b.deleted[0].Base != "base-v1" {
		t.Fatalf("retry %+v %v deletes=%+v", r, e, b.deleted)
	}
	after, e := os.Stat(name)
	if e != nil || !after.ModTime().Equal(info.ModTime()) {
		t.Fatalf("retry rewrote target: %v", e)
	}
	if indexes != 2 || refreshes != 2 {
		t.Fatalf("prerequisites indexes=%d refreshes=%d", indexes, refreshes)
	}
	r, e = s.Execute(context.Background(), p.OperationID)
	if e != nil || !r.NoteDeleted || len(b.deleted) != 1 {
		t.Fatalf("completed replay %+v %v", r, e)
	}
}

func TestOptionsListsOnlyExistingRealDirectories(t *testing.T) {
	c, _ := fixture(t)
	if e := os.MkdirAll(filepath.Join(c.DocumentsDir, "existing/sub"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(t.TempDir(), filepath.Join(c.DocumentsDir, "outside")); e != nil {
		t.Fatal(e)
	}
	s := open(t, c)
	o, e := s.Options(context.Background(), transfer.Request{Kind: "publish", ID: "note1"})
	if e != nil {
		t.Fatal(e)
	}
	if o.Path != "A title.md" || o.Title != "A title" || strings.Join(o.Directories, ",") != ".,existing,existing/sub" {
		t.Fatalf("options %+v", o)
	}
}

func TestUncertainDeleteSurvivesFailedReverification(t *testing.T) {
	c, b := fixture(t)
	b.deleteErr = errors.New("response lost")
	b.deleteHook = func() { b.state = draftnote.EditState{} }
	s := open(t, c)
	p, e := s.Prepare(context.Background(), transfer.Request{Kind: "publish", ID: "note1", Path: "p.md", DeleteDraftnote: true})
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.Execute(context.Background(), p.OperationID)
	if !errors.Is(e, transfer.ErrUnavailable) || r.Status != "cleanup_pending" || r.NoteDeleted {
		t.Fatalf("uncertain %+v %v", r, e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	c.Index = func(context.Context, string) error { return errors.New("temporary index failure") }
	s = open(t, c)
	r, e = s.Execute(context.Background(), p.OperationID)
	if !errors.Is(e, transfer.ErrUnavailable) || r.Status != "cleanup_pending" {
		t.Fatalf("must retain uncertain cleanup: %+v %v", r, e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	b.deleteErr = nil
	c.Index = func(context.Context, string) error { return nil }
	s = open(t, c)
	r, e = s.Execute(context.Background(), p.OperationID)
	if e != nil || !r.NoteDeleted || r.Status != "complete" || len(b.deleted) != 2 {
		t.Fatalf("reconciliation %+v %v deletes=%d", r, e, len(b.deleted))
	}
}

func TestConcurrentInstancesSerializeReplayWithContextBound(t *testing.T) {
	c, b := fixture(t)
	if e := os.WriteFile(filepath.Join(c.DocumentsDir, "source.md"), []byte("# one"), 0600); e != nil {
		t.Fatal(e)
	}
	s1, s2 := open(t, c), open(t, c)
	p, e := s1.Prepare(context.Background(), transfer.Request{Kind: "copy", Path: "source.md"})
	if e != nil {
		t.Fatal(e)
	}
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	b.createHook = func() {
		if len(b.created) == 1 {
			close(started)
			<-release
		}
	}
	go func() { _, e := s1.Execute(context.Background(), p.OperationID); done <- e }()
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, secondErr := s2.Execute(ctx, p.OperationID)
	close(release)
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	if !errors.Is(secondErr, transfer.ErrUnavailable) {
		t.Fatalf("concurrent execution was not bounded: %v", secondErr)
	}
	r, e := s2.Execute(context.Background(), p.OperationID)
	if e != nil || r.Status != "complete" || len(b.created) != 1 {
		t.Fatalf("duplicate replay %+v %v creates=%d", r, e, len(b.created))
	}
}
