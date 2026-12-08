package draftnote_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"go_recoll_webui/internal/draftnote"
)

func TestManagerCreateHTTPGit(t *testing.T) {
	for _, pin := range []string{"", "012345"} {
		t.Run("pin="+pin, func(t *testing.T) {
			f := newWriteFixture(t, fixture, pin)
			ctx := context.Background()
			source, err := f.m.Source(ctx)
			if err != nil || len(source) != 64 {
				t.Fatalf("source: %q %v", source, err)
			}
			req := draftnote.CreateRequest{ID: "copy-a", Source: source, Created: "2026-10-28T12:34:56Z", Title: "Explicit title", Body: "# Different heading\r\n\r\n正文\n", Tags: []string{"one", "二"}}
			state, err := f.m.Create(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			if state.Note.ID != req.ID || state.Note.Title != req.Title || state.Note.Body != "# Different heading\n\n正文\n" || state.Note.Created != req.Created || state.Note.Updated != req.Created || state.Note.Filetype != "markdown" || state.Note.Source != source || state.Base == "" {
				t.Fatalf("created: %+v", state)
			}
			wire := gitTest(t, f.root, "--git-dir="+f.bare, "show", "draftnote:notes/copy-a.json")
			var meta map[string]json.RawMessage
			if err := json.Unmarshal([]byte(wire), &meta); err != nil {
				t.Fatal(err)
			}
			if string(meta["tags"]) != `["one","二"]` || (pin != "" && string(meta["body_encryption_version"]) != "1") {
				t.Fatalf("wire metadata: %s", wire)
			}
			n, err := draftnote.Decode([]byte(wire), pin)
			if err != nil || n.Body != state.Note.Body {
				t.Fatalf("App decode: %+v %v", n, err)
			}
			before := f.m.Settings().Commit
			again, err := f.m.Create(ctx, req)
			if err != nil || again.Base != state.Base || f.m.Settings().Commit != before {
				t.Fatalf("idempotent create: %+v %v", again, err)
			}
		})
	}
}

func TestManagerCheckRefreshesWithoutWriting(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	ctx := context.Background()
	state, err := f.m.Edit(ctx, "note-a")
	if err != nil {
		t.Fatal(err)
	}
	f.remoteFile(t, "unrelated.txt", "keep me")
	head := gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "draftnote")
	checked, err := f.m.Check(ctx, "note-a", state.Base)
	if err != nil || checked.Base != state.Base || f.m.Settings().Commit != head {
		t.Fatalf("check unrelated: %+v %v", checked, err)
	}
	n := state.Note
	n.Body = "remote changed"
	wire, err := draftnote.Encode(n, "012345")
	if err != nil {
		t.Fatal(err)
	}
	f.remoteFile(t, "notes/note-a.json", string(wire))
	_, err = f.m.Check(ctx, "note-a", state.Base)
	var conflict *draftnote.ConflictError
	if !errors.As(err, &conflict) || conflict.Remote.Note.Body != "remote changed" || conflict.Remote.Base == state.Base {
		t.Fatalf("stale check: %+v %v", conflict, err)
	}
	if f.m.Settings().Commit != head {
		t.Fatal("conflict published snapshot")
	}
	if got := gitTest(t, f.root, "--git-dir="+f.bare, "rev-list", "--count", "draftnote"); got != "3" {
		t.Fatalf("Check wrote remote: %s", got)
	}
}

func TestManagerDeleteExactVersionHTTPGit(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	ctx := context.Background()
	state, err := f.m.Edit(ctx, "note-a")
	if err != nil {
		t.Fatal(err)
	}
	f.remoteFile(t, "unrelated.txt", "keep me")
	req := draftnote.DeleteRequest{ID: "note-a", Base: state.Base}
	if err := f.m.Delete(ctx, req); err != nil {
		t.Fatal(err)
	}
	head := gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "draftnote")
	if f.m.Settings().Commit != head || f.m.Settings().NoteCount != 0 {
		t.Fatalf("delete snapshot: %+v", f.m.Settings())
	}
	if got := gitTest(t, f.root, "--git-dir="+f.bare, "ls-tree", "-r", "--name-only", "draftnote"); got != "unrelated.txt" {
		t.Fatalf("delete tree: %q", got)
	}
	if err := f.m.Delete(ctx, req); err != nil {
		t.Fatal(err)
	}
	if got := gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "draftnote"); got != head {
		t.Fatal("repeat delete added commit")
	}
	_, err = f.m.Check(ctx, "note-a", state.Base)
	var conflict *draftnote.ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("missing Check not conflict: %v", err)
	}
}

