package cli

import (
	"flag"
	"fmt"
	"path/filepath"

	"github.com/sahil-ranpariya/treenv/internal/compose"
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
		// Without its .git file the folder resolves to the worktree around it, which must not be removed instead.
		if !isWorktreeRoot(path) {
			return fmt.Errorf("%s is not a worktree root (its .git file is missing?); run `git worktree prune` or remove it by hand", path)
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
	_, e := reg.Find(target)
	var mine []slots.Project // the entry's projects that no other worktree uses
	if e != nil {
		if mine, err = ownProjects(env, reg, target, e.Projects); err != nil {
			return err
		}
		composeDown(env, target, &slots.Entry{Projects: mine}) // volumes stay until git has removed the worktree
		warnEntryPorts(env, e)
	}
	// git may refuse (locked worktree, submodules): then the volumes and the slot are kept.
	if err := git.RemoveWorktree(src.Path, target, force); err != nil {
		return err
	}
	if len(mine) > 0 && compose.Available() {
		for _, p := range mine {
			if err := compose.RemoveProjectVolumes(p.Name); err != nil {
				warnf(env, "%v", err)
			}
		}
	}
	return slots.Update(env.StateDir, func(r *slots.Registry) error {
		if s, e := r.Find(target); e != nil {
			r.Release(s)
		}
		return nil
	})
}

// ownProjects drops the projects another worktree uses too: their containers may be its own, and
// their volumes must stay.
func ownProjects(env Env, reg *slots.Registry, target string, projects []slots.Project) ([]slots.Project, error) {
	if len(projects) == 0 {
		return nil, nil
	}
	gitDir, err := git.Dir(target)
	if err != nil {
		return nil, err
	}
	own, _, err := readNames(gitDir)
	if err != nil {
		own = nil
	}
	common, err := git.CommonDir(target)
	if err != nil {
		return nil, err
	}
	claims := otherClaims(common, target)
	var out []slots.Project
	for _, p := range projects {
		if why := sharedWith(reg, claims, target, own, p); why != "" {
			warnf(env, "keeping the volumes of Compose project %s: %s", p.Name, why)
			continue
		}
		out = append(out, p)
	}
	return out, nil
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
