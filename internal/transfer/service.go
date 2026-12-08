package transfer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"go_recoll_webui/internal/draftnote"
	_ "modernc.org/sqlite"
)

var (
	ErrInvalid     = errors.New("invalid transfer")
	ErrConflict    = errors.New("transfer conflict")
	ErrUnavailable = errors.New("transfer unavailable")
)

type Backend interface {
	Source(context.Context) (string, error)
	Edit(context.Context, string) (draftnote.EditState, error)
	Check(context.Context, string, string) (draftnote.EditState, error)
	Create(context.Context, draftnote.CreateRequest) (draftnote.EditState, error)
	Delete(context.Context, draftnote.DeleteRequest) error
}

type Config struct {
	DataDir, DocumentsDir, ConfDir string
	Backend                        Backend
	Refresh                        func(context.Context) error
	Index                          func(context.Context, string) error
	Erase                          func(context.Context, string) error
}

type Request struct {
	Kind            string `json:"kind"`
	ID              string `json:"id"`
	Path            string `json:"path"`
	Overwrite       bool   `json:"overwrite"`
	DeleteDraftnote bool   `json:"delete_draftnote"`
}

type Options struct {
	Path        string   `json:"path"`
	Title       string   `json:"title"`
	Directories []string `json:"directories"`
}

type Preview struct {
	OperationID string   `json:"operation_id"`
	Kind        string   `json:"kind"`
	ID          string   `json:"id"`
	Path        string   `json:"path"`
	Title       string   `json:"title"`
	Exists      bool     `json:"exists"`
	CanExecute  bool     `json:"can_execute"`
	Warnings    []string `json:"warnings"`
}

type Result struct {
	OperationID string `json:"operation_id"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	Path        string `json:"path"`
	NoteID      string `json:"note_id"`
	NoteDeleted bool   `json:"note_deleted"`
	Message     string `json:"message"`
}

type Service struct {
	mu     sync.Mutex
	config Config
	root   *os.Root
	db     *sql.DB
	lock   *os.File
	closed bool
}

func Open(c Config) (*Service, error) {
	if c.DataDir == "" || c.DocumentsDir == "" {
		return nil, fmt.Errorf("%w: data and documents directories are required", ErrInvalid)
	}
	root, err := os.OpenRoot(c.DocumentsDir)
	if err != nil {
		return nil, fmt.Errorf("%w: documents: %v", ErrInvalid, err)
	}
	if err = os.MkdirAll(c.DataDir, 0700); err != nil {
		root.Close()
		return nil, fmt.Errorf("%w: data directory: %v", ErrUnavailable, err)
	}
	name := filepath.Join(c.DataDir, "transfers.db")
	f, err := os.OpenFile(name, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		root.Close()
		return nil, fmt.Errorf("%w: journal: %v", ErrUnavailable, err)
	}
	if err = f.Chmod(0600); err != nil {
		f.Close()
		root.Close()
		return nil, err
	}
	if err = f.Close(); err != nil {
		root.Close()
		return nil, err
	}
	db, err := sql.Open("sqlite", name)
	if err != nil {
		root.Close()
		return nil, err
	}
	db.SetMaxOpenConns(1)
	var marker int
	err = db.QueryRow("PRAGMA application_id").Scan(&marker)
	if err == nil && marker != 0 && marker != 0x54524652 {
		err = fmt.Errorf("%w: journal application marker mismatch", ErrInvalid)
	}
	if err == nil && marker == 0 {
		var count int
		err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name NOT LIKE 'sqlite_%'").Scan(&count)
		if err == nil && count != 0 {
			err = fmt.Errorf("%w: journal is not a transfer database", ErrInvalid)
		}
	}
	if err == nil {
		_, err = db.Exec(`PRAGMA application_id = 1414678098; PRAGMA synchronous = FULL; PRAGMA busy_timeout = 5000;
		CREATE TABLE IF NOT EXISTS operations (id TEXT PRIMARY KEY, metadata TEXT NOT NULL, stage TEXT NOT NULL);`)
	}
	if err != nil {
		db.Close()
		root.Close()
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(c.DataDir, "transfers.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		db.Close()
		root.Close()
		return nil, err
	}
	return &Service{config: c, root: root, db: db, lock: lock}, nil
}

func (s *Service) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return errors.Join(s.db.Close(), s.root.Close(), s.lock.Close())
}
