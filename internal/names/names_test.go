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
	// sha256("/x/.git") starts e67df5; sha256("/y/.git") starts 8215bf.
	cases := []struct{ repo, slug, folder, common, want string }{
		{"MyApp", "feature-login", "", "/x/.git", "myapp-feature-login-e67df5"},
		{"myapp", "feat", "apps/api", "/x/.git", "myapp-feat-apps-api-e67df5"},
		{"my.app", "Feat_X", "", "/x/.git", "my-app-feat_x-e67df5"},
		{"_x", "y", "", "/x/.git", "x-y-e67df5"},
		{"MyApp", "feature-login", "", "/y/.git", "myapp-feature-login-8215bf"}, // same names, other clone
	}
	for _, c := range cases {
		if got := ProjectName(c.repo, c.slug, c.folder, c.common); got != c.want {
			t.Errorf("%v: got %q", c, got)
		}
	}
}
