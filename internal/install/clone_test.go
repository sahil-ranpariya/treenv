package install

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

var npmCI = []string{"npm", "ci"}

// fakeClone replaces the copy-on-write clone, which most filesystems lack, and returns the source
// folders it was asked for.
func fakeClone(t *testing.T, result func(src, dst string) error) *[]string {
	t.Helper()
	var calls []string
	old := CloneTree
	CloneTree = func(src, dst string) error {
		calls = append(calls, src)
		return result(src, dst)
	}
	t.Cleanup(func() { CloneTree = old })
	return &calls
}

// reinstalled marks modules the way a later npm ci would, with a time that can't collide.
func reinstalled(t *testing.T, modules string) {
	t.Helper()
	marker := filepath.Join(modules, ".package-lock.json")
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(marker, later, later); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, at string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, at); err != nil {
		t.Skip("no symlinks here: ", err)
	}
}

func copied(_, dst string) error { return os.MkdirAll(filepath.Join(dst, "m"), 0o755) }

// cloneFixture is a main checkout that treenv installed with cmd, and an empty worktree with the
// same lockfile. before shapes the seed's node_modules as part of that install.
func cloneFixture(t *testing.T, dir string, cmd []string, before ...func(seedRoot string)) (root string, seed Seed, step Step) {
	t.Helper()
	testutil.FakeTool(t, cmd[0], "installed")
	lock := filepath.ToSlash(filepath.Join(dir, "package-lock.json"))
	step = Step{dir, cmd, lock}
	root, seed = t.TempDir(), Seed{t.TempDir(), filepath.Join(t.TempDir(), "installs.json")}
	for _, w := range []string{root, seed.Root} {
		testutil.Write(t, w, lock, "{}\n")
	}
	testutil.Write(t, seed.Root, filepath.ToSlash(filepath.Join(dir, "node_modules", "m", "index.js")), "1")
	for _, f := range before {
		f(seed.Root)
	}
	if warns := Run(seed.Root, []Step{step}, seed.State, false, Seed{}, &bytes.Buffer{}); len(warns) != 0 {
		t.Fatal(warns)
	}
	return root, seed, step
}

func runFrom(root string, seed Seed, step Step, force bool) (installed bool, out string, warns []string) {
	var b bytes.Buffer
	state := filepath.Join(root, "..", filepath.Base(root)+"-installs.json")
	warns = Run(root, []Step{step}, state, force, seed, &b)
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(step.Dir), "installed"))
	return err == nil, b.String(), warns
}

func TestRunClonesFromSeed(t *testing.T) {
	for name, c := range map[string]struct {
		dir string
		cmd []string
	}{
		"npm":          {".", npmCI},
		"yarn classic": {".", []string{"yarn", "install", "--frozen-lockfile"}},
		"bun":          {".", []string{"bun", "install", "--frozen-lockfile"}},
		"nested app":   {"apps/web", npmCI},
	} {
		t.Run(name, func(t *testing.T) {
			root, seed, step := cloneFixture(t, c.dir, c.cmd)
			calls := fakeClone(t, copied)
			installed, out, warns := runFrom(root, seed, step, false)
			want := filepath.Join(seed.Root, filepath.FromSlash(c.dir), "node_modules")
			if installed || len(warns) != 0 || !slices.Equal(*calls, []string{want}) || !strings.Contains(out, "cloned from the main checkout") {
				t.Fatalf("installed=%v warns=%v calls=%v out=%q", installed, warns, *calls, out)
			}
			if _, out, _ = runFrom(root, seed, step, false); !strings.Contains(out, "lockfile unchanged") {
				t.Errorf("second run: %q", out)
			}
		})
	}
}

