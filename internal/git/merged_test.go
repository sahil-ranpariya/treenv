package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

// lines returns "1\n" to "30\n", with the given lines replaced: far-apart edits merge cleanly.
func lines(edits map[int]string) string {
	var b strings.Builder
	for i := 1; i <= 30; i++ {
		if s, ok := edits[i]; ok {
			b.WriteString(s + "\n")
		} else {
			b.WriteString(strings.Repeat("l", i) + "\n")
		}
	}
	return b.String()
}

func commitFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	testutil.Write(t, dir, rel, content)
	testutil.Commit(t, dir, "edit "+rel)
}

func TestMerged(t *testing.T) {
	squash := func(t *testing.T, r string) {
		testutil.Git(t, r, "merge", "--squash", "feat")
		testutil.Git(t, r, "commit", "-m", "squashed")
	}
	// feat starts with one commit that edits line 5 of a; r is on main, wt on feat.
	for _, tc := range []struct {
		name string
		do   func(t *testing.T, r, wt string)
		ok   bool
		why  string
	}{
		{"fast-forward", func(t *testing.T, r, wt string) { testutil.Git(t, r, "merge", "--ff-only", "feat") }, true, "merged"},
		{"merge commit", func(t *testing.T, r, wt string) { testutil.Git(t, r, "merge", "--no-ff", "feat") }, true, "merged"},
		{"amended, then merged", func(t *testing.T, r, wt string) {
			testutil.Git(t, wt, "commit", "--amend", "-m", "again")
			testutil.Git(t, r, "merge", "feat")
		}, true, "merged"},
		{"rebase merge", func(t *testing.T, r, wt string) {
			commitFile(t, r, "b", "b\n")
			testutil.Git(t, r, "cherry-pick", "feat")
		}, true, "merged by squash or rebase"},
		{"squash", func(t *testing.T, r, wt string) { squash(t, r) }, true, "merged by squash or rebase"},
		{"squash of two commits, main moved", func(t *testing.T, r, wt string) {
			commitFile(t, wt, "new", "n\n")
			squash(t, r)
			commitFile(t, r, "a", lines(map[int]string{5: "five", 25: "main"}))
		}, true, "merged by squash or rebase"},
		{"only in origin", func(t *testing.T, r, wt string) {
			squash(t, r)
			testutil.Git(t, r, "update-ref", "refs/remotes/origin/main", "main")
			testutil.Git(t, r, "reset", "--hard", "HEAD~1")
		}, true, "merged by squash or rebase"},

		{"unmerged", func(t *testing.T, r, wt string) {}, false, "not merged"},
		{"edited squash", func(t *testing.T, r, wt string) {
			testutil.Git(t, r, "merge", "--squash", "feat")
			commitFile(t, r, "a", lines(map[int]string{5: "FIVE"}))
		}, false, "not merged"},
		{"commit after squash", func(t *testing.T, r, wt string) {
			squash(t, r)
			commitFile(t, wt, "late", "x\n")
		}, false, "not merged"},
		{"squash, then revert", func(t *testing.T, r, wt string) {
			squash(t, r)
			testutil.Git(t, r, "revert", "--no-edit", "HEAD")
		}, false, "not merged"},
		{"rename", func(t *testing.T, r, wt string) {
			squash(t, r)
			testutil.Git(t, wt, "mv", "a", "z")
			testutil.Commit(t, wt, "mv")
		}, false, "not merged"},
		{"non-ASCII name", func(t *testing.T, r, wt string) {
			squash(t, r)
			commitFile(t, wt, "é", "x\n")
		}, false, "not merged"},
		{"whitespace only", func(t *testing.T, r, wt string) {
			squash(t, r)
			commitFile(t, wt, "a", lines(map[int]string{5: "five", 20: strings.Repeat("l", 20) + "  "}))
		}, false, "not merged"},
		{"content added in a merge commit", func(t *testing.T, r, wt string) {
			squash(t, r)
			commitFile(t, r, "b", "b\n")
			testutil.Git(t, wt, "merge", "--no-commit", "main")
			testutil.Write(t, wt, "evil", "x\n")
			testutil.Commit(t, wt, "merge")
		}, false, "not merged"},
		{"a tag named like the branch", func(t *testing.T, r, wt string) { testutil.Git(t, r, "tag", "feat", "main") }, false, "not merged"},
		{"a replace ref", func(t *testing.T, r, wt string) { testutil.Git(t, r, "replace", "feat", "main") }, false, "not merged"},
		{"merge=ours in .gitattributes", func(t *testing.T, r, wt string) {
			testutil.Git(t, r, "config", "merge.ours.driver", "true")
			testutil.Write(t, wt, ".gitattributes", "a merge=ours\n") // git reads it where it runs
			commitFile(t, r, "a", lines(map[int]string{5: "FIVE"}))
		}, false, "not merged"},
		{"merge=ours in config", func(t *testing.T, r, wt string) {
			testutil.Git(t, r, "config", "merge.ours.driver", "true")
			testutil.Git(t, r, "config", "merge.default", "ours")
			commitFile(t, r, "a", lines(map[int]string{5: "FIVE"}))
		}, false, "not merged"},
		{"merge=ours in info/attributes", func(t *testing.T, r, wt string) {
			testutil.Git(t, r, "config", "merge.ours.driver", "true")
			testutil.Write(t, r, ".git/info/attributes", "a merge=ours\n")
			commitFile(t, r, "a", lines(map[int]string{5: "FIVE"}))
		}, false, "can't check for a squash or rebase merge"},
		{"unrelated history", func(t *testing.T, r, wt string) {
			testutil.Git(t, r, "checkout", "--orphan", "o")
			testutil.Git(t, r, "commit", "-m", "o")
			testutil.Git(t, r, "branch", "-M", "o", "main")
		}, false, "can't check for a squash or rebase merge"},
		{"net-empty changes", func(t *testing.T, r, wt string) { testutil.Git(t, wt, "revert", "--no-edit", "HEAD") }, false, "no net changes"},
		{"upstream deleted", func(t *testing.T, r, wt string) {
			testutil.Git(t, r, "config", "remote.origin.url", "x")
			testutil.Git(t, r, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
			testutil.Git(t, r, "config", "branch.feat.remote", "origin")
			testutil.Git(t, r, "config", "branch.feat.merge", "refs/heads/feat")
		}, false, "not merged (upstream deleted; check whether it was merged)"},

		{"rebased, then merged by merge commit", func(t *testing.T, r, wt string) {
			commitFile(t, r, "b", "b\n")
			testutil.Git(t, wt, "rebase", "main")
			testutil.Git(t, r, "merge", "--no-ff", "feat")
		}, true, "merged"},
		{"rebased, then fast-forwarded", func(t *testing.T, r, wt string) {
			commitFile(t, r, "b", "b\n")
			testutil.Git(t, wt, "rebase", "main")
			testutil.Git(t, r, "merge", "--ff-only", "feat")
		}, true, "merged"},
		{"work reset away, then rebased empty", func(t *testing.T, r, wt string) {
			testutil.Git(t, wt, "reset", "--hard", "main")
			commitFile(t, r, "b", "b\n")
			testutil.Git(t, wt, "rebase", "main")
		}, false, "no commits of its own (or its reflog expired)"},
		{"own commit dropped by reset", func(t *testing.T, r, wt string) { testutil.Git(t, wt, "reset", "--hard", "main") }, false, "no commits of its own (or its reflog expired)"},
		{"expired reflog", func(t *testing.T, r, wt string) {
			testutil.Git(t, r, "merge", "feat")
			testutil.Git(t, r, "reflog", "expire", "--expire=now", "refs/heads/feat")
		}, false, "no commits of its own (or its reflog expired)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := testutil.Repo(t)
			commitFile(t, r, "a", lines(nil))
			wt := filepath.Join(filepath.Dir(r), "wt")
			testutil.Git(t, r, "worktree", "add", "-b", "feat", wt)
			commitFile(t, wt, "a", lines(map[int]string{5: "five"}))
			tc.do(t, r, wt)
			objects := testutil.Git(t, r, "count-objects", "-v")
			ok, why, err := Merged(wt, "main", "feat")
			if err != nil {
				t.Fatal(err)
			}
			if ok != tc.ok || why != tc.why {
				t.Errorf("Merged = %v, %q; want %v, %q", ok, why, tc.ok, tc.why)
			}
			if after := testutil.Git(t, r, "count-objects", "-v"); after != objects {
				t.Errorf("the check wrote objects:\n%s\nwas\n%s", after, objects)
			}
		})
	}
}

