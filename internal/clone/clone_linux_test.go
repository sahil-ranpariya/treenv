package clone

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// A source that changes under us (npm ci running in the main checkout) must not leave half a folder.
func TestTreeLeavesNothingOnFailure(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	write(t, filepath.Join(src, "a.txt"), "x", 0o644)
	if err := syscall.Mkfifo(filepath.Join(src, "z"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Tree(src, dst); err == nil {
		t.Fatal("cloned a tree holding a FIFO")
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Errorf("dst left behind: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(root, ".treenv-clone-*")); len(left) != 0 {
		t.Errorf("temporary folders left: %v", left)
	}
}
