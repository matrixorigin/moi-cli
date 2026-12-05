//go:build windows

package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsPointerReplaceRecoverAndRemove(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b"} {
		dir := filepath.Join(root, "releases", name)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "marker"), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "current")
	for _, name := range []string{"a", "b", "b"} {
		target := filepath.Join("releases", name)
		if err := pointer(link, target); err != nil {
			t.Fatal(err)
		}
		if !pointerMatches(link, target) {
			t.Fatalf("pointer does not resolve to %s", target)
		}
		data, err := os.ReadFile(filepath.Join(link, "marker"))
		if err != nil || string(data) != name {
			t.Fatalf("data=%q err=%v", data, err)
		}
	}
	if err := pointer(link, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("link still exists: %v", err)
	}
}

func TestWindowsPointerMatchesMissingTarget(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "current")
	target := filepath.Join("releases", "missing")
	targetPath := filepath.Join(root, target)
	if err := os.MkdirAll(targetPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := pointer(link, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(targetPath); err != nil {
		t.Fatal(err)
	}
	if !pointerMatches(link, target) {
		t.Fatal("missing target no longer matches its recorded pointer")
	}
	if pointerMatches(link, filepath.Join("releases", "other")) {
		t.Fatal("matched a different target")
	}
}

func TestWindowsPointerRefusesToReplaceRealDirectory(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "releases", "a")
	if err := os.MkdirAll(target, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "current")
	if err := os.Mkdir(link, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(link, "preserve")
	if err := os.WriteFile(marker, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := pointer(link, filepath.Join("releases", "a")); err == nil {
		t.Fatal("replaced a real directory")
	}
	data, err := os.ReadFile(marker)
	if err != nil || string(data) != "keep" {
		t.Fatalf("data=%q err=%v", data, err)
	}
}
