package transfer_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go_recoll_webui/internal/transfer"
)

func TestPeriodicRunnerUsesSharedIndexLock(t *testing.T) {
	conf := t.TempDir()
	lock, err := os.OpenFile(filepath.Join(conf, "webui-index.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	bin := t.TempDir()
	trace := filepath.Join(bin, "trace")
	if err = os.WriteFile(filepath.Join(bin, "recollindex"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$TRACE\"\nexit 23\n"), 0700); err != nil {
		t.Fatal(err)
	}
	runner, err := filepath.Abs("../../scripts/recoll-index.py")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", runner, "-c", conf)
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "TRACE="+trace)
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
		t.Fatalf("runner exited while lock held: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	if _, err = os.Stat(trace); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("index ran without lock: %v", err)
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	err = <-done
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 23 {
		t.Fatalf("runner did not preserve index exit: %v", err)
	}
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "-c\n"+conf+"\n" {
		t.Fatalf("index arguments: %q", data)
	}
	info, err := os.Stat(filepath.Join(conf, "webui-index.lock"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("lock permissions: %v %v", info, err)
	}
}

func TestPublishRealRecollIndexesBeforeCleanup(t *testing.T) {
	if _, err := exec.LookPath("recollindex"); err != nil {
		if os.Getenv("REQUIRE_RECOLL") == "1" {
			t.Fatal(err)
		}
		t.Skip("real Recoll is only available in the integration image")
	}
	c, b := fixture(t)
	c.Index = nil
	c.ConfDir = t.TempDir()
	b.state.Note.Body = "# Transfer verification\n\ntransferverificationuniquetoken\n"
	conf := "topdirs = " + c.DocumentsDir + "\ndbdir = " + filepath.Join(c.ConfDir, "xapiandb") + "\ndefaultcharset = UTF-8\nfollowLinks = 0\nnoaspell = 1\n"
	if err := os.WriteFile(filepath.Join(c.ConfDir, "recoll.conf"), []byte(conf), 0600); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(c.ConfDir, "webui-index.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	refreshed := make(chan struct{})
	c.Refresh = func(context.Context) error { close(refreshed); return nil }
	s := open(t, c)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := s.Prepare(ctx, transfer.Request{Kind: "publish", ID: "note1", Path: "indexed.html", DeleteDraftnote: true})
	if err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		result transfer.Result
		err    error
	}
	done := make(chan outcome, 1)
	go func() { r, err := s.Execute(ctx, p.OperationID); done <- outcome{r, err} }()
	select {
	case <-refreshed:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case got := <-done:
		t.Fatalf("publish did not wait for shared writer lock: %+v", got)
	case <-time.After(150 * time.Millisecond):
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	got := <-done
	if got.err != nil || got.result.Status != "complete" || !got.result.NoteDeleted || len(b.deleted) != 1 {
		t.Fatalf("real publish: %+v %v deletes=%d", got.result, got.err, len(b.deleted))
	}
	cmd := exec.CommandContext(ctx, "recollq", "-c", c.ConfDir, "-b", "transferverificationuniquetoken")
	data, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(data), "indexed.html") {
		t.Fatalf("published content not searchable: %s %v", data, err)
	}
	t.Logf("real Recoll query: %s", strings.TrimSpace(string(data)))
}

func TestPublishWithoutIndexConfigurationRetainsNote(t *testing.T) {
	c, b := fixture(t)
	c.Index = nil
	s := open(t, c)
	p, err := s.Prepare(context.Background(), transfer.Request{Kind: "publish", ID: "note1", Path: "new.md", DeleteDraftnote: true})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Execute(context.Background(), p.OperationID)
	if !errors.Is(err, transfer.ErrUnavailable) || r.Status != "index_pending" || r.NoteDeleted || len(b.deleted) != 0 {
		t.Fatalf("missing index was treated as success: %+v %v", r, err)
	}
}

func TestPublishRealRecollRejectsUnindexedTarget(t *testing.T) {
	if _, err := exec.LookPath("recollindex"); err != nil {
		if os.Getenv("REQUIRE_RECOLL") == "1" {
			t.Fatal(err)
		}
		t.Skip("real Recoll is only available in the integration image")
	}
	c, b := fixture(t)
	c.Index = nil
	c.ConfDir = t.TempDir()
	conf := "topdirs = " + c.DocumentsDir + "\ndbdir = " + filepath.Join(c.ConfDir, "xapiandb") + "\nskippedNames+ = blocked.html\nnoaspell = 1\n"
	if err := os.WriteFile(filepath.Join(c.ConfDir, "recoll.conf"), []byte(conf), 0600); err != nil {
		t.Fatal(err)
	}
	s := open(t, c)
	p, err := s.Prepare(context.Background(), transfer.Request{Kind: "publish", ID: "note1", Path: "blocked.html", DeleteDraftnote: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := s.Execute(ctx, p.OperationID)
	if !errors.Is(err, transfer.ErrUnavailable) || r.Status != "index_pending" || r.NoteDeleted || len(b.deleted) != 0 {
		t.Fatalf("unindexed target accepted: %+v %v deletes=%d", r, err, len(b.deleted))
	}
	t.Logf("unindexed target retained source: %v", err)
}

func TestPeriodicRunnerCancellationDoesNotStartIndex(t *testing.T) {
	conf := t.TempDir()
	lock, err := os.OpenFile(filepath.Join(conf, "webui-index.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	bin := t.TempDir()
	trace := filepath.Join(bin, "trace")
	if err = os.WriteFile(filepath.Join(bin, "recollindex"), []byte("#!/bin/sh\ntouch \"$TRACE\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	runner, err := filepath.Abs("../../scripts/recoll-index.py")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", runner, "-c", conf)
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "TRACE="+trace)
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if err = cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err = cmd.Wait(); err != nil {
		t.Fatalf("blocked runner shutdown: %v", err)
	}
	if _, err = os.Stat(trace); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled runner started index: %v", err)
	}
}
