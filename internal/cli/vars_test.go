package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

const varsBlock = "# >>> treenv\nTREENV_SLOT=1\nTREENV_NAME=feat-x\n# <<< treenv\n"

// varsRepo commits tracked, ignores and writes ignored in the source, and adds a worktree on feat/x.
func varsRepo(t *testing.T, tracked, ignored map[string]string) (src, wt string) {
	t.Helper()
	src = testutil.Repo(t)
	for rel, c := range tracked {
		testutil.Write(t, src, rel, c)
	}
	if len(tracked) > 0 {
		testutil.Commit(t, src, "tracked")
	}
	testutil.Write(t, src, ".gitignore", "/.env\n/.env.local\n/apps/.env\n")
	testutil.Commit(t, src, "ignore")
	for rel, c := range ignored {
		testutil.Write(t, src, rel, c)
	}
	wt = filepath.Join(filepath.Dir(src), "wt")
	testutil.Git(t, src, "worktree", "add", "-b", "feat/x", wt)
	return src, wt
}

func TestUpWritesWorktreeVars(t *testing.T) {
	tests := []struct {
		name             string
		tracked, ignored map[string]string
		want             map[string]string // content afterwards; "" = must not exist
		warn             string
	}{
		{name: "ignored .env gets a block",
			ignored: map[string]string{".env": "A=1\n"},
			want:    map[string]string{".env": "A=1\n\n" + varsBlock, ".env.local": ""}},
		{name: "a default above its first use is rewritten in place",
			ignored: map[string]string{".env": "TREENV_NAME=main\nREDIS_PREFIX=${TREENV_NAME}\n"},
			want:    map[string]string{".env": "TREENV_NAME=feat-x\nREDIS_PREFIX=${TREENV_NAME}\n\n# >>> treenv\nTREENV_SLOT=1\n# <<< treenv\n"}},
		{name: "no root .env: none is created",
			ignored: map[string]string{"apps/.env": "A=1\n"},
			want:    map[string]string{".env": "", ".env.local": "", "apps/.env": "A=1\n"}},
		{name: "committed .env",
			tracked: map[string]string{".env": "A=1\n"},
			want:    map[string]string{".env": "A=1\n", ".env.local": varsBlock}},
		{name: ".env and .env.local committed",
			tracked: map[string]string{".env": "A=1\n", ".env.local": "B=2\n"},
			want:    map[string]string{".env": "A=1\n", ".env.local": "B=2\n"},
			warn:    ".env.local is committed; TREENV_SLOT and TREENV_NAME not written"},
		{name: "skip_keys",
			tracked: map[string]string{".treenv.toml": "[ports]\nskip_keys = [\"TREENV_NAME\"]\n"},
			ignored: map[string]string{".env": "TREENV_NAME=main\n"},
			want:    map[string]string{".env": "TREENV_NAME=main\n\n# >>> treenv\nTREENV_SLOT=1\n# <<< treenv\n"}},
		{name: "both skipped",
			tracked: map[string]string{".env": "A=1\n", ".treenv.toml": "[ports]\nskip_keys = [\"TREENV_NAME\", \"TREENV_SLOT\"]\n"},
			want:    map[string]string{".env.local": ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, wt := varsRepo(t, tt.tracked, tt.ignored)
			sd := t.TempDir()
			for run := 1; run <= 2; run++ { // a re-run changes nothing
				code, _, errs := runCmd(t, wt, sd, "up")
				if code != 0 || !strings.Contains(errs, tt.warn) {
					t.Fatalf("up %d: exit %d: %s", run, code, errs)
				}
				for rel, want := range tt.want {
					if want == "" {
						if exists(t, wt, rel) {
							t.Errorf("up %d: %s exists:\n%s", run, rel, readFile(t, wt, rel))
						}
					} else if got := readFile(t, wt, rel); got != want {
						t.Errorf("up %d: %s = %q, want %q", run, rel, got, want)
					}
				}
			}
			if st := testutil.Git(t, wt, "status", "--porcelain"); st != "" {
				t.Errorf("git status:\n%s", st)
			}
		})
	}
}