func createRequest(t *testing.T, f *writeFixture) draftnote.CreateRequest {
	t.Helper()
	source, err := f.m.Source(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return draftnote.CreateRequest{ID: "copy-a", Source: source, Created: "2026-10-28T12:34:56.123Z", Title: "Copy title", Body: "copy body", Tags: []string{"one", "two"}}
}

func TestManagerCreateNeverOverwritesDifferentOperation(t *testing.T) {
	for _, field := range []string{"created", "title", "body", "tags", "updated", "filetype", "pinned", "corrupt", "symlink", "directory"} {
		t.Run(field, func(t *testing.T) {
			f := newWriteFixture(t, fixture, "012345")
			req := createRequest(t, f)
			state, err := f.m.Create(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			n := state.Note
			switch field {
			case "created":
				n.Created = "2026-10-28T12:34:57Z"
			case "title":
				n.Title = "different title"
			case "body":
				n.Body = "different body"
			case "tags":
				n.Tags = []string{"two", "one"}
			case "updated":
				n.Updated = "2026-10-28T12:34:57Z"
			}
			wire, err := draftnote.Encode(n, "012345")
			if err != nil {
				t.Fatal(err)
			}
			if field == "filetype" {
				wire = []byte(strings.Replace(string(wire), `"filetype":"markdown"`, `"filetype":"html"`, 1))
			}
			if field == "pinned" {
				wire = []byte(strings.Replace(string(wire), `"filetype":"markdown"`, `"filetype":"markdown","pinned":true`, 1))
			}
			if field == "corrupt" {
				wire = []byte(`{"id":"copy-a"}`)
			}
			if field == "symlink" || field == "directory" {
				gitTest(t, f.work, "fetch", f.bare, "draftnote")
				gitTest(t, f.work, "merge", "--ff-only", "FETCH_HEAD")
				path := filepath.Join(f.work, "notes", "copy-a.json")
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if field == "symlink" {
					if err := os.Symlink("note-a.json", path); err != nil {
						t.Fatal(err)
					}
				} else {
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(path, "keep"), []byte("keep"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				gitTest(t, f.work, "add", "notes")
				gitTest(t, f.work, "commit", "-m", "replace note type")
				gitTest(t, f.work, "push", f.bare, "draftnote")
			} else {
				f.remoteFile(t, "notes/copy-a.json", string(wire))
			}
			before := f.m.Settings().Commit
			remote := gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "draftnote")
			_, err = f.m.Create(context.Background(), req)
			var conflict *draftnote.ConflictError
			if !errors.As(err, &conflict) {
				t.Fatalf("existing %s accepted: %v", field, err)
			}
			if f.m.Settings().Commit != before || gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "draftnote") != remote {
				t.Fatal("conflict mutated snapshot/remote")
			}
		})
	}
}

func TestManagerTransferSourceBinding(t *testing.T) {
	for _, change := range []string{"branch", "repo"} {
		t.Run(change, func(t *testing.T) {
			f := newWriteFixture(t, fixture, "012345")
			ctx := context.Background()
			req := createRequest(t, f)
			state, err := f.m.Edit(ctx, "note-a")
			if err != nil {
				t.Fatal(err)
			}
			if change == "branch" {
				gitTest(t, f.root, "--git-dir="+f.bare, "branch", "other", "draftnote")
				f.config.Branch = "other"
			} else {
				gitTest(t, f.root, "clone", "--bare", f.bare, filepath.Join(f.root, "other.git"))
				f.config.RepoURL = f.server.URL + "/other.git"
			}
			if err := f.m.Save(f.config, false, false); err != nil {
				t.Fatal(err)
			}
			var requests atomic.Int32
			hook := func(w http.ResponseWriter, r *http.Request) bool {
				requests.Add(1)
				return false
			}
			f.hook.Store(&hook)
			_, createErr := f.m.Create(ctx, req)
			_, checkErr := f.m.Check(ctx, "note-a", state.Base)
			deleteErr := f.m.Delete(ctx, draftnote.DeleteRequest{ID: "note-a", Base: state.Base})
			for _, err := range []error{createErr, checkErr, deleteErr} {
				var conflict *draftnote.ConflictError
				if !errors.As(err, &conflict) {
					t.Fatalf("redirected operation: %v", err)
				}
			}
			if requests.Load() != 0 {
				t.Fatalf("old operation contacted new source: %d requests", requests.Load())
			}
			source, err := f.m.Source(ctx)
			if err != nil || source == req.Source {
				t.Fatalf("source unchanged: %q %v", source, err)
			}
		})
	}
}

func TestManagerTransferAcceptedLostPush(t *testing.T) {
	for _, operation := range []string{"create", "delete"} {
		for _, loseFetch := range []bool{false, true} {
			t.Run(operation+map[bool]string{true: "/retry after restart", false: "/verified immediately"}[loseFetch], func(t *testing.T) {
				f := newWriteFixture(t, fixture, "012345")
				ctx := context.Background()
				req := createRequest(t, f)
				state, err := f.m.Edit(ctx, "note-a")
				if err != nil {
					t.Fatal(err)
				}
				before := f.m.Settings().Commit
				var accepted atomic.Bool
				hook := func(w http.ResponseWriter, r *http.Request) bool {
					if accepted.Load() && loseFetch && (r.URL.Query().Get("service") == "git-upload-pack" || strings.HasSuffix(r.URL.Path, "/git-upload-pack")) {
						http.Error(w, "secret-write-token", 503)
						return true
					}
					if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/git-receive-pack") {
						return false
					}
					recorder := httptest.NewRecorder()
					f.backend.ServeHTTP(recorder, r)
					if recorder.Code != http.StatusOK {
						t.Errorf("receive-pack: %d", recorder.Code)
					}
					accepted.Store(true)
					conn, _, err := w.(http.Hijacker).Hijack()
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
				run := func() error {
					if operation == "create" {
						_, err := f.m.Create(ctx, req)
						return err
					}
					return f.m.Delete(ctx, draftnote.DeleteRequest{ID: "note-a", Base: state.Base})
				}
				err = run()
				if !accepted.Load() {
					t.Fatal("push did not reach remote")
				}
				if loseFetch {
					if err == nil || strings.Contains(err.Error(), f.config.Token) || f.m.Settings().Commit != before {
						t.Fatalf("unverified snapshot/error: %v %+v", err, f.m.Settings())
					}
				} else if err != nil {
					t.Fatalf("verified accepted push: %v", err)
				}
				remote := gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "draftnote")
				if remote == before {
					t.Fatal("fixture did not accept push")
				}
				f.hook.Store(nil)
				f.m, err = draftnote.New(f.data)
				if err != nil {
					t.Fatal(err)
				}
				if err := run(); err != nil {
					t.Fatalf("same operation replay: %v", err)
				}
				if got := gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "draftnote"); got != remote || f.m.Settings().Commit != remote {
					t.Fatal("replay duplicated commit or failed to publish verified snapshot")
				}
			})
		}
	}
}

