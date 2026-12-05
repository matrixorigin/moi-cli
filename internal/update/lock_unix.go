//go:build darwin || linux

package update

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// lockFile shares a stable inode with Rust fs2. Never unlink lock files.
func lockFile(root, name string, exclusive bool) (*os.File, error) {
	p := filepath.Join(root, name)
	if err := regular(p); err != nil && !isMissing(err) {
		return nil, err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	operation := syscall.LOCK_SH | syscall.LOCK_NB
	if exclusive {
		operation = syscall.LOCK_EX | syscall.LOCK_NB
	}
	if err = syscall.Flock(int(f.Fd()), operation); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, invalid("BUSY")
		}
		return nil, err
	}
	return f, nil
}
