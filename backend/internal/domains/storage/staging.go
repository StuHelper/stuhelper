package storage

import (
	"context"
	"errors"
	"os"
	"regexp"
	"syscall"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
)

// CreateStagingTemp keeps an exclusive advisory lock until Close. A crashed
// writer drops the lock automatically, including on shared staging volumes.
func CreateStagingTemp(dir, pattern string) (*os.File, error) {
	return objectstore.CreateStagingTemp(dir, pattern)
}

var stagingName = regexp.MustCompile(`^(?:rep|avatar|thp|wiki(?:-enc)?|enc-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})-[0-9]+$`)

func (e *Extension) cleanStaging(ctx context.Context) error {
	root, err := os.OpenRoot(e.Staging())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	entries, err := os.ReadDir(e.Staging())
	if err != nil {
		return err
	}
	cutoff := time.Now().Add(-2 * time.Hour)
	var errs []error
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.Type().IsRegular() || !stagingName.MatchString(entry.Name()) {
			continue
		}
		err := removeStaleTemp(root, entry.Name(), cutoff)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func removeStaleTemp(root *os.Root, name string, cutoff time.Time) error {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || !info.ModTime().Before(cutoff) {
		return err
	}
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); errors.Is(err, syscall.EWOULDBLOCK) {
		return nil
	}
	if err != nil {
		return err
	}
	current, err := f.Stat()
	if err != nil || !os.SameFile(info, current) || !current.ModTime().Before(cutoff) {
		return err
	}
	return root.Remove(name)
}
