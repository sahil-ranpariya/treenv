// Package git wraps the read-only git queries treenv needs.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// ErrNoSource means the repository has no non-bare worktree to copy from.
var ErrNoSource = errors.New("no non-bare worktree found")

// Worktree is one entry of `git worktree list --porcelain`.
type Worktree struct {
	Path, Branch   string // Branch is the short name (refs/heads/ stripped)
	Bare, Detached bool
	Locked         bool
	Prunable       bool // git can no longer find its folder
}

// Run executes `git -C dir args...` and returns trimmed stdout; stderr is wrapped into the error.
func Run(dir string, args ...string) (string, error) {
	out, err := run(dir, args...)
	return strings.TrimSpace(out), err
}

func run(dir string, args ...string) (string, error) { return runEnv(dir, nil, args...) }

// runEnv is run with extra environment variables.
func runEnv(dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(slices.DeleteFunc(os.Environ(), pinsRepo), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// pinsRepo matches the variables git sets for hooks. They override -C, so git would answer for that
// repository instead of dir's.
func pinsRepo(kv string) bool {
	k, _, _ := strings.Cut(kv, "=")
	return slices.Contains([]string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"}, k)
}

// ParsePorcelain parses `git worktree list --porcelain` output.
func ParsePorcelain(out string) []Worktree {
	var ws []Worktree
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		key, val, _ := strings.Cut(line, " ")
		switch key {
		case "worktree":
			ws = append(ws, Worktree{Path: filepath.FromSlash(val)}) // git prints slashes on Windows
		case "branch", "bare", "detached", "locked", "prunable":
			if len(ws) == 0 {
				continue
			}
			w := &ws[len(ws)-1]
			switch key {
			case "branch":
				w.Branch = strings.TrimPrefix(val, "refs/heads/")
			case "bare":
				w.Bare = true
			case "detached":
				w.Detached = true
			case "locked":
				w.Locked = true
			case "prunable":
				w.Prunable = true
			}
		}
	}
	return ws
}

// List returns all worktrees of the repository containing dir.
func List(dir string) ([]Worktree, error) {
	out, err := Run(dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	return ParsePorcelain(out), nil
}

// Toplevel returns the root of the worktree containing dir.
func Toplevel(dir string) (string, error) {
	out, err := Run(dir, "rev-parse", "--show-toplevel")
	return filepath.FromSlash(out), err
}

// CommonDir returns the absolute shared git directory.
func CommonDir(dir string) (string, error) {
	out, err := Run(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	return filepath.FromSlash(out), err
}

// Dir returns the worktree's own absolute git directory; git deletes it with the worktree.
func Dir(dir string) (string, error) {
	out, err := Run(dir, "rev-parse", "--absolute-git-dir")
	return filepath.FromSlash(out), err
}

// repoRoot is the common dir's parent when it is .git or .bare, else the common dir itself.
func repoRoot(commonDir string) string {
	if b := filepath.Base(commonDir); b == ".git" || b == ".bare" {
		return filepath.Dir(commonDir)
	}
	return commonDir
}

// RepoName derives the repository name from its common dir.
func RepoName(commonDir string) string {
	return strings.TrimSuffix(filepath.Base(repoRoot(commonDir)), ".git")
}

// WorktreeHome is the sibling folder <repo>.treenv that holds managed worktrees.
func WorktreeHome(commonDir string) string {
	return filepath.Join(filepath.Dir(repoRoot(commonDir)), RepoName(commonDir)+".treenv")
}

// DefaultBranch returns origin's HEAD branch, else main, else master, else "".
func DefaultBranch(dir string) string {
	if out, err := Run(dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil {
		return strings.TrimPrefix(out, "origin/")
	}
	for _, b := range []string{"main", "master"} {
		if refExists(dir, "refs/heads/"+b) {
			return b
		}
	}
	return ""
}

// Source picks the worktree new ones are copied from: the default branch's, else the first non-bare.
func Source(dir string) (Worktree, error) {
	ws, err := List(dir)
	if err != nil {
		return Worktree{}, err
	}
	def := DefaultBranch(dir)
	var first *Worktree
	for i, w := range ws {
		if w.Bare {
			continue
		}
		if def != "" && w.Branch == def {
			return w, nil
		}
		if first == nil {
			first = &ws[i]
		}
	}
	if first == nil {
		return Worktree{}, ErrNoSource
	}
	return *first, nil
}

// LsFiles runs `git ls-files -z args...` and returns the relative paths.
func LsFiles(dir string, args ...string) ([]string, error) {
	out, err := run(dir, append([]string{"ls-files", "-z"}, args...)...)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, f := range strings.Split(out, "\x00") {
		if f != "" {
			files = append(files, filepath.ToSlash(f))
		}
	}
	return files, nil
}

// IsTracked reports whether rel is tracked in dir's index. rel is literal (a committed ":x" folder must
// not be read as pathspec magic for "x", nor "*" as a glob) and case-insensitive: on macOS and Windows a
// tracked ".ENV.local" is the file treenv would write as ".env.local".
func IsTracked(dir, rel string) bool {
	_, err := Run(dir, "ls-files", "--error-unmatch", "--", ":(literal,icase)"+rel)
	return err == nil
}

// IsIgnored reports whether rel is ignored by gitignore rules. check-ignore refuses --literal-pathspecs;
// the "./" prefix stops a leading ":" from being read as pathspec magic.
func IsIgnored(dir, rel string) bool {
	_, err := Run(dir, "check-ignore", "-q", "--", "./"+rel)
	return err == nil
}

func refExists(dir, ref string) bool {
	_, err := Run(dir, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

// AddWorktree creates a worktree at path: an existing local branch is checked out,
// a remote-only origin/<branch> is tracked, otherwise a new branch is cut from base (default HEAD).
func AddWorktree(dir, path, branch, base string) error {
	args := []string{"worktree", "add"}
	switch {
	case refExists(dir, "refs/heads/"+branch):
		args = append(args, path, branch)
	case refExists(dir, "refs/remotes/origin/"+branch):
		args = append(args, "--track", "-b", branch, path, "origin/"+branch)
	default:
		if base == "" {
			base = "HEAD"
		}
		args = append(args, "-b", branch, path, base)
	}
	_, err := Run(dir, args...)
	return err
}

// RemoveWorktree runs `git worktree remove`; force also removes dirty or locked worktrees.
func RemoveWorktree(dir, path string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	_, err := Run(dir, append(args, path)...)
	return err
}

// Dirty reports whether `git status --porcelain` is non-empty. Untracked files always count,
// whatever status.showUntrackedFiles says.
func Dirty(dir string) (bool, error) {
	out, err := Run(dir, "status", "--porcelain", "--untracked-files=normal")
	return out != "", err
}

// AddExclude appends the missing patterns to <CommonDir>/info/exclude, shared by all worktrees.
// A pattern with a line break is refused: it would add lines of its own (a bare "*" hides every file).
func AddExclude(dir string, patterns ...string) error {
	for _, p := range patterns {
		if strings.ContainsAny(p, "\r\n") {
			return fmt.Errorf("refusing to add %q to info/exclude: it contains a line break", p)
		}
	}
	common, err := CommonDir(dir)
	if err != nil {
		return err
	}
	file := filepath.Join(common, "info", "exclude")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	old, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	have := map[string]bool{}
	for _, l := range strings.Split(string(old), "\n") {
		have[strings.TrimRight(l, "\r")] = true
	}
	var add strings.Builder
	for _, p := range patterns {
		if !have[p] {
			have[p] = true
			add.WriteString(p + "\n")
		}
	}
	if add.Len() == 0 {
		return nil
	}
	text := add.String()
	if len(old) > 0 && old[len(old)-1] != '\n' {
		text = "\n" + text
	}
	// Append, never rewrite: worktrees of one repo share this file, and a concurrent rewrite could drop the
	// user's lines. A race now only duplicates a line, which git ignores.
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
