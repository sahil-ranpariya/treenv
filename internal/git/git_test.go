package git

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func TestParsePorcelain(t *testing.T) {
	out := "worktree /r\nHEAD aaa\nbranch refs/heads/main\n\nworktree /r.treenv/feature-x\nHEAD bbb\nbranch refs/heads/feature/x\n\nworktree /d\nHEAD ccc\ndetached\n\nworktree /b.git\nbare\n"
	w := ParsePorcelain(out)
	if len(w) != 4 {
		t.Fatalf("got %d entries: %+v", len(w), w)
	}
	if w[0].Path != filepath.FromSlash("/r") || w[0].Branch != "main" {
		t.Errorf("w[0] = %+v", w[0])
	}
	if w[1].Branch != "feature/x" {
		t.Errorf("w[1].Branch = %q", w[1].Branch)
	}
	if !w[2].Detached || w[2].Branch != "" {
		t.Errorf("w[2] = %+v", w[2])
	}
	if !w[3].Bare {
		t.Errorf("w[3] = %+v", w[3])
	}
}

func TestListLockedPrunable(t *testing.T) {
	r := testutil.Repo(t)
	home := filepath.Dir(r)
	for _, b := range []string{"plain", "locked", "reason", "gone"} {
		testutil.Git(t, r, "worktree", "add", "-b", b, filepath.Join(home, b))
	}
	testutil.Git(t, r, "worktree", "lock", filepath.Join(home, "locked"))
	testutil.Git(t, r, "worktree", "lock", "--reason", "usb disk\nworktree /forged", filepath.Join(home, "reason"))
	if err := os.RemoveAll(filepath.Join(home, "gone")); err != nil {
		t.Fatal(err)
	}
	ws, err := List(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 5 {
		t.Fatalf("got %d worktrees: %+v", len(ws), ws)
	}
	for _, w := range ws {
		if want := w.Branch == "locked" || w.Branch == "reason"; w.Locked != want {
			t.Errorf("%s: Locked = %v, want %v", w.Branch, w.Locked, want)
		}
		if want := w.Branch == "gone"; w.Prunable != want {
			t.Errorf("%s: Prunable = %v, want %v", w.Branch, w.Prunable, want)
		}
	}
}

// Git hooks export these; with them set, git answers for that repository instead of dir's.
func TestRunIgnoresRepoEnv(t *testing.T) {
	r, other := testutil.Repo(t), testutil.Repo(t)
	for k, v := range map[string]string{
		"GIT_DIR":        filepath.Join(other, ".git"),
		"GIT_WORK_TREE":  other,
		"GIT_INDEX_FILE": filepath.Join(other, "no-index"),
		"GIT_COMMON_DIR": filepath.Join(other, ".git"),
	} {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, v)
			if top, err := Toplevel(r); err != nil || top != r {
				t.Errorf("Toplevel = %q, %v; want %q", top, err, r)
			}
			if c, err := CommonDir(r); err != nil || c != filepath.Join(r, ".git") {
				t.Errorf("CommonDir = %q, %v", c, err)
			}
			if dirty, err := Dirty(r); err != nil || dirty {
				t.Errorf("Dirty = %v, %v; want clean", dirty, err)
			}
		})
	}
}

func TestRepoNameAndHome(t *testing.T) {
	for in, want := range map[string]string{
		"/x/myapp/.git":  "myapp",
		"/x/myapp.git":   "myapp",
		"/x/myapp/.bare": "myapp",
	} {
		if got := RepoName(filepath.FromSlash(in)); got != want {
			t.Errorf("RepoName(%q) = %q, want %q", in, got, want)
		}
	}
	got := WorktreeHome(filepath.FromSlash("/x/myapp/.git"))
	if want := filepath.FromSlash("/x/myapp.treenv"); got != want {
		t.Errorf("WorktreeHome = %q, want %q", got, want)
	}
	got = WorktreeHome(filepath.FromSlash("/x/myapp.git"))
	if want := filepath.FromSlash("/x/myapp.treenv"); got != want {
		t.Errorf("WorktreeHome(bare) = %q, want %q", got, want)
	}
}

func TestSourceFromLinkedWorktree(t *testing.T) {
	r := testutil.Repo(t)
	wt := filepath.Join(filepath.Dir(r), "wt")
	testutil.Git(t, r, "worktree", "add", "-b", "feat", wt)
	s, err := Source(wt)
	if err != nil {
		t.Fatal(err)
	}
	if s.Path != r || s.Branch != "main" {
		t.Errorf("Source = %+v, want path %s on main", s, r)
	}
}

func TestSourceBareLayout(t *testing.T) {
	r := testutil.Repo(t)
	app := filepath.Join(filepath.Dir(r), "app")
	if err := os.Mkdir(app, 0o755); err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(app, ".bare")
	testutil.Git(t, r, "clone", "--bare", r, bare)
	feat, main := filepath.Join(app, "feat"), filepath.Join(app, "main")
	testutil.Git(t, bare, "worktree", "add", "-b", "feat", feat, "main")
	testutil.Git(t, bare, "worktree", "add", main, "main")
	s, err := Source(feat)
	if err != nil {
		t.Fatal(err)
	}
	if s.Path != main {
		t.Errorf("Source.Path = %q, want %q", s.Path, main)
	}
}