func TestManagerTransferRaces(t *testing.T) {
	for _, operation := range []string{"create", "delete"} {
		for _, race := range []string{"unrelated", "bounded", "target", "target after accepted push"} {
			t.Run(operation+"/"+race, func(t *testing.T) {
				f := newWriteFixture(t, fixture, "012345")
				ctx := context.Background()
				req := createRequest(t, f)
				state, err := f.m.Edit(ctx, "note-a")
				if err != nil {
					t.Fatal(err)
				}
				before := f.m.Settings().Commit
				var attempts atomic.Int32
				changeTarget := func() {
					n := state.Note
					if operation == "create" {
						n.ID = req.ID
					}
					n.Body = "external target version"
					wire, err := draftnote.Encode(n, "012345")
					if err != nil {
						t.Error(err)
						return
					}
					gitTest(t, f.work, "fetch", f.bare, "draftnote")
					gitTest(t, f.work, "merge", "--ff-only", "FETCH_HEAD")
					if err := os.MkdirAll(filepath.Join(f.work, "notes"), 0700); err != nil {
						t.Error(err)
						return
					}
					if err := os.WriteFile(filepath.Join(f.work, "notes", n.ID+".json"), wire, 0600); err != nil {
						t.Error(err)
						return
					}
					gitTest(t, f.work, "add", "notes")
					gitTest(t, f.work, "commit", "-m", "external target version")
					gitTest(t, f.work, "push", f.bare, "draftnote")
				}
				hook := func(w http.ResponseWriter, r *http.Request) bool {
					if race == "target after accepted push" {
						if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/git-receive-pack") {
							return false
						}
						attempts.Add(1)
						recorder := httptest.NewRecorder()
						f.backend.ServeHTTP(recorder, r)
						changeTarget()
						for k, values := range recorder.Header() {
							w.Header()[k] = values
						}
						w.WriteHeader(recorder.Code)
						if _, err := w.Write(recorder.Body.Bytes()); err != nil {
							t.Error(err)
						}
						return true
					}
					if r.URL.Query().Get("service") != "git-receive-pack" {
						return false
					}
					n := attempts.Add(1)
					if race == "target" {
						changeTarget()
					} else if race == "bounded" || n == 1 {
						f.remoteFile(t, "unrelated.txt", strings.Repeat("race", int(n)))
					}
					return false
				}
				f.hook.Store(&hook)
				if operation == "create" {
					_, err = f.m.Create(ctx, req)
				} else {
					err = f.m.Delete(ctx, draftnote.DeleteRequest{ID: "note-a", Base: state.Base})
				}
				if race == "unrelated" {
					if err != nil || attempts.Load() != 2 {
						t.Fatalf("unrelated race: %v attempts=%d", err, attempts.Load())
					}
					if got := gitTest(t, f.root, "--git-dir="+f.bare, "show", "draftnote:unrelated.txt"); got != "race" {
						t.Fatalf("unrelated change lost: %q", got)
					}
					if f.m.Settings().Commit != gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "draftnote") {
						t.Fatal("success snapshot differs from verified remote")
					}
					return
				}
				if race == "bounded" {
					if err == nil || attempts.Load() != 3 {
						t.Fatalf("retry bounds: %v attempts=%d", err, attempts.Load())
					}
				} else {
					var conflict *draftnote.ConflictError
					if !errors.As(err, &conflict) || conflict.Remote.Note.Body != "external target version" || attempts.Load() != 1 {
						t.Fatalf("target race: %+v %v attempts=%d", conflict, err, attempts.Load())
					}
				}
				if f.m.Settings().Commit != before {
					t.Fatal("failed race published snapshot")
				}
			})
		}
	}
}

