package lexicon_test

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func accessTime(t *testing.T, path string) time.Time {
	t.Helper()
	var stat syscall.Stat_t
	if err := syscall.Stat(path, &stat); err != nil {
		t.Fatal(err)
	}
	return time.Unix(stat.Atim.Sec, stat.Atim.Nsec)
}

func TestMarkdownCatalogScanDoesNotReadBodies(t *testing.T) {
	root := t.TempDir()
	docs, data := filepath.Join(root, "documents"), filepath.Join(root, "data")
	oldAccess, oldModified := time.Unix(1, 0), time.Unix(2, 0)
	for _, name := range []string{"page.md", "another.markdown"} {
		write(t, docs, name, "body need not be read for filename metadata")
		path := filepath.Join(docs, name)
		if err := os.Chtimes(path, oldAccess, oldModified); err != nil {
			t.Fatal(err)
		}
		if _, err := os.ReadFile(path); err != nil {
			t.Fatal(err)
		}
		if accessTime(t, path).Equal(oldAccess) {
			t.Skip("filesystem does not record file reads in access time")
		}
		if err := os.Chtimes(path, oldAccess, oldModified); err != nil {
			t.Fatal(err)
		}
	}
	s := open(t, data, docs)
	if err := s.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := s.Documents(context.Background(), "")
	if err != nil || len(got) != 2 {
		t.Fatalf("documents=%+v err=%v", got, err)
	}
	for _, name := range []string{"page.md", "another.markdown"} {
		if got := accessTime(t, filepath.Join(docs, name)); !got.Equal(oldAccess) {
			t.Errorf("catalog read Markdown body %s: access time=%v", name, got)
		}
	}
}
