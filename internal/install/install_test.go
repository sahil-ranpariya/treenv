package install

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func TestDetect(t *testing.T) {
	tracked := []string{"package-lock.json", "apps/api/uv.lock", "apps/web/pnpm-lock.yaml", "tools/yarn.lock"}
	read := func(rel string) ([]byte, error) {
		if rel == "tools/yarn.lock" {
			return []byte("__metadata:\n  version: 6\n"), nil
		}
		return nil, os.ErrNotExist
	}
	want := []Step{
		{".", []string{"npm", "ci"}},
		{"apps/api", []string{"uv", "sync", "--frozen"}},
		{"apps/web", []string{"pnpm", "install", "--frozen-lockfile"}},
		{"tools", []string{"yarn", "install", "--immutable"}},
	}
	if got := Detect(tracked, read); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestDetectYarnClassicAndDedupe(t *testing.T) {
	failing := func(string) ([]byte, error) { return nil, os.ErrNotExist }
	got := Detect([]string{"yarn.lock", "bun.lockb", "bun.lock"}, failing)
	want := []Step{
		{".", []string{"yarn", "install", "--frozen-lockfile"}},
		{".", []string{"bun", "install", "--frozen-lockfile"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestStepsOverride(t *testing.T) {
	if got := Steps(&[][]string{}, []string{"package-lock.json"}, nil); len(got) != 0 {
		t.Fatalf("empty override should disable detection, got %v", got)
	}
	got := Steps(&[][]string{{"pnpm", "install"}}, nil, nil)
	if want := []Step{{".", []string{"pnpm", "install"}}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := Steps(&[][]string{{}}, nil, nil); len(got) != 0 {
		t.Fatalf("empty command should be skipped, got %v", got)
	}
}

func TestRunFakeAndMissing(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"a", "b"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	testutil.FakeTool(t, "npm", "installed")
	var out bytes.Buffer
	steps := []Step{{"a", []string{"npm", "ci"}}, {"b", []string{"npm", "ci"}}}
	if w := Run(root, steps, &out); len(w) != 0 {
		t.Fatalf("unexpected warnings %v", w)
	}
	for _, d := range []string{"a", "b"} {
		if _, err := os.Stat(filepath.Join(root, d, "installed")); err != nil {
			t.Fatalf("%s: %v", d, err)
		}
	}
	w := Run(root, []Step{{".", []string{"nosuchtool", "x"}}}, &out)
	if len(w) != 1 || !strings.Contains(w[0], "not found") {
		t.Fatalf("got %v", w)
	}
}

// A configured command with a relative path runs from the worktree, not from treenv's own folder.
func TestRunRelativeCommandFromRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "scripts", "setup.sh"), []byte("#!/bin/sh\ntouch ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if w := Run(root, []Step{{".", []string{"./scripts/setup.sh"}}}, &out); len(w) != 0 {
		t.Fatalf("unexpected warnings %v", w)
	}
	if _, err := os.Stat(filepath.Join(root, "ran")); err != nil {
		t.Fatal(err)
	}
}
