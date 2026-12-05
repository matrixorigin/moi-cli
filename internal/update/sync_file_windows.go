//go:build windows

package update

import "os"

// FlushFileBuffers requires a writable handle on Windows. copyFile already
// syncs its output; syncTree repeats the barrier for verified directory trees.
func syncFile(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
