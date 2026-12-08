package transfer

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"go_recoll_webui/internal/draftnote"
)

type operation struct {
	Request            Request `json:"request"`
	Source             string  `json:"source"`
	Base               string  `json:"base,omitempty"`
	SourceHash         string  `json:"source_hash"`
	DestinationHash    string  `json:"destination_hash,omitempty"`
	DestinationVersion string  `json:"destination_version,omitempty"`
	PublishedVersion   string  `json:"published_version,omitempty"`
	OutputHash         string  `json:"output_hash"`
	Exists             bool    `json:"exists"`
	NoteID             string  `json:"note_id"`
	Created            string  `json:"created"`
	Title              string  `json:"title"`
	Stage              string  `json:"-"`
}

func randomID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func classify(err error) error {
	if errors.Is(err, ErrInvalid) || errors.Is(err, ErrConflict) || errors.Is(err, ErrUnavailable) {
		return err
	}
	if errors.Is(err, draftnote.ErrConflict) {
		return fmt.Errorf("%w: source version changed", ErrConflict)
	}
	if errors.Is(err, draftnote.ErrInvalid) || errors.Is(err, draftnote.ErrReadOnly) {
		return fmt.Errorf("%w: note is not editable", ErrInvalid)
	}
	return fmt.Errorf("%w: %v", ErrUnavailable, err)
}

func (s *Service) ready() error {
	if s.closed {
		return fmt.Errorf("%w: transfer service is closed", ErrUnavailable)
	}
	if s.config.Backend == nil {
		return fmt.Errorf("%w: Draftnote is not configured", ErrUnavailable)
	}
	return nil
}

func (s *Service) Prepare(ctx context.Context, r Request) (Preview, error) {
	if err := s.enter(ctx); err != nil {
		return Preview{}, err
	}
	defer s.leave()
	if r.Kind != "delete" {
		if err := s.ready(); err != nil {
			return Preview{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return Preview{}, classify(err)
	}
	if r.Kind != "copy" && r.Kind != "publish" && r.Kind != "delete" {
		return Preview{}, ErrInvalid
	}
	if r.Kind == "copy" && (r.ID != "" || r.Overwrite || r.DeleteDraftnote) {
		return Preview{}, fmt.Errorf("%w: invalid copy options", ErrInvalid)
	}
	var err error
	r.Path, err = cleanPath(r.Path)
	if err != nil {
		return Preview{}, err
	}
	if r.Kind == "publish" {
		return s.preparePublish(ctx, r)
	}
	if r.Kind == "delete" {
		return s.prepareDelete(ctx, r)
	}
	if !supportedCopy(r.Path) {
		return Preview{}, fmt.Errorf("%w: copy supports HTML and Markdown", ErrInvalid)
	}
	source, err := s.config.Backend.Source(ctx)
	if err != nil {
		return Preview{}, classify(err)
	}
	if source == "" {
		return Preview{}, ErrUnavailable
	}
	data, exists, err := s.read(r.Path)
	if err != nil {
		return Preview{}, classify(err)
	}
	if !exists {
		return Preview{}, fmt.Errorf("%w: source does not exist", ErrInvalid)
	}
	body, title, warnings, err := copyContent(data, r.Path)
	if err != nil {
		return Preview{}, classify(err)
	}
	id, err := randomID()
	if err != nil {
		return Preview{}, err
	}
	noteID, err := randomID()
	if err != nil {
		return Preview{}, err
	}
	op := operation{Request: r, Source: source, SourceHash: digest(data), OutputHash: digest([]byte(body)), NoteID: noteID, Created: time.Now().UTC().Format(time.RFC3339Nano), Title: title, Stage: "prepared"}
	if err = s.insert(ctx, id, op); err != nil {
		return Preview{}, classify(err)
	}
	return Preview{OperationID: id, Kind: r.Kind, Path: r.Path, Title: title, CanExecute: true, Warnings: warnings}, nil
}

func (s *Service) insert(ctx context.Context, id string, op operation) error {
	data, err := json.Marshal(op)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO operations(id,metadata,stage) VALUES(?,?,?)", id, string(data), op.Stage)
	return err
}

func (s *Service) load(ctx context.Context, id string) (operation, error) {
	var op operation
	var data, stage string
	if len(id) != 32 {
		return op, ErrInvalid
	}
	if _, err := hex.DecodeString(id); err != nil {
		return op, ErrInvalid
	}
	err := s.db.QueryRowContext(ctx, "SELECT metadata,stage FROM operations WHERE id=?", id).Scan(&data, &stage)
	if errors.Is(err, sql.ErrNoRows) {
		return op, fmt.Errorf("%w: unknown operation", ErrInvalid)
	}
	if err != nil {
		return op, err
	}
	if err = json.Unmarshal([]byte(data), &op); err != nil {
		return op, err
	}
	op.Stage = stage
	return op, nil
}

func (s *Service) stage(ctx context.Context, id, stage string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE operations SET stage=? WHERE id=?", stage, id)
	return err
}

func (s *Service) Execute(ctx context.Context, id string) (Result, error) {
	if err := s.enter(ctx); err != nil {
		return Result{}, err
	}
	defer s.leave()
	op, err := s.load(ctx, id)
	if err != nil {
		return Result{}, classify(err)
	}
	r := Result{OperationID: id, Kind: op.Request.Kind, Path: op.Request.Path, Status: op.Stage}
	if op.Request.Kind == "delete" {
		return s.executeDelete(ctx, id, op, r)
	}
	if err := s.ready(); err != nil {
		return r, err
	}
	source, err := s.config.Backend.Source(ctx)
	if err != nil {
		return r, classify(err)
	}
	if source != op.Source {
		return r, fmt.Errorf("%w: Draftnote repository changed", ErrConflict)
	}
	if op.Stage == "complete" {
		if op.Request.Kind == "copy" {
			r.NoteID = op.NoteID
		}
		r.NoteDeleted = op.Request.DeleteDraftnote
		return r, nil
	}
	if op.Request.Kind == "publish" {
		return s.executePublish(ctx, id, op, r)
	}
	data, exists, err := s.read(op.Request.Path)
	if err != nil {
		return r, classify(err)
	}
	if !exists || digest(data) != op.SourceHash {
		return r, fmt.Errorf("%w: source document changed", ErrConflict)
	}
	body, _, _, err := copyContent(data, op.Request.Path)
	if err != nil {
		return r, classify(err)
	}
	if digest([]byte(body)) != op.OutputHash {
		return r, fmt.Errorf("%w: conversion changed", ErrConflict)
	}
	state, err := s.config.Backend.Create(ctx, draftnote.CreateRequest{ID: op.NoteID, Source: op.Source, Created: op.Created, Title: op.Title, Body: body, Tags: []string{}})
	if err != nil {
		r.Message = "副本创建结果待确认，请重试当前操作，避免重复创建。"
		return r, classify(err)
	}
	if state.Note.ID != op.NoteID {
		return r, fmt.Errorf("%w: created note identity was not confirmed", ErrUnavailable)
	}
	r.NoteID = op.NoteID
	if err = s.stage(ctx, id, "complete"); err != nil {
		return r, classify(err)
	}
	r.Status = "complete"
	return r, nil
}
