package cli

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"

	"github.com/sahil-ranpariya/treenv/internal/compose"
	"github.com/sahil-ranpariya/treenv/internal/config"
	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/install"
	"github.com/sahil-ranpariya/treenv/internal/names"
	"github.com/sahil-ranpariya/treenv/internal/ports"
	"github.com/sahil-ranpariya/treenv/internal/safefile"
	"github.com/sahil-ranpariya/treenv/internal/slots"
)

const upUsage = "usage: treenv up [path]\n"

// up isolates a worktree: slot, env file copies, shifted ports, Compose override and installs. Safe to re-run.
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
	target, src, wt, err := resolveWorktree(env, arg)
	if err != nil {
		return err
	}
	cfg, err := config.Load(target)
	if err != nil {
		return err
	}
	tracked, err := git.LsFiles(target)
	if err != nil {
		return err
	}
	if target == src.Path {
		steps := install.Steps(cfg.Install.Commands, tracked, readTarget(target))
		msg := "source worktree: nothing to isolate"
		if len(steps) > 0 { // installs can take minutes: say so, or it looks hung
			msg += "; installing dependencies"
		}
		fmt.Fprintln(env.Stdout, msg)
		runInstall(env, target, steps)
		return nil
	}
	common, err := git.CommonDir(target)
	if err != nil {
		return err
	}

	// Copy first: `compose config` fails on a service env_file that is still missing here.
	if err := copyEnvFiles(env, src.Path, target); err != nil {
		return err
	}

	projects := composeProjects(tracked, common, target, worktreeSlug(wt))
	// A folder not checked out here (sparse cone) keeps its registry entry, so down and rm still find its
	// containers, but gets no ports or override. Called again after keepProjectNames for the kept names.
	checkedOut := func() []slots.Project {
		return slices.DeleteFunc(slices.Clone(projects), func(p slots.Project) bool {
			return compose.Files(filepath.Join(target, filepath.FromSlash(p.Dir))) == nil
		})
	}
	available := sync.OnceValue(compose.Available) // Docker is looked up only when there is Compose work
	published, composeBases, err := composePorts(env, src.Path, target, checkedOut(), available, cfg)
	if err != nil {
		return err
	}

	var slot int
	var fresh bool // first up for this worktree
	var stale map[int]*slots.Entry
	err = slots.Update(env.StateDir, func(r *slots.Registry) error {
		stale = r.Stale(folderExists)
		for s := range stale {
			r.Release(s)
		}
		_, e := r.Find(target)
		fresh = e == nil
		var err error
		if slot, err = r.Allocate(target, common); err != nil {
			return err
		}
		keepProjectNames(projects, r.Slots[slot].Projects)
		// rm deletes volumes by project name: a branch crafted to share another worktree's name
		// (the hash is short) must not get it.
		for _, p := range projects {
			if other := projectUser(r, target, p.Name); other != "" {
				return fmt.Errorf("compose project %s is already used by %s", p.Name, other)
			}
		}
		r.Slots[slot].Projects = projects
		return nil
	})
	if err != nil {
		return err
	}
	downStale(env, stale, available)

	writes, shifted, display, warnings, err := envPlan(src.Path, target, tracked, cfg, composeBases, slot)
	if err != nil {
		return err
	}
	for _, rel := range sortedKeys(writes) {
		if err := writeChanged(target, rel, writes[rel]); err != nil {
			return err
		}
	}
	for _, w := range warnings {
		warnf(env, "%s", w)
	}
	composeShifted, composeDisplay, err := isolateCompose(env, src.Path, target, checkedOut(), published, slot)
	if err != nil {
		return err
	}
	display = append(display, composeDisplay...)

	err = slots.Update(env.StateDir, func(r *slots.Registry) error {
		if _, e := r.Find(target); e != nil {
			e.Ports = display
		}
		return nil
	})
	if err != nil {
		return err
	}
	if fresh { // on a re-run the worktree's own services legitimately hold its ports
		warnBusyPorts(env, append(shifted, composeShifted...))
	}
	fmt.Fprintf(env.Stdout, "slot %d (+%d)\n", slot, slot*ports.Step)
	for _, d := range display {
		fmt.Fprintln(env.Stdout, d)
	}
	if cfg, err = sourceInstall(env, cfg, src.Path); err != nil {
		return err
	}
	runInstall(env, target, install.Steps(cfg.Install.Commands, tracked, readTarget(target)))
	return nil
}

// sourceInstall applies the main checkout's say over installs: a branch's .treenv.toml must not run
// commands of its own choosing on `treenv new`, nor turn installs back on where the main checkout
// turned them off. A branch can always turn them off.
func sourceInstall(env Env, cfg config.Config, src string) (config.Config, error) {
	c := cfg.Install.Commands
	if c != nil && len(*c) == 0 {
		return cfg, nil
	}
	srcCfg, err := config.Load(src)
	if err != nil {
		return cfg, err
	}
	s := srcCfg.Install.Commands
	switch {
	case c != nil && (s == nil || !slices.EqualFunc(*c, *s, slices.Equal)):
		warnf(env, "install.commands in this worktree's .treenv.toml aren't the main checkout's; skipping installs (run them yourself if you trust this branch)")
		off := [][]string{}
		cfg.Install.Commands = &off
	case c == nil && s != nil && len(*s) == 0:
		cfg.Install.Commands = s
	}
	return cfg, nil
}

// projectUser returns the path of a worktree other than path whose entry lists Compose project name, or "".
func projectUser(r *slots.Registry, path, name string) string {
	for _, e := range r.Slots {
		if e == nil || e.Path == path {
			continue
		}
		for _, p := range e.Projects {
			if p.Name == name {
				return e.Path
			}
		}
	}
	return ""
}

// folderExists reports whether path may still exist. Only a missing folder frees a slot;
// any other Stat error (e.g. permission denied) keeps it.
func folderExists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, os.ErrNotExist)
}

// warnBusyPorts warns about assigned ports something already listens on. treenv never kills it.
func warnBusyPorts(env Env, ps []int) {
	slices.Sort(ps)
	for _, p := range slices.Compact(ps) {
		l, err := net.Listen("tcp", fmt.Sprintf(":%d", p))
		if err == nil {
			l.Close()
		} else if !errors.Is(err, syscall.EACCES) { // a privileged port tells us nothing
			warnf(env, "port %d is already in use", p)
		}
	}
}

// readTarget returns a reader for files under target (yarn.lock decides the yarn command), capped at 64 MiB.
func readTarget(target string) func(rel string) ([]byte, error) {
	return func(rel string) ([]byte, error) {
		return safefile.Read(filepath.Join(target, filepath.FromSlash(rel)), 64<<20)
	}
}

// runInstall installs dependencies. Their output goes to stderr so stdout stays machine-readable.
func runInstall(env Env, target string, steps []install.Step) {
	for _, w := range install.Run(target, steps, env.Stderr) {
		warnf(env, "%s", w)
	}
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
