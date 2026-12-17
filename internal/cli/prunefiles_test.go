package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/compose"
	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

// disposableFixture is a repo whose worktree tracks the given files and ignores everything else.
func disposableFixture(t *testing.T, tracked ...string) (src, wt string) {
	t.Helper()
	src = testutil.Repo(t)
	for _, rel := range append(tracked, "tracked") {
		testutil.Write(t, src, rel, "x\n")
	}
	testutil.Commit(t, src, "files")
	testutil.Write(t, src, ".git/info/exclude", "*\n")
	wt = filepath.Join(filepath.Dir(src), "wt")
	testutil.Git(t, src, "worktree", "add", "-b", "feat", wt)
	return src, wt
}

func wantBlockers(t *testing.T, wt, src, why string, paths ...string) {
	t.Helper()
	w, ps, err := blockers(wt, src, &written{files: map[string]string{"mine": hashOf([]byte("treenv\n"))}})
	if err != nil {
		t.Fatal(err)
	}
	if why == "" && w != "" || why != "" && !strings.Contains(w, why) || !slices.Equal(ps, paths) {
		t.Errorf("blockers = %q, %q; want %q, %q", w, ps, why, paths)
	}
}

func TestDisposableFiles(t *testing.T) {
	src, wt := disposableFixture(t, "go.mod", "web/package.json", "py/setup.py", "rs/Cargo.toml", "php/composer.json", "data/x")
	wantBlockers(t, wt, src, "")
	for _, rel := range []string{
		"node_modules/a/b.js", "deep/er/.venv/lib/x.py", "__pycache__/x", ".pytest_cache/x", ".mypy_cache/x", ".ruff_cache/x",
		".tox/x", ".gradle/x", ".next/x", ".nuxt/x", ".svelte-kit/x", ".turbo/x", ".parcel-cache/x", ".vite/x",
		"vendor/a/b.go", "php/vendor/a", "rs/target/debug/x", "web/dist/x", "web/coverage/x", "py/htmlcov/x", "py/p.egg-info/x", "py/src/p.egg-info/x",
		".DS_Store", "web/Thumbs.db", "web/a.tsbuildinfo", ".eslintcache", "web/a.pyc", "py/.coverage",
	} {
		testutil.Write(t, wt, rel, "x\n")
	}
	testutil.Write(t, wt, compose.OverrideFile, compose.OverrideHeader+"services: {}\n")
	testutil.Write(t, wt, "mine", "treenv\n")
	testutil.Write(t, src, "sub/copy", "same\n")
	testutil.Write(t, wt, "sub/copy", "same\n")
	wantBlockers(t, wt, src, "")

	for _, rel := range []string{"data.db", "build/x", "out/x", ".cache/x", "data/vendor/x.csv", "target/x", "dist/x", "coverage",
		"py/coverage/x", "web/p.egg-info/x", "src/p.egg-info/x", "web/node_modules.db", "notes/deep/a", "notes/b", ".venv/var/app-instance/app.sqlite"} {
		testutil.Write(t, wt, rel, "precious\n")
	}
	testutil.Write(t, wt, "web/"+compose.OverrideFile, "mine\n")
	testutil.Write(t, wt, "mine", "treenv, edited\n")
	testutil.Write(t, wt, "sub/copy", "sane\n")
	want := []string{".cache/", ".venv/", "build/", "coverage", "data/vendor/", "data.db", "dist/", "mine",
		"notes/", "out/", "py/coverage/", "src/", "sub/", "target/", "web/.treenv.compose.yaml", "web/node_modules.db", "web/p.egg-info/"}
	if runtime.GOOS != "windows" { // which allows no ":" in names
		testutil.Write(t, wt, ":x/y", "precious\n")
		want = slices.Insert(want, 2, ":x/")
	}
	wantBlockers(t, wt, src, "", want...)
}

func TestDisposableSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need a privilege")
	}
	src, wt := disposableFixture(t, "web/package.json")
	out := t.TempDir()
	testutil.Write(t, out, "keep.db", "x\n")
	link := func(to, from string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(from), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, from); err != nil {
			t.Fatal(err)
		}
	}
	link(out, filepath.Join(wt, "node_modules"))
	link(out, filepath.Join(wt, "web", "dist"))
	wantBlockers(t, wt, src, "") // never followed: keep.db isn't looked at
	link(out, filepath.Join(wt, "dist"))
	link(filepath.Join(out, "keep.db"), filepath.Join(wt, "db"))
	wantBlockers(t, wt, src, "", "db", "dist")
	os.Remove(filepath.Join(wt, "db"))
	os.Remove(filepath.Join(wt, "dist"))

	// The source's "copy" is this very file, seen through a linked folder.
	testutil.Write(t, wt, "data/app.db", "only copy\n")
	link(filepath.Join(wt, "data"), filepath.Join(src, "data"))
	wantBlockers(t, wt, src, "", "data/")
	// Nor does a second copy inside this worktree count: both go together.
	testutil.Write(t, wt, "backup/app.db", "only copy\n")
	os.Remove(filepath.Join(src, "data"))
	link(filepath.Join(wt, "backup"), filepath.Join(src, "data"))
	wantBlockers(t, wt, src, "", "backup/", "data/")
}

func TestDisposableNestedRepo(t *testing.T) {
	for _, rel := range []string{"ig/n", "web/n", "node_modules/n"} {
		src, wt := disposableFixture(t, "web/package.json")
		testutil.Write(t, wt, rel+"/a", "x\n")
		testutil.Git(t, filepath.Join(wt, filepath.FromSlash(rel)), "init")
		wantBlockers(t, wt, src, "holds another git repository: "+rel+"/.git")
	}
	src, wt := disposableFixture(t)
	testutil.Write(t, wt, "node_modules/n/.GIT", "gitdir: elsewhere\n")
	wantBlockers(t, wt, src, "holds another git repository")
}

func TestDisposableFolderPermissions(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs unix permissions that apply to this user")
	}
	for perm, why := range map[os.FileMode]string{0o555: "no permission to delete what is in node_modules/a", 0: "no permission"} {
		src, wt := disposableFixture(t)
		testutil.Write(t, wt, "node_modules/a/x", "x\n")
		dir := filepath.Join(wt, "node_modules", "a")
		if err := os.Chmod(dir, perm); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(dir, 0o755) })
		wantBlockers(t, wt, src, why)
	}
}

// A bind mount is on the same device as the folder around it. It is made in a namespace of its own.
func TestDisposableBindMount(t *testing.T) {
	if os.Getenv("TREENV_TEST_MOUNT") != "" {
		wantBlockers(t, os.Getenv("TREENV_TEST_MOUNT"), t.TempDir(), "is a mount")
		return
	}
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	_, wt := disposableFixture(t)
	at := filepath.Join(wt, "node_modules", "a b")
	if err := os.MkdirAll(at, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("unshare", "-rm", "mount", "--bind", t.TempDir(), at).CombinedOutput(); err != nil {
		t.Skipf("can't bind mount: %s", out)
	}
	cmd := exec.Command("unshare", "-rm", "sh", "-c", `mount --bind "$1" "$2" && exec "$3" -test.run='^TestDisposableBindMount$'`,
		"sh", t.TempDir(), at, os.Args[0])
	cmd.Env = append(os.Environ(), "TREENV_TEST_MOUNT="+wt)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
