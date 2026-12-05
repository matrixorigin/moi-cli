//go:build windows

package update

import (
	"os"
	"path/filepath"
	"strings"
)

// resolveManagedPath resolves directory junctions explicitly. On Windows,
// filepath.EvalSymlinks may leave a junction unchanged and then fail when a
// child executable is resolved through it.
func resolveManagedPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return resolveWindowsJunctions(filepath.Clean(absolute))
}

func resolveWindowsJunctions(path string) (string, error) {
	for range 40 {
		volume := filepath.VolumeName(path)
		rest := strings.TrimLeft(strings.TrimPrefix(path, volume), `\`)
		parts := strings.Split(rest, `\`)
		current := volume + string(filepath.Separator)
		linked := false
		for i, part := range parts {
			if part == "" || part == "." {
				continue
			}
			current = filepath.Join(current, part)
			target, err := os.Readlink(current)
			if err == nil {
				if !filepath.IsAbs(target) {
					target = filepath.Join(filepath.Dir(current), target)
				}
				remaining := append([]string{target}, parts[i+1:]...)
				path = filepath.Join(remaining...)
				linked = true
				break
			}
			info, statErr := os.Lstat(current)
			if statErr != nil {
				return "", statErr
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return "", err
			}
		}
		if !linked {
			return filepath.Clean(current), nil
		}
	}
	return "", invalid("PATH_RESOLUTION")
}
