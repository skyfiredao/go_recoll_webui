package transfer_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go_recoll_webui/internal/transfer"
)

func TestDeleteFormalFileWithoutDraftnote(t *testing.T) {
	c, _ := fixture(t)
	c.Backend = nil
	name := filepath.Join(c.DocumentsDir, "formal.bin")
	const body = "private formal file body must not enter journal"
	if err := os.WriteFile(name, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	refreshes, erases := 0, 0
	c.Refresh = func(context.Context) error {
		refreshes++
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("refresh before unlink: %v", err)
		}
		return nil
	}
	c.Erase = func(_ context.Context, got string) error {
		erases++
		if got != name || refreshes != 1 {
			t.Fatalf("erase path/order: %q %d", got, refreshes)
		}
		return nil
	}
	s := open(t, c)
	ctx := context.Background()
	o, err := s.Options(ctx, transfer.Request{Kind: "delete", Path: "formal.bin"})
	if err != nil || o.Path != "formal.bin" || o.Title != "formal.bin" || len(o.Directories) != 0 {
		t.Fatalf("options: %+v %v", o, err)
	}
	p, err := s.Prepare(ctx, transfer.Request{Kind: "delete", Path: "formal.bin"})
	if err != nil || !p.Exists || !p.CanExecute || p.Kind != "delete" || p.Title != "formal.bin" {
		t.Fatalf("preview: %+v %v", p, err)
	}
	if got, err := os.ReadFile(name); err != nil || string(got) != body {
		t.Fatalf("prepare mutated source: %q %v", got, err)
	}
	r, err := s.Execute(ctx, p.OperationID)
	if err != nil || r.Status != "complete" || r.Kind != "delete" || r.Path != "formal.bin" || r.NoteDeleted || r.NoteID != "" || r.Message == "" {
		t.Fatalf("delete: %+v %v", r, err)
	}
	if refreshes != 1 || erases != 1 {
		t.Fatalf("cleanup: %d %d", refreshes, erases)
	}
	if err := os.WriteFile(name, []byte("new file"), 0600); err != nil {
		t.Fatal(err)
	}
	again, err := s.Execute(ctx, p.OperationID)
	if err != nil || again != r || erases != 1 || refreshes != 1 {
		t.Fatalf("complete replay: %+v %v", again, err)
	}
	if got, err := os.ReadFile(name); err != nil || string(got) != "new file" {
		t.Fatalf("replay deleted recreated file: %q %v", got, err)
	}
	data, err := os.ReadFile(filepath.Join(c.DataDir, "transfers.db"))
	if err != nil || strings.Contains(string(data), body) {
		t.Fatalf("journal leaked body: %v", err)
	}
}

