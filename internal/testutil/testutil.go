// Package testutil holds git-backed fixtures shared by integration tests.
package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Repo creates <tmp>/repo with one commit "init" on branch main.
func Repo(t *testing.T) string {
	t.Helper()
	// EvalSymlinks so paths match what git reports (e.g. macOS /var -> /private/var).
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(tmp, "repo")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	Git(t, dir, "init", "-b", "main")
	Write(t, dir, "README.md", "init\n")
	Commit(t, dir, "init")
	return dir
}

// Write creates root/rel (and parent folders) with content.
func Write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Git runs git in dir and returns trimmed stdout; it fails the test on error.
func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// Commit stages everything and commits with a fixed identity.
func Commit(t *testing.T, dir, msg string) {
	t.Helper()
	Git(t, dir, "add", "-A")
	Git(t, dir, "-c", "user.name=treenv", "-c", "user.email=treenv@example.com", "commit", "-m", msg)
}

// FakeTool creates an executable named name that creates the file marker in
// its working folder, and prepends its folder to PATH for the test.
func FakeTool(t *testing.T, name, marker string) string {
	t.Helper()
	dir := t.TempDir()
	file, body, mode := name, "#!/bin/sh\n: > '"+marker+"'\n", os.FileMode(0o755)
	if runtime.GOOS == "windows" {
		file, body, mode = name+".cmd", "@echo off\r\ntype nul > \""+marker+"\"\r\n", 0o644
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}
