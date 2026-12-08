// go_recoll_webui - a web UI for searching Markdown/HTML wikis via Recoll.
// Copyright (C) 2026 go_recoll_webui contributors.
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version. See the LICENSE file for details.

// Package joplin reads notes directly from a Joplin SQLite database, so the
// wiki can be served straight from a Joplin export/backup database without
// first exporting Markdown or HTML files.
//
// The schema used here (the notes/resources/note_resources tables and their
// columns) is taken from recoll's own Joplin indexer, src/filters/rcljoplin.py,
// which is the authoritative reference for how recoll reads a Joplin database.
package joplin

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver (no CGO)
)

// Note is one Joplin note.
type Note struct {
	ID          string // 32-hex Joplin note id
	Title       string
	Body        string // Markdown source
	ParentID    string // notebook (folder) id
	Author      string
	UpdatedTime int64 // ms since epoch (Joplin stores milliseconds)
	CreatedTime int64 // ms since epoch
}

// UpdatedUnix returns the note update time in unix seconds.
func (n Note) UpdatedUnix() int64 { return n.UpdatedTime / 1000 }

// CreatedUnix returns the note creation time in unix seconds.
func (n Note) CreatedUnix() int64 { return n.CreatedTime / 1000 }

// Folder is a Joplin notebook.
type Folder struct {
	ID       string
	Title    string
	ParentID string // parent notebook id ("" for top level)
}

// DB is a read-only handle to a Joplin SQLite database. After Open, all fields
// except the underlying *sql.DB are immutable, and *sql.DB is itself safe for
// concurrent use, so DB needs no additional locking.
type DB struct {
	db *sql.DB

	hasCreated bool // notes.created_time column present
	hasAuthor  bool // notes.author column present
}

// Open opens the Joplin database at path read-only. The caller must Close it.
//
// The database is opened via a "file:" URI with mode=ro&immutable=1 so the
// server can never write to the user's Joplin data (this is verified: writes
// return "attempt to write a readonly database"). The SQLite URI parser in the
// driver does not reliably handle '?' or '#' in the path, and read-only mode is
// only available through the URI form, so a path containing those characters is
// rejected with a clear error rather than silently opening the wrong file.
func Open(path string) (*DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if strings.ContainsAny(abs, "?#") {
		return nil, fmt.Errorf("joplin db path contains '?' or '#', which the SQLite "+
			"read-only URI opener cannot handle; please move the database to a path "+
			"without those characters: %q", abs)
	}
	// '%' must be escaped so it is not treated as a percent-escape introducer.
	uriPath := strings.ReplaceAll(abs, "%", "%25")
	dsn := "file:" + uriPath + "?mode=ro&immutable=1"
	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := sqldb.Ping(); err != nil {
		sqldb.Close()
		return nil, fmt.Errorf("open joplin db: %w", err)
	}
	d := &DB{db: sqldb}
	if err := d.detectColumns(); err != nil {
		sqldb.Close()
		return nil, err
	}
	return d, nil
}

// Close releases the database handle.
func (d *DB) Close() error { return d.db.Close() }

// detectColumns inspects the notes table for optional columns so queries work
// across Joplin schema versions.
func (d *DB) detectColumns() error {
	rows, err := d.db.Query(`PRAGMA table_info(notes)`)
	if err != nil {
		return fmt.Errorf("inspect notes table: %w", err)
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var (
			cid       int
			name      string
			ctype     string
			notnull   int
			dfltValue sql.NullString
			pk        int
		)
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk); err != nil {
			return err
		}
		found[name] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !found["id"] || !found["title"] || !found["body"] {
		return fmt.Errorf("not a Joplin database: notes table missing id/title/body")
	}
	d.hasCreated = found["created_time"]
	d.hasAuthor = found["author"]
	return nil
}

// noteColumns returns the SELECT column list adapted to the detected schema.
func (d *DB) noteColumns() (cols []string, scanCreated, scanAuthor bool) {
	cols = []string{"id", "title", "body", "parent_id", "updated_time"}
	if d.hasCreated {
		cols = append(cols, "created_time")
		scanCreated = true
	}
	if d.hasAuthor {
		cols = append(cols, "author")
		scanAuthor = true
	}
	return
}