func TestMergedFreshBranch(t *testing.T) {
	const none = "no commits of its own (or its reflog expired)"
	check := func(t *testing.T, wt, branch string) {
		t.Helper()
		if ok, why, err := Merged(wt, "main", branch); ok || why != none || err != nil {
			t.Errorf("Merged = %v, %q, %v", ok, why, err)
		}
	}
	r := testutil.Repo(t)
	wt := filepath.Join(filepath.Dir(r), "wt")
	testutil.Git(t, r, "worktree", "add", "-b", "feat", wt)
	check(t, wt, "feat")
	commitFile(t, r, "b", "b\n")
	testutil.Git(t, wt, "pull", "--ff-only", r, "main")
	check(t, wt, "feat")
	commitFile(t, r, "c", "c\n")
	testutil.Git(t, wt, "rebase", "main")
	check(t, wt, "feat")
	testutil.Git(t, wt, "reset", "--hard", "HEAD~1")
	check(t, wt, "feat")
	testutil.Git(t, wt, "branch", "-m", "feat2")
	check(t, wt, "feat2")

	bare := filepath.Join(filepath.Dir(r), "b.git")
	testutil.Git(t, r, "clone", "--bare", r, bare)
	bwt := filepath.Join(filepath.Dir(r), "bwt")
	testutil.Git(t, bare, "worktree", "add", "-b", "nolog", bwt, "main")
	check(t, bwt, "nolog")
}

