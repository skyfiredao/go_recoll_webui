package transfer_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_recoll_webui/internal/transfer"
)

func TestPublishNestedDirectories(t *testing.T) {
	for _, ext := range []string{".md", ".html"} {
		t.Run(ext, func(t *testing.T) {
			c, b := fixture(t)
			prefix := ""
			if ext == ".md" {
				prefix = "existing/"
				if err := os.Mkdir(filepath.Join(c.DocumentsDir, "existing"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			name := prefix + "new/nested/note" + ext
			target := filepath.Join(c.DocumentsDir, filepath.FromSlash(name))
			newDir := filepath.Join(c.DocumentsDir, filepath.FromSlash(prefix+"new"))
			var steps []string
			c.Refresh = func(context.Context) error {
				data, err := os.ReadFile(target)
				if err != nil {
					t.Fatalf("refresh before document exists: %v", err)
				}
				if ext == ".md" && string(data) != b.state.Note.Body {
					t.Fatalf("published Markdown: %q", data)
				}
				if ext == ".html" && !strings.Contains(string(data), "<h1>Heading</h1>") {
					t.Fatalf("published HTML: %q", data)
				}
				if len(b.deleted) != 0 {
					t.Fatal("source deleted before refresh")
				}
				steps = append(steps, "refresh")
				return nil
			}
			c.Index = func(_ context.Context, got string) error {
				if got != target || strings.Join(steps, ",") != "refresh" || len(b.deleted) != 0 {
					t.Fatalf("index: path=%q steps=%v deletes=%d", got, steps, len(b.deleted))
				}
				steps = append(steps, "index")
				return nil
			}
			b.deleteHook = func() {
				if strings.Join(steps, ",") != "refresh,index" {
					t.Fatalf("cleanup before indexing: %v", steps)
				}
			}
			s := open(t, c)
			req := transfer.Request{Kind: "publish", ID: "note1", Path: name, DeleteDraftnote: ext == ".html"}
			if _, err := s.Options(context.Background(), req); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(newDir); !os.IsNotExist(err) {
				t.Fatalf("options created directories: %v", err)
			}
			p, err := s.Prepare(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if !p.CanExecute || p.Exists || p.Path != name || p.OperationID == "" {
				t.Fatalf("preview: %+v", p)
			}
			if _, err := os.Lstat(newDir); !os.IsNotExist(err) {
				t.Fatalf("preview created directories: %v", err)
			}
			if len(steps) != 0 || len(b.deleted) != 0 {
				t.Fatalf("preview side effects: steps=%v deletes=%d", steps, len(b.deleted))
			}
			r, err := s.Execute(context.Background(), p.OperationID)
			if err != nil || r.Status != "complete" || r.NoteDeleted != req.DeleteDraftnote {
				t.Fatalf("execute: %+v %v", r, err)
			}
			if strings.Join(steps, ",") != "refresh,index" || (len(b.deleted) == 1) != req.DeleteDraftnote {
				t.Fatalf("publish sequence: steps=%v deletes=%d", steps, len(b.deleted))
			}
		})
	}
}

func TestPublishPrepareOnlyDoesNotCreateDirectories(t *testing.T) {
	c, b := fixture(t)
	s := open(t, c)
	for _, ext := range []string{".md", ".html"} {
		p, err := s.Prepare(context.Background(), transfer.Request{Kind: "publish", ID: "note1", Path: "cancelled/nested/note" + ext, DeleteDraftnote: true})
		if err != nil || !p.CanExecute || p.Exists {
			t.Fatalf("preview: %+v %v", p, err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, c)
	o, err := s.Options(context.Background(), transfer.Request{Kind: "publish", ID: "note1"})
	if err != nil || strings.Join(o.Directories, ",") != "." {
		t.Fatalf("directories after abandoning preview: %+v %v", o, err)
	}
	entries, err := os.ReadDir(c.DocumentsDir)
	if err != nil || len(entries) != 0 || len(b.deleted) != 0 {
		t.Fatalf("cancel side effects: entries=%v deletes=%d err=%v", entries, len(b.deleted), err)
	}
}

func TestPublishNestedParentsRejectObstructions(t *testing.T) {
	for _, timing := range []string{"before_preview", "after_preview"} {
		for _, obstruction := range []string{"file", "symlink_inside", "symlink_outside", "destination_symlink"} {
			t.Run(timing+"/"+obstruction, func(t *testing.T) {
				c, b := fixture(t)
				if err := os.Mkdir(filepath.Join(c.DocumentsDir, "existing"), 0700); err != nil {
					t.Fatal(err)
				}
				outside := t.TempDir()
				linkTarget := outside
				if obstruction == "symlink_inside" {
					linkTarget = filepath.Join(c.DocumentsDir, "real")
					if err := os.Mkdir(linkTarget, 0700); err != nil {
						t.Fatal(err)
					}
				}
				blocker := filepath.Join(c.DocumentsDir, "existing/new")
				install := func() {
					t.Helper()
					var err error
					switch obstruction {
					case "file":
						err = os.WriteFile(blocker, []byte("keep parent file"), 0600)
					case "destination_symlink":
						if err = os.MkdirAll(filepath.Join(blocker, "nested"), 0700); err != nil {
							t.Fatal(err)
						}
						err = os.Symlink(filepath.Join(outside, "note.md"), filepath.Join(blocker, "nested/note.md"))
					default:
						err = os.Symlink(linkTarget, blocker)
					}
					if err != nil {
						t.Fatal(err)
					}
				}
				s := open(t, c)
				req := transfer.Request{Kind: "publish", ID: "note1", Path: "existing/new/nested/note.md", DeleteDraftnote: true}
				if timing == "before_preview" {
					install()
				}
				p, err := s.Prepare(context.Background(), req)
				if timing == "after_preview" {
					if err != nil || !p.CanExecute {
						t.Fatalf("preview: %+v %v", p, err)
					}
					install()
					r, executeErr := s.Execute(context.Background(), p.OperationID)
					err = executeErr
					if r.NoteDeleted {
						t.Fatalf("source deleted on failure: %+v", r)
					}
				}
				if !errors.Is(err, transfer.ErrInvalid) || len(b.deleted) != 0 || b.state.Note.Body != "# Heading\n\n**bold**\n" {
					t.Fatalf("obstruction: %v deletes=%d source=%q", err, len(b.deleted), b.state.Note.Body)
				}
				entries, err := os.ReadDir(outside)
				if err != nil || len(entries) != 0 {
					t.Fatalf("outside modified: %v %v", entries, err)
				}
				if obstruction == "symlink_inside" {
					entries, err = os.ReadDir(linkTarget)
					if err != nil || len(entries) != 0 {
						t.Fatalf("symlink target modified: %v %v", entries, err)
					}
				}
				if obstruction == "file" {
					data, err := os.ReadFile(blocker)
					if err != nil || string(data) != "keep parent file" {
						t.Fatalf("parent file modified: %q %v", data, err)
					}
				}
			})
		}
	}
}

func TestCopyMissingSourceDoesNotCreateDirectories(t *testing.T) {
	for _, name := range []string{"missing.md", "missing/nested/note.md", "missing/nested/note.html"} {
		t.Run(name, func(t *testing.T) {
			c, b := fixture(t)
			s := open(t, c)
			req := transfer.Request{Kind: "copy", Path: name}
			if _, err := s.Options(context.Background(), req); !errors.Is(err, transfer.ErrInvalid) {
				t.Fatalf("options for missing source: %v", err)
			}
			p, err := s.Prepare(context.Background(), req)
			if !errors.Is(err, transfer.ErrInvalid) || p.OperationID != "" || p.CanExecute {
				t.Fatalf("preview for missing source: %+v %v", p, err)
			}
			entries, err := os.ReadDir(c.DocumentsDir)
			if err != nil || len(entries) != 0 || len(b.created) != 0 || len(b.deleted) != 0 {
				t.Fatalf("copy side effects: entries=%v creates=%d deletes=%d err=%v", entries, len(b.created), len(b.deleted), err)
			}
		})
	}
}

func TestPublishNestedSourceChangeDoesNotCreateDirectories(t *testing.T) {
	c, b := fixture(t)
	s := open(t, c)
	p, err := s.Prepare(context.Background(), transfer.Request{Kind: "publish", ID: "note1", Path: "new/nested/note.md", DeleteDraftnote: true})
	if err != nil {
		t.Fatal(err)
	}
	b.state.Base = "changed"
	r, err := s.Execute(context.Background(), p.OperationID)
	if !errors.Is(err, transfer.ErrConflict) || r.NoteDeleted || len(b.deleted) != 0 {
		t.Fatalf("source change: %+v %v deletes=%d", r, err, len(b.deleted))
	}
	entries, err := os.ReadDir(c.DocumentsDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("created directories despite changed source: %v %v", entries, err)
	}
}
