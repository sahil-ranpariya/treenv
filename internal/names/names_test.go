package names

import "testing"

func TestBranchSlug(t *testing.T) {
	cases := map[string]string{"feature/login": "feature-login", "Fix: bug #12": "Fix-bug-12", "a//b": "a-b", "-x-": "x"}
	for in, want := range cases {
		if got := BranchSlug(in); got != want {
			t.Errorf("BranchSlug(%q)=%q want %q", in, got, want)
		}
	}
}

func TestProjectName(t *testing.T) {
	// Suffix = first 6 hex of sha256(worktree + "\x00" + folder); pinned because names are stored.
	cases := []struct{ repo, slug, folder, worktree, want string }{
		{"MyApp", "feature-login", "", "/x/feature-login", "myapp-feature-login-1f04aa"},
		{"myapp", "feat", "apps/api", "/x/feat", "myapp-feat-apps-api-6623eb"},
		{"my.app", "Feat_X", "", "/x/Feat_X", "my-app-feat_x-e0635f"},
		{"_x", "y", "", "/x/y", "x-y-48914a"},
		{"MyApp", "feature-login", "", "/y/feature-login", "myapp-feature-login-ec275f"}, // same names, other clone
	}
	for _, c := range cases {
		if got := ProjectName(c.repo, c.slug, c.folder, c.worktree); got != c.want {
			t.Errorf("%v: got %q", c, got)
		}
	}
}

func TestProjectNameFoldersDiffer(t *testing.T) {
	// "apps/web" and "apps-web" read the same once sanitized; the hash must still tell them apart.
	w := "/r.treenv/feat"
	if a, b := ProjectName("repo", "feat", "apps/web", w), ProjectName("repo", "feat", "apps-web", w); a == b {
		t.Errorf("folders collide: %q", a)
	}
}
