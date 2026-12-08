// Package git wraps the read-only git queries treenv needs.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrNoSource means the repository has no non-bare worktree to copy from.
var ErrNoSource = errors.New("no non-bare worktree found")

// Worktree is one entry of `git worktree list --porcelain`.
type Worktree struct {
	Path, Head, Branch string // Branch is the short name (refs/heads/ stripped)
	Bare, Detached     bool
}

// Run executes `git -C dir args...` and returns trimmed stdout; stderr is wrapped into the error.
func Run(dir string, args ...string) (string, error) {
	out, err := run(dir, args...)
	return strings.TrimSpace(out), err
}

func run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// ParsePorcelain parses `git worktree list --porcelain` output.
func ParsePorcelain(out string) []Worktree {
	var ws []Worktree
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		key, val, _ := strings.Cut(line, " ")
		switch key {
		case "worktree":
			ws = append(ws, Worktree{Path: filepath.FromSlash(val)}) // git prints slashes on Windows
		case "HEAD", "branch", "bare", "detached":
			if len(ws) == 0 {
				continue
			}
			w := &ws[len(ws)-1]
			switch key {
			case "HEAD":
				w.Head = val
			case "branch":
				w.Branch = strings.TrimPrefix(val, "refs/heads/")
			case "bare":
				w.Bare = true
			case "detached":
				w.Detached = true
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
		if _, err := Run(dir, "show-ref", "--verify", "--quiet", "refs/heads/"+b); err == nil {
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

// IsTracked reports whether rel is tracked in dir's index.
func IsTracked(dir, rel string) bool {
	_, err := Run(dir, "ls-files", "--error-unmatch", "--", rel)
	return err == nil
}

// IsIgnored reports whether rel is ignored by gitignore rules.
func IsIgnored(dir, rel string) bool {
	_, err := Run(dir, "check-ignore", "-q", "--", rel)
	return err == nil
}
