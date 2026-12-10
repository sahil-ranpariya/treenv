package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func TestAddWorktreeNewExistingRemote(t *testing.T) {
	r := testutil.Repo(t)
	tmp := filepath.Dir(r)

	// new branch from HEAD
	p1 := filepath.Join(tmp, "wt-new")
	if err := AddWorktree(r, p1, "feat-new", ""); err != nil {
		t.Fatal(err)
	}
	if got := testutil.Git(t, p1, "rev-parse", "--abbrev-ref", "HEAD"); got != "feat-new" {
		t.Fatalf("new: HEAD = %q", got)
	}

	// existing local branch
	testutil.Git(t, r, "branch", "local-x")
	p2 := filepath.Join(tmp, "wt-local")
	if err := AddWorktree(r, p2, "local-x", ""); err != nil {
		t.Fatal(err)
	}
	if got := testutil.Git(t, p2, "rev-parse", "--abbrev-ref", "HEAD"); got != "local-x" {
		t.Fatalf("local: HEAD = %q", got)
	}

	// remote-only branch
	origin := filepath.Join(tmp, "origin.git")
	testutil.Git(t, tmp, "clone", "--bare", r, origin)
	testutil.Git(t, r, "branch", "remote-x")
	testutil.Git(t, r, "push", origin, "remote-x")
	clone := filepath.Join(tmp, "clone")
	testutil.Git(t, tmp, "clone", origin, clone)
	p3 := filepath.Join(tmp, "wt-remote")
	if err := AddWorktree(clone, p3, "remote-x", ""); err != nil {
		t.Fatal(err)
	}
	if got := testutil.Git(t, p3, "rev-parse", "--abbrev-ref", "remote-x@{upstream}"); got != "origin/remote-x" {
		t.Fatalf("remote: upstream = %q", got)
	}

	// existing path
	err := AddWorktree(r, r, "another", "")
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("existing path: err = %v", err)
	}
}

func TestDirtyAndExclude(t *testing.T) {
	r := testutil.Repo(t)
	dirty := func() bool {
		d, err := Dirty(r)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if dirty() {
		t.Fatal("clean repo reported dirty")
	}
	testutil.Write(t, r, "scratch.txt", "x")
	if !dirty() {
		t.Fatal("untracked file not reported dirty")
	}
	for i := 0; i < 2; i++ {
		if err := AddExclude(r, "/scratch.txt"); err != nil {
			t.Fatal(err)
		}
	}
	if dirty() {
		t.Fatal("excluded file still dirty")
	}
	b, err := os.ReadFile(filepath.Join(r, ".git", "info", "exclude"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "/scratch.txt\n"); n != 1 {
		t.Fatalf("line count = %d in %q", n, b)
	}

	// no trailing newline in the existing file: content is preserved, new line starts fresh
	testutil.Write(t, r, ".git/info/exclude", "keep-me")
	if err := AddExclude(r, "/b"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(r, ".git", "info", "exclude")); string(b) != "keep-me\n/b\n" {
		t.Fatalf("exclude = %q", b)
	}
}

func TestRemoveWorktree(t *testing.T) {
	r := testutil.Repo(t)
	p := filepath.Join(filepath.Dir(r), "wt")
	if err := AddWorktree(r, p, "rm-me", ""); err != nil {
		t.Fatal(err)
	}
	if err := RemoveWorktree(r, p, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("folder still exists: %v", err)
	}
	ws, err := List(r)
	if err != nil || len(ws) != 1 {
		t.Fatalf("List = %v, %v", ws, err)
	}
}

// A path with a line break would add lines of its own to the exclude file every worktree shares.
func TestAddExcludeRefusesLineBreaks(t *testing.T) {
	r := testutil.Repo(t)
	file := filepath.Join(r, ".git", "info", "exclude")
	before, _ := os.ReadFile(file)
	for _, p := range []string{"/a\n*", "/a\r*"} {
		if err := AddExclude(r, "/ok", p); err == nil {
			t.Errorf("AddExclude(%q) succeeded", p)
		}
	}
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Errorf("exclude changed: %q", after)
	}
}