func TestManagerTransferRejectedPushAndFetch(t *testing.T) {
	for _, operation := range []string{"create", "delete", "check"} {
		for _, failure := range []string{"fetch", "push", "post-push fetch"} {
			if operation == "check" && failure != "fetch" {
				continue
			}
			t.Run(operation+"/"+failure, func(t *testing.T) {
				f := newWriteFixture(t, fixture, "012345")
				ctx := context.Background()
				req := createRequest(t, f)
				state, err := f.m.Edit(ctx, "note-a")
				if err != nil {
					t.Fatal(err)
				}
				before := f.m.Settings().Commit
				if failure == "push" {
					if err := os.WriteFile(filepath.Join(f.bare, "hooks", "pre-receive"), []byte("#!/bin/sh\necho secret-write-token >&2\nexit 1\n"), 0700); err != nil {
						t.Fatal(err)
					}
				}
				var accepted atomic.Bool
				hook := func(w http.ResponseWriter, r *http.Request) bool {
					if (failure == "fetch" || (failure == "post-push fetch" && accepted.Load())) && (r.URL.Query().Get("service") == "git-upload-pack" || strings.HasSuffix(r.URL.Path, "/git-upload-pack")) {
						http.Error(w, "secret-write-token", 503)
						return true
					}
					if failure == "post-push fetch" && r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git-receive-pack") {
						f.backend.ServeHTTP(w, r)
						accepted.Store(true)
						return true
					}
					return false
				}
				f.hook.Store(&hook)
				switch operation {
				case "create":
					_, err = f.m.Create(ctx, req)
				case "check":
					_, err = f.m.Check(ctx, "note-a", state.Base)
				case "delete":
					err = f.m.Delete(ctx, draftnote.DeleteRequest{ID: "note-a", Base: state.Base})
				}
				if err == nil || strings.Contains(err.Error(), f.config.Token) || f.m.Settings().Commit != before {
					t.Fatalf("failure result: %v %+v", err, f.m.Settings())
				}
				remote := gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "draftnote")
				if failure == "post-push fetch" {
					if !accepted.Load() || remote == before {
						t.Fatal("fixture did not accept push")
					}
				} else if remote != before {
					t.Fatal("failed operation changed remote")
				}
			})
		}
	}
}

