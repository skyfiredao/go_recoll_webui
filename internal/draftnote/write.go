package draftnote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var ErrConflict = errors.New("Draftnote edit conflict")
var ErrInvalid = errors.New("invalid Draftnote edit")
var ErrReadOnly = errors.New("Draftnote note is read-only")

type EditState struct {
	Note Note   `json:"note"`
	Base string `json:"base"`
}

type EditRequest struct {
	ID       string
	Base     string
	Body     string
	Tags     []string
	TagsOnly bool
}

type ConflictError struct {
	Remote EditState `json:"remote"`
}

func (e *ConflictError) Error() string { return ErrConflict.Error() }
func (e *ConflictError) Unwrap() error { return ErrConflict }

func (m *Manager) source() string {
	digest := sha256.Sum256([]byte(m.config.RepoURL + "\x00" + m.config.Branch))
	return hex.EncodeToString(digest[:])
}

func (m *Manager) editState(ctx context.Context, id, commit string) (EditState, string, error) {
	if !safeID.MatchString(id) || len(id) > 128 {
		return EditState{}, "", ErrInvalid
	}
	if commit == "" {
		return EditState{}, "", ErrReadOnly
	}
	path := "notes/" + id + ".json"
	out, err := m.git(ctx, nil, "ls-tree", "-z", commit, "--", path)
	if err != nil {
		return EditState{}, "", err
	}
	meta, name, ok := strings.Cut(strings.TrimSuffix(string(out), "\x00"), "\t")
	parts := strings.Fields(meta)
	if !ok || name != path || len(parts) != 3 || (parts[0] != "100644" && parts[0] != "100755") || parts[1] != "blob" || !safeSHA.MatchString(parts[2]) {
		return EditState{}, "", ErrReadOnly
	}
	data, err := m.git(ctx, nil, "cat-file", "blob", parts[2])
	if err != nil {
		return EditState{}, "", err
	}
	n, err := Decode(data, m.config.PIN)
	if n.ID != id {
		n.ID, n.Body, n.Error = id, "", "note ID does not match filename"
	}
	n.Blob, n.Source = parts[2], m.source()
	state := EditState{Note: n, Base: "v1:" + n.Source + ":" + id + ":" + n.Blob}
	if err != nil || n.Error != "" {
		return state, parts[0], fmt.Errorf("%w: note cannot be decoded", ErrReadOnly)
	}
	if n.Trashed {
		return state, parts[0], ErrReadOnly
	}
	return state, parts[0], nil
}

func (m *Manager) Edit(ctx context.Context, id string) (EditState, error) {
	ctx, unlock, err := m.lock(ctx)
	if err != nil {
		return EditState{}, err
	}
	defer unlock()
	state, _, err := m.editState(ctx, id, m.commit)
	return state, err
}

func validateEdit(req EditRequest) error {
	if !safeID.MatchString(req.ID) || len(req.ID) > 128 || len(req.Body) > MaxBodyBytes || !utf8.ValidString(req.Body) || len(req.Base) > 512 || len(req.Tags) > 128 {
		return ErrInvalid
	}
	base := strings.Split(req.Base, ":")
	if len(base) != 4 || base[0] != "v1" || len(base[1]) != 64 || !safeSHA.MatchString(base[1]) || base[2] != req.ID || !safeSHA.MatchString(base[3]) {
		return ErrInvalid
	}
	total := 0
	for _, tag := range req.Tags {
		total += len(tag)
		if tag == "" || len(tag) > 256 || !utf8.ValidString(tag) || strings.IndexFunc(tag, unicode.IsControl) >= 0 {
			return ErrInvalid
		}
	}
	if total > 16<<10 {
		return ErrInvalid
	}
	return nil
}

func firstLineTitle(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.TrimFunc(line, appWhitespace) == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			line = strings.TrimLeft(line, "#")
			line = strings.TrimLeftFunc(line, appWhitespace)
		}
		return strings.TrimFunc(line, appWhitespace)
	}
	return ""
}

