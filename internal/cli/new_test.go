package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/slots"
	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func runNew(t *testing.T, dir, stateDir, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	env := Env{Dir: dir, StateDir: stateDir, Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errb}
	return Run(env, append([]string{"new"}, args...)), out.String(), errb.String()
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	return lines[len(lines)-1]
}

func TestNewSlashBranch(t *testing.T) {
	repo, state := testutil.Repo(t), t.TempDir()
	code, out, errs := runNew(t, repo, state, "", "feature/login")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	want := filepath.Join(filepath.Dir(repo), "repo.treenv", "feature-login")
	if got := lastLine(out); got != want {
		t.Errorf("last line %q, want %q", got, want)
	}
	if b := testutil.Git(t, want, "branch", "--show-current"); b != "feature/login" {
		t.Errorf("branch %q", b)
	}
	r, err := slots.Read(state)
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := r.Slots[1]; !ok || e.Path != want {
		t.Errorf("slot 1 = %+v", r.Slots[1])
	}
}

func TestNewExistingBranch(t *testing.T) {
	repo := testutil.Repo(t)
	testutil.Git(t, repo, "branch", "existing")
	before := testutil.Git(t, repo, "rev-parse", "existing")
	code, out, errs := runNew(t, repo, t.TempDir(), "", "existing")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	p := lastLine(out)
	if b := testutil.Git(t, p, "branch", "--show-current"); b != "existing" {
		t.Errorf("branch %q", b)
	}
	if after := testutil.Git(t, repo, "rev-parse", "existing"); after != before {
		t.Errorf("branch moved")
	}
}

func TestNewRemoteBranch(t *testing.T) {
	origin := testutil.Repo(t)
	testutil.Git(t, origin, "branch", "remote-x")
	clone := filepath.Join(filepath.Dir(origin), "clone")
	testutil.Git(t, filepath.Dir(origin), "clone", origin, clone)
	code, out, errs := runNew(t, clone, t.TempDir(), "", "remote-x")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	up := testutil.Git(t, lastLine(out), "rev-parse", "--abbrev-ref", "remote-x@{upstream}")
	if up != "origin/remote-x" {
		t.Errorf("upstream %q", up)
	}
}

func TestNewStdinJSON(t *testing.T) {
	repo := testutil.Repo(t)
	code, out, errs := runNew(t, repo, t.TempDir(), `{"name":"agent-1","session_id":"s"}`, "--stdin-json")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, errs)
	}
	want := filepath.Join(filepath.Dir(repo), "repo.treenv", "agent-1") + "\n"
	if out != want {
		t.Errorf("stdout %q, want %q", out, want)
	}
	if !strings.Contains(errs, "slot 1") {
		t.Errorf("up summary should go to stderr: %q", errs)
	}
}

func TestNewStdinJSONCwd(t *testing.T) {
	repo := testutil.Repo(t)
	// Marshal, don't concatenate: a Windows path's backslashes are not valid JSON escapes.
	in, err := json.Marshal(map[string]string{"name": "a", "cwd": repo})
	if err != nil {
		t.Fatal(err)
	}
	code, out, errs := runNew(t, t.TempDir(), t.TempDir(), string(in), "--stdin-json")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, errs)
	}
	if want := filepath.Join(filepath.Dir(repo), "repo.treenv", "a") + "\n"; out != want {
		t.Errorf("stdout %q, want %q", out, want)
	}
}

func TestNewStdinJSONNoName(t *testing.T) {
	code, out, errs := runNew(t, testutil.Repo(t), t.TempDir(), `{"cwd":"x"}`, "--stdin-json")
	if code != 1 || out != "" || !strings.Contains(errs, `treenv: --stdin-json input has no "name"`) {
		t.Errorf("exit %d out %q err %q", code, out, errs)
	}
}

func TestNewStdinJSONWithPositional(t *testing.T) {
	code, _, _ := runNew(t, testutil.Repo(t), t.TempDir(), `{"name":"a"}`, "--stdin-json", "b")
	if code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
}

func TestNewSlugCollision(t *testing.T) {
	repo, state := testutil.Repo(t), t.TempDir()
	if code, _, errs := runNew(t, repo, state, "", "feature/login"); code != 0 {
		t.Fatal(errs)
	}
	code, _, errs := runNew(t, repo, state, "", "feature-login")
	if code != 1 || !strings.Contains(errs, "already exists") {
		t.Errorf("exit %d err %q", code, errs)
	}
}

func TestNewBase(t *testing.T) {
	repo := testutil.Repo(t)
	first := testutil.Git(t, repo, "rev-parse", "HEAD")
	testutil.Write(t, repo, "b.txt", "b\n")
	testutil.Commit(t, repo, "second")
	code, out, errs := runNew(t, repo, t.TempDir(), "", "x", "--base", first)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, errs)
	}
	if head := testutil.Git(t, lastLine(out), "rev-parse", "HEAD"); head != first {
		t.Errorf("HEAD %s, want %s", head, first)
	}
}

func TestNewInvalidBranch(t *testing.T) {
	code, out, errs := runNew(t, testutil.Repo(t), t.TempDir(), "", "--", "-x")
	if code != 1 || out != "" || !strings.Contains(errs, `treenv: invalid branch name "-x"`) {
		t.Errorf("exit %d out %q err %q", code, out, errs)
	}
}

func TestNewUsage(t *testing.T) {
	for _, args := range [][]string{{}, {"a", "b"}} {
		if code, _, errs := runNew(t, testutil.Repo(t), t.TempDir(), "", args...); code != 2 || !strings.Contains(errs, "usage: treenv new") {
			t.Errorf("%v: exit %d err %q", args, code, errs)
		}
	}
}
