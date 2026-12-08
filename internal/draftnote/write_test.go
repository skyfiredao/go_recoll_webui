package draftnote_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"go_recoll_webui/internal/draftnote"
)

type writeFixture struct {
	m                      *draftnote.Manager
	root, bare, work, data string
	config                 draftnote.Config
	server                 *httptest.Server
	backend                *cgi.Handler
	hook                   atomic.Pointer[func(http.ResponseWriter, *http.Request) bool]
}

func newWriteFixture(t *testing.T, data, pin string) *writeFixture {
	t.Helper()
	f := &writeFixture{root: t.TempDir(), data: t.TempDir()}
	f.bare, f.work = filepath.Join(f.root, "remote.git"), filepath.Join(f.root, "work")
	gitTest(t, f.root, "init", "--bare", f.bare)
	gitTest(t, f.root, "--git-dir="+f.bare, "config", "http.receivepack", "true")
	gitTest(t, f.root, "init", "-b", "draftnote", f.work)
	if err := os.Mkdir(filepath.Join(f.work, "notes"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.work, "notes", "note-a.json"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, f.work, "add", "notes")
	gitTest(t, f.work, "commit", "-m", "initial note")
	gitTest(t, f.work, "push", f.bare, "draftnote")
	f.backend = &cgi.Handler{Path: filepath.Join(gitTest(t, f.root, "--exec-path"), "git-http-backend"), Env: []string{"GIT_PROJECT_ROOT=" + f.root, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=fixture-user"}}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "fixture-user" || p != "secret-write-token" {
			w.Header().Set("WWW-Authenticate", `Basic realm="fixture"`)
			w.WriteHeader(401)
			return
		}
		if hook := f.hook.Load(); hook != nil && (*hook)(w, r) {
			return
		}
		f.backend.ServeHTTP(w, r)
	}))
	t.Cleanup(f.server.Close)
	var err error
	f.m, err = draftnote.New(f.data)
	if err != nil {
		t.Fatal(err)
	}
	f.config = draftnote.Config{RepoURL: f.server.URL + "/remote.git", Branch: "draftnote", Username: "fixture-user", Token: "secret-write-token", PIN: pin}
	if err := f.m.Save(f.config, false, false); err != nil {
		t.Fatal(err)
	}
	if err := f.m.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *writeFixture) remoteFile(t *testing.T, path, body string) {
	t.Helper()
	gitTest(t, f.work, "fetch", f.bare, "draftnote")
	gitTest(t, f.work, "merge", "--ff-only", "FETCH_HEAD")
	if err := os.WriteFile(filepath.Join(f.work, path), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, f.work, "add", path)
	gitTest(t, f.work, "commit", "-m", "external update")
	gitTest(t, f.work, "push", f.bare, "draftnote")
}

func TestManagerUpdateRetriesUnrelatedHTTPGitRace(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	state, err := f.m.Edit(context.Background(), "note-a")
	if err != nil {
		t.Fatal(err)
	}
	var raced atomic.Bool
	hook := func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Query().Get("service") == "git-receive-pack" && !raced.Swap(true) {
			f.remoteFile(t, "unrelated.txt", "remote unrelated change\n")
		}
		return false
	}
	f.hook.Store(&hook)
	saved, err := f.m.Update(context.Background(), draftnote.EditRequest{ID: "note-a", Base: state.Base, Body: "new body"})
	if err != nil {
		t.Fatalf("unrelated race rejected: %v", err)
	}
	if !raced.Load() || saved.Note.Body != "new body" {
		t.Fatalf("race/save: %+v", saved)
	}
	if got := gitTest(t, f.root, "--git-dir="+f.bare, "show", "refs/heads/draftnote:unrelated.txt"); got != "remote unrelated change" {
		t.Fatalf("lost remote file: %q", got)
	}
}

func TestManagerUpdateTargetConflictHasRemote(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	state, err := f.m.Edit(context.Background(), "note-a")
	if err != nil {
		t.Fatal(err)
	}
	n := state.Note
	n.Body = "remote body"
	wire, err := draftnote.Encode(n, "012345")
	if err != nil {
		t.Fatal(err)
	}
	f.remoteFile(t, "notes/note-a.json", string(wire))
	before := f.m.Settings().Commit
	_, err = f.m.Update(context.Background(), draftnote.EditRequest{ID: "note-a", Base: state.Base, Body: "local body"})
	var conflict *draftnote.ConflictError
	if !errors.Is(err, draftnote.ErrConflict) || !errors.As(err, &conflict) || conflict.Remote.Note.Body != "remote body" || conflict.Remote.Base == state.Base {
		t.Fatalf("conflict: %+v %v", conflict, err)
	}
	if f.m.Settings().Commit != before {
		t.Fatal("conflict published snapshot")
	}
}

