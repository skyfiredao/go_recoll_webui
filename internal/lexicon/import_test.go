package lexicon_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"

	"go_recoll_webui/internal/lexicon"
)

func TestImportMultilineWordsPreservesExistingTerms(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "documents"), filepath.Join(root, "data")
	write(t, docs, "manual.md", "document")
	s := open(t, data, docs)
	existing, err := s.Save(ctx, lexicon.Term{Text: "桂枝", Aliases: []string{"桂枝方"}, Mode: "manual", ManualPaths: []string{"manual.md"}})
	if err != nil {
		t.Fatal(err)
	}
	text := " 桂枝 \r\n白芍\r\n白芍\n\nK\nK\n　甘草　"
	before := s.Snapshot()
	preview, err := s.PreviewImport(ctx, text)
	if err != nil || len(preview.New) != 3 || len(preview.Skipped) != 3 || len(preview.Invalid) != 0 || len(preview.Conflicts) != 0 {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	if s.Stats().Terms != 1 || s.Snapshot() != before {
		t.Fatal("preview changed the dictionary")
	}
	result, err := s.Import(ctx, text)
	if err != nil || result.Imported != 3 || s.Stats().Terms != 4 {
		t.Fatalf("import=%+v err=%v", result, err)
	}
	got, err := s.Get(ctx, existing.ID)
	if err != nil || !reflect.DeepEqual(got, existing) {
		t.Fatalf("existing term overwritten: %+v %v", got, err)
	}
	terms, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, term := range terms {
		if term.ID != existing.ID && (!term.Enabled || term.Mode != "auto" || len(term.Aliases) != 0 || len(term.ManualPaths) != 0) {
			t.Fatalf("unexpected imported defaults: %+v", term)
		}
	}
	result, err = s.Import(ctx, text)
	if err != nil || result.Imported != 0 || len(result.Skipped) != 6 || s.Stats().Terms != 4 {
		t.Fatalf("repeat=%+v %v", result, err)
	}
}

func TestImportRejectsWholeBatchOnValidationOrDatabaseFailure(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "documents"), filepath.Join(root, "data")
	write(t, docs, "doc.md", "document")
	s := open(t, data, docs)
	if _, err := s.Save(ctx, lexicon.Term{Text: "已有词", Aliases: []string{"已用别名"}, Mode: "auto", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{"新词\n已用别名", "新词\n无效\x00词"} {
		before := s.Snapshot()
		if _, err := s.Import(ctx, input); err == nil {
			t.Fatal("invalid batch accepted")
		}
		if s.Stats().Terms != 1 || s.Snapshot() != before {
			t.Fatal("part of rejected batch was imported")
		}
	}
	db, err := sql.Open("sqlite", filepath.Join(data, "wiki.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TRIGGER reject_batch BEFORE INSERT ON terms WHEN NEW.text='拒绝词' BEGIN SELECT RAISE(ABORT,'fixture failure'); END`); err != nil {
		t.Fatal(err)
	}
	before := s.Snapshot()
	if _, err := s.Import(ctx, "先成功\n拒绝词"); err == nil {
		t.Fatal("database failure ignored")
	}
	if s.Stats().Terms != 1 || s.Snapshot() != before {
		t.Fatal("failed transaction published partial state")
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM terms`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("database contains partial batch: %d %v", count, err)
	}
}

func TestImportRevalidatesAfterPreview(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	docs, data := filepath.Join(root, "documents"), filepath.Join(root, "data")
	write(t, docs, "doc.md", "document")
	s := open(t, data, docs)
	input := "新词\n后来被占用"
	preview, err := s.PreviewImport(ctx, input)
	if err != nil || len(preview.New) != 2 {
		t.Fatal(preview, err)
	}
	if _, err := s.Save(ctx, lexicon.Term{Text: "另一个词", Aliases: []string{"后来被占用"}, Enabled: true, Mode: "auto"}); err != nil {
		t.Fatal(err)
	}
	result, err := s.Import(ctx, input)
	if err == nil || len(result.Conflicts) != 1 || s.Stats().Terms != 1 {
		t.Fatalf("stale preview was committed: %+v %v", result, err)
	}
}
