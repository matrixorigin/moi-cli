//go:build windows

package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsResolveManagedPathThroughJunction(t *testing.T) {
	root := t.TempDir()
	hash := strings.Repeat("a", 64)
	release := filepath.Join(root, "releases", hash)
	if err := os.MkdirAll(release, 0o700); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(release, "astra.exe")
	if err := os.WriteFile(want, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "current")
	if err := pointer(link, "releases/"+hash); err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveManagedPath(filepath.Join(link, "astra.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(resolved, want) {
		t.Fatalf("resolved=%q, want %q", resolved, want)
	}
	direct, err := resolveManagedPath(want)
	if err != nil || !strings.EqualFold(direct, want) {
		t.Fatalf("direct=%q, want %q (err=%v)", direct, want, err)
	}
}

func TestWindowsResolveManagedPathRejectsDanglingJunction(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "releases", "missing")
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "current")
	if err := pointer(link, "releases/missing"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveManagedPath(filepath.Join(link, "astra.exe")); err == nil {
		t.Fatal("resolved a dangling junction")
	}
}
