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

// init makes every git a test (or the code under test) runs ignore the machine's git config,
// ignore files and locale; child processes inherit the environment.
func init() {
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_NOSYSTEM": "1",
		// Git's default ignore/attributes files live under $XDG_CONFIG_HOME/git even without config.
		// Under the user's cache dir, not the shared temp dir, where another user could create them first.
		"XDG_CONFIG_HOME":     filepath.Join(userCacheDir(), "treenv-test-no-xdg-config"),
		"LC_ALL":              "C",
		"GIT_AUTHOR_NAME":     "treenv",
		"GIT_AUTHOR_EMAIL":    "treenv@example.com",
		"GIT_COMMITTER_NAME":  "treenv",
		"GIT_COMMITTER_EMAIL": "treenv@example.com",
	} {
		os.Setenv(k, v)
	}
}

func userCacheDir() string {
	if d, err := os.UserCacheDir(); err == nil {
		return d
	}
	return os.TempDir()
}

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
	Git(t, dir, "commit", "-m", msg) // identity comes from the GIT_AUTHOR_*/GIT_COMMITTER_* env set by init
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
