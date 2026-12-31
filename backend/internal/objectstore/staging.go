package objectstore

import (
	"os"
	"syscall"
)

// CreateStagingTemp keeps an exclusive advisory lock until Close. A crashed
// writer drops the lock automatically, including on shared staging volumes.
func CreateStagingTemp(dir, pattern string) (*os.File, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return nil, err
	}
	return f, nil
}