func TestManagerTransferInputLimitsAndCancellation(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	ctx := context.Background()
	req := createRequest(t, f)
	state, err := f.m.Edit(ctx, "note-a")
	if err != nil {
		t.Fatal(err)
	}
	invalid := []func(*draftnote.CreateRequest){
		func(r *draftnote.CreateRequest) { r.ID = "../escape" },
		func(r *draftnote.CreateRequest) { r.ID = strings.Repeat("a", 129) },
		func(r *draftnote.CreateRequest) { r.Source = "" },
		func(r *draftnote.CreateRequest) { r.Source = strings.Repeat("g", 64) },
		func(r *draftnote.CreateRequest) { r.Created = "" },
		func(r *draftnote.CreateRequest) { r.Created = "2026-02-31T12:00:00Z" },
		func(r *draftnote.CreateRequest) { r.Title = string([]byte{0xff}) },
		func(r *draftnote.CreateRequest) { r.Title = strings.Repeat("a", draftnote.MaxBodyBytes+1) },
		func(r *draftnote.CreateRequest) { r.Body = string([]byte{0xff}) },
		func(r *draftnote.CreateRequest) { r.Body = strings.Repeat("a", draftnote.MaxBodyBytes+1) },
		func(r *draftnote.CreateRequest) { r.Tags = []string{""} },
		func(r *draftnote.CreateRequest) { r.Tags = []string{"control\ncharacter"} },
		func(r *draftnote.CreateRequest) { r.Tags = []string{string([]byte{0xff})} },
		func(r *draftnote.CreateRequest) { r.Tags = []string{strings.Repeat("a", 257)} },
		func(r *draftnote.CreateRequest) { r.Tags = make([]string, 129) },
		func(r *draftnote.CreateRequest) {
			r.Tags = make([]string, 128)
			for i := range r.Tags {
				r.Tags[i] = strings.Repeat("a", 129)
			}
		},
	}
	var requests atomic.Int32
	hook := func(w http.ResponseWriter, r *http.Request) bool {
		requests.Add(1)
		return false
	}
	f.hook.Store(&hook)
	for i, mutate := range invalid {
		bad := req
		mutate(&bad)
		if _, err := f.m.Create(ctx, bad); !errors.Is(err, draftnote.ErrInvalid) {
			t.Fatalf("invalid create %d accepted: %v", i, err)
		}
	}
	for _, base := range []string{"", "HEAD", strings.Replace(state.Base, "note-a:", "wrong:", 1), state.Base + ":extra"} {
		if _, err := f.m.Check(ctx, "note-a", base); !errors.Is(err, draftnote.ErrInvalid) {
			t.Fatalf("invalid Check accepted: %v", err)
		}
		if err := f.m.Delete(ctx, draftnote.DeleteRequest{ID: "note-a", Base: base}); !errors.Is(err, draftnote.ErrInvalid) {
			t.Fatalf("invalid Delete accepted: %v", err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, sourceErr := f.m.Source(canceled)
	_, createErr := f.m.Create(canceled, req)
	_, checkErr := f.m.Check(canceled, "note-a", state.Base)
	deleteErr := f.m.Delete(canceled, draftnote.DeleteRequest{ID: "note-a", Base: state.Base})
	for _, err := range []error{sourceErr, createErr, checkErr, deleteErr} {
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation ignored: %v", err)
		}
	}
	if requests.Load() != 0 {
		t.Fatalf("invalid/canceled request performed HTTP: %d", requests.Load())
	}
	f.hook.Store(nil)
	req.Body = strings.Repeat("a", draftnote.MaxBodyBytes)
	req.Tags = make([]string, 128)
	for i := range req.Tags {
		req.Tags[i] = strings.Repeat("t", 128)
	}
	created, err := f.m.Create(ctx, req)
	if err != nil || len(created.Note.Body) != draftnote.MaxBodyBytes || len(created.Note.Tags) != 128 {
		t.Fatalf("maximum accepted limits: %v", err)
	}
}

func TestManagerCreateConcurrentReplay(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	req := createRequest(t, f)
	var group sync.WaitGroup
	for i := 0; i < 4; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			state, err := f.m.Create(context.Background(), req)
			if err != nil || state.Note.ID != req.ID {
				t.Errorf("concurrent create: %+v %v", state, err)
			}
		}()
	}
	group.Wait()
	if got := gitTest(t, f.root, "--git-dir="+f.bare, "rev-list", "--count", "draftnote"); got != "2" {
		t.Fatalf("duplicate concurrent commits: %s", got)
	}
	if f.m.Settings().NoteCount != 2 {
		t.Fatalf("duplicate notes: %+v", f.m.Settings())
	}
}