func TestManagerUpdateRejectsPushWithoutPublishing(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	state, err := f.m.Edit(context.Background(), "note-a")
	if err != nil {
		t.Fatal(err)
	}
	before := f.m.Settings().Commit
	gitTest(t, f.root, "--git-dir="+f.bare, "config", "receive.denyNonFastForwards", "true")
	if err := os.WriteFile(filepath.Join(f.bare, "hooks", "pre-receive"), []byte("#!/bin/sh\necho secret-write-token >&2\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.Update(context.Background(), draftnote.EditRequest{ID: "note-a", Base: state.Base, Body: "unpublished plaintext draft"})
	if err == nil || strings.Contains(err.Error(), "secret-write-token") {
		t.Fatalf("push error: %v", err)
	}
	if f.m.Settings().Commit != before || gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "refs/heads/draftnote") != before {
		t.Fatal("failed push published changes")
	}
	current, readErr := f.m.Edit(context.Background(), "note-a")
	if readErr != nil || current.Base != state.Base || current.Note.Body != state.Note.Body {
		t.Fatalf("snapshot changed: %+v %v", current, readErr)
	}
	if err := filepath.Walk(f.data, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "unpublished plaintext draft") {
			t.Errorf("plaintext draft on disk: %s", path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestManagerUpdateRefusesStaleTargetAfterSync(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	state, err := f.m.Edit(context.Background(), "note-a")
	if err != nil {
		t.Fatal(err)
	}
	n := state.Note
	n.Body = "remote newer body"
	wire, err := draftnote.Encode(n, "012345")
	if err != nil {
		t.Fatal(err)
	}
	f.remoteFile(t, "notes/note-a.json", string(wire))
	if err := f.m.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.Update(context.Background(), draftnote.EditRequest{ID: "note-a", Base: state.Base, Body: "stale target"})
	var conflict *draftnote.ConflictError
	if !errors.As(err, &conflict) || conflict.Remote.Note.Body != "remote newer body" {
		t.Fatalf("stale after sync: %+v %v", conflict, err)
	}
}

func TestManagerUpdateSourceChangeConflicts(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	state, err := f.m.Edit(context.Background(), "note-a")
	if err != nil {
		t.Fatal(err)
	}
	gitTest(t, f.root, "--git-dir="+f.bare, "branch", "other", "draftnote")
	f.config.Branch = "other"
	if err := f.m.Save(f.config, false, false); err != nil {
		t.Fatal(err)
	}
	if err := f.m.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.Update(context.Background(), draftnote.EditRequest{ID: "note-a", Base: state.Base, Body: "wrong branch"})
	var conflict *draftnote.ConflictError
	if !errors.As(err, &conflict) || conflict.Remote.Note.Body != state.Note.Body || conflict.Remote.Base == state.Base {
		t.Fatalf("source conflict: %+v %v", conflict, err)
	}
	if gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "other") != f.m.Settings().Commit {
		t.Fatal("source conflict wrote")
	}
}

func TestManagerUpdateTargetRaceConflictsAndBoundsRetries(t *testing.T) {
	for _, target := range []bool{true, false} {
		t.Run(map[bool]string{true: "target", false: "unrelated bounded"}[target], func(t *testing.T) {
			f := newWriteFixture(t, fixture, "012345")
			state, err := f.m.Edit(context.Background(), "note-a")
			if err != nil {
				t.Fatal(err)
			}
			before := f.m.Settings().Commit
			var attempts atomic.Int32
			hook := func(w http.ResponseWriter, r *http.Request) bool {
				if r.URL.Query().Get("service") != "git-receive-pack" {
					return false
				}
				n := attempts.Add(1)
				if target {
					note := state.Note
					note.Body = "race target body"
					wire, err := draftnote.Encode(note, "012345")
					if err != nil {
						t.Error(err)
						return true
					}
					f.remoteFile(t, "notes/note-a.json", string(wire))
				} else {
					f.remoteFile(t, "race.txt", strings.Repeat("race", int(n)))
				}
				return false
			}
			f.hook.Store(&hook)
			_, err = f.m.Update(context.Background(), draftnote.EditRequest{ID: "note-a", Base: state.Base, Body: "local body"})
			if target {
				var conflict *draftnote.ConflictError
				if !errors.As(err, &conflict) || conflict.Remote.Note.Body != "race target body" || attempts.Load() != 1 {
					t.Fatalf("race conflict: %+v %v attempts=%d", conflict, err, attempts.Load())
				}
			} else if err == nil || attempts.Load() != 3 {
				t.Fatalf("unbounded/missing retry: %v attempts=%d", err, attempts.Load())
			}
			if f.m.Settings().Commit != before {
				t.Fatal("race failure published snapshot")
			}
		})
	}
}

func TestManagerEditUpdateBoundariesAndAppTitles(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	ctx := context.Background()
	state, err := f.m.Edit(ctx, "note-a")
	if err != nil {
		t.Fatal(err)
	}
	for _, req := range []draftnote.EditRequest{
		{ID: "../note-a", Base: state.Base}, {ID: "note-a", Base: "HEAD"}, {ID: "note-b", Base: state.Base},
		{ID: "note-a", Base: state.Base, Body: strings.Repeat("a", draftnote.MaxBodyBytes+1)},
		{ID: "note-a", Base: state.Base, Body: string([]byte{0xff})},
		{ID: "note-a", Base: state.Base, Tags: []string{"line\nbreak"}},
		{ID: "note-a", Base: state.Base, Tags: []string{strings.Repeat("a", 257)}},
		{ID: "note-a", Base: state.Base, Tags: make([]string, 129)},
	} {
		if _, err := f.m.Update(ctx, req); !errors.Is(err, draftnote.ErrInvalid) {
			t.Fatalf("invalid edit: %v", err)
		}
	}
	if _, err := f.m.Edit(ctx, "note-a@"+f.m.Settings().Commit); !errors.Is(err, draftnote.ErrInvalid) {
		t.Fatalf("historical edit accepted: %v", err)
	}
	for body, title := range map[string]string{
		"\r# heading":        "# heading",
		"\n## Heading\nrest": "Heading", "  ## indented": "## indented", "\ufeff\n#\tTitle\uFEFF": "Title", "\u0085\n# later": "\u0085", "###": "", "\r\n \t": "",
	} {
		state, err = f.m.Update(ctx, draftnote.EditRequest{ID: "note-a", Base: state.Base, Body: body})
		if err != nil || state.Note.Title != title {
			t.Fatalf("body %q title %q want %q: %v", body, state.Note.Title, title, err)
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.m.Edit(ctx, "note-a"); !errors.Is(err, context.Canceled) {
		t.Fatalf("edit cancel: %v", err)
	}
	if _, err := f.m.Update(ctx, draftnote.EditRequest{ID: "note-a", Base: state.Base}); !errors.Is(err, context.Canceled) {
		t.Fatalf("update cancel: %v", err)
	}
}

func TestManagerEditUpdateReadOnly(t *testing.T) {
	for _, tc := range []struct{ name, data, pin string }{
		{"trash", strings.Replace(fixture, `"tags":[]`, `"tags":[],"trashed":true`, 1), "012345"},
		{"wrong PIN", fixture, "999999"}, {"no PIN", fixture, ""},
		{"unknown version", strings.Replace(fixture, `"body_encryption_version":1`, `"body_encryption_version":2`, 1), "012345"},
		{"bad ID", strings.Replace(fixture, `"note-a"`, `"note-b"`, 1), "012345"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWriteFixture(t, tc.data, tc.pin)
			state, err := f.m.Edit(context.Background(), "note-a")
			if !errors.Is(err, draftnote.ErrReadOnly) {
				t.Fatalf("editable invalid note: %v", err)
			}
			if state.Base != "" {
				if _, err := f.m.Update(context.Background(), draftnote.EditRequest{ID: "note-a", Base: state.Base, Body: "must not write"}); !errors.Is(err, draftnote.ErrReadOnly) {
					t.Fatalf("wrote invalid note: %v", err)
				}
			}
			before := f.m.Settings().Commit
			if before != gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "draftnote") {
				t.Fatal("read-only edit wrote Git")
			}
		})
	}
}

func TestManagerNoteCarriesBlobIdentity(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	n, err := f.m.Note(context.Background(), "note-a", "")
	if err != nil {
		t.Fatal(err)
	}
	state, err := f.m.Edit(context.Background(), "note-a")
	if err != nil {
		t.Fatal(err)
	}
	if n.Blob == "" || n.Source == "" || n.Blob != state.Note.Blob || n.Source != state.Note.Source {
		t.Fatalf("missing note identity: %+v", n)
	}
}

func TestManagerUpdateCorruptedTargetReturnsRemoteConflict(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	state, err := f.m.Edit(context.Background(), "note-a")
	if err != nil {
		t.Fatal(err)
	}
	f.remoteFile(t, "notes/note-a.json", `{"id":"note-a","body":"invalid metadata"}`)
	_, err = f.m.Update(context.Background(), draftnote.EditRequest{ID: "note-a", Base: state.Base, Body: "pending body"})
	var conflict *draftnote.ConflictError
	if !errors.As(err, &conflict) || conflict.Remote.Base == "" || conflict.Remote.Note.ID != "note-a" || conflict.Remote.Note.Error == "" || conflict.Remote.Note.Body != "" {
		t.Fatalf("corrupted conflict: %+v %v", conflict, err)
	}
}

func TestManagerUpdateAmbiguousPushDoesNotPublish(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	state, err := f.m.Edit(context.Background(), "note-a")
	if err != nil {
		t.Fatal(err)
	}
	before := f.m.Settings().Commit
	hook := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/git-receive-pack") {
			return false
		}
		recorder := httptest.NewRecorder()
		f.backend.ServeHTTP(recorder, r)
		if recorder.Code != http.StatusOK {
			t.Errorf("fixture receive-pack: %d", recorder.Code)
		}
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			t.Error("fixture cannot close response")
			http.Error(w, "fixture", 500)
			return true
		}
		conn, _, err := hijacker.Hijack()
		if err != nil {
			t.Error(err)
			return true
		}
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
		return true
	}
	f.hook.Store(&hook)
	_, err = f.m.Update(context.Background(), draftnote.EditRequest{ID: "note-a", Base: state.Base, Body: "ambiguous body"})
	if err == nil || f.m.Settings().Commit != before {
		t.Fatalf("ambiguous push published success: %v", err)
	}
	remote := gitTest(t, f.root, "--git-dir="+f.bare, "show", "refs/heads/draftnote:notes/note-a.json")
	n, decodeErr := draftnote.Decode([]byte(remote), "012345")
	if decodeErr != nil || n.Body != "ambiguous body" {
		t.Fatalf("fixture push did not land: %+v %v", n, decodeErr)
	}
}

