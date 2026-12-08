package lexicon

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"golang.org/x/net/html"
	_ "modernc.org/sqlite"
)

type Document struct {
	Path    string
	Title   string
	Present bool
}

type Term struct {
	ID          int64
	Text        string
	Aliases     []string
	Enabled     bool
	Mode        string
	ManualPaths []string
	Targets     []Document
}

type Rule struct {
	ID        int64
	Text      string
	Spellings []string
	Targets   []Document
}

// Snapshot and all its nested slices are read-only to callers.
type Snapshot struct {
	Version uint64
	Rules   []Rule
}

type Stats struct {
	Terms     int
	Enabled   int
	Documents int
	LastScan  time.Time
	ScanError string
}

type Store struct {
	mu        sync.Mutex
	db        *sql.DB
	docsRoot  string
	terms     []Term
	documents []Document
	stats     Stats
	snapshot  atomic.Pointer[Snapshot]
	closed    bool
}

const (
	applicationID = 0x4c58434e
	schemaVersion = 1
)

func Open(dataDir, docsRoot string) (*Store, error) {
	docs, err := canonicalDir(docsRoot, false)
	if err != nil {
		return nil, fmt.Errorf("documents root: %w", err)
	}
	data, err := canonicalDir(dataDir, true)
	if err != nil {
		return nil, fmt.Errorf("data directory: %w", err)
	}
	if within(docs, data) {
		return nil, errors.New("data directory must be outside documents root")
	}
	if err := os.MkdirAll(data, 0700); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(data, "wiki.db")
	fresh := true
	if info, err := os.Lstat(dbPath); err == nil {
		if !info.Mode().IsRegular() {
			return nil, errors.New("database must be a regular, non-symlink file")
		}
		fresh = info.Size() == 0
		if !fresh {
			if err := validateDatabase(dbPath); err != nil {
				return nil, err
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	chmodErr := f.Chmod(0600)
	closeErr := f.Close()
	if err := errors.Join(chmodErr, closeErr); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", databaseDSN(dbPath, false))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, docsRoot: docs}
	if fresh {
		err = initializeDatabase(db)
	}
	if err == nil {
		err = s.Refresh(context.Background())
	}
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return s, nil
}

func validateDatabase(path string) error {
	db, err := sql.Open("sqlite", databaseDSN(path, true))
	if err != nil {
		return err
	}
	var id, version int
	err = db.QueryRow(`PRAGMA application_id`).Scan(&id)
	if err == nil {
		err = db.QueryRow(`PRAGMA user_version`).Scan(&version)
	}
	if err := errors.Join(err, db.Close()); err != nil {
		return fmt.Errorf("inspect existing database: %w", err)
	}
	if id != applicationID || version != schemaVersion {
		return fmt.Errorf("unrecognized lexicon database: application_id=%d user_version=%d", id, version)
	}
	return nil
}

func databaseDSN(path string, readOnly bool) string {
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "busy_timeout(5000)")
	if readOnly {
		q.Set("mode", "ro")
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}
	return u.String()
}

func initializeDatabase(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(fmt.Sprintf(`PRAGMA application_id=%d; PRAGMA user_version=%d;
CREATE TABLE documents (path TEXT PRIMARY KEY, title TEXT NOT NULL, present INTEGER NOT NULL);
CREATE TABLE terms (id INTEGER PRIMARY KEY AUTOINCREMENT, text TEXT NOT NULL, enabled INTEGER NOT NULL, mode TEXT NOT NULL CHECK(mode IN ('auto','manual')));
CREATE TABLE spellings (term_id INTEGER NOT NULL REFERENCES terms(id) ON DELETE CASCADE, position INTEGER NOT NULL, word TEXT NOT NULL, spelling_key TEXT NOT NULL UNIQUE, PRIMARY KEY(term_id,position));
CREATE TABLE manual_bindings (term_id INTEGER NOT NULL REFERENCES terms(id) ON DELETE CASCADE, path TEXT NOT NULL REFERENCES documents(path), position INTEGER NOT NULL, PRIMARY KEY(term_id,path));`, applicationID, schemaVersion))
	if err != nil {
		return err
	}
	return tx.Commit()
}

func canonicalDir(path string, allowMissing bool) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("empty directory")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	for p := abs; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil {
			if allowMissing && errors.Is(err, os.ErrNotExist) {
				continue
			}
			return "", err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("not a non-symlink directory: %s", p)
		}
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil {
			return "", err
		}
		if resolved != p {
			return "", fmt.Errorf("symlink directory: %s", p)
		}
		break
	}
	return abs, nil
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.db.Close()
}

