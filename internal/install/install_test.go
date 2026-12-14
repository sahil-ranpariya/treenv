package install

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func TestDetect(t *testing.T) {
	tracked := []string{"package-lock.json", "apps/api/uv.lock", "apps/web/pnpm-lock.yaml", "tools/yarn.lock"}
	read := func(rel string) ([]byte, error) {
		if rel == "tools/yarn.lock" {
			return []byte("__metadata:\n  version: 6\n"), nil
		}
		return nil, os.ErrNotExist
	}
	want := []Step{
		{".", []string{"npm", "ci"}, "package-lock.json"},
		{"apps/api", []string{"uv", "sync", "--frozen"}, "apps/api/uv.lock"},
		{"apps/web", []string{"pnpm", "install", "--frozen-lockfile"}, "apps/web/pnpm-lock.yaml"},
		{"tools", []string{"yarn", "install", "--immutable"}, "tools/yarn.lock"},
	}
	if got := Detect(tracked, read); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestDetectYarnClassicAndDedupe(t *testing.T) {
	failing := func(string) ([]byte, error) { return nil, os.ErrNotExist }
	got := Detect([]string{"yarn.lock", "bun.lockb", "bun.lock"}, failing)
	want := []Step{
		{".", []string{"yarn", "install", "--frozen-lockfile"}, "yarn.lock"},
		{".", []string{"bun", "install", "--frozen-lockfile"}, "bun.lockb"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestStepsOverride(t *testing.T) {
	if got := Steps(&[][]string{}, []string{"package-lock.json"}, nil); len(got) != 0 {
		t.Fatalf("empty override should disable detection, got %v", got)
	}
	got := Steps(&[][]string{{"pnpm", "install"}}, nil, nil)
	if want := []Step{{Dir: ".", Cmd: []string{"pnpm", "install"}}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := Steps(&[][]string{{}}, nil, nil); len(got) != 0 {
		t.Fatalf("empty command should be skipped, got %v", got)
	}
}

func TestRunFakeAndMissing(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"a", "b"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	testutil.FakeTool(t, "npm", "installed")
	var out bytes.Buffer
	steps := []Step{{Dir: "a", Cmd: []string{"npm", "ci"}}, {Dir: "b", Cmd: []string{"npm", "ci"}}}
	if w := Run(root, steps, "", false, Seed{}, &out); len(w) != 0 {
		t.Fatalf("unexpected warnings %v", w)
	}
	for _, d := range []string{"a", "b"} {
		if _, err := os.Stat(filepath.Join(root, d, "installed")); err != nil {
			t.Fatalf("%s: %v", d, err)
		}
	}
	w := Run(root, []Step{{Dir: ".", Cmd: []string{"nosuchtool", "x"}}}, "", false, Seed{}, &out)
	if len(w) != 1 || !strings.Contains(w[0], "not found") {
		t.Fatalf("got %v", w)
	}
}

// A configured command with a relative path runs from the worktree, not from treenv's own folder.
func TestRunRelativeCommandFromRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "scripts", "setup.sh"), []byte("#!/bin/sh\ntouch ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if w := Run(root, []Step{{Dir: ".", Cmd: []string{"./scripts/setup.sh"}}}, "", false, Seed{}, &out); len(w) != 0 {
		t.Fatalf("unexpected warnings %v", w)
	}
	if _, err := os.Stat(filepath.Join(root, "ran")); err != nil {
		t.Fatal(err)
	}
}

// installFixture is a worktree with a lockfile, its install's output folder and a fake tool that leaves "ran".
func installFixture(t *testing.T, tool, lock, output string) (root, state string, step Step) {
	t.Helper()
	root = t.TempDir()
	testutil.FakeTool(t, tool, "ran")
	testutil.Write(t, root, lock, "v1\n")
	if output != "" {
		testutil.Write(t, root, output+"/x", "")
	}
	return root, filepath.Join(t.TempDir(), "installs.json"), Step{".", []string{tool, "install"}, lock}
}

// ran runs the step and reports whether the tool was started.
func ran(t *testing.T, root, state string, step Step, force bool) bool {
	t.Helper()
	marker := filepath.Join(root, "ran")
	_ = os.Remove(marker)
	var out bytes.Buffer
	Run(root, []Step{step}, state, force, Seed{}, &out)
	_, err := os.Stat(marker)
	return err == nil
}

func TestRunSkipsUnchangedInstall(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, root string, step *Step)
		force  bool
		want   bool
	}{
		{"nothing changed", nil, false, false},
		{"lockfile changed", func(t *testing.T, root string, _ *Step) { testutil.Write(t, root, "package-lock.json", "v2\n") }, false, true},
		{"command changed", func(_ *testing.T, _ string, s *Step) { s.Cmd = []string{"npm", "ci"} }, false, true},
		{"output folder gone", func(t *testing.T, root string, _ *Step) {
			if err := os.RemoveAll(filepath.Join(root, "node_modules")); err != nil {
				t.Fatal(err)
			}
		}, false, true},
		{"forced", nil, true, true},
		{"configured command", func(_ *testing.T, _ string, s *Step) { s.Lock = "" }, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, state, step := installFixture(t, "npm", "package-lock.json", "node_modules")
			if !ran(t, root, state, step, false) {
				t.Fatal("first run did not install")
			}
			if tt.change != nil {
				tt.change(t, root, &step)
			}
			if got := ran(t, root, state, step, tt.force); got != tt.want {
				t.Errorf("second run installed = %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("corrupt state", func(t *testing.T) {
		root, state, step := installFixture(t, "npm", "package-lock.json", "node_modules")
		for _, bad := range []string{"{", "null"} {
			if err := os.WriteFile(state, []byte(bad), 0o644); err != nil {
				t.Fatal(err)
			}
			if !ran(t, root, state, step, false) || ran(t, root, state, step, false) {
				t.Errorf("state %q: want one install, then a skip", bad)
			}
		}
	})
}

func TestRunOutputFolders(t *testing.T) {
	tests := []struct {
		tool, lock, output string
		rerun              bool // without any output folder
	}{
		{"pnpm", "pnpm-lock.yaml", "node_modules", true},
		{"yarn", "yarn.lock", ".pnp.cjs", true},
		{"bun", "bun.lock", "node_modules", true},
		{"uv", "uv.lock", ".venv", true},
		{"composer", "composer.lock", "vendor", true},
		{"poetry", "poetry.lock", "", false},
		{"bundle", "Gemfile.lock", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			root, state, step := installFixture(t, tt.tool, tt.lock, "")
			ran(t, root, state, step, false)
			if got := ran(t, root, state, step, false); got != tt.rerun {
				t.Errorf("without output: installed = %v, want %v", got, tt.rerun)
			}
			if tt.output != "" {
				testutil.Write(t, root, tt.output+"/x", "")
				if ran(t, root, state, step, false) {
					t.Errorf("installed although %s exists", tt.output)
				}
			}
		})
	}
}

// A failed or interrupted install leaves a half-written output folder: the next run must redo it.
func TestRunRetriesAfterFailure(t *testing.T) {
	root, state, step := installFixture(t, "npm", "package-lock.json", "node_modules")
	testutil.FakeTool(t, "npm", "gate/ran") // fails while gate/ is missing
	testutil.Write(t, root, "gate/x", "")
	var out bytes.Buffer
	if w := Run(root, []Step{step}, state, false, Seed{}, &out); len(w) != 0 {
		t.Fatalf("first run: %v", w)
	}
	if err := os.RemoveAll(filepath.Join(root, "gate")); err != nil {
		t.Fatal(err)
	}
	if w := Run(root, []Step{step}, state, true, Seed{}, &out); len(w) != 1 {
		t.Fatalf("want the forced run to fail, got %v", w)
	}
	if w := Run(root, []Step{step}, state, false, Seed{}, &out); len(w) != 1 {
		t.Fatalf("want the install to run again after a failure, got %v\n%s", w, out.String())
	}
}

// Tools that share an output folder undo each other's install: after a branch on pnpm rewrites
// node_modules, going back to npm must install again.
func TestRunAnotherToolDropsTheRecord(t *testing.T) {
	root, state, npm := installFixture(t, "npm", "package-lock.json", "node_modules")
	testutil.FakeTool(t, "pnpm", "ran")
	testutil.Write(t, root, "pnpm-lock.yaml", "v1\n")
	pnpm := Step{".", []string{"pnpm", "install"}, "pnpm-lock.yaml"}
	ran(t, root, state, npm, false)
	ran(t, root, state, pnpm, false)
	if !ran(t, root, state, npm, false) {
		t.Error("npm skipped although pnpm had rewritten node_modules")
	}

	// Both lockfiles committed: each run has both steps, and neither must force the other to repeat.
	var out bytes.Buffer
	Run(root, []Step{npm, pnpm}, state, false, Seed{}, &out)
	_ = os.Remove(filepath.Join(root, "ran"))
	Run(root, []Step{npm, pnpm}, state, false, Seed{}, &out)
	if _, err := os.Stat(filepath.Join(root, "ran")); err == nil {
		t.Errorf("repo with two lockfiles reinstalled:\n%s", out.String())
	}
}

// fakeScript puts a sh script named tool on PATH.
func fakeScript(t *testing.T, tool, body string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, tool), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// Two `up`s at once: one records success while the other is still installing, then the other fails
// and leaves a partial output folder.
func TestRunFailureDropsAConcurrentRecord(t *testing.T) {
	root, state, step := installFixture(t, "npm", "package-lock.json", "node_modules")
	ran(t, root, state, step, false)
	good, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	fakeScript(t, "npm", "printf '%s' '"+string(good)+"' > '"+state+"'\nexit 1")
	var out bytes.Buffer
	Run(root, []Step{step}, state, false, Seed{}, &out)
	testutil.FakeTool(t, "npm", "ran")
	if !ran(t, root, state, step, false) {
		t.Error("skipped after a failed install")
	}
}

// A `git pull` during the install: what got installed is the lockfile the run started with.
func TestRunLockfileChangedDuringInstall(t *testing.T) {
	root, state, step := installFixture(t, "npm", "package-lock.json", "node_modules")
	fakeScript(t, "npm", "echo v2 > package-lock.json")
	var out bytes.Buffer
	Run(root, []Step{step}, state, false, Seed{}, &out)
	testutil.FakeTool(t, "npm", "ran")
	if !ran(t, root, state, step, false) {
		t.Error("the changed lockfile was recorded as installed")
	}
}