func TestUpWorktreeVarsFollowTheBranch(t *testing.T) {
	src, wt := varsRepo(t, nil, map[string]string{".env": "TREENV_NAME=main\n"})
	sd := t.TempDir()
	mustUp(t, wt, sd)
	mustUp(t, src, sd) // the source keeps its own default
	if got := readFile(t, src, ".env"); got != "TREENV_NAME=main\n" {
		t.Errorf("source .env = %q", got)
	}
	testutil.Git(t, wt, "checkout", "-b", "fix/y")
	mustUp(t, wt, sd)
	wantEnv(t, wt, ".env", map[string]string{"TREENV_NAME": "fix-y", "TREENV_SLOT": "1"})
	testutil.Git(t, wt, "checkout", "--detach")
	mustUp(t, wt, sd)
	wantEnv(t, wt, ".env", map[string]string{"TREENV_NAME": "wt-1"})
}

// Compose isolation creates a folder's .env: the first up must already name the worktree in it.
func TestUpWritesWorktreeVarsIntoComposeEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake docker is a sh script")
	}
	fakeDocker(t, configFakeDocker)
	_, wt := varsRepo(t, map[string]string{"compose.yaml": "services: {}\n"}, nil)
	mustUp(t, wt, t.TempDir())
	wantEnv(t, wt, ".env", map[string]string{"TREENV_NAME": "feat-x", "TREENV_SLOT": "1"})
}

func TestUpWorktreeVarsSkipNonFiles(t *testing.T) {
	// A virtualenv folder named .env.
	_, wt := varsRepo(t, nil, nil)
	testutil.Write(t, wt, ".env/pyvenv.cfg", "home = /usr\n")
	mustUp(t, wt, t.TempDir())

	if runtime.GOOS == "windows" {
		return
	}
	// A .env linked to the main checkout's must not be written through.
	src, wt2 := varsRepo(t, nil, map[string]string{".env": "A=1\n"})
	if err := os.Symlink(filepath.Join(src, ".env"), filepath.Join(wt2, ".env")); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runCmd(t, wt2, t.TempDir(), "up")
	if code != 0 || !strings.Contains(errs, ".env is not a regular file; TREENV_SLOT and TREENV_NAME not written") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if got := readFile(t, src, ".env"); got != "A=1\n" {
		t.Errorf("source .env = %q", got)
	}
}

// Repos without ports got no .env.local before: a .gitignore that un-ignores it must not fail `up`.
func TestUpWorktreeVarsVisibleFileWarns(t *testing.T) {
	src := testutil.Repo(t)
	testutil.Write(t, src, ".env", "A=1\n")
	testutil.Write(t, src, ".gitignore", "!/.env.local\n")
	testutil.Commit(t, src, "tracked env")
	wt := filepath.Join(filepath.Dir(src), "wt")
	testutil.Git(t, src, "worktree", "add", "-b", "feat", wt)
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 0 || !strings.Contains(errs, ".env.local would be visible to git") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if exists(t, wt, ".env.local") {
		t.Error(".env.local written")
	}
}

// A read-only .env (mode 0400, copied as such) must not fail `up` over two optional variables.
func TestUpWorktreeVarsReadOnlyEnvWarns(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs permissions that stop a write")
	}
	src, wt := varsRepo(t, nil, map[string]string{".env": "A=1\n"})
	if err := os.Chmod(filepath.Join(src, ".env"), 0o400); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 0 || !strings.Contains(errs, "TREENV_SLOT and TREENV_NAME not written") {
		t.Fatalf("exit %d: %s", code, errs)
	}
}

// Some tools lay out detached worktrees as <id>/<repo>: equal folder names must not share a prefix.
func TestUpWorktreeVarsDetachedSameFolderName(t *testing.T) {
	src, _ := varsRepo(t, nil, map[string]string{".env": "TREENV_NAME=main\n"})
	sd := t.TempDir()
	for i, id := range []string{"a", "b"} {
		wt := filepath.Join(filepath.Dir(src), id, "repo")
		testutil.Git(t, src, "worktree", "add", "--detach", wt)
		for run := 0; run < 2; run++ { // the slot, and so the name, is stable
			mustUp(t, wt, sd)
			wantEnv(t, wt, ".env", map[string]string{"TREENV_NAME": fmt.Sprintf("repo-%d", i+1)})
		}
	}
}