func TestDeleteLargeFormalFile(t *testing.T) {
	c, _ := fixture(t)
	c.Backend = nil
	c.Erase = func(context.Context, string) error { return nil }
	name := filepath.Join(c.DocumentsDir, "large.pdf")
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(17 << 20); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	s := open(t, c)
	if _, err := s.Options(context.Background(), transfer.Request{Kind: "delete", Path: "large.pdf"}); err != nil {
		t.Fatal(err)
	}
	p, err := s.Prepare(context.Background(), transfer.Request{Kind: "delete", Path: "large.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Execute(context.Background(), p.OperationID)
	if err != nil || r.Status != "complete" {
		t.Fatalf("large delete: %+v %v", r, err)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatalf("large file retained: %v", err)
	}
}

func deleteJournal(t *testing.T, c transfer.Config, statement string, args ...any) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(c.DataDir, "transfers.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(statement, args...); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteRejectsUnsafeRequests(t *testing.T) {
	c, _ := fixture(t)
	c.Backend = struct{ transfer.Backend }{}
	if err := os.Mkdir(filepath.Join(c.DocumentsDir, "directory"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.DocumentsDir, "file"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("file", filepath.Join(c.DocumentsDir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("directory", filepath.Join(c.DocumentsDir, "linkdir")); err != nil {
		t.Fatal(err)
	}
	s := open(t, c)
	requests := []transfer.Request{
		{Path: "../file"}, {Path: "/file"}, {Path: "directory/../file"}, {Path: "directory//file"},
		{Path: "directory"}, {Path: "link"}, {Path: "linkdir/file"}, {Path: "file/child"},
		{Path: "missing/child"}, {Path: "file", ID: "note1"}, {Path: "file", Overwrite: true}, {Path: "file", DeleteDraftnote: true},
	}
	for _, r := range requests {
		r.Kind = "delete"
		if _, err := s.Options(context.Background(), r); !errors.Is(err, transfer.ErrInvalid) {
			t.Errorf("options accepted %+v: %v", r, err)
		}
		if _, err := s.Prepare(context.Background(), r); !errors.Is(err, transfer.ErrInvalid) {
			t.Errorf("prepare accepted %+v: %v", r, err)
		}
	}
	if _, err := os.Stat(filepath.Join(c.DocumentsDir, "missing")); !os.IsNotExist(err) {
		t.Fatalf("created parent: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(c.DocumentsDir, "file")); err != nil || string(data) != "keep" {
		t.Fatalf("source mutated: %s %v", data, err)
	}
}

func TestDeletePreparedGuardsHashAndIdentity(t *testing.T) {
	for _, change := range []string{"content", "identity", "absent", "symlink"} {
		t.Run(change, func(t *testing.T) {
			c, _ := fixture(t)
			c.Backend = struct{ transfer.Backend }{}
			c.Erase = func(context.Context, string) error { t.Fatal("erase called before removal"); return nil }
			name := filepath.Join(c.DocumentsDir, "file.md")
			if err := os.WriteFile(name, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			s := open(t, c)
			p, err := s.Prepare(context.Background(), transfer.Request{Kind: "delete", Path: "file.md"})
			if err != nil {
				t.Fatal(err)
			}
			switch change {
			case "content":
				if err := os.WriteFile(name, []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
			case "identity":
				if err := os.WriteFile(name+".replacement", []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(name+".replacement", name); err != nil {
					t.Fatal(err)
				}
			case "absent":
				if err := os.Remove(name); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Rename(name, name+".original"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(name+".original", name); err != nil {
					t.Fatal(err)
				}
			}
			r, err := s.Execute(context.Background(), p.OperationID)
			want := transfer.ErrConflict
			if change == "symlink" {
				want = transfer.ErrInvalid
			}
			if !errors.Is(err, want) || r.Status != "prepared" {
				t.Fatalf("changed source: %+v %v", r, err)
			}
			if change != "absent" {
				if _, err := os.Lstat(name); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestDeletePartialRetryRetainsRecreatedTarget(t *testing.T) {
	for _, failure := range []string{"refresh", "erase", "missing_refresh", "missing_recoll"} {
		t.Run(failure, func(t *testing.T) {
			c, _ := fixture(t)
			c.Backend = struct{ transfer.Backend }{}
			name := filepath.Join(c.DocumentsDir, "file.md")
			if err := os.WriteFile(name, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			refreshes, erases := 0, 0
			failed := true
			c.Refresh = func(context.Context) error {
				refreshes++
				if failed && failure == "refresh" {
					return errors.New("refresh unavailable")
				}
				return nil
			}
			c.Erase = func(context.Context, string) error {
				erases++
				if failed && failure == "erase" {
					return errors.New("erase unavailable")
				}
				return nil
			}
			if failure == "missing_refresh" {
				c.Refresh = nil
			}
			if failure == "missing_recoll" {
				c.Erase = nil
			}
			s := open(t, c)
			p, err := s.Prepare(context.Background(), transfer.Request{Kind: "delete", Path: "file.md"})
			if err != nil {
				t.Fatal(err)
			}
			r, err := s.Execute(context.Background(), p.OperationID)
			if !errors.Is(err, transfer.ErrUnavailable) || r.Status != "delete_pending" || r.NoteDeleted || r.Message == "" {
				t.Fatalf("partial: %+v %v", r, err)
			}
			if _, err := os.Stat(name); !os.IsNotExist(err) {
				t.Fatalf("not removed: %v", err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			failed = false
			c.Refresh = func(context.Context) error { refreshes++; return nil }
			c.Erase = func(context.Context, string) error { erases++; return nil }
			s = open(t, c)
			if err := os.WriteFile(name, []byte("recreated"), 0600); err != nil {
				t.Fatal(err)
			}
			beforeRefresh, beforeErase := refreshes, erases
			r, err = s.Execute(context.Background(), p.OperationID)
			if !errors.Is(err, transfer.ErrConflict) || r.Status != "delete_pending" || refreshes != beforeRefresh || erases != beforeErase {
				t.Fatalf("recreated target cleanup: %+v %v", r, err)
			}
			if data, err := os.ReadFile(name); err != nil || string(data) != "recreated" {
				t.Fatalf("recreated deleted: %s %v", data, err)
			}
			if err := os.Remove(name); err != nil {
				t.Fatal(err)
			}
			r, err = s.Execute(context.Background(), p.OperationID)
			if err != nil || r.Status != "complete" || r.NoteDeleted {
				t.Fatalf("retry: %+v %v", r, err)
			}
		})
	}
}

func TestDeleteDeletingReplay(t *testing.T) {
	for _, state := range []string{"original", "absent", "changed", "replacement"} {
		t.Run(state, func(t *testing.T) {
			c, _ := fixture(t)
			c.Backend = nil
			c.Erase = func(context.Context, string) error { return nil }
			name := filepath.Join(c.DocumentsDir, "file.md")
			if err := os.WriteFile(name, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			s := open(t, c)
			p, err := s.Prepare(context.Background(), transfer.Request{Kind: "delete", Path: "file.md"})
			if err != nil {
				t.Fatal(err)
			}
			deleteJournal(t, c, "UPDATE operations SET stage='deleting' WHERE id=?", p.OperationID)
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			switch state {
			case "absent":
				if err := os.Remove(name); err != nil {
					t.Fatal(err)
				}
			case "changed":
				if err := os.WriteFile(name, []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
			case "replacement":
				if err := os.WriteFile(name+".new", []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(name+".new", name); err != nil {
					t.Fatal(err)
				}
			}
			s = open(t, c)
			r, err := s.Execute(context.Background(), p.OperationID)
			if state == "changed" || state == "replacement" {
				if !errors.Is(err, transfer.ErrConflict) || r.Status != "deleting" {
					t.Fatalf("stale deleting replay: %+v %v", r, err)
				}
				if _, err := os.Stat(name); err != nil {
					t.Fatal(err)
				}
			} else if err != nil || r.Status != "complete" {
				t.Fatalf("reconcile deleting: %+v %v", r, err)
			}
		})
	}
}

func TestDeleteJournalFaultBoundaries(t *testing.T) {
	for _, stage := range []string{"deleting", "delete_pending", "complete"} {
		t.Run(stage, func(t *testing.T) {
			c, _ := fixture(t)
			c.Backend = nil
			c.Erase = func(context.Context, string) error { return nil }
			name := filepath.Join(c.DocumentsDir, "file.md")
			if err := os.WriteFile(name, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			s := open(t, c)
			p, err := s.Prepare(context.Background(), transfer.Request{Kind: "delete", Path: "file.md"})
			if err != nil {
				t.Fatal(err)
			}
			deleteJournal(t, c, "CREATE TRIGGER reject_stage BEFORE UPDATE OF stage ON operations WHEN NEW.stage='"+stage+"' BEGIN SELECT RAISE(FAIL,'injected journal failure'); END")
			r, err := s.Execute(context.Background(), p.OperationID)
			want := "delete_pending"
			if stage == "deleting" {
				want = "prepared"
			}
			if !errors.Is(err, transfer.ErrUnavailable) || r.Status != want {
				t.Fatalf("persistence boundary: %+v %v", r, err)
			}
			_, statErr := os.Stat(name)
			if stage == "deleting" && statErr != nil {
				t.Fatalf("unlink before journal: %v", statErr)
			}
			if stage != "deleting" && !os.IsNotExist(statErr) {
				t.Fatalf("not unlinked: %v", statErr)
			}
			deleteJournal(t, c, "DROP TRIGGER reject_stage")
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			s = open(t, c)
			r, err = s.Execute(context.Background(), p.OperationID)
			if err != nil || r.Status != "complete" {
				t.Fatalf("recover persistence failure: %+v %v", r, err)
			}
		})
	}
}

func TestDeleteCancellationAndClose(t *testing.T) {
	c, _ := fixture(t)
	c.Backend = nil
	name := filepath.Join(c.DocumentsDir, "file.md")
	if err := os.WriteFile(name, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.Erase = func(context.Context, string) error { cancel(); return context.Canceled }
	s := open(t, c)
	p, err := s.Prepare(ctx, transfer.Request{Kind: "delete", Path: "file.md"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Execute(ctx, p.OperationID)
	if !errors.Is(err, transfer.ErrUnavailable) || r.Status != "delete_pending" {
		t.Fatalf("cancel after unlink: %+v %v", r, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	c.Erase = func(context.Context, string) error { return nil }
	s = open(t, c)
	r, err = s.Execute(context.Background(), p.OperationID)
	if err != nil || r.Status != "complete" {
		t.Fatalf("retry canceled cleanup: %+v %v", r, err)
	}
	if err := os.WriteFile(name, []byte("new file"), 0600); err != nil {
		t.Fatal(err)
	}
	p, err = s.Prepare(context.Background(), transfer.Request{Kind: "delete", Path: "file.md"})
	if err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(c.DataDir, "transfers.lock"), os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	if _, err := s.Execute(ctx, p.OperationID); !errors.Is(err, transfer.ErrUnavailable) {
		t.Fatalf("canceled lock: %v", err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(name); err != nil || string(data) != "new file" {
		t.Fatalf("canceled execute removed file: %s %v", data, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Execute(context.Background(), p.OperationID); !errors.Is(err, transfer.ErrUnavailable) {
		t.Fatalf("closed execute: %v", err)
	}
}

func TestDeleteRemovesOnlyExactFileAndKeepsParent(t *testing.T) {
	c, _ := fixture(t)
	c.Backend = nil
	c.Erase = func(context.Context, string) error { return nil }
	parent := filepath.Join(c.DocumentsDir, "nested")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(parent, "file.md")
	if err := os.WriteFile(name, []byte("shared body"), 0600); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(parent, "sibling.md")
	if err := os.Link(name, sibling); err != nil {
		t.Fatal(err)
	}
	s := open(t, c)
	p, err := s.Prepare(context.Background(), transfer.Request{Kind: "delete", Path: "nested/file.md"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Execute(context.Background(), p.OperationID)
	if err != nil || r.Status != "complete" {
		t.Fatalf("nested delete: %+v %v", r, err)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatalf("exact file retained: %v", err)
	}
	if data, err := os.ReadFile(sibling); err != nil || string(data) != "shared body" {
		t.Fatalf("sibling changed: %s %v", data, err)
	}
	if err := os.Remove(sibling); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(parent); err != nil || !info.IsDir() {
		t.Fatalf("parent removed: %v %v", info, err)
	}
}

func TestDeleteMissingRecollCommandsIsPending(t *testing.T) {
	c, _ := fixture(t)
	c.Backend = nil
	c.ConfDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(c.ConfDir, "recoll.conf"), []byte("noaspell = 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(c.DocumentsDir, "file.md")
	if err := os.WriteFile(name, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	s := open(t, c)
	p, err := s.Prepare(context.Background(), transfer.Request{Kind: "delete", Path: "file.md"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Execute(context.Background(), p.OperationID)
	if !errors.Is(err, transfer.ErrUnavailable) || r.Status != "delete_pending" || r.NoteDeleted {
		t.Fatalf("missing Recoll accepted: %+v %v", r, err)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatalf("file not deleted: %v", err)
	}
}

func TestDeleteSerializesAcrossServicesAndCloseWaits(t *testing.T) {
	c, _ := fixture(t)
	c.Backend = nil
	name := filepath.Join(c.DocumentsDir, "file.md")
	if err := os.WriteFile(name, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	c.Erase = func(context.Context, string) error { close(entered); <-release; return nil }
	s := open(t, c)
	other := open(t, c)
	p, err := s.Prepare(context.Background(), transfer.Request{Kind: "delete", Path: "file.md"})
	if err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		result transfer.Result
		err    error
	}
	done := make(chan outcome, 1)
	go func() { r, err := s.Execute(context.Background(), p.OperationID); done <- outcome{r, err} }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("erase never started")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	if _, err := other.Execute(ctx, p.OperationID); !errors.Is(err, transfer.ErrUnavailable) {
		t.Fatalf("concurrent replay not serialized: %v", err)
	}
	closed := make(chan error, 1)
	go func() { closed <- s.Close() }()
	select {
	case err := <-closed:
		t.Fatalf("Close did not wait for operation: %v", err)
	case <-time.After(60 * time.Millisecond):
	}
	close(release)
	got := <-done
	if got.err != nil || got.result.Status != "complete" {
		t.Fatalf("serialized delete: %+v %v", got.result, got.err)
	}
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	r, err := other.Execute(context.Background(), p.OperationID)
	if err != nil || r != got.result {
		t.Fatalf("other service replay: %+v %v", r, err)
	}
}
