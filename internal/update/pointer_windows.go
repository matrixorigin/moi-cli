//go:build windows

package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// setPointer uses directory junctions, which ordinary Windows users can create
// without the symbolic-link privilege. Replacing an existing junction is a
// recoverable remove-and-rename sequence; commit always records transaction.json
// before calling this function, and clients fail closed until recovery succeeds.
func setPointer(path, target string) error {
	if target == "" {
		return removeWindowsPointer(path)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return invalid("UNSAFE_DIRECTORY")
	}
	parent := filepath.Dir(path)
	temporary, err := os.MkdirTemp(parent, ".pointer-")
	if err != nil {
		return err
	}
	if err := os.Remove(temporary); err != nil {
		return err
	}
	defer os.Remove(temporary)
	if err := createJunction(temporary, target); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		if err := removeWindowsPointer(path); err != nil {
			return err
		}
	} else if !isMissing(err) {
		return err
	}
	if err := os.Rename(temporary, path); err != nil {
		return err
	}
	return syncDir(parent)
}

func createJunction(path, target string) error {
	output, err := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", path, target).CombinedOutput()
	if err != nil {
		return fmt.Errorf("create directory junction: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func removeWindowsPointer(path string) error {
	if _, err := os.Readlink(path); err != nil {
		if isMissing(err) {
			return nil
		}
		return invalid("UNSAFE_FILE")
	}
	if err := os.Remove(path); err != nil && !isMissing(err) {
		return err
	}
	return syncDir(filepath.Dir(path))
}

func pointerMatches(path, target string) bool {
	actual, err := os.Readlink(path)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(actual) {
		actual = filepath.Join(filepath.Dir(path), actual)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return strings.EqualFold(normalizePointerPath(actual), normalizePointerPath(target))
}

// normalizePointerPath compares junction targets without requiring the target
// to exist. Missing Skill copies and dangling pointers must remain recoverable.
func normalizePointerPath(path string) string {
	path = filepath.Clean(path)
	if strings.HasPrefix(strings.ToLower(path), `\\?\unc\`) {
		return `\\` + path[8:]
	}
	return strings.TrimPrefix(path, `\\?\`)
}
