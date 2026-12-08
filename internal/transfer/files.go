package transfer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"syscall"
	"unicode"
)

const maxDocumentBytes = 16 << 20

func digest(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func cleanPath(name string) (string, error) {
	if name == "" || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("%w: a relative document path is required", ErrInvalid)
	}
	for _, p := range strings.Split(name, "/") {
		if p == "" || p == "." || p == ".." {
			return "", fmt.Errorf("%w: invalid path component", ErrInvalid)
		}
	}
	return name, nil
}

func (s *Service) parent(name string, create bool) (*os.Root, string, error) {
	name, err := cleanPath(name)
	if err != nil {
		return nil, "", err
	}
	r, err := s.root.OpenRoot(".")
	if err != nil {
		return nil, "", err
	}
	parts := strings.Split(name, "/")
	for _, part := range parts[:len(parts)-1] {
		info, e := r.Lstat(part)
		if os.IsNotExist(e) {
			if !create {
				r.Close()
				return nil, "", e
			}
			if e = r.Mkdir(part, 0700); e != nil {
				r.Close()
				return nil, "", fmt.Errorf("%w: 无法创建目标父目录: %v", ErrUnavailable, e)
			}
			info, e = r.Lstat(part)
		}
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			r.Close()
			return nil, "", fmt.Errorf("%w: 目标父路径必须是真实目录，不能是文件或符号链接", ErrInvalid)
		}
		next, e := r.OpenRoot(part)
		r.Close()
		if e != nil {
			return nil, "", fmt.Errorf("%w: 无法打开目标父目录: %v", ErrInvalid, e)
		}
		r = next
	}
	return r, parts[len(parts)-1], nil
}

func readAt(r *os.Root, name string) ([]byte, bool, error) {
	data, exists, _, err := readVersionAt(r, name)
	return data, exists, err
}

func fileVersion(info os.FileInfo) (string, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", fmt.Errorf("%w: file identity is unavailable", ErrUnavailable)
	}
	return fmt.Sprintf("%d:%d:%d:%d", stat.Dev, stat.Ino, info.Size(), info.ModTime().UnixNano()), nil
}

func openRegularVersioned(r *os.Root, name string) (*os.File, bool, string, error) {
	info, err := r.Lstat(name)
	if os.IsNotExist(err) {
		return nil, false, "", nil
	}
	if err != nil {
		return nil, false, "", err
	}
	if !info.Mode().IsRegular() {
		return nil, false, "", fmt.Errorf("%w: document must be a regular file, not a symlink", ErrInvalid)
	}
	f, err := r.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, false, "", err
	}
	info, err = f.Stat()
	if err != nil {
		f.Close()
		return nil, false, "", err
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, false, "", ErrInvalid
	}
	version, err := fileVersion(info)
	if err != nil {
		f.Close()
		return nil, false, "", err
	}
	return f, true, version, nil
}

func verifyFileVersion(f *os.File, version string) error {
	after, err := f.Stat()
	if err != nil {
		return err
	}
	afterVersion, err := fileVersion(after)
	if err != nil {
		return err
	}
	if afterVersion != version {
		return fmt.Errorf("%w: document changed while reading", ErrConflict)
	}
	return nil
}

func readVersionAt(r *os.Root, name string) ([]byte, bool, string, error) {
	f, exists, version, err := openRegularVersioned(r, name)
	if err != nil || !exists {
		return nil, exists, "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxDocumentBytes+1))
	if err != nil {
		return nil, false, "", err
	}
	if len(data) > maxDocumentBytes {
		return nil, false, "", fmt.Errorf("%w: document exceeds size limit", ErrInvalid)
	}
	if err := verifyFileVersion(f, version); err != nil {
		return nil, false, "", err
	}
	return data, true, version, nil
}

func (s *Service) read(name string) ([]byte, bool, error) {
	r, base, err := s.parent(name, false)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer r.Close()
	return readAt(r, base)
}

func (s *Service) readVersion(name string) ([]byte, bool, string, error) {
	r, base, err := s.parent(name, false)
	if os.IsNotExist(err) {
		return nil, false, "", nil
	}
	if err != nil {
		return nil, false, "", err
	}
	defer r.Close()
	return readVersionAt(r, base)
}

func supportedCopy(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".html", ".htm":
		return true
	}
	return false
}