// scanNote scans a row using the column layout from noteColumns.
func scanNote(rows *sql.Rows, scanCreated, scanAuthor bool) (Note, error) {
	var n Note
	dest := []any{&n.ID, &n.Title, &n.Body, &n.ParentID, &n.UpdatedTime}
	var created sql.NullInt64
	var author sql.NullString
	if scanCreated {
		dest = append(dest, &created)
	}
	if scanAuthor {
		dest = append(dest, &author)
	}
	if err := rows.Scan(dest...); err != nil {
		return Note{}, err
	}
	if created.Valid {
		n.CreatedTime = created.Int64
	}
	if author.Valid {
		n.Author = author.String
	}
	return n, nil
}

// Notes returns every row of the Joplin `notes` table (regular notes and
// to-dos alike; in Joplin both live in this table and both carry a Markdown
// body worth serving). Results are sorted by title for stable output.
func (d *DB) Notes() ([]Note, error) {
	cols, sc, sa := d.noteColumns()
	q := "SELECT " + strings.Join(cols, ",") + " FROM notes"
	rows, err := d.db.Query(q)
	if err != nil {
		return nil, fmt.Errorf("query notes: %w", err)
	}
	defer rows.Close()
	var out []Note
	for rows.Next() {
		n, err := scanNote(rows, sc, sa)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out, nil
}

// NoteMeta is a note without its (potentially large) body, for building trees
// and listings without loading every note's full text.
type NoteMeta struct {
	ID       string
	Title    string
	ParentID string
}

// NotesMeta returns id/title/parent_id for every note, sorted by title. This is
// far cheaper than Notes() for the sidebar tree and notebook listings, which do
// not need note bodies.
func (d *DB) NotesMeta() ([]NoteMeta, error) {
	rows, err := d.db.Query(`SELECT id, title, parent_id FROM notes`)
	if err != nil {
		return nil, fmt.Errorf("query notes meta: %w", err)
	}
	defer rows.Close()
	var out []NoteMeta
	for rows.Next() {
		var m NoteMeta
		var parent sql.NullString
		if err := rows.Scan(&m.ID, &m.Title, &parent); err != nil {
			return nil, err
		}
		if parent.Valid {
			m.ParentID = parent.String
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out, nil
}

// Note returns a single note by id, or sql.ErrNoRows if absent.
func (d *DB) Note(id string) (Note, error) {
	cols, sc, sa := d.noteColumns()
	q := "SELECT " + strings.Join(cols, ",") + " FROM notes WHERE id = ? LIMIT 1"
	rows, err := d.db.Query(q, id)
	if err != nil {
		return Note{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return Note{}, err
		}
		return Note{}, sql.ErrNoRows
	}
	return scanNote(rows, sc, sa)
}

// Folders returns all notebooks (folders table). A genuinely absent folders
// table yields (nil, nil); any other query error (locked/corrupt db, I/O) is
// returned so real failures are not silently hidden as "no notebooks".
func (d *DB) Folders() ([]Folder, error) {
	rows, err := d.db.Query(`SELECT id, title, parent_id FROM folders`)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return nil, nil
		}
		return nil, fmt.Errorf("query folders: %w", err)
	}
	defer rows.Close()
	var out []Folder
	for rows.Next() {
		var f Folder
		var parent sql.NullString
		if err := rows.Scan(&f.ID, &f.Title, &parent); err != nil {
			return nil, err
		}
		if parent.Valid {
			f.ParentID = parent.String
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out, nil
}

// FolderPath returns the notebook path for a note (root -> ... -> notebook),
// using the folders table. Returns nil if folders are unavailable.
func (d *DB) FolderPath(folders []Folder, parentID string) []Folder {
	byID := make(map[string]Folder, len(folders))
	for _, f := range folders {
		byID[f.ID] = f
	}
	var path []Folder
	seen := map[string]bool{}
	for parentID != "" && !seen[parentID] {
		seen[parentID] = true
		f, ok := byID[parentID]
		if !ok {
			break
		}
		path = append([]Folder{f}, path...)
		parentID = f.ParentID
	}
	return path
}

// MaxUpdated returns the newest updated_time across all notes (ms), useful as a
// cheap change signal for cache invalidation. Returns 0 if there are no notes.
func (d *DB) MaxUpdated() (int64, error) {
	var v sql.NullInt64
	err := d.db.QueryRow(`SELECT MAX(updated_time) FROM notes`).Scan(&v)
	if err != nil {
		return 0, err
	}
	if v.Valid {
		return v.Int64, nil
	}
	return 0, nil
}

// ModTime converts a Joplin millisecond timestamp to time.Time.
func ModTime(ms int64) time.Time { return time.UnixMilli(ms) }
