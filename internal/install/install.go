// Package install detects lockfiles and runs the matching dependency install.
package install

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Step is one install command; Dir is a slash-form path relative to the
// worktree root ("." for the root).
type Step struct {
	Dir string
	Cmd []string
}

var lockfiles = map[string][]string{
	"package-lock.json": {"npm", "ci"},
	"pnpm-lock.yaml":    {"pnpm", "install", "--frozen-lockfile"},
	"bun.lock":          {"bun", "install", "--frozen-lockfile"},
	"bun.lockb":         {"bun", "install", "--frozen-lockfile"},
	"uv.lock":           {"uv", "sync", "--frozen"},
	"poetry.lock":       {"poetry", "install"},
	"Pipfile.lock":      {"pipenv", "sync"},
	"Gemfile.lock":      {"bundle", "install"},
	"composer.lock":     {"composer", "install"},
}

// Detect maps tracked lockfiles to install steps, sorted by Dir. read returns
// the content of a tracked file (used to tell Yarn Berry from classic).
func Detect(tracked []string, read func(rel string) ([]byte, error)) []Step {
	var steps []Step
	seen := map[string]bool{}
	for _, rel := range tracked {
		base := path.Base(rel)
		cmd, ok := lockfiles[base]
		if base == "yarn.lock" {
			ok = true
			cmd = []string{"yarn", "install", "--frozen-lockfile"}
			if b, err := read(rel); err == nil && bytes.Contains(b, []byte("__metadata:")) {
				cmd = []string{"yarn", "install", "--immutable"}
			}
		}
		if !ok {
			continue
		}
		dir := path.Dir(rel)
		if key := dir + "\x00" + strings.Join(cmd, " "); !seen[key] {
			seen[key] = true
			steps = append(steps, Step{dir, cmd})
		}
	}
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].Dir < steps[j].Dir })
	return steps
}

// Steps returns the configured commands (at the root) when commands is set,
// otherwise the detected ones. Empty commands are skipped.
func Steps(commands *[][]string, tracked []string, read func(string) ([]byte, error)) []Step {
	if commands == nil {
		return Detect(tracked, read)
	}
	var steps []Step
	for _, c := range *commands {
		if len(c) > 0 {
			steps = append(steps, Step{".", c})
		}
	}
	return steps
}

// Run executes each step under root, streaming output to out. Missing tools
// and failures are returned as warnings; later steps still run.
func Run(root string, steps []Step, out io.Writer) []string {
	var warns []string
	for _, s := range steps {
		if len(s.Cmd) == 0 {
			continue
		}
		name := strings.Join(s.Cmd, " ")
		// exec.Command looks bare names up on PATH; a relative path ("./setup.sh") resolves against cmd.Dir.
		cmd := exec.Command(s.Cmd[0], s.Cmd[1:]...)
		if errors.Is(cmd.Err, exec.ErrNotFound) {
			warns = append(warns, fmt.Sprintf("%s in %s skipped: %s not found", name, s.Dir, s.Cmd[0]))
			continue
		}
		cmd.Dir = filepath.Join(root, filepath.FromSlash(s.Dir))
		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Run(); err != nil {
			warns = append(warns, fmt.Sprintf("%s in %s failed: %v", name, s.Dir, err))
		}
	}
	return warns
}