func appWhitespace(r rune) bool {
	return r == '\uFEFF' || r == '\t' || r == '\v' || r == '\f' || r == ' ' || r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029' || unicode.Is(unicode.Zs, r)
}

func (m *Manager) writeCredentials() ([]string, func(), error) {
	dir, err := os.MkdirTemp(filepath.Join(m.dataDir, "draftnote"), "askpass-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	helper := filepath.Join(dir, "askpass")
	script := "#!/bin/sh\ncase \"$1\" in\n*Username*) printf '%s\\n' \"$DRAFTNOTE_USERNAME\" ;;\n*) printf '%s\\n' \"$DRAFTNOTE_TOKEN\" ;;\nesac\n"
	if err := os.WriteFile(helper, []byte(script), 0700); err != nil {
		cleanup()
		return nil, nil, err
	}
	user := m.config.Username
	if user == "" {
		user = "git"
	}
	return []string{"GIT_ASKPASS=" + helper, "DRAFTNOTE_USERNAME=" + user, "DRAFTNOTE_TOKEN=" + m.config.Token}, cleanup, nil
}

func (m *Manager) fetchWrite(ctx context.Context, env []string) (string, error) {
	if _, err := m.git(ctx, env, "fetch", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head", "--", m.config.RepoURL, "+refs/heads/"+m.config.Branch+":refs/draftnote/fetched"); err != nil {
		return "", err
	}
	out, err := m.git(ctx, nil, "rev-parse", "--verify", "refs/draftnote/fetched^{commit}")
	if err != nil {
		return "", err
	}
	head := strings.TrimSpace(string(out))
	if !safeSHA.MatchString(head) {
		return "", errors.New("invalid fetched commit")
	}
	return head, nil
}

func (m *Manager) gitInput(ctx context.Context, env []string, data []byte, args ...string) ([]byte, error) {
	return m.commandInput(ctx, m.dataDir, env, bytes.NewReader(data), append([]string{"--git-dir=" + m.repo()}, args...)...)
}

func (m *Manager) commitEdit(ctx context.Context, parent, mode, id string, wire []byte) (string, error) {
	blob := ""
	if mode != "" {
		out, err := m.gitInput(ctx, nil, wire, "hash-object", "-w", "--stdin")
		if err != nil {
			return "", err
		}
		blob = strings.TrimSpace(string(out))
		if !safeSHA.MatchString(blob) {
			return "", errors.New("invalid note object")
		}
	}
	dir, err := os.MkdirTemp(filepath.Join(m.dataDir, "draftnote"), "write-index-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}
	if _, err := m.git(ctx, env, "read-tree", parent); err != nil {
		return "", err
	}
	if mode == "" {
		entry := "0 " + strings.Repeat("0", 40) + "\tnotes/" + id + ".json\x00"
		if _, err := m.gitInput(ctx, env, []byte(entry), "update-index", "-z", "--index-info"); err != nil {
			return "", err
		}
	} else if _, err := m.git(ctx, env, "update-index", "--add", "--cacheinfo", mode, blob, "notes/"+id+".json"); err != nil {
		return "", err
	}
	out, err := m.git(ctx, env, "write-tree")
	if err != nil {
		return "", err
	}
	tree := strings.TrimSpace(string(out))
	if !safeSHA.MatchString(tree) {
		return "", errors.New("invalid note tree")
	}
	env = []string{"GIT_AUTHOR_NAME=Draftnote Web", "GIT_AUTHOR_EMAIL=draftnote-web@localhost", "GIT_COMMITTER_NAME=Draftnote Web", "GIT_COMMITTER_EMAIL=draftnote-web@localhost"}
	out, err = m.gitInput(ctx, env, []byte("Update Draftnote "+id+"\n"), "commit-tree", tree, "-p", parent)
	if err != nil {
		return "", err
	}
	commit := strings.TrimSpace(string(out))
	if !safeSHA.MatchString(commit) {
		return "", errors.New("invalid note commit")
	}
	return commit, nil
}

func (m *Manager) Update(ctx context.Context, req EditRequest) (EditState, error) {
	if err := validateEdit(req); err != nil {
		return EditState{}, err
	}
	ctx, unlock, err := m.lock(ctx)
	if err != nil {
		return EditState{}, err
	}
	defer unlock()
	if strings.Split(req.Base, ":")[1] != m.source() {
		remote, _, remoteErr := m.editState(ctx, req.ID, m.commit)
		if ctx.Err() != nil {
			return EditState{}, ctx.Err()
		}
		if remoteErr != nil && !errors.Is(remoteErr, ErrReadOnly) {
			return EditState{}, remoteErr
		}
		return EditState{}, &ConflictError{Remote: remote}
	}
	if m.config.RepoURL == "" || m.commit == "" {
		return EditState{}, ErrReadOnly
	}
	env, cleanup, err := m.writeCredentials()
	if err != nil {
		return EditState{}, err
	}
	defer cleanup()
	head, err := m.fetchWrite(ctx, env)
	if err != nil {
		return EditState{}, err
	}
	for attempt := 0; attempt < 3; attempt++ {
		remote, mode, err := m.editState(ctx, req.ID, head)
		if remote.Base != "" && req.Base != remote.Base {
			return EditState{}, &ConflictError{Remote: remote}
		}
		if err != nil {
			return EditState{}, err
		}
		n := remote.Note
		n.Tags = append([]string{}, req.Tags...)
		n.Updated = time.Now().UTC().Format(time.RFC3339Nano)
		var wire []byte
		if req.TagsOnly {
			patch := make(map[string]any, len(n.raw))
			for key, value := range n.raw {
				patch[key] = value
			}
			patch["tags"], patch["updated"] = n.Tags, n.Updated
			var encoded bytes.Buffer
			encoder := json.NewEncoder(&encoded)
			encoder.SetEscapeHTML(false)
			err = encoder.Encode(patch)
			wire = encoded.Bytes()
		} else {
			n.Body, n.Title = normalizeBody(req.Body), firstLineTitle(req.Body)
			wire, err = Encode(n, m.config.PIN)
		}
		if err != nil {
			return EditState{}, fmt.Errorf("%w: cannot encode note", ErrInvalid)
		}
		commit, err := m.commitEdit(ctx, head, mode, req.ID, wire)
		if err != nil {
			return EditState{}, err
		}
		_, pushErr := m.git(ctx, env, "push", "--porcelain", "--", m.config.RepoURL, commit+":refs/heads/"+m.config.Branch)
		if pushErr != nil {
			latest, fetchErr := m.fetchWrite(ctx, env)
			if fetchErr != nil || latest == head {
				return EditState{}, pushErr
			}
			current, _, readErr := m.editState(ctx, req.ID, latest)
			if current.Base != "" && current.Base != req.Base {
				return EditState{}, &ConflictError{Remote: current}
			}
			if readErr != nil {
				return EditState{}, readErr
			}
			if attempt == 2 {
				return EditState{}, errors.New("remote branch kept changing; retry the save")
			}
			head = latest
			continue
		}
		state, _, err := m.editState(ctx, req.ID, commit)
		if err != nil {
			return EditState{}, err
		}
		ids, err := m.ids(ctx, commit)
		if err != nil {
			return EditState{}, err
		}
		if _, err := m.git(ctx, nil, "update-ref", "refs/draftnote/snapshot", commit); err != nil {
			return EditState{}, err
		}
		m.commit, m.count, m.status, m.lastError = commit, len(ids), "ready", ""
		return state, nil
	}
	return EditState{}, errors.New("remote branch kept changing; retry the save")
}