// npm, Yarn and Bun put packages that can't be hoisted in the workspace's own node_modules.
func TestRunClonesWorkspaceModules(t *testing.T) {
	root, seed, step := cloneFixture(t, ".", npmCI, func(seedRoot string) {
		testutil.Write(t, seedRoot, "apps/web/node_modules/dep/index.js", "2")
		link(t, filepath.Join("..", "..", "apps", "web"), filepath.Join(seedRoot, "node_modules", "@app", "web"))
	})
	testutil.Write(t, root, "apps/web/package.json", "{}")
	calls := fakeClone(t, copied)
	installed, out, warns := runFrom(root, seed, step, false)
	want := []string{filepath.Join(seed.Root, "node_modules"), filepath.Join(seed.Root, "apps", "web", "node_modules")}
	if installed || len(warns) != 0 || !slices.Equal(*calls, want) {
		t.Fatalf("installed=%v warns=%v calls=%v out=%q", installed, warns, *calls, out)
	}
}

func TestRunCloneNotEligible(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, root string, seed *Seed, force *bool){
		"force":     func(t *testing.T, _ string, _ *Seed, force *bool) { *force = true },
		"zero seed": func(t *testing.T, _ string, seed *Seed, _ *bool) { *seed = Seed{} },
		"lockfile differs": func(t *testing.T, root string, _ *Seed, _ *bool) {
			testutil.Write(t, root, "package-lock.json", "{ }\n")
		},
		"seed lockfile changed since its install": func(t *testing.T, root string, seed *Seed, _ *bool) {
			testutil.Write(t, root, "package-lock.json", "{ }\n")
			testutil.Write(t, seed.Root, "package-lock.json", "{ }\n")
		},
		"only the seed's lockfile moved on": func(t *testing.T, _ string, seed *Seed, _ *bool) {
			testutil.Write(t, seed.Root, "package-lock.json", "{ }\n")
		},
		"seed installed by hand since": func(t *testing.T, _ string, seed *Seed, _ *bool) {
			reinstalled(t, filepath.Join(seed.Root, "node_modules"))
		},
		"node_modules already there": func(t *testing.T, root string, _ *Seed, _ *bool) {
			testutil.Write(t, root, "node_modules/keep", "")
		},
		"node_modules is a dangling link": func(t *testing.T, root string, _ *Seed, _ *bool) {
			link(t, "nowhere", filepath.Join(root, "node_modules"))
		},
		"seed node_modules is a link": func(t *testing.T, _ string, seed *Seed, _ *bool) {
			real := filepath.Join(seed.Root, "real")
			if err := os.Rename(filepath.Join(seed.Root, "node_modules"), real); err != nil {
				t.Fatal(err)
			}
			link(t, "real", filepath.Join(seed.Root, "node_modules"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			if runtime.GOOS == "windows" && strings.Contains(name, "link") {
				t.Skip("symlinks need privileges")
			}
			root, seed, step := cloneFixture(t, ".", npmCI)
			force := false
			change(t, root, &seed, &force)
			calls := fakeClone(t, copied)
			installed, out, warns := runFrom(root, seed, step, force)
			if !installed || len(*calls) != 0 || len(warns) != 0 {
				t.Errorf("installed=%v calls=%v warns=%v out=%q", installed, *calls, warns, out)
			}
		})
	}
	for name, target := range map[string]func(seedRoot string) string{
		"absolute link into the seed":   func(seedRoot string) string { return filepath.Join(seedRoot, "node_modules", "m") },
		"relative link out of the seed": func(string) string { return filepath.Join("..", "..", "..", "elsewhere") },
	} {
		t.Run(name, func(t *testing.T) {
			root, seed, step := cloneFixture(t, ".", npmCI, func(seedRoot string) {
				link(t, target(seedRoot), filepath.Join(seedRoot, "node_modules", "m", "link"))
			})
			calls := fakeClone(t, copied)
			if installed, out, _ := runFrom(root, seed, step, false); !installed || len(*calls) != 0 {
				t.Errorf("installed=%v calls=%v out=%q", installed, *calls, out)
			}
		})
	}
	for name, cmd := range map[string][]string{
		"pnpm":       {"pnpm", "install", "--frozen-lockfile"},
		"yarn berry": {"yarn", "install", "--immutable"},
	} {
		t.Run(name, func(t *testing.T) {
			root, seed, step := cloneFixture(t, ".", cmd)
			calls := fakeClone(t, copied)
			if installed, _, _ := runFrom(root, seed, step, false); !installed || len(*calls) != 0 {
				t.Errorf("installed=%v calls=%v", installed, *calls)
			}
		})
	}
}