func (s *Store) scan(ctx context.Context) ([]Document, error) {
	if _, err := canonicalDir(s.docsRoot, false); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(s.docsRoot)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	docs := []Document{}
	err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		if path == "." {
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") || strings.HasPrefix(entry.Name(), "_") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 || entry.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".md" && ext != ".markdown" && ext != ".html" && ext != ".htm" {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		f, err := root.Open(path)
		if err != nil {
			return err
		}
		title := strings.TrimSuffix(entry.Name(), filepath.Ext(path))
		if ext == ".html" || ext == ".htm" {
			var node *html.Node
			node, err = html.Parse(f)
			if err == nil {
				if found := htmlTitle(node); found != "" {
					title = found
				}
			}
		}
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
		docs = append(docs, Document{Path: path, Title: title, Present: true})
		return nil
	})
	return docs, err
}

func htmlTitle(n *html.Node) string {
	if n.Type == html.ElementNode && n.Data == "title" {
		var b strings.Builder
		var text func(*html.Node)
		text = func(n *html.Node) {
			if n.Type == html.TextNode {
				b.WriteString(n.Data)
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				text(c)
			}
		}
		text(n)
		return strings.TrimSpace(b.String())
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if title := htmlTitle(c); title != "" {
			return title
		}
	}
	return ""
}

func (s *Store) Refresh(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return sql.ErrConnDone
	}
	docs, err := s.scan(ctx)
	if err == nil {
		err = s.commitScan(ctx, docs)
	}
	if err != nil {
		s.stats.ScanError = err.Error()
		return err
	}
	s.stats.LastScan = time.Now()
	s.stats.ScanError = ""
	return nil
}

func (s *Store) commitScan(ctx context.Context, docs []Document) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE documents SET present=0`); err != nil {
		return err
	}
	for _, d := range docs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO documents(path,title,present) VALUES(?,?,1) ON CONFLICT(path) DO UPDATE SET title=excluded.title,present=1`, d.Path, d.Title); err != nil {
			return err
		}
	}
	state, err := readState(ctx, tx)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.publish(state)
	return nil
}

type state struct {
	terms     []Term
	documents []Document
}

