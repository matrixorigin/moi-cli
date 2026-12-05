//go:build windows

package update

// Windows does not provide Unix-style fsync on a read-only directory handle.
// File contents are synced before atomic replacement, and transaction recovery
// handles interrupted pointer updates.
func syncDir(_ string) error {
	return nil
}