func TestRunCloneFallsBackToInstall(t *testing.T) {
	for name, c := range map[string]struct {
		clone func(src, dst string) error
		warn  string // "" for silence
	}{
		"filesystem can't": {func(string, string) error { return errors.ErrUnsupported }, ""},
		"clone fails":      {func(string, string) error { return errors.New("boom") }, "cloning node_modules in . failed: boom"},
		"seed reinstalled during the clone": {func(src, dst string) error {
			reinstalled(t, src)
			return copied(src, dst)
		}, "changed while cloning"},
	} {
		t.Run(name, func(t *testing.T) {
			root, seed, step := cloneFixture(t, ".", npmCI)
			fakeClone(t, c.clone)
			installed, out, warns := runFrom(root, seed, step, false)
			if !installed || strings.Contains(out, "cloned") {
				t.Errorf("installed=%v out=%q", installed, out)
			}
			if got := strings.Join(warns, "\n"); c.warn == "" && got != "" || !strings.Contains(got, c.warn) {
				t.Errorf("warns = %q, want %q", got, c.warn)
			}
			if _, err := os.Stat(filepath.Join(root, "node_modules")); !os.IsNotExist(err) {
				t.Errorf("a half-made node_modules is left: %v", err)
			}
		})
	}
}

// npm ci runs the project's own install scripts; a clone would not, so those projects install.
func TestRunCloneAndInstallScripts(t *testing.T) {
	for name, c := range map[string]struct {
		file, json string
		clones     bool
	}{
		"postinstall":             {"package.json", `{"scripts":{"postinstall":"prisma generate"}}`, false},
		"prepare":                 {"package.json", `{"scripts":{"prepare":"husky"}}`, false},
		"preinstall":              {"package.json", `{"scripts":{"preinstall":"x"}}`, false},
		"a workspace's prepare":   {"packages/ui/package.json", `{"scripts":{"prepare":"tsc"}}`, false},
		"unreadable package.json": {"package.json", `{`, false},
		"other scripts":           {"package.json", `{"scripts":{"dev":"vite","build":"vite build"}}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			root, seed, step := cloneFixture(t, ".", npmCI, func(seedRoot string) {
				if strings.HasPrefix(c.file, "packages/") { // a workspace with no node_modules of its own
					testutil.Write(t, seedRoot, c.file, "{}")
					link(t, filepath.Join("..", "packages", "ui"), filepath.Join(seedRoot, "node_modules", "ui"))
				}
			})
			testutil.Write(t, root, c.file, c.json)
			calls := fakeClone(t, copied)
			installed, out, warns := runFrom(root, seed, step, false)
			if installed == c.clones || (len(*calls) > 0) != c.clones {
				t.Errorf("installed=%v calls=%v warns=%v out=%q", installed, *calls, warns, out)
			}
		})
	}
}

// The one test with the real clone; it needs APFS, Btrfs or XFS.
func TestRunRealClone(t *testing.T) {
	root, seed, step := cloneFixture(t, ".", npmCI)
	installed, out, warns := runFrom(root, seed, step, false)
	if installed && len(warns) == 0 && os.Getenv("TREENV_REQUIRE_CLONE") == "" {
		t.Skip("no copy-on-write here")
	}
	b, err := os.ReadFile(filepath.Join(root, "node_modules", "m", "index.js"))
	if installed || err != nil || string(b) != "1" {
		t.Fatalf("installed=%v err=%v out=%q warns=%v", installed, err, out, warns)
	}
}