func TestManagerTransferRequiresVerifiedFetchForMissingNote(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	ctx := context.Background()
	state, err := f.m.Edit(ctx, "note-a")
	if err != nil {
		t.Fatal(err)
	}
	req := draftnote.DeleteRequest{ID: "note-a", Base: state.Base}
	if err := f.m.Delete(ctx, req); err != nil {
		t.Fatal(err)
	}
	before := f.m.Settings().Commit
	hook := func(w http.ResponseWriter, r *http.Request) bool {
		http.Error(w, "secret-write-token", 503)
		return true
	}
	f.hook.Store(&hook)
	if err := f.m.Delete(ctx, req); err == nil || errors.Is(err, draftnote.ErrConflict) || strings.Contains(err.Error(), f.config.Token) {
		t.Fatalf("unverified absence accepted: %v", err)
	}
	if _, err := f.m.Check(ctx, "note-a", state.Base); err == nil || errors.Is(err, draftnote.ErrConflict) {
		t.Fatalf("unverified Check: %v", err)
	}
	if f.m.Settings().Commit != before {
		t.Fatal("failed verification changed snapshot")
	}
}

func TestManagerDeleteRefusesStaleCorruptAndReadOnlyTargets(t *testing.T) {
	for _, target := range []string{"changed", "corrupt", "trash", "symlink"} {
		t.Run(target, func(t *testing.T) {
			f := newWriteFixture(t, fixture, "012345")
			ctx := context.Background()
			state, err := f.m.Edit(ctx, "note-a")
			if err != nil {
				t.Fatal(err)
			}
			before := f.m.Settings().Commit
			n := state.Note
			n.Body = "new version"
			wire, err := draftnote.Encode(n, "012345")
			if err != nil {
				t.Fatal(err)
			}
			switch target {
			case "corrupt":
				wire = []byte(`{"id":"note-a"}`)
			case "trash":
				wire = []byte(strings.Replace(string(wire), `"id":"note-a"`, `"id":"note-a","trashed":true`, 1))
			}
			if target == "symlink" {
				path := filepath.Join(f.work, "notes", "note-a.json")
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("outside", path); err != nil {
					t.Fatal(err)
				}
				gitTest(t, f.work, "add", "notes")
				gitTest(t, f.work, "commit", "-m", "symlink target")
				gitTest(t, f.work, "push", f.bare, "draftnote")
			} else {
				f.remoteFile(t, "notes/note-a.json", string(wire))
			}
			remote := gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "draftnote")
			_, checkErr := f.m.Check(ctx, "note-a", state.Base)
			deleteErr := f.m.Delete(ctx, draftnote.DeleteRequest{ID: "note-a", Base: state.Base})
			for _, err := range []error{checkErr, deleteErr} {
				var conflict *draftnote.ConflictError
				if !errors.As(err, &conflict) {
					t.Fatalf("changed %s accepted: %v", target, err)
				}
			}
			if f.m.Settings().Commit != before || gitTest(t, f.root, "--git-dir="+f.bare, "rev-parse", "draftnote") != remote {
				t.Fatal("stale target changed snapshot/remote")
			}
		})
	}
}

