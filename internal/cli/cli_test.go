package cli

import (
	"bytes"
	"flag"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func TestRunVersionAndUsage(t *testing.T) {
	var out, errb bytes.Buffer
	env := Env{Stdout: &out, Stderr: &errb}
	if Run(env, []string{"--version"}) != 0 || out.String() != "treenv dev\n" {
		t.Fatal(out.String())
	}
	if Run(env, nil) != 2 || !strings.Contains(errb.String(), "usage: treenv") {
		t.Fatal(errb.String())
	}
	errb.Reset()
	if Run(env, []string{"bogus"}) != 2 || !strings.Contains(errb.String(), `unknown command "bogus"`) {
		t.Fatal(errb.String())
	}
}

func TestParseInterspersed(t *testing.T) {
	fs := flag.NewFlagSet("rm", flag.ContinueOnError)
	force := fs.Bool("force", false, "")
	pos, err := parseInterspersed(fs, []string{"feature/login", "--force"})
	if err != nil || !*force || len(pos) != 1 || pos[0] != "feature/login" {
		t.Fatalf("%v %v %v", pos, *force, err)
	}
}

func TestRunHelp(t *testing.T) {
	for _, arg := range []string{"--help", "-h", "help"} {
		var out, errb bytes.Buffer
		if code := Run(Env{Stdout: &out, Stderr: &errb}, []string{arg}); code != 0 {
			t.Fatalf("%s: exit %d, stderr %q", arg, code, errb.String())
		}
		for _, want := range []string{"treenv new <branch>", "treenv rm", "treenv ls [--json]", "sahil-ranpariya.github.io/treenv"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%s: stdout lacks %q:\n%s", arg, want, out.String())
			}
		}
	}
}

func TestSubcommandHelp(t *testing.T) {
	src, _, _ := setupRepo(t)
	before := testutil.Git(t, src, "worktree", "list")
	for _, cmd := range []string{"new", "up", "down", "rm", "ls", "init"} {
		for _, h := range []string{"--help", "-h"} {
			code, _, errs := runCmd(t, src, t.TempDir(), cmd, h)
			if code != 0 || !strings.Contains(errs, "usage: treenv "+cmd) {
				t.Errorf("%s %s: exit %d, stderr %q", cmd, h, code, errs)
			}
		}
	}
	if after := testutil.Git(t, src, "worktree", "list"); after != before {
		t.Errorf("help created a worktree:\n%s", after)
	}
}
