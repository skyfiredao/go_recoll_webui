// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

package joplin

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// makeDB creates a minimal Joplin-like database mirroring the columns that
// rcljoplin.py reads (id, title, body, parent_id, updated_time, author) plus
// created_time and a folders table.
func makeDB(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "database.sqlite")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stmts := []string{
		`CREATE TABLE folders (id TEXT PRIMARY KEY, title TEXT, parent_id TEXT)`,
		`CREATE TABLE notes (
			id TEXT PRIMARY KEY, title TEXT, body TEXT, parent_id TEXT,
			created_time INTEGER, updated_time INTEGER, author TEXT, type_ INTEGER)`,
		`INSERT INTO folders VALUES ('froot','名家医案','')`,
		`INSERT INTO folders VALUES ('fsub','桂枝类','froot')`,
		`INSERT INTO notes VALUES ('n1','012 大柴胡汤','# 大柴胡汤 正文内容','froot',
			1700000000000, 1788176833000, '胡希恕', 1)`,
		`INSERT INTO notes VALUES ('n2','桂枝汤','桂枝汤主之','fsub',
			1700000001000, 1788176900000, '', 1)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	return path
}

func TestOpenAndNotes(t *testing.T) {
	path := makeDB(t)
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	notes, err := d.Notes()
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 2 {
		t.Fatalf("got %d notes, want 2", len(notes))
	}
	// sorted by title: "012 大柴胡汤" < "桂枝汤"
	if notes[0].Title != "012 大柴胡汤" {
		t.Errorf("notes[0].Title = %q", notes[0].Title)
	}
	n0 := notes[0]
	if n0.Body != "# 大柴胡汤 正文内容" || n0.Author != "胡希恕" || n0.ParentID != "froot" {
		t.Errorf("note fields wrong: %+v", n0)
	}
	if n0.UpdatedUnix() != 1788176833 {
		t.Errorf("UpdatedUnix = %d, want 1788176833", n0.UpdatedUnix())
	}
	if n0.CreatedUnix() != 1700000000 {
		t.Errorf("CreatedUnix = %d, want 1700000000", n0.CreatedUnix())
	}
}

func TestNoteByID(t *testing.T) {
	d, err := Open(makeDB(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	n, err := d.Note("n2")
	if err != nil {
		t.Fatal(err)
	}
	if n.Title != "桂枝汤" || n.Body != "桂枝汤主之" {
		t.Errorf("note n2 wrong: %+v", n)
	}
	if _, err := d.Note("missing"); err != sql.ErrNoRows {
		t.Errorf("missing note err = %v, want ErrNoRows", err)
	}
}

func TestFoldersAndPath(t *testing.T) {
	d, err := Open(makeDB(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	folders, err := d.Folders()
	if err != nil {
		t.Fatal(err)
	}
	if len(folders) != 2 {
		t.Fatalf("got %d folders, want 2", len(folders))
	}
	// note n2 is in fsub, whose path is 名家医案 / 桂枝类
	path := d.FolderPath(folders, "fsub")
	if len(path) != 2 || path[0].Title != "名家医案" || path[1].Title != "桂枝类" {
		t.Errorf("folder path wrong: %+v", path)
	}
}

func TestMaxUpdated(t *testing.T) {
	d, err := Open(makeDB(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	mx, err := d.MaxUpdated()
	if err != nil {
		t.Fatal(err)
	}
	if mx != 1788176900000 {
		t.Errorf("MaxUpdated = %d, want 1788176900000", mx)
	}
}

func TestOpenRejectsNonJoplin(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.sqlite")
	db, _ := sql.Open("sqlite", "file:"+path)
	db.Exec(`CREATE TABLE notes (id TEXT, foo TEXT)`) // missing title/body
	db.Close()
	if _, err := Open(path); err == nil {
		t.Errorf("expected error opening non-Joplin db")
	}
}

func TestOpenReadOnlyEnforced(t *testing.T) {
	d, err := Open(makeDB(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	// The Joplin backup must never be writable through our handle.
	if _, e := d.db.Exec("INSERT INTO notes VALUES('x','x','x','x',0,0,'')"); e == nil {
		t.Error("read-only not enforced: write succeeded")
	}
}

func TestOpenRejectsBreakingPathChars(t *testing.T) {
	// '?' and '#' break the SQLite read-only URI opener; must fail loudly rather
	// than silently open the wrong (or an empty) database.
	dir := t.TempDir()
	for _, name := range []string{"q?x.sqlite", "note#1.sqlite"} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte("x"), 0o644)
		if _, err := Open(p); err == nil {
			t.Errorf("path %q should be rejected", name)
		}
	}
}

func TestNotesMeta(t *testing.T) {
	d, err := Open(makeDB(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	meta, err := d.NotesMeta()
	if err != nil {
		t.Fatal(err)
	}
	if len(meta) != 2 {
		t.Fatalf("got %d meta, want 2", len(meta))
	}
	// sorted by title; carries id/title/parent without body
	if meta[0].Title != "012 大柴胡汤" || meta[0].ParentID != "froot" || meta[0].ID != "n1" {
		t.Errorf("meta[0] = %+v", meta[0])
	}
}
