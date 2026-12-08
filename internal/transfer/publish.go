package transfer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	gmhtml "github.com/yuin/goldmark/v2/renderer/html"
	"go_recoll_webui/internal/draftnote"
)

func noteHash(state draftnote.EditState) string {
	data, err := json.Marshal(state)
	if err != nil {
		return ""
	}
	return digest(data)
}

func publishContent(n draftnote.Note, name string) ([]byte, error) {
	body := n.Body
	if n.Filetype != "" && n.Filetype != "md" && n.Filetype != "markdown" {
		fence := "```"
		for strings.Contains(body, fence) {
			fence += "`"
		}
		language := n.Filetype
		if strings.IndexFunc(language, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '-' }) >= 0 {
			language = ""
		}
		body = fence + language + "\n" + body + "\n" + fence + "\n"
	}
	if strings.EqualFold(path.Ext(name), ".md") {
		return []byte(body), nil
	}
	var out bytes.Buffer
	data := []byte(body)
	p := parser.New(parser.WithExtensions(extension.GFMParser))
	r := gmhtml.New(gmhtml.WithExtensions(extension.GFMHTMLRenderer))
	if err := r.Render(&out, data, p.Parse(data)); err != nil {
		return nil, err
	}
	return []byte("<!doctype html>\n<html><head><meta charset=\"utf-8\"><title>" + html.EscapeString(n.Title) + "</title></head><body><main id=\"rendered-md\">\n" + out.String() + "</main></body></html>\n"), nil
}

func (s *Service) preparePublish(ctx context.Context, r Request) (Preview, error) {
	if r.ID == "" || (strings.ToLower(path.Ext(r.Path)) != ".md" && strings.ToLower(path.Ext(r.Path)) != ".html") {
		return Preview{}, fmt.Errorf("%w: publish requires a note and .md or .html path", ErrInvalid)
	}
	state, err := s.config.Backend.Edit(ctx, r.ID)
	if err != nil {
		return Preview{}, classify(err)
	}
	if state.Base == "" || state.Note.ID != r.ID || state.Note.Trashed || state.Note.Error != "" {
		return Preview{}, fmt.Errorf("%w: note is not editable", ErrInvalid)
	}
	source, err := s.config.Backend.Source(ctx)
	if err != nil {
		return Preview{}, classify(err)
	}
	if source == "" || source != state.Note.Source {
		return Preview{}, fmt.Errorf("%w: note repository changed", ErrConflict)
	}
	data, exists, version, err := s.readVersion(r.Path)
	if err != nil {
		return Preview{}, classify(err)
	}
	output, err := publishContent(state.Note, r.Path)
	if err != nil {
		return Preview{}, classify(err)
	}
	id, err := randomID()
	if err != nil {
		return Preview{}, err
	}
	op := operation{Request: r, Source: source, Base: state.Base, SourceHash: noteHash(state), OutputHash: digest(output), Exists: exists, Title: state.Note.Title, Stage: "prepared"}
	if exists {
		op.DestinationHash = digest(data)
		op.DestinationVersion = version
	}
	if err = s.insert(ctx, id, op); err != nil {
		return Preview{}, classify(err)
	}
	warnings := []string{}
	if exists && !r.Overwrite {
		warnings = append(warnings, "目标文档已存在，请修改路径或勾选覆盖。")
	}
	return Preview{OperationID: id, Kind: r.Kind, ID: r.ID, Path: r.Path, Title: state.Note.Title, Exists: exists, CanExecute: !exists || r.Overwrite, Warnings: warnings}, nil
}

