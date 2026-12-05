//go:build darwin || linux

package update

import "path/filepath"

func resolveManagedPath(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
