package lexicon_test

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"go_recoll_webui/internal/lexicon"
	"modernc.org/sqlite"
)

func write(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T, data, docs string) *lexicon.Store {
	t.Helper()
	s, err := lexicon.Open(data, docs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := s.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestOpenLoadsDatabaseWithoutScanningDirectory(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "docs"), filepath.Join(root, "data")
	write(t, docs, "first.md", "# First")
	s, err := lexicon.Open(data, docs)
	if err != nil {
		t.Fatal(err)
	}
	if s.Stats().Documents != 0 {
		t.Fatalf("Open scanned directory: docs=%d", s.Stats().Documents)
	}
	if err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if s.Stats().Documents != 1 {
		t.Fatalf("Refresh did not scan directory: docs=%d", s.Stats().Documents)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	write(t, docs, "second.md", "# Second")
	reopened, err := lexicon.Open(data, docs)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if reopened.Stats().Documents != 1 {
		t.Fatalf("reopen should load persisted catalog without rescanning: docs=%d", reopened.Stats().Documents)
	}
}

func TestOpenRefreshDoesNotCreateTerms(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "docs"), filepath.Join(root, "data")
	write(t, docs, "002 桂枝汤.md", "# Human document\nprivate body")
	s := open(t, data, docs)
	for i := 0; i < 2; i++ {
		terms, err := s.List(ctx)
		if err != nil || len(terms) != 0 {
			t.Fatalf("terms=%v err=%v", terms, err)
		}
		if err := s.Refresh(ctx); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Documents(ctx, "桂枝")
	if err != nil || len(got) != 1 || got[0].Path != "002 桂枝汤.md" || got[0].Title != "002 桂枝汤" || !got[0].Present {
		t.Fatalf("documents=%v err=%v", got, err)
	}
	if stats := s.Stats(); stats.Terms != 0 || stats.Documents != 1 || stats.LastScan.IsZero() || stats.ScanError != "" {
		t.Fatalf("stats=%+v", stats)
	}
	if snap := s.Snapshot(); snap == nil || len(snap.Rules) != 0 {
		t.Fatalf("snapshot=%+v", snap)
	}
	info, err := os.Stat(filepath.Join(data, "wiki.db"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("database mode: %v %v", info, err)
	}
}

func TestSavedTermsPersistAndMatchAutomaticCandidates(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "docs"), filepath.Join(root, "data")
	for _, name := range []string{"002 桂枝汤.md", "another/桂枝汤.md", "002桂枝汤.md", "桂枝汤2026.md", "2026-10-26桂枝汤.md", "桂枝汤 extra.md", "other.md"} {
		write(t, docs, name, "body")
	}
	write(t, docs, "alias.html", "<html><title>桂枝汤别名</title><body>secret text</body></html>")
	s := open(t, data, docs)
	term, err := s.Save(ctx, lexicon.Term{Text: "桂枝汤", Aliases: []string{"桂枝汤别名"}, Enabled: true, Mode: "auto"})
	if err != nil {
		t.Fatal(err)
	}
	if term.ID <= 0 || len(term.Targets) != 4 {
		t.Fatalf("term=%+v", term)
	}
	if term.Targets[0].Path != "002 桂枝汤.md" || term.Targets[1].Path != "002桂枝汤.md" || term.Targets[2].Title != "桂枝汤别名" {
		t.Fatalf("targets=%+v", term.Targets)
	}
	got, err := s.Candidates(ctx, term.ID, "002 桂枝汤.md")
	if err != nil || len(got) != 3 {
		t.Fatalf("candidates=%v err=%v", got, err)
	}
	unique, err := s.Save(ctx, lexicon.Term{Text: "other", Enabled: true, Mode: "auto"})
	if err != nil || len(unique.Targets) != 1 {
		t.Fatalf("unique=%+v err=%v", unique, err)
	}
	if snap := s.Snapshot(); len(snap.Rules) != 2 || len(snap.Rules[0].Spellings) != 2 || len(snap.Rules[0].Targets) != 4 {
		t.Fatalf("snapshot=%+v", snap)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, data, docs)
	gotTerm, err := s.Get(ctx, term.ID)
	if err != nil || gotTerm.Text != term.Text || len(gotTerm.Aliases) != 1 || gotTerm.Aliases[0] != "桂枝汤别名" || len(gotTerm.Targets) != 4 {
		t.Fatalf("persisted=%+v err=%v", gotTerm, err)
	}
	if stats := s.Stats(); stats.Terms != 2 || stats.Enabled != 2 {
		t.Fatalf("stats=%+v", stats)
	}
}

func TestAutomaticCandidatesAllowNumericAndSymbolBoundaries(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "docs"), filepath.Join(root, "data")
	want := []string{
		"  桂枝  .md",
		"001桂枝.md",
		"002 桂枝.md",
		"003桂枝（《本经》）.html",
		"metadata.html",
		"桂枝 - 出处.md",
		"桂枝+.md",
		"桂枝。.md",
		"桂枝【本经】.md",
		"桂枝（《本经》）.md",
		"１２３桂枝.md",
		"\u3000桂枝\u3000.md",
	}
	for _, path := range want {
		body := "document"
		if path == "metadata.html" {
			body = "<html><title> １２３桂枝（《本经》） </title><body>document</body></html>"
		}
		write(t, docs, path, body)
	}
	for _, path := range []string{"桂枝汤.md", "肉桂枝.md", "桂枝2026.md", "桂枝 extra.md", "2026-10-26桂枝.md"} {
		write(t, docs, path, "not the same name")
	}
	s := open(t, data, docs)
	term, err := s.Save(ctx, lexicon.Term{Text: "桂枝", Enabled: true, Mode: "auto"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, target := range term.Targets {
		got[target.Path] = true
		if !target.Present {
			t.Errorf("candidate marked missing: %+v", target)
		}
	}
	if len(got) != len(want) {
		t.Errorf("matched %d documents, want %d: %+v", len(got), len(want), term.Targets)
	}
	for _, path := range want {
		if !got[path] {
			t.Errorf("missing numeric/symbol/whitespace candidate: %q", path)
		}
	}
	for _, path := range want {
		if _, err := os.Stat(filepath.Join(docs, path)); err != nil {
			t.Errorf("source was renamed: %q: %v", path, err)
		}
	}
	terms, err := s.List(ctx)
	if err != nil || len(terms) != 1 || terms[0].Text != "桂枝" || len(terms[0].Aliases) != 0 {
		t.Fatal("normalization changed the human dictionary", terms, err)
	}
}

func TestManualBindingsSurviveMissingDocumentsAndModeSwitches(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "docs"), filepath.Join(root, "data")
	write(t, docs, "original.md", "human text")
	write(t, docs, "term.md", "automatic target")
	s := open(t, data, docs)
	term, err := s.Save(ctx, lexicon.Term{Text: "term", Aliases: []string{"human alias"}, Enabled: true, Mode: "manual", ManualPaths: []string{"original.md"}})
	if err != nil || len(term.Targets) != 1 || term.Targets[0].Path != "original.md" {
		t.Fatalf("manual=%+v err=%v", term, err)
	}
	if err := os.Rename(filepath.Join(docs, "original.md"), filepath.Join(docs, "moved.md")); err != nil {
		t.Fatal(err)
	}
	if err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	term, err = s.Get(ctx, term.ID)
	if err != nil || len(term.Targets) != 1 || term.Targets[0].Present || term.Targets[0].Path != "original.md" || len(term.ManualPaths) != 1 || term.Aliases[0] != "human alias" {
		t.Fatalf("missing=%+v err=%v", term, err)
	}
	if got, err := s.Candidates(ctx, term.ID, ""); err != nil || len(got) != 0 {
		t.Fatalf("missing candidates=%v err=%v", got, err)
	}
	if len(s.Snapshot().Rules) != 0 {
		t.Fatal("missing manual target published")
	}
	term.Text = "edited"
	term, err = s.Save(ctx, term)
	if err != nil {
		t.Fatalf("retained missing selection rejected: %v", err)
	}
	term.Mode = "auto"
	term.Text = "term"
	term.ManualPaths = nil
	term, err = s.Save(ctx, term)
	if err != nil || len(term.Targets) != 1 || term.Targets[0].Path != "term.md" || len(term.ManualPaths) != 1 {
		t.Fatalf("auto=%+v err=%v", term, err)
	}
	term.Mode = "manual"
	term, err = s.Save(ctx, term)
	if err != nil || len(term.Targets) != 1 || term.Targets[0].Present {
		t.Fatalf("back to manual=%+v err=%v", term, err)
	}
	for _, path := range []string{"original.md", "../escape.md", "/absolute.md", "_hidden.md", "not-cataloged.md"} {
		if _, err := s.Save(ctx, lexicon.Term{Text: "new " + path, Enabled: true, Mode: "manual", ManualPaths: []string{path}}); err == nil {
			t.Fatalf("accepted new invalid binding %q", path)
		}
	}
	term.Enabled = false
	term, err = s.Save(ctx, term)
	if err != nil || term.Enabled {
		t.Fatalf("disabled=%+v err=%v", term, err)
	}
	if err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, data, docs)
	term, err = s.Get(ctx, term.ID)
	if err != nil || term.Enabled || term.Mode != "manual" || len(term.ManualPaths) != 1 || term.Targets[0].Path != "original.md" || term.Targets[0].Present {
		t.Fatalf("reopened=%+v err=%v", term, err)
	}
}

func TestCollisionsRollbackAndDeleteReleasesSpellings(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "docs"), filepath.Join(root, "data")
	write(t, docs, "one.md", "human document")
	s := open(t, data, docs)
	one, err := s.Save(ctx, lexicon.Term{Text: "one", Aliases: []string{"first"}, Mode: "auto", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	two, err := s.Save(ctx, lexicon.Term{Text: "two", Aliases: []string{"second"}, Mode: "manual", Enabled: true, ManualPaths: []string{"one.md"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []lexicon.Term{
		{Text: "first", Mode: "auto"},
		{Text: "new", Aliases: []string{"one"}, Mode: "auto"},
		{Text: "new", Aliases: []string{"new"}, Mode: "auto"},
		{Text: "new", Aliases: []string{"repeated", "repeated"}, Mode: "auto"},
		{ID: two.ID, Text: "changed", Aliases: []string{"first"}, Mode: "auto"},
		{ID: two.ID, Text: "one", Mode: "manual"},
	} {
		before := s.Snapshot()
		if _, err := s.Save(ctx, edit); err == nil {
			t.Fatalf("accepted collision: %+v", edit)
		}
		if s.Snapshot() != before {
			t.Fatal("failed save published a snapshot")
		}
		got, err := s.Get(ctx, two.ID)
		if err != nil || got.Text != "two" || got.Aliases[0] != "second" || !got.Enabled || got.Mode != "manual" || len(got.ManualPaths) != 1 {
			t.Fatalf("partial edit=%+v err=%v", got, err)
		}
		if s.Stats().Terms != 2 {
			t.Fatal("failed creation left a term")
		}
	}
	before := s.Snapshot()
	if err := s.Delete(ctx, one.ID); err != nil {
		t.Fatal(err)
	}
	if s.Snapshot().Version <= before.Version || len(s.Snapshot().Rules) != 1 {
		t.Fatal("delete did not republish")
	}
	if _, err := s.Get(ctx, one.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("deleted get: %v", err)
	}
	if err := s.Delete(ctx, one.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing delete: %v", err)
	}
	if _, err := s.Save(ctx, lexicon.Term{Text: "first", Aliases: []string{"one"}, Mode: "auto", Enabled: true}); err != nil {
		t.Fatalf("deleted spelling still reserved: %v", err)
	}
	if err := s.Delete(ctx, two.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, data, docs)
	if _, err := s.Get(ctx, two.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("delete not durable: %v", err)
	}
}

func TestCatalogExcludesHiddenFilesSymlinksAndBodies(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data, outside := filepath.Join(root, "docs"), filepath.Join(root, "data"), filepath.Join(root, "outside")
	secret := "BODY_SECRET_NEVER_PERSIST_938104273"
	files := map[string]string{
		"page.md": secret, "nested/page.markdown": secret, "page.HTML": "<title>Display title</title><body>" + secret + "</body>",
		".hidden.md": secret, "_hidden.html": secret, ".private/page.md": secret, "_draftnote/page.md": secret,
		"settings.json": "config untouched", "image.png": "binary unchanged",
	}
	for path, body := range files {
		write(t, docs, path, body)
	}
	write(t, outside, "external.md", secret)
	write(t, data, "config.json", "external configuration")
	for link, target := range map[string]string{"escape.md": filepath.Join(outside, "external.md"), "escape-dir": outside, "internal.md": filepath.Join(docs, "page.md"), "internal-dir": filepath.Join(docs, "nested"), "dangling.md": filepath.Join(outside, "missing")} {
		if err := os.Symlink(target, filepath.Join(docs, link)); err != nil {
			t.Fatal(err)
		}
	}
	s := open(t, data, docs)
	got, err := s.Documents(ctx, "")
	if err != nil || len(got) != 3 {
		t.Fatalf("catalog=%+v err=%v", got, err)
	}
	if got[0].Path != "nested/page.markdown" || got[1].Title != "Display title" || got[2].Path != "page.md" {
		t.Fatalf("documents=%+v", got)
	}
	if _, err := s.Save(ctx, lexicon.Term{Text: "page", Mode: "auto", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for path, body := range files {
		got, err := os.ReadFile(filepath.Join(docs, path))
		if err != nil || string(got) != body {
			t.Fatalf("source changed %s: %q %v", path, got, err)
		}
	}
	config, err := os.ReadFile(filepath.Join(data, "config.json"))
	if err != nil || string(config) != "external configuration" {
		t.Fatalf("config changed: %q %v", config, err)
	}
	db, err := os.ReadFile(filepath.Join(data, "wiki.db"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(db, []byte(secret)) {
		t.Fatal("source body persisted in database")
	}
}

func TestFailedRefreshPreservesCatalogAndRejectsRootSymlink(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data, outside := filepath.Join(root, "docs"), filepath.Join(root, "data"), filepath.Join(root, "outside")
	write(t, docs, "term.md", "human document")
	write(t, outside, "escape.md", "outside")
	s := open(t, data, docs)
	term, err := s.Save(ctx, lexicon.Term{Text: "term", Mode: "auto", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	before, stats := s.Snapshot(), s.Stats()
	if err := os.Rename(docs, docs+"-saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, docs); err != nil {
		t.Fatal(err)
	}
	if err := s.Refresh(ctx); err == nil {
		t.Fatal("followed substituted documents root symlink")
	}
	if s.Snapshot() != before || !s.Stats().LastScan.Equal(stats.LastScan) || s.Stats().ScanError == "" {
		t.Fatalf("failed scan changed state: %+v", s.Stats())
	}
	got, err := s.Get(ctx, term.ID)
	if err != nil || len(got.Targets) != 1 || !got.Targets[0].Present {
		t.Fatalf("failed scan erased targets: %+v %v", got, err)
	}
	if err := os.Remove(docs); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(docs+"-saved", docs); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.Refresh(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled refresh: %v", err)
	}
	if s.Snapshot() != before {
		t.Fatal("canceled scan published state")
	}
	if err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if s.Stats().ScanError != "" || s.Snapshot().Version <= before.Version {
		t.Fatalf("recovery stats=%+v", s.Stats())
	}
}

func TestSnapshotsAreStableAndConcurrentReadsAreSafe(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "docs"), filepath.Join(root, "data")
	write(t, docs, "term.md", "human document")
	s := open(t, data, docs)
	term, err := s.Save(ctx, lexicon.Term{Text: "term", Aliases: []string{"alias"}, Mode: "auto", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	old := s.Snapshot()
	want := &lexicon.Snapshot{Version: old.Version, Rules: []lexicon.Rule{{ID: term.ID, Text: "term", Spellings: []string{"term", "alias"}, Targets: []lexicon.Document{{Path: "term.md", Title: "term", Present: true}}}}}
	term.Aliases[0], term.Targets[0].Title = "external mutation", "external mutation"
	listed, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	listed[0].Aliases[0], listed[0].Targets[0].Path = "list mutation", "list mutation"
	candidates, err := s.Candidates(ctx, term.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	candidates[0].Path = "candidate mutation"
	if !reflect.DeepEqual(old, want) {
		t.Fatalf("returned management values share snapshot storage: %+v", old)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var version uint64
			for j := 0; j < 80; j++ {
				snap := s.Snapshot()
				if snap.Version < version {
					t.Error("snapshot version regressed")
				}
				version = snap.Version
				if len(snap.Rules) != 1 || snap.Rules[0].Targets[0].Path != "term.md" {
					t.Errorf("incoherent snapshot: %+v", snap)
				}
				if _, err := s.Candidates(ctx, term.ID, "term.md"); err != nil {
					t.Error(err)
				}
				if _, err := s.Get(ctx, term.ID); err != nil {
					t.Error(err)
				}
				if _, err := s.Documents(ctx, "term"); err != nil {
					t.Error(err)
				}
				s.Stats()
			}
		}()
	}
	for i := 0; i < 12; i++ {
		if _, err := s.Save(ctx, lexicon.Term{ID: term.ID, Text: "term", Aliases: []string{fmt.Sprintf("alias%d", i)}, Mode: "auto", Enabled: true}); err != nil {
			t.Fatal(err)
		}
		if err := s.Refresh(ctx); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
	if !reflect.DeepEqual(old, want) {
		t.Fatalf("old snapshot changed after publication: %+v", old)
	}
	if s.Snapshot().Version <= old.Version {
		t.Fatal("version did not advance")
	}
	term, err = s.Get(ctx, term.ID)
	if err != nil {
		t.Fatal(err)
	}
	term.Enabled = false
	if _, err := s.Save(ctx, term); err != nil {
		t.Fatal(err)
	}
	if len(s.Snapshot().Rules) != 0 {
		t.Fatal("disabled term published")
	}
	if got, err := s.Candidates(ctx, term.ID, ""); err != nil || len(got) != 0 {
		t.Fatalf("disabled candidates=%v err=%v", got, err)
	}
}

func TestOpenRejectsOverlapsAndSymlinkStorage(t *testing.T) {
	root := t.TempDir()
	docs, data, outside := filepath.Join(root, "docs"), filepath.Join(root, "data"), filepath.Join(root, "outside")
	write(t, docs, "page.md", "document")
	write(t, data, "keep.txt", "data")
	write(t, outside, "keep.txt", "outside")
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{docs, docs}, {filepath.Join(docs, "data"), docs}, {filepath.Join(root, "linked", "data"), docs}, {data, filepath.Join(root, "linked")}} {
		if s, err := lexicon.Open(pair[0], pair[1]); err == nil {
			s.Close()
			t.Fatalf("accepted unsafe roots: %v", pair)
		}
	}
	if err := os.Symlink(filepath.Join(outside, "keep.txt"), filepath.Join(data, "wiki.db")); err != nil {
		t.Fatal(err)
	}
	if s, err := lexicon.Open(data, docs); err == nil {
		s.Close()
		t.Fatal("accepted database symlink")
	}
	info, err := os.Stat(filepath.Join(outside, "keep.txt"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("symlink target changed: %v %v", info, err)
	}
}

func TestOpenAllowsDocumentsInsideDataDirectory(t *testing.T) {
	ctx := context.Background()
	data := t.TempDir()
	docs := filepath.Join(data, "documents")
	write(t, docs, "published.md", "published body")
	write(t, data, "config/settings.md", "configuration, not a document")
	write(t, data, "draftnote/private.md", "private draft")
	s := open(t, data, docs)
	got, err := s.Documents(ctx, "")
	want := []lexicon.Document{{Path: "published.md", Title: "published", Present: true}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("documents=%+v err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(data, "wiki.db")); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"config/settings.md": "configuration, not a document", "draftnote/private.md": "private draft"} {
		got, err := os.ReadFile(filepath.Join(data, path))
		if err != nil || string(got) != want {
			t.Fatalf("non-document changed: %s %q %v", path, got, err)
		}
	}
}

func TestCaseFoldedSpellingCollisionsRollback(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "documents"), filepath.Join(root, "data")
	write(t, docs, "Apple.md", "human document")
	s := open(t, data, docs)
	first, err := s.Save(ctx, lexicon.Term{Text: "Apple", Aliases: []string{"Fruit", "K"}, Mode: "auto", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Save(ctx, lexicon.Term{Text: "Other", Aliases: []string{"Original"}, Mode: "manual", Enabled: true, ManualPaths: []string{"Apple.md"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []lexicon.Term{
		{Text: "apple", Mode: "auto"},
		{Text: "fRUIT", Mode: "auto"},
		{Text: "K", Mode: "auto"},
		{Text: "New", Aliases: []string{"aPPLE"}, Mode: "auto"},
		{Text: "New", Aliases: []string{"k"}, Mode: "auto"},
		{Text: "Pear", Aliases: []string{"pEAR"}, Mode: "auto"},
		{Text: "New", Aliases: []string{"σ", "ς"}, Mode: "auto"},
		{ID: second.ID, Text: "Changed", Aliases: []string{"FRUIT"}, Mode: "auto"},
		{ID: second.ID, Text: "APPLE", Mode: "auto"},
	} {
		before := s.Snapshot()
		if _, err := s.Save(ctx, edit); err == nil {
			t.Fatalf("accepted folded collision: %+v", edit)
		}
		if s.Snapshot() != before || s.Stats().Terms != 2 {
			t.Fatal("folded collision changed published state")
		}
		got, err := s.Get(ctx, second.ID)
		if err != nil || !reflect.DeepEqual(got, second) {
			t.Fatalf("partial edit=%+v err=%v", got, err)
		}
	}
	first.Text, first.Aliases = "aPPLe", []string{"FRuit", "K"}
	first, err = s.Save(ctx, first)
	if err != nil {
		t.Fatalf("own spellings cannot change visible case: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, data, docs)
	got, err := s.Get(ctx, first.ID)
	if err != nil || got.Text != "aPPLe" || !reflect.DeepEqual(got.Aliases, []string{"FRuit", "K"}) {
		t.Fatalf("visible spellings not preserved=%+v err=%v", got, err)
	}
	if _, err := s.Save(ctx, lexicon.Term{Text: "K", Mode: "auto"}); err == nil {
		t.Fatal("folded uniqueness lost after reopen")
	}
}

func TestAutomaticCandidatesUseUnicodeCaseFold(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "documents"), filepath.Join(root, "data")
	for name, body := range map[string]string{
		"Apple.md": "document", "002 APPLE.md": "document", "002APPLE.md": "numeric prefix document", "Apple10.md": "not a match",
		"PEAR.html": "<title>Unrelated title</title>", "named.html": "<title>pEaR</title>",
		"kelvin.html": "<title>K</title>", "ς.md": "final sigma document",
	} {
		write(t, docs, name, body)
	}
	s := open(t, data, docs)
	term, err := s.Save(ctx, lexicon.Term{Text: "aPPle", Aliases: []string{"pEAr"}, Mode: "auto", Enabled: true})
	want := []lexicon.Document{
		{Path: "002 APPLE.md", Title: "002 APPLE", Present: true},
		{Path: "002APPLE.md", Title: "002APPLE", Present: true},
		{Path: "Apple.md", Title: "Apple", Present: true},
		{Path: "PEAR.html", Title: "Unrelated title", Present: true},
		{Path: "named.html", Title: "pEaR", Present: true},
	}
	if err != nil || !reflect.DeepEqual(term.Targets, want) {
		t.Fatalf("folded targets=%+v err=%v", term.Targets, err)
	}
	if got, err := s.Candidates(ctx, term.ID, "Apple.md"); err != nil || len(got) != 4 {
		t.Fatalf("folded candidates=%+v err=%v", got, err)
	}
	for word, path := range map[string]string{"k": "kelvin.html", "Σ": "ς.md"} {
		got, err := s.Save(ctx, lexicon.Term{Text: word, Mode: "auto", Enabled: true})
		if err != nil || len(got.Targets) != 1 || got.Targets[0].Path != path {
			t.Fatalf("unicode folded %q=%+v err=%v", word, got, err)
		}
	}
	if err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, term.ID)
	if err != nil || got.Text != "aPPle" || !reflect.DeepEqual(got.Aliases, []string{"pEAr"}) || !reflect.DeepEqual(got.Targets, want) {
		t.Fatalf("refresh changed folded display strings: %+v %v", got, err)
	}
}

func TestOpenDoesNotResetUnknownDatabaseFile(t *testing.T) {
	root := t.TempDir()
	docs, data := filepath.Join(root, "documents"), filepath.Join(root, "data")
	write(t, docs, "page.md", "human document")
	const original = "unknown existing file must not be reset"
	write(t, data, "wiki.db", original)
	if s, err := lexicon.Open(data, docs); err == nil {
		s.Close()
		t.Fatal("accepted unknown database file")
	}
	got, err := os.ReadFile(filepath.Join(data, "wiki.db"))
	if err != nil || string(got) != original {
		t.Fatalf("unknown database overwritten: %q %v", got, err)
	}
}

func TestOpenRefusesUnrelatedSQLiteWithoutMutation(t *testing.T) {
	for _, marker := range []int{0, 0x54455354} {
		t.Run(fmt.Sprintf("application_id_%d", marker), func(t *testing.T) {
			root := t.TempDir()
			docs, data := filepath.Join(root, "documents"), filepath.Join(root, "data")
			write(t, docs, "page.md", "human document")
			write(t, data, "wiki.db", "")
			path := filepath.Join(data, "wiki.db")
			foreign, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := foreign.Exec(fmt.Sprintf(`CREATE TABLE foreign_records (value TEXT); INSERT INTO foreign_records VALUES ('keep me'); PRAGMA application_id=%d; PRAGMA user_version=17;`, marker)); err != nil {
				t.Fatal(err)
			}
			if err := foreign.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, 0640); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if s, err := lexicon.Open(data, docs); err == nil {
				if err := s.Close(); err != nil {
					t.Error(err)
				}
				t.Error("accepted unrelated SQLite database")
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Errorf("unrelated database bytes changed: %v", err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0640 {
				t.Errorf("unrelated database permissions changed: %v", info.Mode().Perm())
			}
			foreign, err = sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			defer foreign.Close()
			rows, err := foreign.Query(`SELECT name FROM sqlite_schema WHERE type='table' ORDER BY name`)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for rows.Next() {
				var name string
				if err := rows.Scan(&name); err != nil {
					t.Fatal(err)
				}
				names = append(names, name)
			}
			if err := errors.Join(rows.Err(), rows.Close()); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(names, []string{"foreign_records"}) {
				t.Errorf("unrelated database tables changed: %v", names)
			}
		})
	}
}

func TestDatabaseOwnershipMarkerAndReopen(t *testing.T) {
	for _, zeroByte := range []bool{false, true} {
		t.Run(fmt.Sprintf("zero_byte_%t", zeroByte), func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			docs, data := filepath.Join(root, "documents"), filepath.Join(root, "data")
			write(t, docs, "page.md", "human document")
			if zeroByte {
				write(t, data, "wiki.db", "")
			}
			s := open(t, data, docs)
			term, err := s.Save(ctx, lexicon.Term{Text: "page", Mode: "auto", Enabled: true})
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(data, "wiki.db")
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			var id, version int
			if err := db.QueryRow(`PRAGMA application_id`).Scan(&id); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			if id != 0x4c58434e || version != 1 {
				t.Fatalf("application_id=%#x user_version=%d", id, version)
			}
			s = open(t, data, docs)
			got, err := s.Get(ctx, term.ID)
			if err != nil || !reflect.DeepEqual(got, term) {
				t.Fatalf("owned reopen=%+v err=%v", got, err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			db, err = sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`PRAGMA user_version=2`); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, 0640); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if s, err := lexicon.Open(data, docs); err == nil {
				s.Close()
				t.Fatal("accepted unsupported schema version")
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("unsupported schema mutated: %v", err)
			}
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0640 {
				t.Fatalf("unsupported schema permissions changed: %v %v", info, err)
			}
		})
	}
}

func TestEverySQLiteConnectionStartsWithRequiredPragmas(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "documents"), filepath.Join(root, "data")
	write(t, docs, "page.md", "human document")
	path := filepath.Join(data, "wiki.db")
	var connections atomic.Int32
	sqlite.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, dsn string) error {
		u, err := url.Parse(dsn)
		if err != nil {
			return err
		}
		if u.Path != path {
			return nil
		}
		for _, check := range []struct {
			name string
			want int64
		}{{"foreign_keys", 1}, {"busy_timeout", 5000}} {
			rows, err := conn.QueryContext(ctx, "PRAGMA "+check.name, nil)
			if err != nil {
				return err
			}
			values := make([]driver.Value, 1)
			err = rows.Next(values)
			if err := errors.Join(err, rows.Close()); err != nil {
				return err
			}
			if values[0] != check.want {
				return fmt.Errorf("new SQLite connection %s=%v, want %d", check.name, values[0], check.want)
			}
		}
		connections.Add(1)
		return nil
	})
	for i := 0; i < 2; i++ {
		s := open(t, data, docs)
		if _, err := s.Save(ctx, lexicon.Term{Text: fmt.Sprintf("term%d", i), Mode: "auto", Enabled: true}); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if got := connections.Load(); got < 2 {
		t.Fatalf("observed %d configured connections, want at least two across reopen", got)
	}
}
