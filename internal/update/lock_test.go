package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLockFileSharedExclusiveLifecycle(t *testing.T) {
	root := t.TempDir()
	name := "runtime.lock"
	if err := os.WriteFile(filepath.Join(root, name), nil, 0600); err != nil {
		t.Fatal(err)
	}
	first, err := lockFile(root, name, false)
	if err != nil {
		t.Fatal(err)
	}
	second, err := lockFile(root, name, false)
	if err != nil {
		first.Close()
		t.Fatal(err)
	}
	if _, err := lockFile(root, name, true); err == nil || !strings.Contains(PublicError(err), "BUSY") {
		t.Fatalf("exclusive lock during shared leases: %v", err)
	}
	second.Close()
	if _, err := lockFile(root, name, true); err == nil || !strings.Contains(PublicError(err), "BUSY") {
		t.Fatalf("exclusive lock with remaining shared lease: %v", err)
	}
	first.Close()
	exclusive, err := lockFile(root, name, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockFile(root, name, false); err == nil || !strings.Contains(PublicError(err), "BUSY") {
		t.Fatalf("shared lock during exclusive lease: %v", err)
	}
	exclusive.Close()
	shared, err := lockFile(root, name, false)
	if err != nil {
		t.Fatal(err)
	}
	shared.Close()
}
