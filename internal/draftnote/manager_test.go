package draftnote_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go_recoll_webui/internal/draftnote"
)

func gitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Fixture Author", "GIT_AUTHOR_EMAIL=fixture@example.invalid", "GIT_COMMITTER_NAME=Fixture Author", "GIT_COMMITTER_EMAIL=fixture@example.invalid")
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s: %v", args, b, err)
	}
	return strings.TrimSpace(string(b))
}

func TestManagerHTTPGitLifecycle(t *testing.T) {
	root := t.TempDir()
	bare, work := filepath.Join(root, "remote.git"), filepath.Join(root, "work")
	gitTest(t, root, "init", "--bare", bare)
	gitTest(t, root, "init", "-b", "draftnote", work)
	if err := os.Mkdir(filepath.Join(work, "notes"), 0700); err != nil {
		t.Fatal(err)
	}
	legacy := `{"id":"note-a","title":"legacy","created":"2026-09-01T00:00:00Z","updated":"2026-09-01T00:00:00Z","body":"old body\n"}`
	notePath := filepath.Join(work, "notes", "note-a.json")
	if err := os.WriteFile(notePath, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, work, "add", "notes")
	gitTest(t, work, "commit", "-m", "legacy note")
	first := gitTest(t, work, "rev-parse", "HEAD")
	if err := os.WriteFile(notePath, []byte(fixture), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, work, "add", "notes")
	gitTest(t, work, "commit", "-m", "encrypted note")
	second := gitTest(t, work, "rev-parse", "HEAD")
	gitTest(t, work, "push", bare, "draftnote")
	execPath := gitTest(t, root, "--exec-path")
	backend := &cgi.Handler{Path: filepath.Join(execPath, "git-http-backend"), Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "fixture-user" || pass != "private-token-never-log" {
			w.Header().Set("WWW-Authenticate", `Basic realm="fixture"`)
			w.WriteHeader(401)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	defer srv.Close()
	data := t.TempDir()
	m, err := draftnote.New(data)
	if err != nil {
		t.Fatal(err)
	}
	config := draftnote.Config{RepoURL: srv.URL + "/remote.git", Branch: "draftnote", Username: "fixture-user", Token: "private-token-never-log", PIN: "012345"}
	if err := m.Save(config, false, false); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := m.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	notes, err := m.Notes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].Body != "first paragraph\n\n正文\n" {
		t.Fatalf("notes: %+v", notes)
	}
	settings, snapshotNotes, err := m.Snapshot(ctx)
	if err != nil || settings.Commit != second || settings.NoteCount != len(snapshotNotes) || len(snapshotNotes) != 1 {
		t.Fatalf("inconsistent snapshot: %+v %+v %v", settings, snapshotNotes, err)
	}
	snapshotErrors := make(chan error, 2)
	go func() {
		for i := 0; i < 10; i++ {
			for _, next := range []draftnote.Config{{Branch: "draftnote"}, config} {
				if err := m.Save(next, false, false); err != nil {
					snapshotErrors <- err
					return
				}
			}
		}
		snapshotErrors <- nil
	}()
	go func() {
		for i := 0; i < 20; i++ {
			state, list, err := m.Snapshot(ctx)
			if err != nil {
				snapshotErrors <- err
				return
			}
			if state.NoteCount != len(list) || (state.RepoURL == "" && (state.Commit != "" || len(list) != 0)) || (state.RepoURL != "" && state.Commit != second) {
				snapshotErrors <- fmt.Errorf("mixed source/snapshot metadata: %+v, %d notes", state, len(list))
				return
			}
		}
		snapshotErrors <- nil
	}()
	for i := 0; i < 2; i++ {
		if err := <-snapshotErrors; err != nil {
			t.Fatal(err)
		}
	}
	hist, err := m.History(ctx, "note-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 2 || hist[0].SHA != second || hist[1].SHA != first || hist[0].Subject != "encrypted note" || hist[0].Author != "Fixture Author" {
		t.Fatalf("history: %+v", hist)
	}
	comparison, err := m.Compare(ctx, "note-a", first, "")
	if err != nil {
		t.Fatal(err)
	}
	if comparison.Before.Body != "old body\n" || !strings.Contains(comparison.Diff, "-old body") || !strings.Contains(comparison.Diff, "+first paragraph") || strings.Contains(comparison.Diff, "yk39") || strings.Contains(comparison.Diff, "/tmp/") {
		t.Fatalf("comparison: %+v", comparison)
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	wrapper := "#!/bin/sh\nfor arg do\nif [ \"$arg\" = diff ]; then printf 'diff --git a/before b/after\\n'; exit 2; fi\ndone\nexec " + realGit + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	oldPath := os.Getenv("PATH")
	t.Setenv("PATH", bin+":"+oldPath)
	_, diffErr := m.Compare(ctx, "note-a", first, "")
	t.Setenv("PATH", oldPath)
	if diffErr == nil {
		t.Fatal("accepted a partially written diff with exit status 2")
	}
	current, err := m.Note(ctx, "note-a", second)
	if err != nil || current.Body != notes[0].Body {
		t.Fatalf("note: %+v %v", current, err)
	}
	s := m.Settings()
	if s.Commit != second || s.NoteCount != 1 || !s.HasPIN || !s.HasToken {
		t.Fatalf("settings: %+v", s)
	}
	for path, mode := range map[string]os.FileMode{"config": 0700, "config/draftnote.json": 0600} {
		st, err := os.Stat(filepath.Join(data, path))
		if err != nil || st.Mode().Perm() != mode {
			t.Fatalf("mode %s: %v %v", path, st, err)
		}
	}
	config.Token, config.PIN = "", ""
	if err := m.Save(config, false, false); err != nil {
		t.Fatal(err)
	}
	reloaded, err := draftnote.New(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Settings().HasPIN || !reloaded.Settings().HasToken {
		t.Fatal("blank secret did not persist")
	}
	if n, err := reloaded.Note(ctx, "note-a", ""); err != nil || n.Body != notes[0].Body {
		t.Fatalf("cached read after restart: %+v %v", n, err)
	}
	if err := reloaded.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	wrong := config
	wrong.PIN = "999999"
	if err := m.Save(wrong, false, false); err != nil {
		t.Fatal(err)
	}
	badNotes, err := m.Notes(ctx)
	if err != nil || len(badNotes) != 1 || badNotes[0].Title != "fixture" || badNotes[0].Body != "" || badNotes[0].Error == "" {
		t.Fatalf("decode error listing: %+v %v", badNotes, err)
	}
	if _, err := m.Compare(ctx, "note-a", first, ""); err == nil {
		t.Fatal("comparison accepted wrong PIN")
	}
	config.PIN = "012345"
	if err := m.Save(config, false, false); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"../note-a", "a/b", "a.json", "中文", ""} {
		if _, err := m.Note(ctx, id, ""); err == nil {
			t.Fatalf("accepted ID %q", id)
		}
		if _, err := m.History(ctx, id); err == nil {
			t.Fatalf("history accepted ID %q", id)
		}
	}
	for _, rev := range []string{"HEAD", "--all", first + ":notes/note-a.json", first[:8]} {
		if _, err := m.Note(ctx, "note-a", rev); err == nil {
			t.Fatalf("accepted revision %q", rev)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := m.Note(ctx, "note-a", ""); err != nil {
				t.Error(err)
			}
			_ = m.Settings()
		}()
	}
	wg.Wait()
	if err := filepath.Walk(filepath.Join(data, "draftnote"), func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && info.Name() == "config" {
			b, e := os.ReadFile(path)
			if e != nil {
				return e
			}
			if strings.Contains(string(b), "private-token") || strings.Contains(string(b), "fixture-user") {
				t.Error("credential persisted in Git config")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	srv.Close()
	err = m.Sync(ctx)
	if err == nil || strings.Contains(err.Error(), "private-token") {
		t.Fatalf("sync failure: %v", err)
	}
	notes, err = m.Notes(ctx)
	if err != nil || len(notes) != 1 || m.Settings().Status != "error" || m.Settings().Commit != second {
		t.Fatalf("lost snapshot: %+v %v %+v", notes, err, m.Settings())
	}
	config.Branch = "another"
	if err := m.Save(config, false, false); err != nil {
		t.Fatal(err)
	}
	if notes, err = m.Notes(ctx); err == nil || len(notes) != 0 {
		t.Fatalf("old source exposed: %+v %v", notes, err)
	}
	if err := m.Save(config, true, true); err != nil {
		t.Fatal(err)
	}
	if m.Settings().HasPIN || m.Settings().HasToken {
		t.Fatal("explicit clear ignored")
	}
}

func TestManagerRejectsUnsafeConfiguration(t *testing.T) {
	m, err := draftnote.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"file:///tmp/repo", "ssh://example.test/repo", "ext::evil", "https://user:secret@example.test/repo", "https://example.test/repo?secret=x", "https://example.test/repo?", "https://example.test/repo#", "https://example.test/repo#x", "https://"} {
		if err := m.Save(draftnote.Config{RepoURL: u}, false, false); err == nil {
			t.Fatalf("accepted URL %q", u)
		}
	}
	for _, branch := range []string{"--upload-pack=evil", "../main", "a/../main", "main:other", "a//b", "a/.b", "a.lock", "a.lock/b", "main@{1}", "main\n"} {
		if err := m.Save(draftnote.Config{RepoURL: "https://example.test/repo", Branch: branch}, false, false); err == nil {
			t.Fatalf("accepted branch %q", branch)
		}
	}
	for _, pin := range []string{"12345", "1234567", "12a456", "１２３４５６"} {
		if err := m.Save(draftnote.Config{PIN: pin}, false, false); err == nil {
			t.Fatalf("accepted PIN %q", pin)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := m.Sync(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	if _, err := m.Notes(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("list cancellation: %v", err)
	}
	if _, err := m.Note(ctx, "a", ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("read cancellation: %v", err)
	}
	if _, err := m.History(ctx, "a"); !errors.Is(err, context.Canceled) {
		t.Fatalf("history cancellation: %v", err)
	}
	if _, err := m.Compare(ctx, "a", "", ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("compare cancellation: %v", err)
	}
}

func TestManagerHTTPRedirectAndDeadline(t *testing.T) {
	var redirected bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected = true
		http.Error(w, "unexpected redirect", 500)
	}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	m, err := draftnote.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Save(draftnote.Config{RepoURL: redirect.URL + "/remote.git"}, false, false); err != nil {
		t.Fatal(err)
	}
	if err := m.Sync(context.Background()); err == nil {
		t.Fatal("redirect accepted")
	}
	if redirected {
		t.Fatal("followed redirect")
	}
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release }))
	defer slow.Close()
	defer close(release)
	if err := m.Save(draftnote.Config{RepoURL: slow.URL + "/remote.git"}, false, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := m.Sync(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline: %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("Git did not return within cancellation bound")
	}
}
