package draftnote

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

type CreateRequest struct {
	ID, Source, Created, Title, Body string
	Tags                             []string
}

type DeleteRequest struct {
	ID, Base string
}

func (m *Manager) deleteState(ctx context.Context, head string, req DeleteRequest) (bool, error) {
	exists, err := m.transferEntry(ctx, head, req.ID)
	if err != nil || !exists {
		return !exists, err
	}
	state, _, err := m.editState(ctx, req.ID, head)
	if err != nil && !errors.Is(err, ErrReadOnly) {
		return false, err
	}
	if state.Base != req.Base {
		return false, &ConflictError{Remote: state}
	}
	return false, err
}

func (m *Manager) Delete(ctx context.Context, req DeleteRequest) error {
	if err := validateEdit(EditRequest{ID: req.ID, Base: req.Base}); err != nil {
		return err
	}
	ctx, unlock, err := m.lock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	if strings.Split(req.Base, ":")[1] != m.source() {
		return &ConflictError{}
	}
	head, env, cleanup, err := m.transferHead(ctx)
	if err != nil {
		return err
	}
	defer cleanup()
	for attempt := 0; attempt < 3; attempt++ {
		missing, err := m.deleteState(ctx, head, req)
		if err != nil {
			return err
		}
		if missing {
			return m.publishTransfer(ctx, head)
		}
		commit, err := m.commitEdit(ctx, head, "", req.ID, nil)
		if err != nil {
			return err
		}
		_, pushErr := m.git(ctx, env, "push", "--porcelain", "--", m.config.RepoURL, commit+":refs/heads/"+m.config.Branch)
		latest, err := m.fetchWrite(ctx, env)
		if err != nil {
			return err
		}
		missing, err = m.deleteState(ctx, latest, req)
		if err != nil {
			return err
		}
		if missing {
			return m.publishTransfer(ctx, latest)
		}
		accepted, err := m.transferAccepted(ctx, commit, latest)
		if err != nil {
			return err
		}
		if pushErr == nil || accepted {
			return &ConflictError{}
		}
		if latest == head {
			return pushErr
		}
		head = latest
	}
	return errors.New("remote branch kept changing; retry the delete")
}

func (m *Manager) Check(ctx context.Context, id, base string) (EditState, error) {
	if err := validateEdit(EditRequest{ID: id, Base: base}); err != nil {
		return EditState{}, err
	}
	ctx, unlock, err := m.lock(ctx)
	if err != nil {
		return EditState{}, err
	}
	defer unlock()
	if strings.Split(base, ":")[1] != m.source() {
		return EditState{}, &ConflictError{}
	}
	head, _, cleanup, err := m.transferHead(ctx)
	if err != nil {
		return EditState{}, err
	}
	defer cleanup()
	state, _, err := m.editState(ctx, id, head)
	if err != nil && !errors.Is(err, ErrReadOnly) {
		return EditState{}, err
	}
	if state.Base != base {
		return EditState{}, &ConflictError{Remote: state}
	}
	if err != nil {
		return EditState{}, err
	}
	if err := m.publishTransfer(ctx, head); err != nil {
		return EditState{}, err
	}
	return state, nil
}

func (m *Manager) Source(ctx context.Context) (string, error) {
	_, unlock, err := m.lock(ctx)
	if err != nil {
		return "", err
	}
	defer unlock()
	if m.config.RepoURL == "" {
		return "", ErrReadOnly
	}
	return m.source(), nil
}

func (m *Manager) transferHead(ctx context.Context) (string, []string, func(), error) {
	if m.config.RepoURL == "" {
		return "", nil, nil, ErrReadOnly
	}
	if _, err := os.Stat(m.repo()); errors.Is(err, os.ErrNotExist) {
		if _, err := m.command(ctx, m.dataDir, nil, "init", "--bare", "--template=", m.repo()); err != nil {
			return "", nil, nil, err
		}
	} else if err != nil {
		return "", nil, nil, err
	}
	env, cleanup, err := m.writeCredentials()
	if err != nil {
		return "", nil, nil, err
	}
	head, err := m.fetchWrite(ctx, env)
	if err != nil {
		cleanup()
		return "", nil, nil, err
	}
	return head, env, cleanup, nil
}

