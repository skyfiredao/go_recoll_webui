package transfer

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode"
)

func (s *Service) Options(ctx context.Context, r Request) (Options, error) {
	if err := s.enter(ctx); err != nil {
		return Options{}, err
	}
	defer s.leave()
	if r.Kind != "delete" {
		if err := s.ready(); err != nil {
			return Options{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return Options{}, classify(err)
	}
	o := Options{Directories: []string{}}
	switch r.Kind {
	case "delete":
		if err := validDelete(r); err != nil {
			return o, err
		}
		_, exists, _, err := s.deleteSnapshot(ctx, r.Path)
		if err != nil {
			return o, classify(err)
		}
		if !exists {
			return o, fmt.Errorf("%w: document does not exist", ErrInvalid)
		}
		o.Path, o.Title = r.Path, path.Base(r.Path)
		return o, nil
	case "publish":
		if r.ID == "" {
			return o, ErrInvalid
		}
		state, err := s.config.Backend.Edit(ctx, r.ID)
		if err != nil {
			return o, classify(err)
		}
		o.Title = state.Note.Title
		name := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
				return '-'
			}
			return r
		}, o.Title)
		name = strings.Trim(name, " .")
		if name == "" || len(name) > 160 {
			name = "note"
		}
		o.Path = name + ".md"
	case "copy":
		name, err := cleanPath(r.Path)
		if err != nil {
			return o, err
		}
		if !supportedCopy(name) {
			return o, ErrInvalid
		}
		data, exists, err := s.read(name)
		if err != nil {
			return o, classify(err)
		}
		if !exists {
			return o, fmt.Errorf("%w: source does not exist", ErrInvalid)
		}
		o.Title, err = copyTitle(data, name)
		if err != nil {
			return o, classify(err)
		}
		o.Path = name
		return o, nil
	default:
		return o, ErrInvalid
	}
	err := fs.WalkDir(s.root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() {
			if name != "." && strings.HasPrefix(path.Base(name), ".") {
				return fs.SkipDir
			}
			o.Directories = append(o.Directories, name)
		}
		return nil
	})
	if err != nil {
		return o, classify(err)
	}
	return o, nil
}
