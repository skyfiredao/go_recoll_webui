package transfer

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func flock(ctx context.Context, f *os.File) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
			return err
		}
		timer := time.NewTimer(20 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Service) erase(ctx context.Context, name string) error {
	name, err := filepath.Abs(name)
	if err != nil {
		return err
	}
	if s.config.ConfDir == "" {
		return fmt.Errorf("%w: Recoll configuration is missing", ErrUnavailable)
	}
	if info, err := os.Stat(filepath.Join(s.config.ConfDir, "recoll.conf")); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: Recoll configuration is missing", ErrUnavailable)
	}
	f, err := os.OpenFile(filepath.Join(s.config.ConfDir, "webui-index.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = flock(ctx, f); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	cmd := exec.CommandContext(ctx, "recollindex", "-c", s.config.ConfDir, "-e", name)
	if data, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: index erasure failed: %v: %s", ErrUnavailable, err, strings.TrimSpace(string(data)))
	}
	// --notindexed skips missing files, so query the stored URLs instead.
	directory := filepath.Dir(name)
	// dir: expands globs even inside quotes. Widen to a literal ancestor,
	// then compare exact stored URLs so special filenames cannot hide a hit.
	if i := strings.IndexAny(directory, "*?[]"); i >= 0 {
		directory = filepath.Dir(directory[:i])
	}
	directory = strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(directory)
	cmd = exec.CommandContext(ctx, "recollq", "-c", s.config.ConfDir, "-F", "url", "-n", "0", "-E", `dir:"`+directory+`"`)
	data, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("%w: index erasure verification failed: %v", ErrUnavailable, err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	for i, line := range lines {
		number, ok := strings.CutSuffix(strings.TrimSpace(line), " results")
		if !ok {
			continue
		}
		count, err := strconv.Atoi(number)
		if err != nil || count < 0 || len(lines)-i-1 != count {
			return fmt.Errorf("%w: invalid Recoll verification result count", ErrUnavailable)
		}
		for _, encoded := range lines[i+1:] {
			storedURL, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
			if err != nil {
				return fmt.Errorf("%w: invalid Recoll verification URL: %v", ErrUnavailable, err)
			}
			if string(storedURL) == "file://"+name {
				return fmt.Errorf("%w: deleted document remains indexed", ErrUnavailable)
			}
		}
		return nil
	}
	return fmt.Errorf("%w: missing Recoll verification results", ErrUnavailable)
}

func (s *Service) enter(ctx context.Context) error {
	for !s.mu.TryLock() {
		timer := time.NewTimer(20 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return classify(ctx.Err())
		case <-timer.C:
		}
	}
	if s.closed {
		s.mu.Unlock()
		return fmt.Errorf("%w: transfer service is closed", ErrUnavailable)
	}
	if err := flock(ctx, s.lock); err != nil {
		s.mu.Unlock()
		return classify(err)
	}
	return nil
}

func (s *Service) leave() {
	defer s.mu.Unlock()
	syscall.Flock(int(s.lock.Fd()), syscall.LOCK_UN)
}

func (s *Service) index(ctx context.Context, name string) error {
	if s.config.ConfDir == "" {
		return fmt.Errorf("%w: Recoll configuration is missing", ErrUnavailable)
	}
	if info, err := os.Stat(filepath.Join(s.config.ConfDir, "recoll.conf")); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: Recoll configuration is missing", ErrUnavailable)
	}
	f, err := os.OpenFile(filepath.Join(s.config.ConfDir, "webui-index.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = flock(ctx, f); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	cmd := exec.CommandContext(ctx, "recollindex", "-c", s.config.ConfDir, "-i", "-Z", name)
	if data, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: forced indexing failed: %v: %s", ErrUnavailable, err, strings.TrimSpace(string(data)))
	}
	cmd = exec.CommandContext(ctx, "recollindex", "-c", s.config.ConfDir, "--notindexed", name)
	data, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: index verification failed: %v: %s", ErrUnavailable, err, strings.TrimSpace(string(data)))
	}
	if strings.Contains(string(data), name) {
		return fmt.Errorf("%w: published file is not indexed", ErrUnavailable)
	}
	return nil
}
