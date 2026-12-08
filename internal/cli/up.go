package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/sahil-ranpariya/treenv/internal/config"
	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/names"
	"github.com/sahil-ranpariya/treenv/internal/ports"
	"github.com/sahil-ranpariya/treenv/internal/slots"
)

const upUsage = "usage: treenv up [path]\n"

// up isolates a worktree: slot, env file copies and shifted ports. Safe to re-run.
func up(env Env, args []string) int {
	fs := flag.NewFlagSet("up", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	fs.Usage = func() { fmt.Fprint(env.Stderr, upUsage) }
	pos, err := parseInterspersed(fs, args)
	if err != nil || len(pos) > 1 {
		if err == nil {
			fs.Usage()
		}
		return 2
	}
	arg := ""
	if len(pos) == 1 {
		arg = pos[0]
	}
	if err := runUp(env, arg); err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
		return 1
	}
	return 0
}

func runUp(env Env, arg string) error {
	target, src, _, err := resolveWorktree(env, arg)
	if err != nil {
		return err
	}
	if target == src.Path {
		fmt.Fprintln(env.Stdout, "source worktree: nothing to isolate")
		return nil
	}
	cfg, err := config.Load(target)
	if err != nil {
		return err
	}
	common, err := git.CommonDir(target)
	if err != nil {
		return err
	}

	var slot int
	var stale map[int]*slots.Entry // Task 11 runs compose down for these
	err = slots.Update(env.StateDir, func(r *slots.Registry) error {
		stale = r.Stale(func(p string) bool { _, err := os.Stat(p); return err == nil })
		for s := range stale {
			r.Release(s)
		}
		var err error
		slot, err = r.Allocate(target, common)
		return err
	})
	if err != nil {
		return err
	}

	if err := copyEnvFiles(src.Path, target); err != nil {
		return err
	}
	writes, _, display, err := envPlan(src.Path, target, cfg, nil, slot)
	if err != nil {
		return err
	}
	for _, rel := range sortedKeys(writes) {
		p := filepath.Join(target, filepath.FromSlash(rel))
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			if err := excludeIfVisible(target, rel); err != nil {
				return err
			}
		}
		if err := os.WriteFile(p, writes[rel], 0o644); err != nil {
			return err
		}
		if base := strings.TrimSuffix(rel, ".local"); base != rel && git.IsTracked(target, base) {
			warnf(env, "%s is committed; overrides written to %s (apps that load only %s with plain dotenv won't see them)", base, rel, path.Base(base))
		}
	}

	err = slots.Update(env.StateDir, func(r *slots.Registry) error {
		if _, e := r.Find(target); e != nil {
			e.Ports = display
		}
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "slot %d (+%d)\n", slot, slot*ports.Step)
	for _, d := range display {
		fmt.Fprintln(env.Stdout, d)
	}
	return nil
}

// resolveWorktree finds the worktree containing arg (or env.Dir), its git-reported path and the source worktree.
func resolveWorktree(env Env, arg string) (target string, src git.Worktree, wt git.Worktree, err error) {
	dir := env.Dir
	if arg != "" {
		dir = arg
		if !filepath.IsAbs(arg) {
			dir = filepath.Join(env.Dir, arg)
		}
	}
	if target, err = git.Toplevel(dir); err != nil {
		return
	}
	if src, err = git.Source(target); err != nil {
		return
	}
	ws, err := git.List(target)
	if err != nil {
		return
	}
	for _, w := range ws {
		if w.Path == target {
			return target, src, w, nil
		}
	}
	err = fmt.Errorf("%s is not in `git worktree list`", target)
	return
}

// worktreeSlug names a worktree by its branch, or by its folder when detached.
func worktreeSlug(wt git.Worktree) string {
	if wt.Branch == "" {
		return filepath.Base(wt.Path)
	}
	return names.BranchSlug(wt.Branch)
}