func TestManagerTransferConfiguredButNotSynced(t *testing.T) {
	f := newWriteFixture(t, fixture, "012345")
	m, err := draftnote.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := m.Source(ctx); !errors.Is(err, draftnote.ErrReadOnly) {
		t.Fatalf("unconfigured Source: %v", err)
	}
	if err := m.Save(f.config, false, false); err != nil {
		t.Fatal(err)
	}
	f.m = m
	req := createRequest(t, f)
	state, err := m.Create(ctx, req)
	if err != nil || state.Note.ID != req.ID || m.Settings().NoteCount != 2 {
		t.Fatalf("configured unsynced Create: %+v %v", state, err)
	}
}

func TestManagerTransferLostPushDoesNotRepeatAcceptedMutation(t *testing.T) {
	for _, operation := range []string{"create", "delete"} {
		t.Run(operation, func(t *testing.T) {
			f := newWriteFixture(t, fixture, "012345")
			ctx := context.Background()
			req := createRequest(t, f)
			state, err := f.m.Edit(ctx, "note-a")
			if err != nil {
				t.Fatal(err)
			}
			before := f.m.Settings().Commit
			var attempts atomic.Int32
			hook := func(w http.ResponseWriter, r *http.Request) bool {
				if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/git-receive-pack") {
					return false
				}
				if attempts.Add(1) != 1 {
					return false
				}
				recorder := httptest.NewRecorder()
				f.backend.ServeHTTP(recorder, r)
				gitTest(t, f.work, "fetch", f.bare, "draftnote")
				gitTest(t, f.work, "merge", "--ff-only", "FETCH_HEAD")
				if operation == "create" {
					gitTest(t, f.work, "rm", "notes/copy-a.json")
				} else {
					if err := os.MkdirAll(filepath.Join(f.work, "notes"), 0700); err != nil {
						t.Error(err)
						return true
					}
					if err := os.WriteFile(filepath.Join(f.work, "notes", "note-a.json"), []byte(fixture), 0600); err != nil {
						t.Error(err)
						return true
					}
					gitTest(t, f.work, "add", "notes")
				}
				gitTest(t, f.work, "commit", "-m", "reverse accepted mutation")
				gitTest(t, f.work, "push", f.bare, "draftnote")
				conn, _, err := w.(http.Hijacker).Hijack()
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
			if operation == "create" {
				_, err = f.m.Create(ctx, req)
			} else {
				err = f.m.Delete(ctx, draftnote.DeleteRequest{ID: "note-a", Base: state.Base})
			}
			var conflict *draftnote.ConflictError
			if !errors.As(err, &conflict) || f.m.Settings().Commit != before {
				t.Fatalf("accepted mutation repeated: %v attempts=%d", err, attempts.Load())
			}
			if got := gitTest(t, f.root, "--git-dir="+f.bare, "rev-list", "--count", "draftnote"); got != "3" {
				t.Fatalf("extra mutation commits: %s", got)
			}
		})
	}
}