func (m *Manager) publishTransfer(ctx context.Context, head string) error {
	ids, err := m.ids(ctx, head)
	if err != nil {
		return err
	}
	if _, err := m.git(ctx, nil, "update-ref", "refs/draftnote/snapshot", head); err != nil {
		return err
	}
	m.commit, m.count, m.status, m.lastError = head, len(ids), "ready", ""
	return nil
}

func (m *Manager) transferEntry(ctx context.Context, head, id string) (bool, error) {
	out, err := m.git(ctx, nil, "ls-tree", "-z", head, "--", "notes/"+id+".json")
	return len(out) != 0, err
}

func (m *Manager) transferAccepted(ctx context.Context, commit, head string) (bool, error) {
	out, err := m.git(ctx, nil, "rev-list", "--count", commit, "--not", head)
	return strings.TrimSpace(string(out)) == "0", err
}

func (m *Manager) createState(ctx context.Context, head, id, blob string) (EditState, bool, error) {
	exists, err := m.transferEntry(ctx, head, id)
	if err != nil || !exists {
		return EditState{}, false, err
	}
	state, _, err := m.editState(ctx, id, head)
	if err != nil && !errors.Is(err, ErrReadOnly) {
		return EditState{}, false, err
	}
	if err != nil || state.Note.Blob != blob {
		return EditState{}, false, &ConflictError{Remote: state}
	}
	return state, true, nil
}

func (m *Manager) Create(ctx context.Context, req CreateRequest) (EditState, error) {
	base := "v1:" + req.Source + ":" + req.ID + ":" + strings.Repeat("0", 40)
	if validateEdit(EditRequest{ID: req.ID, Base: base, Body: req.Body, Tags: req.Tags}) != nil || !utf8.ValidString(req.Title) || len(req.Title) > MaxBodyBytes {
		return EditState{}, ErrInvalid
	}
	if _, err := time.Parse(time.RFC3339Nano, req.Created); err != nil {
		return EditState{}, ErrInvalid
	}
	ctx, unlock, err := m.lock(ctx)
	if err != nil {
		return EditState{}, err
	}
	defer unlock()
	if req.Source != m.source() {
		return EditState{}, &ConflictError{}
	}
	head, env, cleanup, err := m.transferHead(ctx)
	if err != nil {
		return EditState{}, err
	}
	defer cleanup()
	n := Note{ID: req.ID, Title: req.Title, Body: req.Body, Tags: append([]string{}, req.Tags...), Created: req.Created, Updated: req.Created, raw: map[string]json.RawMessage{"filetype": json.RawMessage(`"markdown"`)}}
	wire, err := Encode(n, m.config.PIN)
	if err != nil {
		return EditState{}, ErrInvalid
	}
	out, err := m.gitInput(ctx, nil, wire, "hash-object", "--stdin")
	if err != nil {
		return EditState{}, err
	}
	blob := strings.TrimSpace(string(out))
	if !safeSHA.MatchString(blob) {
		return EditState{}, errors.New("invalid note object")
	}
	for attempt := 0; attempt < 3; attempt++ {
		state, exists, err := m.createState(ctx, head, req.ID, blob)
		if err != nil {
			return EditState{}, err
		}
		if exists {
			if err := m.publishTransfer(ctx, head); err != nil {
				return EditState{}, err
			}
			return state, nil
		}
		commit, err := m.commitEdit(ctx, head, "100644", req.ID, wire)
		if err != nil {
			return EditState{}, err
		}
		_, pushErr := m.git(ctx, env, "push", "--porcelain", "--", m.config.RepoURL, commit+":refs/heads/"+m.config.Branch)
		latest, err := m.fetchWrite(ctx, env)
		if err != nil {
			return EditState{}, err
		}
		state, exists, err = m.createState(ctx, latest, req.ID, blob)
		if err != nil {
			return EditState{}, err
		}
		if exists {
			if err := m.publishTransfer(ctx, latest); err != nil {
				return EditState{}, err
			}
			return state, nil
		}
		accepted, err := m.transferAccepted(ctx, commit, latest)
		if err != nil {
			return EditState{}, err
		}
		if pushErr == nil || accepted {
			return EditState{}, &ConflictError{}
		}
		if latest == head {
			return EditState{}, pushErr
		}
		head = latest
	}
	return EditState{}, errors.New("remote branch kept changing; retry the create")
}