func TestManagerEditUpdateHTTPGit(t *testing.T) {
	f := newWriteFixture(t, strings.Replace(fixture, `"tags":[]`, `"tags":[],"pinned":true,"filetype":"markdown","future":{"counter":123456789012345678901234567890}`, 1), "012345")
	ctx := context.Background()
	state, err := f.m.Edit(ctx, "note-a")
	if err != nil || state.Base == "" || state.Note.Blob == "" {
		t.Fatalf("edit: %+v %v", state, err)
	}
	before := f.m.Settings().Commit
	saved, err := f.m.Update(ctx, draftnote.EditRequest{ID: "note-a", Base: state.Base, Body: "\n## New title\r\n\r\n正文 changed\n", Tags: []string{"one", "二"}})
	if err != nil {
		t.Fatal(err)
	}
	remote := gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "refs/heads/draftnote")
	if saved.Note.Title != "New title" || saved.Note.Body != "\n## New title\n\n正文 changed\n" || saved.Base == state.Base || f.m.Settings().Commit != remote || remote == before {
		t.Fatalf("saved: %+v settings:%+v", saved, f.m.Settings())
	}
	wire := gitTest(t, f.root, "--git-dir="+f.bare, "show", remote+":notes/note-a.json")
	var metadata map[string]json.RawMessage
	if err := json.Unmarshal([]byte(wire), &metadata); err != nil {
		t.Fatal(err)
	}
	if string(metadata["pinned"]) != "true" || string(metadata["future"]) != `{"counter":123456789012345678901234567890}` || string(metadata["filetype"]) != `"markdown"` || strings.Contains(wire, "正文 changed") {
		t.Fatalf("lost metadata or encryption: %s", wire)
	}
	n, err := draftnote.Decode([]byte(wire), "012345")
	if err != nil || n.Body != saved.Note.Body {
		t.Fatalf("remote: %+v %v", n, err)
	}
	if gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", remote+"^") != before {
		t.Fatal("save did not append commit")
	}
}