func (s *Service) executePublish(ctx context.Context, id string, op operation, r Result) (Result, error) {
	source, err := s.config.Backend.Source(ctx)
	if err != nil {
		return r, classify(err)
	}
	if source != op.Source {
		return r, fmt.Errorf("%w: Draftnote repository changed", ErrConflict)
	}
	if op.Exists && !op.Request.Overwrite {
		return r, fmt.Errorf("%w: overwrite was not approved", ErrConflict)
	}
	if op.Stage == "prepared" {
		state, e := s.config.Backend.Check(ctx, op.Request.ID, op.Base)
		if e != nil {
			return r, classify(e)
		}
		if noteHash(state) != op.SourceHash {
			return r, fmt.Errorf("%w: note content changed", ErrConflict)
		}
		output, e := publishContent(state.Note, op.Request.Path)
		if e != nil {
			return r, classify(e)
		}
		if digest(output) != op.OutputHash {
			return r, fmt.Errorf("%w: rendered output changed", ErrConflict)
		}
		version, e := s.write(ctx, op, output)
		if e != nil {
			return r, classify(e)
		}
		op.PublishedVersion = version
		r.Status = "written"
		metadata, e := json.Marshal(op)
		if e != nil {
			return r, classify(e)
		}
		persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_, e = s.db.ExecContext(persistCtx, "UPDATE operations SET metadata=?,stage='written' WHERE id=?", string(metadata), id)
		cancel()
		if e != nil {
			return r, classify(e)
		}
	}
	if err = s.verifyPublished(op); err != nil {
		return r, classify(err)
	}
	if op.Stage != "cleanup_pending" {
		r.Status = "index_pending"
		if err = s.durableStage(ctx, id, r.Status); err != nil {
			return r, classify(err)
		}
	}
	if s.config.Refresh == nil {
		return r, fmt.Errorf("%w: catalog refresh is not configured", ErrUnavailable)
	}
	if err = s.config.Refresh(ctx); err != nil {
		return r, classify(err)
	}
	index := s.config.Index
	if index == nil {
		index = s.index
	}
	if err = index(ctx, filepath.Join(s.config.DocumentsDir, filepath.FromSlash(op.Request.Path))); err != nil {
		return r, classify(err)
	}
	if err = s.verifyPublished(op); err != nil {
		return r, classify(err)
	}
	if op.Stage != "cleanup_pending" {
		r.Status = "indexed"
		if err = s.durableStage(ctx, id, r.Status); err != nil {
			return r, classify(err)
		}
	}
	if op.Request.DeleteDraftnote {
		// A pending delete may already have reached Git; Delete reconciles absence
		// while still checking repository and blob identity if the note exists.
		if op.Stage != "cleanup_pending" {
			state, e := s.config.Backend.Check(ctx, op.Request.ID, op.Base)
			if e != nil {
				return r, classify(e)
			}
			if noteHash(state) != op.SourceHash {
				return r, fmt.Errorf("%w: source note changed; retained", ErrConflict)
			}
		}
		r.Status = "cleanup_pending"
		if err = s.durableStage(ctx, id, r.Status); err != nil {
			return r, classify(err)
		}
		if err = s.verifyPublished(op); err != nil {
			return r, classify(err)
		}
		if err = s.config.Backend.Delete(ctx, draftnote.DeleteRequest{ID: op.Request.ID, Base: op.Base}); err != nil {
			r.Message = "文档和索引已更新，原笔记删除结果待确认，请重试当前操作。"
			return r, classify(err)
		}
		r.NoteDeleted = true
	}
	if err = s.durableStage(ctx, id, "complete"); err != nil {
		return r, classify(err)
	}
	r.Status = "complete"
	return r, nil
}

func (s *Service) durableStage(ctx context.Context, id, stage string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return s.stage(ctx, id, stage)
}

func (s *Service) verifyPublished(op operation) error {
	data, exists, version, err := s.readVersion(op.Request.Path)
	if err != nil {
		return err
	}
	if !exists || op.PublishedVersion == "" || version != op.PublishedVersion || digest(data) != op.OutputHash {
		return fmt.Errorf("%w: published document changed; no write or cleanup attempted", ErrConflict)
	}
	return nil
}

func (s *Service) write(ctx context.Context, op operation, output []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	r, name, err := s.parent(op.Request.Path, true)
	if err != nil {
		return "", err
	}
	defer r.Close()
	current, exists, version, err := readVersionAt(r, name)
	if err != nil {
		return "", err
	}
	if exists != op.Exists || (exists && (digest(current) != op.DestinationHash || version != op.DestinationVersion)) {
		return "", fmt.Errorf("%w: destination changed since preview", ErrConflict)
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	id, err := randomID()
	if err != nil {
		return "", err
	}
	temp := ".webui-transfer-" + id
	f, err := r.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	defer r.Remove(temp)
	_, writeErr := f.Write(output)
	syncErr := f.Sync()
	info, statErr := f.Stat()
	closeErr := f.Close()
	if err = errors.Join(writeErr, syncErr, statErr, closeErr); err != nil {
		return "", err
	}
	publishedVersion, err := fileVersion(info)
	if err != nil {
		return "", err
	}
	current, exists, version, err = readVersionAt(r, name)
	if err != nil {
		return "", err
	}
	if exists != op.Exists || (exists && (digest(current) != op.DestinationHash || version != op.DestinationVersion)) {
		return "", fmt.Errorf("%w: destination changed while writing", ErrConflict)
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if !op.Exists {
		if err = r.Link(temp, name); err != nil {
			return "", fmt.Errorf("%w: destination appeared: %v", ErrConflict, err)
		}
	} else if err = r.Rename(temp, name); err != nil {
		return "", err
	}
	dir, err := r.Open(".")
	if err != nil {
		return "", err
	}
	defer dir.Close()
	return publishedVersion, dir.Sync()
}
