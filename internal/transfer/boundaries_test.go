package transfer_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_recoll_webui/internal/draftnote"
	"go_recoll_webui/internal/transfer"
)

func TestCopyPublishRoundTripRendersTablesAndStrike(t *testing.T) {
	c, b := fixture(t)
	const source = `<html><head><title>Round trip</title></head><body><h1>Heading</h1><p><s>obsolete</s></p><table><tr><th>A</th><th>B</th></tr><tr><td>one</td><td>two</td></tr></table></body></html>`
	name := filepath.Join(c.DocumentsDir, "original.html")
	if err := os.WriteFile(name, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	s := open(t, c)
	p, err := s.Prepare(context.Background(), transfer.Request{Kind: "copy", Path: "original.html"})
	if err != nil {
		t.Fatal(err)
	}
	copied, err := s.Execute(context.Background(), p.OperationID)
	if err != nil || len(b.created) != 1 {
		t.Fatalf("copy: %+v %v", copied, err)
	}
	created := b.created[0]
	b.state = draftnote.EditState{Base: "copied-version", Note: draftnote.Note{ID: copied.NoteID, Title: created.Title, Body: created.Body, Filetype: "markdown", Source: b.source}}
	p, err = s.Prepare(context.Background(), transfer.Request{Kind: "publish", ID: copied.NoteID, Path: "roundtrip.html"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Execute(context.Background(), p.OperationID)
	if err != nil || r.Status != "complete" {
		t.Fatalf("publish: %+v %v", r, err)
	}
	data, err := os.ReadFile(filepath.Join(c.DocumentsDir, "roundtrip.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, element := range []string{"<h1>Heading</h1>", "<table>", "<th>A</th>", "<th>B</th>", "<td>one</td>", "<td>two</td>", "<del>obsolete</del>"} {
		if !strings.Contains(string(data), element) {
			t.Errorf("missing %s in published HTML: %s", element, data)
		}
	}
	if strings.Contains(string(data), "~~obsolete~~") || strings.Contains(string(data), "| one | two |") {
		t.Fatalf("literal GFM in published HTML: %s", data)
	}
	before, err := os.ReadFile(name)
	if err != nil || string(before) != source {
		t.Fatalf("original changed: %q %v", before, err)
	}
}

func TestPublishRejectsExternallyCreatedIdenticalDestination(t *testing.T) {
	c, b := fixture(t)
	s := open(t, c)
	p, err := s.Prepare(context.Background(), transfer.Request{Kind: "publish", ID: "note1", Path: "new.md", DeleteDraftnote: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(c.DocumentsDir, "new.md"), []byte(b.state.Note.Body), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := s.Execute(context.Background(), p.OperationID)
	if !errors.Is(err, transfer.ErrConflict) || len(b.deleted) != 0 || r.NoteDeleted {
		t.Fatalf("external destination must not be adopted: %+v %v deletes=%d", r, err, len(b.deleted))
	}
}

func TestPublishOverwriteRequiresPermissionAndPreviewVersion(t *testing.T) {
	for _, scenario := range []string{"unapproved", "approved", "changed", "identical_replacement"} {
		t.Run(scenario, func(t *testing.T) {
			c, b := fixture(t)
			name := filepath.Join(c.DocumentsDir, "existing.md")
			if err := os.WriteFile(name, []byte("previous document"), 0600); err != nil {
				t.Fatal(err)
			}
			s := open(t, c)
			p, err := s.Prepare(context.Background(), transfer.Request{Kind: "publish", ID: "note1", Path: "existing.md", Overwrite: scenario != "unapproved"})
			if err != nil {
				t.Fatal(err)
			}
			if !p.Exists || p.CanExecute != (scenario != "unapproved") {
				t.Fatalf("overwrite preview: %+v", p)
			}
			if scenario == "changed" {
				if err = os.WriteFile(name, []byte("external document"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "identical_replacement" {
				if err = os.WriteFile(name+".replacement", []byte("previous document"), 0600); err != nil {
					t.Fatal(err)
				}
				if err = os.Rename(name+".replacement", name); err != nil {
					t.Fatal(err)
				}
			}
			r, err := s.Execute(context.Background(), p.OperationID)
			if scenario == "approved" {
				if err != nil || r.Status != "complete" {
					t.Fatalf("approved overwrite: %+v %v", r, err)
				}
			} else if !errors.Is(err, transfer.ErrConflict) {
				t.Fatalf("unapproved or stale overwrite: %+v %v", r, err)
			}
			data, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			want := "previous document"
			if scenario == "approved" {
				want = b.state.Note.Body
			}
			if scenario == "changed" {
				want = "external document"
			}
			if string(data) != want {
				t.Fatalf("destination: got %q want %q", data, want)
			}
		})
	}
}

func TestCompletedReplayRejectsRepositoryChanges(t *testing.T) {
	for _, kind := range []string{"copy", "publish"} {
		t.Run(kind, func(t *testing.T) {
			c, b := fixture(t)
			if err := os.WriteFile(filepath.Join(c.DocumentsDir, "source.md"), []byte("copy body"), 0600); err != nil {
				t.Fatal(err)
			}
			s := open(t, c)
			req := transfer.Request{Kind: kind, Path: "source.md"}
			if kind == "publish" {
				req.ID = "note1"
				req.Path = "new.md"
			}
			p, err := s.Prepare(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.Execute(context.Background(), p.OperationID); err != nil {
				t.Fatal(err)
			}
			b.source = "repo-v2"
			_, err = s.Execute(context.Background(), p.OperationID)
			if !errors.Is(err, transfer.ErrConflict) {
				t.Fatalf("completed operation adopted new repository: %v", err)
			}
		})
	}
}

func TestPreparedTransferGuardsVersions(t *testing.T) {
	for _, kind := range []string{"copy", "publish"} {
		for _, change := range []string{"source", "repository", "destination"} {
			if kind == "copy" && change == "destination" {
				continue
			}
			t.Run(kind+"/"+change, func(t *testing.T) {
				c, b := fixture(t)
				if err := os.WriteFile(filepath.Join(c.DocumentsDir, "source.md"), []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
				s := open(t, c)
				req := transfer.Request{Kind: kind, Path: "source.md"}
				if kind == "publish" {
					req.ID = "note1"
					req.Path = "new.md"
					req.DeleteDraftnote = true
				}
				p, err := s.Prepare(context.Background(), req)
				if err != nil {
					t.Fatal(err)
				}
				switch change {
				case "source":
					if kind == "copy" {
						if err = os.WriteFile(filepath.Join(c.DocumentsDir, "source.md"), []byte("changed"), 0600); err != nil {
							t.Fatal(err)
						}
					} else {
						b.state.Base = "changed"
					}
				case "repository":
					b.source = "repo-v2"
				case "destination":
					if err = os.WriteFile(filepath.Join(c.DocumentsDir, "new.md"), []byte("other work"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				_, err = s.Execute(context.Background(), p.OperationID)
				if !errors.Is(err, transfer.ErrConflict) || len(b.created) != 0 || len(b.deleted) != 0 {
					t.Fatalf("guard: %v creates=%d deletes=%d", err, len(b.created), len(b.deleted))
				}
			})
		}
	}
}

func TestPublishPendingRechecksRepositoryAndDestination(t *testing.T) {
	for _, change := range []string{"repository", "destination", "identical_replacement"} {
		t.Run(change, func(t *testing.T) {
			c, b := fixture(t)
			c.Index = func(context.Context, string) error { return errors.New("unavailable") }
			s := open(t, c)
			p, err := s.Prepare(context.Background(), transfer.Request{Kind: "publish", ID: "note1", Path: "new.md", DeleteDraftnote: true})
			if err != nil {
				t.Fatal(err)
			}
			r, err := s.Execute(context.Background(), p.OperationID)
			if !errors.Is(err, transfer.ErrUnavailable) || r.Status != "index_pending" {
				t.Fatalf("initial: %+v %v", r, err)
			}
			if change == "repository" {
				b.source = "repo-v2"
			} else if change == "identical_replacement" {
				name := filepath.Join(c.DocumentsDir, "new.md")
				if err = os.WriteFile(name+".replacement", []byte(b.state.Note.Body), 0600); err != nil {
					t.Fatal(err)
				}
				if err = os.Rename(name+".replacement", name); err != nil {
					t.Fatal(err)
				}
			} else {
				if err = os.WriteFile(filepath.Join(c.DocumentsDir, "new.md"), []byte("external replacement"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			_, err = s.Execute(context.Background(), p.OperationID)
			if !errors.Is(err, transfer.ErrConflict) || len(b.deleted) != 0 {
				t.Fatalf("retry: %v deletes=%d", err, len(b.deleted))
			}
		})
	}
}

func TestTransferPathsRejectTraversalAndSymlinks(t *testing.T) {
	c, _ := fixture(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "note.md"), []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(c.DocumentsDir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "note.md"), filepath.Join(c.DocumentsDir, "note.md")); err != nil {
		t.Fatal(err)
	}
	s := open(t, c)
	for _, name := range []string{"../note.md", "/note.md", "./note.md", "x//note.md", "x/../note.md", "x\\note.md", "note\x00.md", "link/note.md", "note.md"} {
		for _, kind := range []string{"copy", "publish"} {
			_, err := s.Prepare(context.Background(), transfer.Request{Kind: kind, ID: map[string]string{"publish": "note1"}[kind], Path: name})
			if !errors.Is(err, transfer.ErrInvalid) {
				t.Errorf("%s %q: %v", kind, name, err)
			}
		}
	}
	data, err := os.ReadFile(filepath.Join(outside, "note.md"))
	if err != nil || string(data) != "outside" {
		t.Fatalf("outside changed: %q %v", data, err)
	}
}

func TestCopyRetryKeepsIdentityWithoutJournalBody(t *testing.T) {
	c, b := fixture(t)
	const body = "# Secret body that must not reach transfers.db"
	if err := os.WriteFile(filepath.Join(c.DocumentsDir, "source.md"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	b.createErr = errors.New("uncertain push")
	s := open(t, c)
	p, err := s.Prepare(context.Background(), transfer.Request{Kind: "copy", Path: "source.md"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Execute(context.Background(), p.OperationID); !errors.Is(err, transfer.ErrUnavailable) {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	b.createErr = nil
	s = open(t, c)
	r, err := s.Execute(context.Background(), p.OperationID)
	if err != nil || r.Status != "complete" || len(b.created) != 2 {
		t.Fatalf("retry: %+v %v", r, err)
	}
	a, z := b.created[0], b.created[1]
	if a.ID != z.ID || a.Created != z.Created || a.Body != z.Body || a.Source != z.Source {
		t.Fatal("copy retry changed identity")
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(c.DataDir, "transfers.db*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), body) {
			t.Fatalf("journal leaked body: %s", name)
		}
	}
}
