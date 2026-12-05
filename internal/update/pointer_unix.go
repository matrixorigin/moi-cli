//go:build darwin || linux

package update

import (
	"os"
	"path/filepath"
)

func setPointer(path, target string) error {
	if target == "" {
		if err := os.Remove(path); err != nil && !isMissing(err) {
			return err
		}
		return syncDir(filepath.Dir(path))
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".pointer-")
	if err != nil {
		return err
	}
	f.Close()
	os.Remove(f.Name())
	defer os.Remove(f.Name())
	if err = os.Symlink(target, f.Name()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

func pointerMatches(path, target string) bool {
	actual, err := os.Readlink(path)
	return err == nil && actual == target
}
