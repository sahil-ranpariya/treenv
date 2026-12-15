package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/install"
	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

// installedSource is a main checkout with a lockfile and a workspace link, installed by treenv.
func installedSource(t *testing.T) (src, sd string) {
	t.Helper()
	src, _, _ = setupRepo(t)
	testutil.FakeTool(t, "npm", "installed")
	testutil.Write(t, src, ".gitignore", "/.env\n/apps/web/.env\n/installed\nnode_modules/\n")
	testutil.Write(t, src, "package-lock.json", "{}\n")
	testutil.Write(t, src, "apps/web/package.json", "{}\n")
	testutil.Commit(t, src, "lockfile")
	testutil.Write(t, src, "node_modules/left-pad/index.js", "pad")
	if err := os.MkdirAll(filepath.Join(src, "node_modules", "@app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "..", "apps", "web"), filepath.Join(src, "node_modules", "@app", "web")); err != nil {
		t.Skip("no symlinks here: ", err)
	}
	sd = t.TempDir()
	mustUp(t, src, sd)
	return src, sd
}

func newFast(t *testing.T, src, sd string) (wt, stdout, stderr string) {
	t.Helper()
	code, stdout, stderr := runCmd(t, src, sd, "new", "fast")
	if code != 0 {
		t.Fatalf("new: exit %d: %s", code, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	return lines[len(lines)-1], stdout, stderr
}

// Runs on every filesystem: the clone itself is replaced, so this covers what up hands to install.
func TestNewSeedsInstallsFromTheSource(t *testing.T) {
	src, sd := installedSource(t)
	var from []string
	old := install.CloneTree
	install.CloneTree = func(s, d string) error {
		from = append(from, s)
		return os.MkdirAll(d, 0o755)
	}
	t.Cleanup(func() { install.CloneTree = old })

	wt, stdout, stderr := newFast(t, src, sd)

	want := filepath.Join(src, "node_modules")
	// SameFile: git may spell the same folder differently (macOS /private, Windows short names).
	same := func(a, b string) bool {
		x, errA := os.Stat(a)
		y, errB := os.Stat(b)
		return errA == nil && errB == nil && os.SameFile(x, y)
	}
	if len(from) != 1 || !same(from[0], want) {
		t.Fatalf("cloned from %v, want %s; stderr: %s", from, want, stderr)
	}
	if exists(t, wt, "installed") {
		t.Error("installed although node_modules were cloned")
	}
	if !strings.Contains(stderr, "cloned from the main checkout") || strings.Contains(stdout, "cloned") {
		t.Errorf("the message belongs on stderr only\nstdout: %s\nstderr: %s", stdout, stderr)
	}
	if st := testutil.Git(t, wt, "status", "--porcelain"); st != "" {
		t.Errorf("git status:\n%s", st)
	}
}

// The real clone; it needs APFS, Btrfs or XFS.
func TestNewClonesNodeModulesFromSource(t *testing.T) {
	src, sd := installedSource(t)
	wt, _, stderr := newFast(t, src, sd)
	if !strings.Contains(stderr, "cloned") && os.Getenv("TREENV_REQUIRE_CLONE") == "" {
		t.Skip("no copy-on-write here")
	}
	if got := readFile(t, wt, "node_modules/left-pad/index.js"); got != "pad" || exists(t, wt, "installed") {
		t.Fatalf("index.js=%q; stderr: %s", got, stderr)
	}
	// The workspace link must lead into the new worktree, not back into the main checkout.
	link, err := filepath.EvalSymlinks(filepath.Join(wt, "node_modules", "@app", "web"))
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(filepath.Join(wt, "apps", "web"))
	if err != nil || link != real {
		t.Errorf("@app/web -> %s, want %s (%v)", link, real, err)
	}
}