func TestSourceFallsBackToFirstNonBare(t *testing.T) {
	r := testutil.Repo(t)
	testutil.Git(t, r, "branch", "-m", "trunk")
	s, err := Source(r)
	if err != nil {
		t.Fatal(err)
	}
	if s.Path != r || s.Branch != "trunk" {
		t.Errorf("Source = %+v", s)
	}
}

func TestSourceNone(t *testing.T) {
	r := testutil.Repo(t)
	bare := filepath.Join(filepath.Dir(r), "b.git")
	testutil.Git(t, r, "clone", "--bare", r, bare)
	if _, err := Source(bare); err != ErrNoSource {
		t.Errorf("err = %v, want ErrNoSource", err)
	}
}

func TestDefaultBranchFromOrigin(t *testing.T) {
	r := testutil.Repo(t)
	testutil.Git(t, r, "branch", "-m", "develop")
	clone := filepath.Join(filepath.Dir(r), "clone")
	testutil.Git(t, r, "clone", r, clone)
	if got := DefaultBranch(clone); got != "develop" {
		t.Errorf("DefaultBranch = %q, want develop", got)
	}
}

func TestDefaultBranchLocalFallbacks(t *testing.T) {
	r := testutil.Repo(t)
	if got := DefaultBranch(r); got != "main" {
		t.Errorf("got %q, want main", got)
	}
	testutil.Git(t, r, "branch", "-m", "master")
	if got := DefaultBranch(r); got != "master" {
		t.Errorf("got %q, want master", got)
	}
	testutil.Git(t, r, "branch", "-m", "trunk")
	if got := DefaultBranch(r); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestLsFilesTrackedIgnored(t *testing.T) {
	r := testutil.Repo(t)
	testutil.Write(t, r, ".gitignore", ".env\n")
	testutil.Write(t, r, "sub/.env", "A=1\n")
	testutil.Write(t, r, "sub/tracked.txt", "x\n")
	testutil.Commit(t, r, "more")

	got, err := LsFiles(r, "--others", "--ignored", "--exclude-standard")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "sub/.env" {
		t.Errorf("LsFiles ignored = %q", got)
	}
	if !IsTracked(r, "sub/tracked.txt") || IsTracked(r, "sub/.env") {
		t.Error("IsTracked wrong")
	}
	if !IsIgnored(r, "sub/.env") || IsIgnored(r, "sub/tracked.txt") {
		t.Error("IsIgnored wrong")
	}
}

func TestToplevelAndCommonDir(t *testing.T) {
	r := testutil.Repo(t)
	wt := filepath.Join(filepath.Dir(r), "wt")
	testutil.Git(t, r, "worktree", "add", "-b", "feat", wt)
	if top, err := Toplevel(wt); err != nil || top != wt {
		t.Errorf("Toplevel = %q, %v", top, err)
	}
	cd, err := CommonDir(wt)
	if err != nil || cd != filepath.Join(r, ".git") {
		t.Errorf("CommonDir = %q, %v", cd, err)
	}
	if RepoName(cd) != "repo" {
		t.Errorf("RepoName = %q", RepoName(cd))
	}
}

func TestDirtyUntrackedWithShowUntrackedNo(t *testing.T) {
	repo := testutil.Repo(t)
	testutil.Git(t, repo, "config", "status.showUntrackedFiles", "no")
	if d, err := Dirty(repo); err != nil || d {
		t.Fatalf("clean repo: dirty=%v err=%v", d, err)
	}
	testutil.Write(t, repo, "notes.txt", "x\n")
	if d, err := Dirty(repo); err != nil || !d {
		t.Errorf("untracked file: dirty=%v err=%v, want true", d, err)
	}
}

// A committed folder named ":x" must not be checked as "x" (pathspec magic), nor "*" match as a glob:
// writeChanged trusts IsTracked to refuse tracked files.
func TestTrackedIgnoredAreLiteral(t *testing.T) {
	r := testutil.Repo(t)
	testutil.Write(t, r, ".gitignore", "/dist/\n")
	testutil.Write(t, r, "x/f", "1\n")
	testutil.Commit(t, r, "x")
	if IsTracked(r, ":x/f") || IsTracked(r, "x/*") || !IsTracked(r, "x/f") {
		t.Errorf("IsTracked :x/f=%v x/*=%v x/f=%v", IsTracked(r, ":x/f"), IsTracked(r, "x/*"), IsTracked(r, "x/f"))
	}
	// On macOS and Windows "X/F" opens the tracked "x/f", so it must count as tracked.
	if !IsTracked(r, "X/F") {
		t.Error("IsTracked is case-sensitive")
	}
	if IsIgnored(r, ":dist/a") || !IsIgnored(r, "dist/a") {
		t.Errorf("IsIgnored :dist/a=%v dist/a=%v", IsIgnored(r, ":dist/a"), IsIgnored(r, "dist/a"))
	}
}
