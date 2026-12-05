package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSyncTreeAfterCopy(t *testing.T) {
	source := filepath.Join(t.TempDir(), "source")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("skill"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target")
	if err := copyTree(source, target); err != nil {
		t.Fatal(err)
	}
	if err := syncTree(target); err != nil {
		t.Fatal(err)
	}
}
