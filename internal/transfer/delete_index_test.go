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

func deleteRecollFixture(t *testing.T) (transfer.Config, string) {
	t.Helper()
	if _, err := exec.LookPath("recollindex"); err != nil {
		if os.Getenv("REQUIRE_RECOLL") == "1" {
			t.Fatal(err)
		}
		t.Skip("real Recoll is only available in the integration image")
	}
	c, _ := fixture(t)
	c.Backend = struct{ transfer.Backend }{}
	c.DocumentsDir = filepath.Join(c.DocumentsDir, `documents "路径" %20 [literal]*?`)
	if err := os.Mkdir(c.DocumentsDir, 0700); err != nil {
		t.Fatal(err)
	}
	c.ConfDir = t.TempDir()
	// Recoll's configuration parser accepts quoted paths with escaped quotes.
	quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(c.DocumentsDir)
	conf := "topdirs = \"" + quoted + "\"\ndbdir = " + filepath.Join(c.ConfDir, "xapiandb") + "\nnoaspell = 1\nfollowLinks = 0\n"
	if err := os.WriteFile(filepath.Join(c.ConfDir, "recoll.conf"), []byte(conf), 0600); err != nil {
		t.Fatal(err)
	}
	name := `formal %20 "测试".md`
	if err := os.WriteFile(filepath.Join(c.DocumentsDir, name), []byte("# Formal deletion\n\nformaldeletionuniquetoken\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if data, err := exec.CommandContext(ctx, "recollindex", "-c", c.ConfDir).CombinedOutput(); err != nil {
		t.Fatalf("initial indexing: %s %v", data, err)
	}
	data, err := exec.CommandContext(ctx, "recollq", "-c", c.ConfDir, "-b", "formaldeletionuniquetoken").CombinedOutput()
	if err != nil || !strings.Contains(string(data), name) {
		t.Fatalf("file not initially searchable: %s %v", data, err)
	}
	t.Logf("before delete: %s", strings.TrimSpace(string(data)))
	return c, name
}

func TestDeleteRealRecollErasesSearchAndUsesSharedLock(t *testing.T) {
	c, name := deleteRecollFixture(t)
	lock, err := os.OpenFile(filepath.Join(c.ConfDir, "webui-index.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	refreshed := make(chan struct{})
	c.Refresh = func(context.Context) error {
		if _, err := os.Stat(filepath.Join(c.DocumentsDir, name)); !os.IsNotExist(err) {
			t.Errorf("catalog refresh before unlink: %v", err)
		}
		close(refreshed)
		return nil
	}
	s := open(t, c)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := s.Prepare(ctx, transfer.Request{Kind: "delete", Path: name})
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
		t.Fatalf("erase did not wait for shared index lock: %+v", got)
	case <-time.After(150 * time.Millisecond):
	}
	data, err := exec.CommandContext(ctx, "recollq", "-c", c.ConfDir, "-b", "formaldeletionuniquetoken").CombinedOutput()
	if err != nil || !strings.Contains(string(data), name) {
		t.Fatalf("erase ran while lock held: %s %v", data, err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	got := <-done
	if got.err != nil || got.result.Status != "complete" || got.result.NoteDeleted {
		t.Fatalf("real delete: %+v %v", got.result, got.err)
	}
	data, err = exec.CommandContext(ctx, "recollq", "-c", c.ConfDir, "-Q", "formaldeletionuniquetoken").CombinedOutput()
	if err != nil || !strings.Contains(string(data), "0 results") {
		t.Fatalf("deleted content still searchable: %s %v", data, err)
	}
	t.Logf("after delete: %s", strings.TrimSpace(string(data)))
}

func TestDeleteRealRecollDetectsNoopEraseAndRetries(t *testing.T) {
	c, name := deleteRecollFixture(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "recollindex"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	originalPath := os.Getenv("PATH")
	t.Setenv("PATH", bin+":"+originalPath)
	s := open(t, c)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := s.Prepare(ctx, transfer.Request{Kind: "delete", Path: name})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Execute(ctx, p.OperationID)
	if !errors.Is(err, transfer.ErrUnavailable) || r.Status != "delete_pending" || !strings.Contains(err.Error(), "remains indexed") {
		t.Fatalf("unverified erasure accepted: %+v %v", r, err)
	}
	t.Logf("no-op erasure detected: %v", err)
	t.Setenv("PATH", originalPath)
	r, err = s.Execute(ctx, p.OperationID)
	if err != nil || r.Status != "complete" || r.NoteDeleted {
		t.Fatalf("real erasure retry: %+v %v", r, err)
	}
	data, err := exec.CommandContext(ctx, "recollq", "-c", c.ConfDir, "-Q", "formaldeletionuniquetoken").CombinedOutput()
	if err != nil || !strings.Contains(string(data), "0 results") {
		t.Fatalf("retry left searchable document: %s %v", data, err)
	}
	t.Logf("after retry: %s", strings.TrimSpace(string(data)))
}

func TestDeleteRealRecollRelativeDocumentsRoot(t *testing.T) {
	c, name := deleteRecollFixture(t)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	c.DocumentsDir, err = filepath.Rel(wd, c.DocumentsDir)
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "recollindex"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	originalPath := os.Getenv("PATH")
	t.Setenv("PATH", bin+":"+originalPath)
	s := open(t, c)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := s.Prepare(ctx, transfer.Request{Kind: "delete", Path: name})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Execute(ctx, p.OperationID)
	if !errors.Is(err, transfer.ErrUnavailable) || r.Status != "delete_pending" || !strings.Contains(err.Error(), "remains indexed") {
		t.Fatalf("relative root unverified erasure: %+v %v", r, err)
	}
	t.Setenv("PATH", originalPath)
	r, err = s.Execute(ctx, p.OperationID)
	if err != nil || r.Status != "complete" {
		t.Fatalf("relative root deletion: %+v %v", r, err)
	}
	data, err := exec.CommandContext(ctx, "recollq", "-c", c.ConfDir, "-Q", "formaldeletionuniquetoken").CombinedOutput()
	if err != nil || !strings.Contains(string(data), "0 results") {
		t.Fatalf("relative root left stale index: %s %v", data, err)
	}
}
