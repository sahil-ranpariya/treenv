package cli

import (
	"bytes"
	"flag"
	"strings"
	"testing"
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
