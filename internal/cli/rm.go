package cli

import (
	"flag"
	"fmt"
	"path/filepath"

	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/slots"
)

const rmUsage = "usage: treenv rm [--force] <branch|path>\n"

// rm removes a worktree through `git worktree remove` only; treenv never deletes files itself. The branch is kept.
func rm(env Env, args []string) int {
	fs := flag.NewFlagSet("rm", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	fs.Usage = func() { fmt.Fprint(env.Stderr, rmUsage) }
	force := fs.Bool("force", false, "remove even with uncommitted changes")
	pos, err := parseInterspersed(fs, args)
	if err != nil || len(pos) != 1 {
		if err == nil {
			fs.Usage()
		}
		return 2
	}
	if err := runRm(env, pos[0], *force); err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
		return 1
	}
	return 0
}

func runRm(env Env, arg string, force bool) error {
	path := arg
	if !filepath.IsAbs(path) {
		path = filepath.Join(env.Dir, arg)
	}
	// The path route is only for a worktree root; a subfolder that merely shares a branch's name must not
	// resolve to the worktree around it.
	if !isWorktreeRoot(path) {
		ws, err := git.List(env.Dir)
		if err != nil {
			return err
		}
		path = ""
		for _, w := range ws {
			if w.Branch == arg {
				path = w.Path
				break
			}
		}
		if path == "" {
			return fmt.Errorf("no worktree for %q", arg)
		}
	}
	target, src, _, err := resolveWorktree(env, path)
	if err != nil {
		return err
	}
	if target == src.Path {
		return fmt.Errorf("refusing to remove the source worktree")
	}
	if !force {
		dirty, err := git.Dirty(target)
		if err != nil {
			return err
		}
		if dirty {
			return fmt.Errorf("%s has uncommitted changes; use --force to remove anyway", target)
		}
	}

	reg, err := slots.Read(env.StateDir)
	if err != nil {
		return err
	}
	if _, e := reg.Find(target); e != nil {
		composeDown(env, target, e, true)
		warnEntryPorts(env, e)
	}
	// The slot is released before the removal: if git fails the worktree may be half-removed,
	// and a slot kept for a broken worktree would only leak until the next stale sweep.
	err = slots.Update(env.StateDir, func(r *slots.Registry) error {
		if s, e := r.Find(target); e != nil {
			r.Release(s)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return git.RemoveWorktree(src.Path, target, force)
}

// isWorktreeRoot reports whether path is a directory that is itself a git worktree's top level.
func isWorktreeRoot(path string) bool {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	top, err := git.Toplevel(real)
	return err == nil && filepath.Clean(top) == filepath.Clean(real)
}
