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
	cases := []struct{ repo, slug, folder, want string }{
		{"MyApp", "feature-login", "", "myapp-feature-login"},
		{"myapp", "feat", "apps/api", "myapp-feat-apps-api"},
		{"my.app", "Feat_X", "", "my-app-feat_x"},
		{"_x", "y", "", "x-y"},
	}
	for _, c := range cases {
		if got := ProjectName(c.repo, c.slug, c.folder); got != c.want {
			t.Errorf("%v: got %q", c, got)
		}
	}
}
