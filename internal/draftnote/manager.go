package draftnote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Config struct {
	RepoURL  string `json:"repo_url"`
	Branch   string `json:"branch"`
	Username string `json:"username"`
	Token    string `json:"token"`
	PIN      string `json:"pin"`
}

type Settings struct {
	RepoURL         string `json:"repo_url"`
	Branch          string `json:"branch"`
	Username        string `json:"username"`
	HasToken        bool   `json:"has_token"`
	HasPIN          bool   `json:"has_pin"`
	Status          string `json:"status"`
	Error           string `json:"error"`
	Commit          string `json:"commit"`
	SupportedFormat string `json:"supported_format"`
	NoteCount       int    `json:"note_count"`
}

type Revision struct {
	SHA     string `json:"sha"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

type Comparison struct {
	Before Note   `json:"before"`
	After  Note   `json:"after"`
	Diff   string `json:"diff"`
}

type Manager struct {
	gate      chan struct{}
	dataDir   string
	config    Config
	status    string
	lastError string
	commit    string
	count     int
}

var safeSHA = regexp.MustCompile(`^(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)
var safeBranch = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`)

func validate(c Config) error {
	if c.RepoURL != "" {
		u, err := url.Parse(c.RepoURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(c.RepoURL, "#") || strings.ContainsAny(c.RepoURL, "\x00\r\n\t ") || u.Opaque != "" {
			return errors.New("repository URL must be HTTP(S) without embedded credentials, query, or fragment")
		}
	}
	if !safeBranch.MatchString(c.Branch) || strings.Contains(c.Branch, "..") || strings.Contains(c.Branch, "//") || strings.HasSuffix(c.Branch, "/") || strings.HasSuffix(c.Branch, ".") {
		return errors.New("invalid branch name")
	}
	for _, part := range strings.Split(c.Branch, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return errors.New("invalid branch name")
		}
	}
	if c.PIN != "" && !safePIN.MatchString(c.PIN) {
		return errors.New("PIN must be exactly six ASCII digits or empty")
	}
	return nil
}

func privateDir(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("private directory is not a directory")
	}
	return os.Chmod(path, 0700)
}

func New(dataDir string) (*Manager, error) {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	m := &Manager{gate: make(chan struct{}, 1), dataDir: abs, config: Config{Branch: "draftnote"}, status: "unconfigured"}
	if err := privateDir(filepath.Join(abs, "config")); err != nil {
		return nil, err
	}
	if err := privateDir(filepath.Join(abs, "draftnote")); err != nil {
		return nil, err
	}
	path := filepath.Join(abs, "config", "draftnote.json")
	st, err := os.Lstat(path)
	if err == nil {
		if !st.Mode().IsRegular() {
			return nil, errors.New("Draftnote settings must be a regular file")
		}
		if err := os.Chmod(path, 0600); err != nil {
			return nil, err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if json.Unmarshal(b, &m.config) != nil {
			return nil, errors.New("invalid Draftnote settings JSON")
		}
		if m.config.Branch == "" {
			m.config.Branch = "draftnote"
		}
		if err := validate(m.config); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := m.refresh(ctx); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) lock(ctx context.Context) (context.Context, context.CancelFunc, error) {
	bounded, cancel := context.WithTimeout(ctx, time.Minute)
	select {
	case m.gate <- struct{}{}:
		if err := bounded.Err(); err != nil {
			<-m.gate
			cancel()
			return nil, nil, err
		}
		return bounded, func() { <-m.gate; cancel() }, nil
	case <-bounded.Done():
		cancel()
		return nil, nil, bounded.Err()
	}
}

func (m *Manager) Settings() Settings {
	m.gate <- struct{}{}
	defer func() { <-m.gate }()
	return m.settings()
}

func (m *Manager) settings() Settings {
	return Settings{RepoURL: m.config.RepoURL, Branch: m.config.Branch, Username: m.config.Username, HasToken: m.config.Token != "", HasPIN: m.config.PIN != "", Status: m.status, Error: m.lastError, Commit: m.commit, NoteCount: m.count, SupportedFormat: "plaintext, aes-gcm-siv-v1"}
}

func (m *Manager) Save(c Config, clearToken, clearPIN bool) error {
	ctx, unlock, err := m.lock(context.Background())
	if err != nil {
		return err
	}
	defer unlock()
	if c.Branch == "" {
		c.Branch = "draftnote"
	}
	if clearToken {
		c.Token = ""
	} else if c.Token == "" {
		c.Token = m.config.Token
	}
	if clearPIN {
		c.PIN = ""
	} else if c.PIN == "" {
		c.PIN = m.config.PIN
	}
	if err := validate(c); err != nil {
		return err
	}
	if err := privateDir(filepath.Join(m.dataDir, "config")); err != nil {
		return err
	}
	b, err := json.Marshal(c)
	if err != nil {
		return errors.New("cannot encode Draftnote settings")
	}
	f, err := os.CreateTemp(filepath.Join(m.dataDir, "config"), ".draftnote-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(b); err != nil {
		closeErr := f.Close()
		return errors.Join(err, closeErr)
	}
	if err := f.Sync(); err != nil {
		closeErr := f.Close()
		return errors.Join(err, closeErr)
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), filepath.Join(m.dataDir, "config", "draftnote.json")); err != nil {
		return err
	}
	changed := c.RepoURL != m.config.RepoURL || c.Branch != m.config.Branch
	m.config = c
	if changed {
		return m.refresh(ctx)
	}
	return nil
}

func (m *Manager) repo() string {
	digest := sha256.Sum256([]byte(m.config.RepoURL + "\x00" + m.config.Branch))
	return filepath.Join(m.dataDir, "draftnote", hex.EncodeToString(digest[:])+".git")
}

func (m *Manager) refresh(ctx context.Context) error {
	m.commit, m.count, m.lastError = "", 0, ""
	if m.config.RepoURL == "" {
		m.status = "unconfigured"
		return nil
	}
	m.status = "not_synced"
	if _, err := os.Stat(m.repo()); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	out, err := m.git(ctx, nil, "rev-parse", "--verify", "refs/draftnote/snapshot^{commit}")
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return nil
	}
	commit := strings.TrimSpace(string(out))
	if !safeSHA.MatchString(commit) {
		return errors.New("invalid cached snapshot")
	}
	ids, err := m.ids(ctx, commit)
	if err != nil {
		return err
	}
	m.commit, m.count, m.status = commit, len(ids), "ready"
	return nil
}

func (m *Manager) command(ctx context.Context, dir string, extraEnv []string, args ...string) ([]byte, error) {
	return m.commandInput(ctx, dir, extraEnv, nil, args...)
}

func (m *Manager) commandInput(ctx context.Context, dir string, extraEnv []string, input io.Reader, args ...string) ([]byte, error) {
	options := []string{"-c", "credential.helper=", "-c", "core.hooksPath=/dev/null", "-c", "protocol.allow=never", "-c", "protocol.http.allow=always", "-c", "protocol.https.allow=always", "-c", "protocol.file.allow=never", "-c", "protocol.ext.allow=never", "-c", "http.followRedirects=false", "-c", "fetch.recurseSubmodules=false", "-c", "gc.auto=0"}
	cmd := exec.CommandContext(ctx, "git", append(options, args...)...)
	cmd.Dir = dir
	cmd.Stdin = input
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + m.dataDir, "LANG=C.UTF-8", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=http:https"}, extraEnv...)
	cmd.WaitDelay = time.Second
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var exit *exec.ExitError
		if len(args) > 0 && args[0] == "diff" && errors.As(err, &exit) && exit.ExitCode() == 1 {
			return stdout.Bytes(), nil
		}
		return stdout.Bytes(), errors.New("Git operation failed (check repository, branch, credentials, or connectivity)")
	}
	return stdout.Bytes(), nil
}

func (m *Manager) git(ctx context.Context, env []string, args ...string) ([]byte, error) {
	return m.command(ctx, m.dataDir, env, append([]string{"--git-dir=" + m.repo()}, args...)...)
}

func (m *Manager) Sync(ctx context.Context) (err error) {
	ctx, unlock, err := m.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	defer func() {
		if err != nil {
			m.status = "error"
			m.lastError = err.Error()
		}
	}()
	if m.config.RepoURL == "" {
		return errors.New("no Draftnote repository configured")
	}
	if _, statErr := os.Stat(m.repo()); errors.Is(statErr, os.ErrNotExist) {
		if _, err = m.command(ctx, m.dataDir, nil, "init", "--bare", "--template=", m.repo()); err != nil {
			return err
		}
	} else if statErr != nil {
		return statErr
	}
	askDir, err := os.MkdirTemp(filepath.Join(m.dataDir, "draftnote"), "askpass-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(askDir)
	helper := filepath.Join(askDir, "askpass")
	script := "#!/bin/sh\ncase \"$1\" in\n*Username*) printf '%s\\n' \"$DRAFTNOTE_USERNAME\" ;;\n*) printf '%s\\n' \"$DRAFTNOTE_TOKEN\" ;;\nesac\n"
	if err = os.WriteFile(helper, []byte(script), 0700); err != nil {
		return err
	}
	user := m.config.Username
	if user == "" {
		user = "git"
	}
	env := []string{"GIT_ASKPASS=" + helper, "DRAFTNOTE_USERNAME=" + user, "DRAFTNOTE_TOKEN=" + m.config.Token}
	if _, err = m.git(ctx, env, "fetch", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head", "--", m.config.RepoURL, "+refs/heads/"+m.config.Branch+":refs/draftnote/fetched"); err != nil {
		return err
	}
	out, err := m.git(ctx, nil, "rev-parse", "--verify", "refs/draftnote/fetched^{commit}")
	if err != nil {
		return err
	}
	commit := strings.TrimSpace(string(out))
	if !safeSHA.MatchString(commit) {
		return errors.New("invalid fetched commit")
	}
	ids, err := m.ids(ctx, commit)
	if err != nil {
		return err
	}
	if _, err = m.git(ctx, nil, "update-ref", "refs/draftnote/snapshot", commit); err != nil {
		return err
	}
	m.commit, m.count, m.status, m.lastError = commit, len(ids), "ready", ""
	return nil
}

func (m *Manager) ids(ctx context.Context, commit string) ([]string, error) {
	out, err := m.git(ctx, nil, "ls-tree", "-r", "-z", "--full-tree", commit, "--", "notes/")
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, entry := range strings.Split(string(out), "\x00") {
		meta, path, ok := strings.Cut(entry, "\t")
		if !ok {
			continue
		}
		if !strings.HasPrefix(meta, "100644 blob ") && !strings.HasPrefix(meta, "100755 blob ") {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(path, "notes/"), ".json")
		if path == "notes/"+id+".json" && safeID.MatchString(id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (m *Manager) resolve(ctx context.Context, revision string) (string, error) {
	if m.commit == "" {
		return "", errors.New("no synced Draftnote snapshot available")
	}
	if revision == "" {
		return m.commit, nil
	}
	if !safeSHA.MatchString(revision) {
		return "", errors.New("revision must be a full commit SHA")
	}
	out, err := m.git(ctx, nil, "rev-parse", "--verify", revision+"^{commit}")
	if err != nil {
		return "", err
	}
	commit := strings.TrimSpace(string(out))
	if !safeSHA.MatchString(commit) {
		return "", errors.New("invalid commit")
	}
	if _, err := m.git(ctx, nil, "merge-base", "--is-ancestor", commit, m.commit); err != nil {
		return "", errors.New("revision is not in the synced branch history")
	}
	return commit, nil
}

func (m *Manager) note(ctx context.Context, id, revision string) (Note, error) {
	if !safeID.MatchString(id) {
		return Note{}, errors.New("invalid note ID")
	}
	commit, err := m.resolve(ctx, revision)
	if err != nil {
		return Note{}, err
	}
	data, err := m.git(ctx, nil, "cat-file", "blob", commit+":notes/"+id+".json")
	if err != nil {
		return Note{}, err
	}
	n, err := Decode(data, m.config.PIN)
	if err == nil {
		out, blobErr := m.git(ctx, nil, "rev-parse", "--verify", commit+":notes/"+id+".json")
		if blobErr != nil {
			return Note{}, blobErr
		}
		blob := strings.TrimSpace(string(out))
		if !safeSHA.MatchString(blob) {
			return Note{}, errors.New("invalid note object")
		}
		n.Blob, n.Source = blob, m.source()
	}
	if n.ID != id {
		n.ID = id
		n.Body = ""
		n.Error = "note ID does not match filename"
		return n, errors.New(n.Error)
	}
	return n, err
}

func (m *Manager) Notes(ctx context.Context) ([]Note, error) {
	ctx, unlock, err := m.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return m.notes(ctx)
}

func (m *Manager) Snapshot(ctx context.Context) (Settings, []Note, error) {
	ctx, unlock, err := m.lock(ctx)
	if err != nil {
		return Settings{}, nil, err
	}
	defer unlock()
	if m.commit == "" {
		return m.settings(), nil, nil
	}
	notes, err := m.notes(ctx)
	return m.settings(), notes, err
}

func (m *Manager) notes(ctx context.Context) ([]Note, error) {
	commit, err := m.resolve(ctx, "")
	if err != nil {
		return nil, err
	}
	ids, err := m.ids(ctx, commit)
	if err != nil {
		return nil, err
	}
	notes := make([]Note, 0, len(ids))
	for _, id := range ids {
		n, err := m.note(ctx, id, commit)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil && n.Error == "" {
			n = Note{ID: id, Error: err.Error()}
		}
		notes = append(notes, n)
	}
	return notes, nil
}

func (m *Manager) Note(ctx context.Context, id, revision string) (Note, error) {
	ctx, unlock, err := m.lock(ctx)
	if err != nil {
		return Note{}, err
	}
	defer unlock()
	return m.note(ctx, id, revision)
}

func (m *Manager) History(ctx context.Context, id string) ([]Revision, error) {
	ctx, unlock, err := m.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if !safeID.MatchString(id) {
		return nil, errors.New("invalid note ID")
	}
	commit, err := m.resolve(ctx, "")
	if err != nil {
		return nil, err
	}
	out, err := m.git(ctx, nil, "log", "-z", "--format=%H%x00%an%x00%aI%x00%s", commit, "--", "notes/"+id+".json")
	if err != nil {
		return nil, err
	}
	parts := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	revisions := []Revision{}
	if len(out) == 0 {
		return revisions, nil
	}
	if len(parts)%4 != 0 {
		return nil, errors.New("invalid Git history output")
	}
	for i := 0; i < len(parts); i += 4 {
		revisions = append(revisions, Revision{SHA: parts[i], Author: parts[i+1], Date: parts[i+2], Subject: parts[i+3]})
	}
	return revisions, nil
}

func (m *Manager) Compare(ctx context.Context, id, from, to string) (Comparison, error) {
	ctx, unlock, err := m.lock(ctx)
	if err != nil {
		return Comparison{}, err
	}
	defer unlock()
	before, err := m.note(ctx, id, from)
	if err != nil {
		return Comparison{}, err
	}
	after, err := m.note(ctx, id, to)
	if err != nil {
		return Comparison{}, err
	}
	result := Comparison{Before: before, After: after}
	if before.Body == after.Body {
		return result, nil
	}
	tmp, err := os.MkdirTemp(filepath.Join(m.dataDir, "draftnote"), "compare-")
	if err != nil {
		return Comparison{}, err
	}
	defer os.RemoveAll(tmp)
	for name, body := range map[string]string{"before": before.Body, "after": after.Body} {
		if err := os.WriteFile(filepath.Join(tmp, name), []byte(body), 0600); err != nil {
			return Comparison{}, err
		}
	}
	out, err := m.command(ctx, tmp, nil, "diff", "--no-index", "--no-ext-diff", "--no-textconv", "--text", "--no-color", "--", "before", "after")
	if err != nil {
		return Comparison{}, err
	}
	result.Diff = string(out)
	return result, nil
}
