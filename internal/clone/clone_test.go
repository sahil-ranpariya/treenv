package clone

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// cloneOrSkip runs Tree, skipping where the filesystem can't clone unless TREENV_REQUIRE_CLONE is set.
func cloneOrSkip(t *testing.T, src, dst string) {
	t.Helper()
	err := Tree(src, dst)
	if errors.Is(err, errors.ErrUnsupported) && os.Getenv("TREENV_REQUIRE_CLONE") == "" {
		t.Skipf("no copy-on-write here: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTreeClonesFilesAndRelativeSymlinks(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	write(t, filepath.Join(src, "a", "b.txt"), "hello", 0o644)
	write(t, filepath.Join(src, "bin", "x"), "#!/bin/sh\n", 0o755)
	for _, d := range []string{".bin", "e"} {
		if err := os.Mkdir(filepath.Join(src, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../bin/x", filepath.Join(src, ".bin", "x")); err != nil {
		t.Skip("no symlinks here: ", err)
	}

	cloneOrSkip(t, src, dst)

	if got := read(t, filepath.Join(dst, "a", "b.txt")); got != "hello" {
		t.Errorf("b.txt = %q", got)
	}
	if fi, err := os.Stat(filepath.Join(dst, "bin", "x")); err != nil || fi.Mode()&0o100 == 0 {
		t.Errorf("bin/x lost its exec bit: %v %v", fi, err)
	}
	if got, err := os.Readlink(filepath.Join(dst, ".bin", "x")); err != nil || got != "../bin/x" {
		t.Errorf(".bin/x -> %q, %v", got, err)
	}
	if fi, err := os.Stat(filepath.Join(dst, "e")); err != nil || !fi.IsDir() {
		t.Errorf("empty folder missing: %v", err)
	}
	write(t, filepath.Join(dst, "a", "b.txt"), "changed", 0o644)
	if got := read(t, filepath.Join(src, "a", "b.txt")); got != "hello" {
		t.Errorf("writing the clone changed the source: %q", got)
	}
}

func TestTreeRefusesExistingDst(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	write(t, filepath.Join(src, "a"), "x", 0o644)
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Tree(src, dst); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("err = %v, want fs.ErrExist", err)
	}
	if es, err := os.ReadDir(dst); err != nil || len(es) != 0 {
		t.Errorf("dst was written: %v %v", es, err)
	}
}
