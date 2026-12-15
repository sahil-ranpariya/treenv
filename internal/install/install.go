// Package install detects lockfiles and runs the matching dependency install.
package install

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/sahil-ranpariya/treenv/internal/safefile"
)

// Step is one install command; Dir is a slash-form path relative to the
// worktree root ("." for the root).
type Step struct {
	Dir  string
	Cmd  []string
	Lock string // slash-form path of the lockfile; "" for a configured command, which always runs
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
			steps = append(steps, Step{dir, cmd, rel})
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
			steps = append(steps, Step{Dir: ".", Cmd: c})
		}
	}
	return steps
}

// outputs lists, per tool, what an install leaves in the step's folder; any one will do. Tools
// not listed install outside the worktree, so only the lockfile hash counts for them.
var outputs = map[string][]string{
	"npm":      {"node_modules"},
	"pnpm":     {"node_modules"},
	"bun":      {"node_modules"},
	"yarn":     {"node_modules", ".pnp.cjs"},
	"uv":       {".venv"},
	"composer": {"vendor"},
}

// Run executes each step under root, streaming output to out. Missing tools
// and failures are returned as warnings; later steps still run.
//
// state is a file recording the lockfile of each successful step ("" records nothing). Unless force
// is set, a step is skipped when its lockfile and command are unchanged and its output still exists,
// and node_modules may be cloned from seed instead of installed.
func Run(root string, steps []Step, state string, force bool, seed Seed, out io.Writer) []string {
	var warns []string
	done := map[string]string{} // "<dir>: <command>" -> lockfile hash
	if b, err := os.ReadFile(state); err == nil && json.Unmarshal(b, &done) != nil || done == nil {
		done = map[string]string{} // unreadable record: install again
	}
	save := func() {
		if state == "" {
			return
		}
		b, err := json.Marshal(done)
		if err == nil {
			err = os.WriteFile(state, b, 0o644)
		}
		if err != nil {
			warns = append(warns, fmt.Sprintf("cannot record installs: %v", err))
		}
	}
	current := map[string]bool{}
	for _, s := range steps {
		if len(s.Cmd) > 0 {
			current[s.Dir+": "+strings.Join(s.Cmd, " ")] = true
		}
	}
	for _, s := range steps {
		if len(s.Cmd) == 0 {
			continue
		}
		name := strings.Join(s.Cmd, " ")
		dir := filepath.Join(root, filepath.FromSlash(s.Dir))
		key := s.Dir + ": " + name
		if !force && done[key] != "" && done[key] == lockHash(root, s.Lock) && hasOutput(dir, s.Cmd[0]) {
			fmt.Fprintf(out, "treenv: %s in %s skipped: lockfile unchanged (`treenv up --reinstall` runs it)\n", name, s.Dir)
			continue
		}
		// exec.Command looks bare names up on PATH; a relative path ("./setup.sh") resolves against cmd.Dir.
		cmd := exec.Command(s.Cmd[0], s.Cmd[1:]...)
		if errors.Is(cmd.Err, exec.ErrNotFound) {
			warns = append(warns, fmt.Sprintf("%s in %s skipped: %s not found", name, s.Dir, s.Cmd[0]))
			continue
		}
		cmd.Dir = dir
		cmd.Stdout, cmd.Stderr = out, out
		// Forget first: a failed or interrupted install leaves a partial output folder. A tool that is
		// no longer used here (npm before a move to pnpm) is forgotten too: this run rewrites its output.
		before := len(done)
		maps.DeleteFunc(done, func(k, _ string) bool {
			return k == key || !current[k] && sharesOutput(k, s)
		})
		if len(done) != before {
			save()
		}
		h := lockHash(root, s.Lock) // what this run installs, even if the file changes meanwhile
		succeeded := func() {
			done[key] = h
			if marker, ok := cloneable[name]; ok {
				done[key+stampSuffix] = stamp(filepath.Join(dir, "node_modules"), marker)
			}
			save()
		}
		if !force {
			cloned, err := fromSeed(seed, root, s, name, h, out)
			if err != nil {
				warns = append(warns, fmt.Sprintf("cloning node_modules in %s failed: %v; installing instead", s.Dir, err))
			}
			if cloned {
				succeeded()
				continue
			}
		}
		if err := cmd.Run(); err != nil {
			warns = append(warns, fmt.Sprintf("%s in %s failed: %v", name, s.Dir, err))
			save() // over a record a concurrent run wrote: the output folder may be partial now
		} else if h != "" {
			succeeded()
		}
	}
	return warns
}

// sharesOutput reports whether the record key is for an install into an output folder s also writes.
func sharesOutput(key string, s Step) bool {
	cmd, ok := strings.CutPrefix(key, s.Dir+": ")
	tool, _, _ := strings.Cut(cmd, " ")
	return ok && slices.ContainsFunc(outputs[tool], func(n string) bool { return slices.Contains(outputs[s.Cmd[0]], n) })
}

// lockHash is the lockfile's sha256, or "" when there is none to read.
func lockHash(root, lock string) string {
	if lock == "" {
		return ""
	}
	b, err := safefile.Read(filepath.Join(root, filepath.FromSlash(lock)), 64<<20)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func hasOutput(dir, tool string) bool {
	names := outputs[tool]
	return len(names) == 0 || slices.ContainsFunc(names, func(n string) bool {
		_, err := os.Stat(filepath.Join(dir, n))
		return err == nil
	})
}
