package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

// includeRepo commits a .worktreeinclude and a .gitignore to the source and brings wt up to date.
func includeRepo(t *testing.T, gitignore, include string) (src, wt string) {
	t.Helper()
	src, wt, _ = setupRepo(t)
	testutil.Write(t, src, ".gitignore", "/.env\n/apps/web/.env\n"+gitignore)
	testutil.Write(t, src, ".worktreeinclude", include)
	testutil.Commit(t, src, "worktreeinclude")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	return src, wt
}

func TestUpCopiesWorktreeInclude(t *testing.T) {
	src, wt := includeRepo(t,
		".npmrc\n.claude/\n*.local.json\nsecrets/\nnode_modules/\n.venv/\nvendor/\n*.log\ngone.txt\n",
		"# comment\n.npmrc\n**/settings.local.json\nconfig/*.local.json\n!config/keep.local.json\nsecrets/\nnotes.txt\ngone.txt\nnode_modules/\n")
	// A file committed in the source (although ignored) that this branch deleted stays deleted.
	testutil.Write(t, src, "gone.txt", "x\n")
	testutil.Git(t, src, "add", "-f", "gone.txt")
	testutil.Git(t, src, "commit", "-m", "gone")
	// A worktree inside the source (where Claude Code puts its own) is another checkout: never entered.
	testutil.Git(t, src, "worktree", "add", "-b", "nested", filepath.Join(src, ".claude", "worktrees", "n"))

	tests := []struct {
		rel  string
		want bool
	}{
		{".npmrc", true},
		{"a/b/.npmrc", true},
		{".claude/settings.local.json", true}, // ** reaches into a wholly ignored folder
		{"config/x.local.json", true},
		{"secrets/sub/key", true},
		{"config/keep.local.json", false}, // negated
		{"notes.txt", false},              // matched but not ignored
		{"debug.log", false},              // ignored but not matched
		{"gone.txt", false},               // tracked
		{"node_modules/p/.npmrc", false},
		{"apps/web/node_modules/p/.npmrc", false},
		{".venv/.npmrc", false},
		{"vendor/.npmrc", false},
		{".claude/worktrees/n/.npmrc", false},
	}
	for _, tt := range tests {
		if tt.rel != "gone.txt" {
			testutil.Write(t, src, tt.rel, "from source\n")
		}
	}
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	for _, tt := range tests {
		if got := exists(t, wt, tt.rel); got != tt.want {
			t.Errorf("%s copied = %v, want %v", tt.rel, got, tt.want)
		}
	}
	if n := strings.Count(errs, "doesn't copy from dependency folders"); n != 1 {
		t.Errorf("want one dependency folder warning, got %d:\n%s", n, errs)
	}
	if st := testutil.Git(t, wt, "status", "--porcelain"); st != "" {
		t.Errorf("git status:\n%s", st)
	}
}

func TestUpWorktreeIncludeOnlyWhenMissing(t *testing.T) {
	src, wt := includeRepo(t, ".npmrc\n", ".npmrc\n.env\n")
	testutil.Write(t, src, ".npmrc", "source\n")
	testutil.Write(t, wt, ".npmrc", "mine\n")
	sd := t.TempDir()
	mustUp(t, wt, sd)
	if got := readFile(t, wt, ".npmrc"); got != "mine\n" {
		t.Errorf(".npmrc = %q", got)
	}
	// .env belongs to the env logic: it keeps its shifted port although .worktreeinclude names it.
	wantEnv(t, wt, ".env", map[string]string{"PORT": "3100"})
}

func TestUpWorktreeIncludeKeepsMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no permission bits")
	}
	src, wt := includeRepo(t, ".npmrc\n", ".npmrc\n")
	testutil.Write(t, src, ".npmrc", "token\n")
	if err := os.Chmod(filepath.Join(src, ".npmrc"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustUp(t, wt, t.TempDir())
	fi, err := os.Stat(filepath.Join(wt, ".npmrc"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want 0600", fi.Mode().Perm())
	}
}

func TestUpWorktreeIncludeSkipsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs symlinks")
	}
	src, wt := includeRepo(t, "link\n", "link\n")
	if err := os.Symlink(filepath.Join(src, "README.md"), filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 0 || !strings.Contains(errs, "link is not a regular file; not copying it") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if _, err := os.Lstat(filepath.Join(wt, "link")); err == nil {
		t.Error("link was copied")
	}
}

// The env logic never looks inside a wholly ignored folder, so a listed one must bring its env files.
func TestUpWorktreeIncludeEnvFilesInIgnoredFolder(t *testing.T) {
	src, wt := includeRepo(t, "secrets/\n", "secrets/\n")
	testutil.Write(t, src, "secrets/.env", "PORT=3000\n")
	testutil.Write(t, src, "secrets/.env.local", "K=1\n")
	mustUp(t, wt, t.TempDir())
	for rel, want := range map[string]string{"secrets/.env": "PORT=3000\n", "secrets/.env.local": "K=1\n"} {
		if !exists(t, wt, rel) {
			t.Errorf("%s not copied", rel)
		} else if got := readFile(t, wt, rel); got != want {
			t.Errorf("%s = %q, want %q", rel, got, want)
		}
	}
}

func TestUpWorktreeIncludeUnreadableFileWarns(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs permissions that stop a read")
	}
	src, wt := includeRepo(t, "*.sec\n", "*.sec\n")
	testutil.Write(t, src, "a.sec", "x\n")
	testutil.Write(t, src, "b.sec", "y\n")
	if err := os.Chmod(filepath.Join(src, "a.sec"), 0); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 0 || !strings.Contains(errs, "a.sec") || !strings.Contains(errs, "not copying it") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if !exists(t, wt, "b.sec") || exists(t, wt, "a.sec") {
		t.Error("want b.sec copied and a.sec not")
	}
}
