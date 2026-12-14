package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/names"
)

const newUsage = "usage: treenv new [--base <ref>] [--stdin-json] <branch>\n"

// newCmd creates a worktree for a branch in the <repo>.treenv sibling folder, then runs up on it.
func newCmd(env Env, args []string) int {
	fs := flag.NewFlagSet("new", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	fs.Usage = func() { fmt.Fprint(env.Stderr, newUsage) }
	base := fs.String("base", "", "ref to cut a new branch from (default HEAD)")
	stdinJSON := fs.Bool("stdin-json", false, "read {\"name\", \"cwd\"} from stdin")
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return usageExit(err)
	}
	if len(pos) != 1 && !(*stdinJSON && len(pos) == 0) || *stdinJSON && len(pos) > 0 {
		fs.Usage()
		return 2
	}

	dir, branch := env.Dir, ""
	if len(pos) == 1 {
		branch = pos[0]
	} else {
		var in struct{ Name, Cwd string }
		if err := json.NewDecoder(env.Stdin).Decode(&in); err != nil {
			fmt.Fprintf(env.Stderr, "treenv: --stdin-json: %v\n", err)
			return 1
		}
		if in.Name == "" {
			fmt.Fprintln(env.Stderr, `treenv: --stdin-json input has no "name"`)
			return 1
		}
		branch = in.Name
		if in.Cwd != "" {
			dir = in.Cwd
		}
	}

	path, err := createWorktree(dir, branch, *base)
	if err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
		return 1
	}

	// up's summary is buffered so a failed up leaves stdout empty.
	var summary bytes.Buffer
	upEnv := env
	upEnv.Stdout = &summary
	if code := up(upEnv, []string{path}); code != 0 {
		return 1 // the worktree stays for inspection; up already reported why
	}
	var summaryTo io.Writer = env.Stdout
	if *stdinJSON {
		summaryTo = env.Stderr
	}
	summaryTo.Write(summary.Bytes())
	fmt.Fprintln(env.Stdout, path)
	return 0
}

// createWorktree adds the branch's worktree beside the repo and returns the path git reports.
func createWorktree(dir, branch, base string) (string, error) {
	if _, err := git.Run(dir, "check-ref-format", "--branch", branch); err != nil {
		return "", fmt.Errorf("invalid branch name %q", branch)
	}
	slug := names.BranchSlug(branch)
	if slug == "" || slug == "." || slug == ".." {
		return "", fmt.Errorf("cannot make a folder name from branch %q", branch)
	}
	common, err := git.CommonDir(dir)
	if err != nil {
		return "", err
	}
	path := filepath.Join(git.WorktreeHome(common), slug)
	if _, err := os.Lstat(path); err == nil {
		return "", fmt.Errorf("%s already exists", path)
	}
	if err := git.AddWorktree(dir, path, branch, base); err != nil {
		return "", err
	}
	return git.Toplevel(path)
}
