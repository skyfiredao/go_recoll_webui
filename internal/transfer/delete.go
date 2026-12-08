package transfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"syscall"
)

func validDelete(r Request) error {
	if r.ID != "" || r.Overwrite || r.DeleteDraftnote {
		return fmt.Errorf("%w: invalid formal delete options", ErrInvalid)
	}
	_, err := cleanPath(r.Path)
	return err
}

func (s *Service) prepareDelete(ctx context.Context, r Request) (Preview, error) {
	if err := validDelete(r); err != nil {
		return Preview{}, err
	}
	hash, exists, version, err := s.deleteSnapshot(ctx, r.Path)
	if err != nil {
		return Preview{}, classify(err)
	}
	if !exists {
		return Preview{}, fmt.Errorf("%w: document does not exist", ErrInvalid)
	}
	id, err := randomID()
	if err != nil {
		return Preview{}, classify(err)
	}
	title := path.Base(r.Path)
	op := operation{Request: r, SourceHash: hash, DestinationVersion: version, Exists: true, Title: title, Stage: "prepared"}
	if err = s.insert(ctx, id, op); err != nil {
		return Preview{}, classify(err)
	}
	return Preview{OperationID: id, Kind: "delete", Path: r.Path, Title: title, Exists: true, CanExecute: true, Warnings: []string{}}, nil
}

func (s *Service) executeDelete(ctx context.Context, id string, op operation, result Result) (Result, error) {
	if op.Stage == "complete" {
		result.Message = "正式文档已删除，目录和搜索索引已更新，Draftnote 笔记保留。"
		return result, nil
	}
	if err := validDelete(op.Request); err != nil {
		return result, err
	}
	if op.Stage != "prepared" && op.Stage != "deleting" && op.Stage != "delete_pending" {
		return result, fmt.Errorf("%w: invalid delete stage", ErrInvalid)
	}
	if op.Stage != "delete_pending" {
		hash, exists, version, err := s.deleteSnapshot(ctx, op.Request.Path)
		if err != nil {
			return result, classify(err)
		}
		if (!exists && op.Stage == "prepared") || (exists && (hash != op.SourceHash || version != op.DestinationVersion)) {
			return result, fmt.Errorf("%w: formal document changed since preview", ErrConflict)
		}
		if exists {
			if err = ctx.Err(); err != nil {
				return result, classify(err)
			}
			if err = s.durableStage(ctx, id, "deleting"); err != nil {
				return result, classify(err)
			}
			result.Status = "deleting"
			parent, name, err := s.parent(op.Request.Path, false)
			if err != nil {
				return result, classify(err)
			}
			defer parent.Close()
			if err = ctx.Err(); err != nil {
				return result, classify(err)
			}
			if err = parent.Remove(name); err != nil {
				return result, classify(err)
			}
			result.Status = "delete_pending"
			result.Message = "正式文件已删除，目录或搜索索引清理待完成，请重试当前操作。Draftnote 笔记保留。"
			dir, openErr := parent.Open(".")
			var syncErr error
			if openErr == nil {
				syncErr = errors.Join(dir.Sync(), dir.Close())
			}
			if err = errors.Join(openErr, syncErr, s.durableStage(ctx, id, "delete_pending")); err != nil {
				return result, classify(err)
			}
		} else {
			result.Status = "delete_pending"
			result.Message = "正式文件已删除，目录或搜索索引清理待完成，请重试当前操作。Draftnote 笔记保留。"
			if err := s.durableStage(ctx, id, "delete_pending"); err != nil {
				return result, classify(err)
			}
		}
	}
	result.Status = "delete_pending"
	result.Message = "正式文件已删除，目录或搜索索引清理待完成，请重试当前操作。Draftnote 笔记保留。"
	if err := s.verifyDeleted(op.Request.Path); err != nil {
		result.Message = "目标路径已重新出现或无法确认，未继续清理，请检查文档。Draftnote 笔记保留。"
		return result, classify(err)
	}
	if s.config.Refresh == nil {
		return result, fmt.Errorf("%w: catalog refresh is not configured", ErrUnavailable)
	}
	if err := s.config.Refresh(ctx); err != nil {
		return result, classify(err)
	}
	if err := s.verifyDeleted(op.Request.Path); err != nil {
		return result, classify(err)
	}
	erase := s.config.Erase
	if erase == nil {
		erase = s.erase
	}
	if err := erase(ctx, filepath.Join(s.config.DocumentsDir, filepath.FromSlash(op.Request.Path))); err != nil {
		return result, classify(err)
	}
	if err := s.verifyDeleted(op.Request.Path); err != nil {
		return result, classify(err)
	}
	if err := s.durableStage(ctx, id, "complete"); err != nil {
		return result, classify(err)
	}
	result.Status = "complete"
	result.Message = "正式文档已删除，目录和搜索索引已更新，Draftnote 笔记保留。"
	return result, nil
}

func (s *Service) deleteSnapshot(ctx context.Context, name string) (string, bool, string, error) {
	parent, base, err := s.parent(name, false)
	if os.IsNotExist(err) {
		return "", false, "", nil
	}
	if err != nil {
		return "", false, "", err
	}
	defer parent.Close()
	info, err := parent.Lstat(base)
	if os.IsNotExist(err) {
		return "", false, "", nil
	}
	if err != nil {
		return "", false, "", err
	}
	if !info.Mode().IsRegular() {
		return "", false, "", fmt.Errorf("%w: document must be a regular file, not a symlink", ErrInvalid)
	}
	f, err := parent.OpenFile(base, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", false, "", err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return "", false, "", err
	}
	if !info.Mode().IsRegular() {
		return "", false, "", ErrInvalid
	}
	version, err := fileVersion(info)
	if err != nil {
		return "", false, "", err
	}
	hash := sha256.New()
	buffer := make([]byte, 64<<10)
	for {
		if err := ctx.Err(); err != nil {
			return "", false, "", err
		}
		n, readErr := f.Read(buffer)
		hash.Write(buffer[:n])
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return "", false, "", readErr
		}
	}
	after, err := f.Stat()
	if err != nil {
		return "", false, "", err
	}
	afterVersion, err := fileVersion(after)
	if err != nil {
		return "", false, "", err
	}
	if afterVersion != version {
		return "", false, "", fmt.Errorf("%w: document changed while reading", ErrConflict)
	}
	return hex.EncodeToString(hash.Sum(nil)), true, version, nil
}

func (s *Service) verifyDeleted(name string) error {
	parent, base, err := s.parent(name, false)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer parent.Close()
	_, err = parent.Lstat(base)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("%w: formal document reappeared; cleanup refused", ErrConflict)
}