func TestMergedDefaultBranch(t *testing.T) {
	r := testutil.Repo(t)
	if ok, why, _ := Merged(r, "main", "main"); ok || why != "on the default branch" {
		t.Errorf("main itself: %v, %q", ok, why)
	}
	testutil.Git(t, r, "branch", "feat")
	for _, def := range []string{"", "gone"} {
		if ok, why, _ := Merged(r, def, "feat"); ok || why != "can't tell the default branch" {
			t.Errorf("default %q: %v, %q", def, ok, why)
		}
	}
}

// The alternate object path is split on the path separator and read as a quoted string.
func TestMergedOddRepoPaths(t *testing.T) {
	name := `o'd d`
	if os.PathListSeparator == ':' {
		name += `:"x\`
	}
	r := filepath.Join(filepath.Dir(testutil.Repo(t)), name)
	if err := os.Mkdir(r, 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, r, "init", "-b", "main", "--object-format=sha256")
	commitFile(t, r, "a", "1\n")
	testutil.Git(t, r, "checkout", "-b", "feat")
	commitFile(t, r, "a", "2\n")
	testutil.Git(t, r, "checkout", "main")
	testutil.Git(t, r, "merge", "--squash", "feat")
	testutil.Git(t, r, "commit", "-m", "s")
	if ok, why, err := Merged(r, "main", "feat"); !ok || err != nil {
		t.Errorf("Merged = %v, %q, %v", ok, why, err)
	}
}

// A partial clone lacks files; looking for a squash merge must not download them.
func TestMergedPartialCloneStaysOffline(t *testing.T) {
	r := testutil.Repo(t)
	testutil.Git(t, r, "config", "uploadpack.allowFilter", "true")
	commitFile(t, r, "a", lines(nil))
	testutil.Git(t, r, "checkout", "-b", "feat")
	commitFile(t, r, "a", lines(map[int]string{5: "five"}))
	testutil.Git(t, r, "checkout", "main")
	commitFile(t, r, "a", lines(map[int]string{25: "main"}))
	pc := filepath.Join(filepath.Dir(r), "pc")
	url := "file://" + filepath.ToSlash(r)
	if os.PathSeparator == '\\' {
		url = "file:///" + filepath.ToSlash(r)
	}
	testutil.Git(t, r, "clone", "--filter=blob:none", url, pc)
	testutil.Git(t, pc, "branch", "feat", "origin/feat")
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE2_EVENT", filepath.ToSlash(trace))
	ok, why, err := Merged(pc, "main", "feat")
	if ok || why != "can't check for a squash or rebase merge" || err != nil {
		t.Errorf("Merged = %v, %q, %v", ok, why, err)
	}
	b, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"fetch"`) {
		t.Error("it fetched from the remote")
	}
}