func readState(ctx context.Context, tx *sql.Tx) (state, error) {
	var st state
	rows, err := tx.QueryContext(ctx, `SELECT path,title,present FROM documents ORDER BY path`)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var d Document
		if err := rows.Scan(&d.Path, &d.Title, &d.Present); err != nil {
			rows.Close()
			return st, err
		}
		st.documents = append(st.documents, d)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return st, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT id,text,enabled,mode FROM terms ORDER BY id`)
	if err != nil {
		return st, err
	}
	indices := map[int64]int{}
	for rows.Next() {
		var t Term
		if err := rows.Scan(&t.ID, &t.Text, &t.Enabled, &t.Mode); err != nil {
			rows.Close()
			return st, err
		}
		indices[t.ID] = len(st.terms)
		st.terms = append(st.terms, t)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return st, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT term_id,word FROM spellings WHERE position>0 ORDER BY term_id,position`)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var id int64
		var word string
		if err := rows.Scan(&id, &word); err != nil {
			rows.Close()
			return st, err
		}
		i := indices[id]
		st.terms[i].Aliases = append(st.terms[i].Aliases, word)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return st, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT term_id,path FROM manual_bindings ORDER BY term_id,position`)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var id int64
		var path string
		if err := rows.Scan(&id, &path); err != nil {
			rows.Close()
			return st, err
		}
		i := indices[id]
		st.terms[i].ManualPaths = append(st.terms[i].ManualPaths, path)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return st, err
	}
	byName := map[string][]Document{}
	byPath := map[string]Document{}
	for _, d := range st.documents {
		byPath[d.Path] = d
		if !d.Present {
			continue
		}
		stem := strings.TrimSuffix(filepath.Base(d.Path), filepath.Ext(d.Path))
		names := matchingKeys(d.Title)
		for key := range matchingKeys(stem) {
			names[key] = true
		}
		for name := range names {
			byName[name] = append(byName[name], d)
		}
	}
	for i := range st.terms {
		t := &st.terms[i]
		if t.Mode == "manual" {
			for _, path := range t.ManualPaths {
				t.Targets = append(t.Targets, byPath[path])
			}
		} else {
			seen := map[string]bool{}
			for _, spelling := range append([]string{t.Text}, t.Aliases...) {
				for _, d := range byName[spellingKey(spelling)] {
					if !seen[d.Path] {
						t.Targets = append(t.Targets, d)
						seen[d.Path] = true
					}
				}
			}
			sort.Slice(t.Targets, func(i, j int) bool { return t.Targets[i].Path < t.Targets[j].Path })
		}
	}
	return st, nil
}

func matchingKeys(name string) map[string]bool {
	name = strings.TrimSpace(name)
	keys := map[string]bool{}
	for _, variant := range []string{name, strings.TrimSpace(strings.TrimLeftFunc(name, unicode.IsDigit))} {
		key := spellingKey(variant)
		if key == "" {
			continue
		}
		keys[key] = true
		for offset, character := range key {
			if unicode.IsPunct(character) || unicode.IsSymbol(character) {
				if prefix := strings.TrimSpace(key[:offset]); prefix != "" {
					keys[prefix] = true
				}
			}
		}
	}
	return keys
}

func spellingKey(word string) string {
	return strings.Map(func(r rune) rune {
		min := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			if next < min {
				min = next
			}
		}
		return min
	}, word)
}

func (s *Store) publish(st state) {
	s.terms, s.documents = st.terms, st.documents
	s.stats.Terms, s.stats.Enabled, s.stats.Documents = len(st.terms), 0, 0
	for _, d := range st.documents {
		if d.Present {
			s.stats.Documents++
		}
	}
	version := uint64(1)
	if old := s.snapshot.Load(); old != nil {
		version = old.Version + 1
	}
	snap := &Snapshot{Version: version}
	for _, t := range st.terms {
		if !t.Enabled {
			continue
		}
		s.stats.Enabled++
		rule := Rule{ID: t.ID, Text: t.Text, Spellings: append([]string{t.Text}, t.Aliases...)}
		for _, d := range t.Targets {
			if d.Present {
				rule.Targets = append(rule.Targets, d)
			}
		}
		if len(rule.Targets) > 0 {
			snap.Rules = append(snap.Rules, rule)
		}
	}
	s.snapshot.Store(snap)
}

func (s *Store) Save(ctx context.Context, term Term) (Term, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return Term{}, sql.ErrConnDone
	}
	term.Text = strings.TrimSpace(term.Text)
	if term.Text == "" || term.ID < 0 {
		return Term{}, errors.New("term text and valid ID required")
	}
	if term.Mode != "auto" && term.Mode != "manual" {
		return Term{}, errors.New("mode must be auto or manual")
	}
	spellings := []string{term.Text}
	for _, alias := range term.Aliases {
		alias = strings.TrimSpace(alias)
		if alias == "" {
			return Term{}, errors.New("empty alias")
		}
		spellings = append(spellings, alias)
	}
	retained := map[string]bool{}
	for _, old := range s.terms {
		if old.ID == term.ID {
			if term.Mode == "auto" && term.ManualPaths == nil {
				term.ManualPaths = append([]string(nil), old.ManualPaths...)
			}
			for _, path := range old.ManualPaths {
				retained[path] = true
			}
			break
		}
	}
	present := map[string]bool{}
	for _, d := range s.documents {
		if d.Present {
			present[d.Path] = true
		}
	}
	seenPaths := map[string]bool{}
	for _, path := range term.ManualPaths {
		if seenPaths[path] {
			return Term{}, fmt.Errorf("duplicate manual path: %s", path)
		}
		seenPaths[path] = true
		if !retained[path] && !present[path] {
			return Term{}, fmt.Errorf("manual path is not a present catalog document: %s", path)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Term{}, err
	}
	defer tx.Rollback()
	if term.ID == 0 {
		result, err := tx.ExecContext(ctx, `INSERT INTO terms(text,enabled,mode) VALUES(?,?,?)`, term.Text, term.Enabled, term.Mode)
		if err != nil {
			return Term{}, err
		}
		term.ID, err = result.LastInsertId()
		if err != nil {
			return Term{}, err
		}
	} else {
		result, err := tx.ExecContext(ctx, `UPDATE terms SET text=?,enabled=?,mode=? WHERE id=?`, term.Text, term.Enabled, term.Mode, term.ID)
		if err != nil {
			return Term{}, err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return Term{}, err
		}
		if n == 0 {
			return Term{}, sql.ErrNoRows
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM spellings WHERE term_id=?`, term.ID); err != nil {
			return Term{}, err
		}
	}
	for i, word := range spellings {
		if _, err := tx.ExecContext(ctx, `INSERT INTO spellings(term_id,position,word,spelling_key) VALUES(?,?,?,?)`, term.ID, i, word, spellingKey(word)); err != nil {
			return Term{}, fmt.Errorf("spelling %q already used: %w", word, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM manual_bindings WHERE term_id=?`, term.ID); err != nil {
		return Term{}, err
	}
	for i, path := range term.ManualPaths {
		if _, err := tx.ExecContext(ctx, `INSERT INTO manual_bindings(term_id,path,position) VALUES(?,?,?)`, term.ID, path, i); err != nil {
			return Term{}, err
		}
	}
	st, err := readState(ctx, tx)
	if err != nil {
		return Term{}, err
	}
	if err := tx.Commit(); err != nil {
		return Term{}, err
	}
	s.publish(st)
	for _, t := range st.terms {
		if t.ID == term.ID {
			return cloneTerm(t), nil
		}
	}
	return Term{}, sql.ErrNoRows
}

func (s *Store) Candidates(ctx context.Context, id int64, currentPath string) ([]Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// This read uses only the atomically published matching snapshot.
	snap := s.snapshot.Load()
	docs := []Document{}
	if snap != nil {
		for _, rule := range snap.Rules {
			if rule.ID == id {
				for _, d := range rule.Targets {
					if d.Path != currentPath && d.Present {
						docs = append(docs, d)
					}
				}
				break
			}
		}
	}
	return docs, nil
}

func (s *Store) Delete(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return sql.ErrConnDone
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `DELETE FROM terms WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	st, err := readState(ctx, tx)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.publish(st)
	return nil
}

func cloneTerm(t Term) Term {
	t.Aliases = append([]string(nil), t.Aliases...)
	t.ManualPaths = append([]string(nil), t.ManualPaths...)
	t.Targets = append([]Document(nil), t.Targets...)
	return t
}

func (s *Store) List(ctx context.Context) ([]Term, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.closed {
		return nil, sql.ErrConnDone
	}
	terms := make([]Term, len(s.terms))
	for i, t := range s.terms {
		terms[i] = cloneTerm(t)
	}
	return terms, nil
}

func (s *Store) Get(ctx context.Context, id int64) (Term, error) {
	terms, err := s.List(ctx)
	if err != nil {
		return Term{}, err
	}
	for _, t := range terms {
		if t.ID == id {
			return t, nil
		}
	}
	return Term{}, sql.ErrNoRows
}

func (s *Store) Documents(ctx context.Context, q string) ([]Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.closed {
		return nil, sql.ErrConnDone
	}
	q = strings.ToLower(strings.TrimSpace(q))
	docs := []Document{}
	for _, d := range s.documents {
		if d.Present && (strings.Contains(strings.ToLower(d.Title), q) || strings.Contains(strings.ToLower(d.Path), q)) {
			docs = append(docs, d)
		}
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].Path < docs[j].Path })
	return docs, nil
}

func (s *Store) Snapshot() *Snapshot { return s.snapshot.Load() }

func (s *Store) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stats
}
