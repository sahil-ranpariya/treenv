package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func TestUnsaved(t *testing.T) {
	const (
		lost   = "commits that only its own reflog still holds"
		busy   = "a git operation is in progress"
		hidden = "git is told to ignore changes to some tracked files (assume-unchanged or skip-worktree)"
		filter = "tracked files go through a git filter, which can hide changes"
	)
	// fails runs a git command that stops with a conflict.
	fails := func(t *testing.T, dir string, args ...string) {
		t.Helper()
		if _, err := Run(dir, args...); err == nil {
			t.Fatalf("git %v was expected to conflict", args)
		}
	}
	conflict := func(t *testing.T, r, wt string) {
		commitFile(t, r, "a", "main\n")
		commitFile(t, wt, "a", "feat\n")
	}
	for _, tc := range []struct {
		name string
		do   func(t *testing.T, r, wt string)
		want string
	}{
		{"clean", func(t *testing.T, r, wt string) {}, ""},
		{"ignored file", func(t *testing.T, r, wt string) {
			testutil.Write(t, r, ".git/info/exclude", "x\n")
			testutil.Write(t, wt, "x", "")
		}, ""},
		{"edited", func(t *testing.T, r, wt string) { testutil.Write(t, wt, "a", "edit\n") }, "uncommitted changes"},
		{"untracked, hidden by config", func(t *testing.T, r, wt string) {
			testutil.Git(t, r, "config", "status.showUntrackedFiles", "no")
			testutil.Write(t, wt, "new", "")
		}, "uncommitted changes"},
		{"faulty fsmonitor", func(t *testing.T, r, wt string) {
			if runtime.GOOS == "windows" {
				t.Skip("the hook is a sh script")
			}
			hook := filepath.Join(t.TempDir(), "hook")
			if err := os.WriteFile(hook, []byte("#!/bin/sh\nprintf 'token\\0'\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			testutil.Git(t, r, "config", "core.fsmonitor", hook)
			testutil.Git(t, wt, "update-index", "--fsmonitor")
			testutil.Git(t, wt, "status")
			testutil.Write(t, wt, "a", "edit\n")
			if out := testutil.Git(t, wt, "status", "--porcelain"); out != "" {
				t.Fatalf("the hook was meant to hide the edit: %s", out)
			}
		}, "uncommitted changes"},
		{"assume-unchanged", func(t *testing.T, r, wt string) { testutil.Git(t, wt, "update-index", "--assume-unchanged", "a") }, hidden},
		{"skip-worktree", func(t *testing.T, r, wt string) { testutil.Git(t, wt, "update-index", "--skip-worktree", "a") }, hidden},
		{"sparse checkout", func(t *testing.T, r, wt string) {
			testutil.Git(t, wt, "update-index", "--skip-worktree", "a")
			os.Remove(filepath.Join(wt, "a"))
		}, ""},
		{"filter", func(t *testing.T, r, wt string) { commitFile(t, wt, ".gitattributes", "a filter=strip\n") }, filter},
		{"lfs and no filter", func(t *testing.T, r, wt string) {
			commitFile(t, wt, ".gitattributes", "a filter=lfs\nREADME.md -filter\n")
		}, ""},
		{"merge", func(t *testing.T, r, wt string) {
			conflict(t, r, wt)
			fails(t, wt, "merge", "main")
		}, busy},
		{"rebase", func(t *testing.T, r, wt string) {
			conflict(t, r, wt)
			fails(t, wt, "rebase", "main")
		}, busy},
		{"cherry-pick", func(t *testing.T, r, wt string) {
			conflict(t, r, wt)
			fails(t, wt, "cherry-pick", "main")
			testutil.Git(t, wt, "checkout", "--ours", "a")
			testutil.Git(t, wt, "add", "a")
		}, busy},
		{"several cherry-picks", func(t *testing.T, r, wt string) {
			conflict(t, r, wt)
			commitFile(t, r, "b", "")
			fails(t, wt, "cherry-pick", "main~1", "main")
		}, busy},
		{"bisect", func(t *testing.T, r, wt string) { testutil.Git(t, wt, "bisect", "start") }, busy},
		{"notes merge", func(t *testing.T, r, wt string) { notesMerge(t, wt) }, busy},
		{"aborted notes merge", func(t *testing.T, r, wt string) {
			notesMerge(t, wt)
			testutil.Git(t, wt, "notes", "merge", "--abort")
		}, ""},
		{"commit on a detached HEAD", func(t *testing.T, r, wt string) { detachedCommit(t, wt) }, lost},
		{"the same, kept by a branch", func(t *testing.T, r, wt string) {
			testutil.Git(t, wt, "branch", "keep", detachedCommit(t, wt))
		}, ""},
		{"commit on a deleted branch", func(t *testing.T, r, wt string) {
			testutil.Git(t, wt, "checkout", "-b", "tmp")
			commitFile(t, wt, "a", "tmp\n")
			testutil.Git(t, wt, "checkout", "feat")
			testutil.Git(t, wt, "branch", "-D", "tmp")
		}, lost},
		{"amended and rebased", func(t *testing.T, r, wt string) { // the old commits are in the branch's reflog
			commitFile(t, wt, "b", "one\n")
			testutil.Git(t, wt, "commit", "--amend", "-m", "again")
			commitFile(t, r, "c", "main\n")
			testutil.Git(t, wt, "rebase", "main")
		}, ""},
		{"a ref of its own", func(t *testing.T, r, wt string) { testutil.Git(t, wt, "update-ref", "refs/worktree/x", "HEAD") }, "has refs of its own (refs/worktree)"},
		{"another worktree's ref", func(t *testing.T, r, wt string) { testutil.Git(t, r, "update-ref", "refs/worktree/x", "HEAD") }, ""},
		{"submodule", func(t *testing.T, r, wt string) {
			testutil.Git(t, wt, "-c", "protocol.file.allow=always", "submodule", "add", testutil.Repo(t), "sub")
			testutil.Commit(t, wt, "sub")
		}, "has submodules"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := testutil.Repo(t)
			commitFile(t, r, "a", "a\n")
			wt := filepath.Join(filepath.Dir(r), "wt")
			testutil.Git(t, r, "worktree", "add", "-b", "feat", wt)
			tc.do(t, r, wt)
			if got, err := Unsaved(wt); err != nil || got != tc.want {
				t.Errorf("Unsaved = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

// detachedCommit commits without a branch, goes back to feat and returns the commit.
func detachedCommit(t *testing.T, wt string) string {
	t.Helper()
	testutil.Git(t, wt, "checkout", "--detach")
	commitFile(t, wt, "a", "detached\n")
	hash := testutil.Git(t, wt, "rev-parse", "HEAD")
	testutil.Git(t, wt, "checkout", "feat")
	return hash
}

func notesMerge(t *testing.T, wt string) {
	t.Helper()
	testutil.Git(t, wt, "notes", "add", "-m", "one")
	testutil.Git(t, wt, "notes", "--ref=other", "add", "-m", "two")
	if _, err := Run(wt, "notes", "merge", "other"); err == nil {
		t.Fatal("the notes merge was expected to conflict")
	}
}

func TestUnsavedReftableCherryPick(t *testing.T) {
	r := filepath.Join(t.TempDir(), "r")
	if out, err := exec.Command("git", "init", "-b", "main", "--ref-format=reftable", r).CombinedOutput(); err != nil {
		t.Skipf("this git has no reftable: %s", out)
	}
	commitFile(t, r, "a", "a\n")
	testutil.Git(t, r, "checkout", "-b", "feat")
	commitFile(t, r, "a", "feat\n")
	testutil.Git(t, r, "checkout", "main")
	commitFile(t, r, "a", "main\n")
	if _, err := Run(r, "cherry-pick", "feat"); err == nil {
		t.Fatal("the cherry-pick was expected to conflict")
	}
	testutil.Git(t, r, "checkout", "--ours", "a")
	testutil.Git(t, r, "add", "a")
	if got, err := Unsaved(r); err != nil || got != "a git operation is in progress" {
		t.Errorf("Unsaved = %q, %v", got, err)
	}
}

func TestUnsavedErrorIsNotClean(t *testing.T) {
	if got, err := Unsaved(t.TempDir()); err == nil {
		t.Errorf("outside a repository: %q, no error", got)
	}
}
