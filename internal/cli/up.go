package cli

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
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

const upUsage = "usage: treenv up [--reinstall] [path]\n"

// installsFile records, in a worktree's git directory, what treenv last installed there.
const installsFile = "treenv-installs.json"

// up isolates a worktree: slot, env file copies, shifted ports, Compose override and installs. Safe to re-run.
func up(env Env, args []string) int {
	fs := flag.NewFlagSet("up", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	fs.Usage = func() { fmt.Fprint(env.Stderr, upUsage) }
	reinstall := fs.Bool("reinstall", false, "install even if the lockfile is unchanged")
	pos, err := parseInterspersed(fs, args)
	if err != nil || len(pos) > 1 {
		if err == nil {
			fs.Usage()
		}
		return usageExit(err)
	}
	arg := ""
	if len(pos) == 1 {
		arg = pos[0]
	}
	if err := runUp(env, arg, *reinstall); err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
		return 1
	}
	return 0
}

func runUp(env Env, arg string, reinstall bool) error {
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
		return runInstall(env, target, steps, reinstall, install.Seed{})
	}
	common, err := git.CommonDir(target)
	if err != nil {
		return err
	}

	gitDir, err := git.Dir(target)
	if err != nil {
		return err
	}
	own, _, err := readNames(gitDir)
	if err != nil {
		warnf(env, "ignoring %s: %v", namesFile, err)
		own = nil
	}
	claims := otherClaims(common, target)
	if claims.unreadable != "" {
		warnf(env, "%s; a project name may be shared", claims.unreadable)
	}
	// Read before the env copies below: only a .env this worktree already had says what it was called.
	var envNames []slots.Project
	for _, p := range composeProjects(tracked, common, target, worktreeSlug(wt)) {
		if name := envProjectName(target, p.Dir); name != "" {
			envNames = append(envNames, slots.Project{Name: name, Dir: p.Dir})
		}
	}

	claim, err := slots.NewClaim(env.StateDir, target, "up")
	if err != nil {
		return err
	}
	defer claim.Release()
	if !folderExists(target) || !folderExists(gitDir) { // a prune finished just before the claim
		return fmt.Errorf("%s was removed while treenv was starting", target)
	}
	files := readWritten(env, gitDir)
	defer files.save(env) // also when up fails half-way
	// Copy first: `compose config` fails on a service env_file that is still missing here.
	if err := copyEnvFiles(env, files, src.Path, target); err != nil {
		return err
	}
	if err := copyIncluded(env, files, src.Path, target); err != nil {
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
	var stored []slots.Project // projects, plus those of folders this branch no longer tracks
	taken := map[string]bool{} // names the "already used by" warning has explained
	err = slots.Update(env.StateDir, func(r *slots.Registry) error {
		orphaned := followOwners(r, target)
		stale = r.Stale(folderExists)
		maps.Copy(stale, orphaned)
		for s := range stale {
			r.Release(s)
		}
		_, e := r.Find(target)
		fresh = e == nil
		var err error
		if slot, err = r.Allocate(target, common); err != nil {
			return err
		}
		before := r.Slots[slot].Projects
		// Lowest priority first: a moved v0.2 worktree's name (its .env, held by a slot just freed),
		// the slot's entry, then the worktree's own names file.
		keepProjectNames(projects, slices.DeleteFunc(slices.Clone(envNames), func(p slots.Project) bool {
			return !staleHolds(stale, common, p.Name)
		}))
		keepProjectNames(projects, before)
		keepProjectNames(projects, own)
		// rm deletes volumes by project name, so a name another worktree has is not used. The own names
		// file wins over a copied .env.
		for i, p := range projects {
			if slices.Contains(own, p) {
				continue
			}
			free, other := freeName(r, claims, common, target, worktreeSlug(wt), p)
			if other != "" {
				warnf(env, "compose project %s is already used by %s; using %s", p.Name, other, free.Name)
				taken[p.Name] = true
				projects[i] = free
			}
		}
		stored = slices.Clone(projects)
		for _, p := range append(slices.Clone(own), before...) {
			if slices.ContainsFunc(stored, func(s slots.Project) bool { return s.Dir == p.Dir }) {
				continue
			}
			if slices.Contains(own, p) || (claims.by(p) == "" && projectUser(r, target, p.Name) == "") {
				stored = append(stored, p)
			}
		}
		r.Slots[slot].Projects = stored
		return nil
	})
	if err != nil {
		return err
	}
	// Before writing the names file: the stale slots are already released, so their containers stop now or never.
	downStale(env, stale, available, func(p slots.Project) bool {
		// A claim from a folder that is gone (deleted, not yet pruned by git) keeps nothing running.
		at := claims.by(p)
		return (at != "" && folderExists(at)) || slices.ContainsFunc(stored, func(s slots.Project) bool { return s.Name == p.Name })
	})
	if len(stored) > 0 {
		if err := writeNames(gitDir, stored); err != nil {
			return err
		}
	}

	writes, shifted, display, warnings, err := envPlan(src.Path, target, tracked, cfg, composeBases, slot)
	if err != nil {
		return err
	}
	for _, rel := range sortedKeys(writes) {
		if err := writeChanged(files, target, rel, writes[rel]); err != nil {
			return err
		}
	}
	for _, w := range warnings {
		warnf(env, "%s", w)
	}
	composeShifted, composeDisplay, err := isolateCompose(env, files, src.Path, target, checkedOut(), published, slot)
	if err != nil {
		return err
	}
	display = append(display, composeDisplay...)
	// Read back rather than predict: a symlinked or tracked .env, or no Docker, leaves the old name in place.
	for _, e := range envNames {
		if now := envProjectName(target, e.Dir); now != "" && now != e.Name && !taken[e.Name] {
			warnf(env, "COMPOSE_PROJECT_NAME in %s changed from %s to %s, which does not share %s's volumes; they are not deleted: docker volume ls --filter label=com.docker.compose.project=%s",
				path.Join(e.Dir, ".env"), e.Name, now, e.Name, e.Name)
		}
	}
	// After Compose isolation, which may have just created the root .env.
	name := names.BranchSlug(worktreeSlug(wt)) // a detached worktree's folder name can hold anything
	switch {
	case name == "":
		name = fmt.Sprintf("slot-%d", slot)
	case wt.Branch == "": // detached folders often share a name (<id>/<repo>): the slot tells them apart
		name = fmt.Sprintf("%s-%d", name, slot)
	}
	if err := writeWorktreeVars(env, files, target, tracked, cfg, slot, name); err != nil {
		return err
	}
	files.save(env) // installs can be interrupted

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
	var seed install.Seed
	if srcGit, err := git.Dir(src.Path); err == nil {
		seed = install.Seed{Root: src.Path, State: filepath.Join(srcGit, installsFile)}
	}
	return runInstall(env, target, install.Steps(cfg.Install.Commands, tracked, readTarget(target)), reinstall, seed)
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

// staleHolds reports whether a stale entry of this repository lists the project.
func staleHolds(stale map[int]*slots.Entry, repo, name string) bool {
	for _, e := range stale {
		if e.Repo == repo && slices.ContainsFunc(e.Projects, func(p slots.Project) bool { return p.Name == name }) {
			return true
		}
	}
	return false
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
		if portBusy(p) {
			warnf(env, "port %d is already in use", p)
		}
	}
}

// portBusy reports whether something already listens on p. The loopback addresses are tried too: on
// macOS and Windows a wildcard bind can succeed beside a server that listens on localhost only.
func portBusy(p int) bool {
	for _, host := range []string{"", "127.0.0.1", "::1"} {
		l, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(p)))
		if err == nil {
			l.Close()
			continue
		}
		if errors.Is(err, syscall.EACCES) { // a privileged port tells us nothing
			continue
		}
		// A host that can't bind any port means this machine lacks that loopback, not that p is taken.
		// Asked this way because Windows' error codes don't match syscall.EADDRNOTAVAIL and friends.
		if free, err := net.Listen("tcp", net.JoinHostPort(host, "0")); err == nil {
			free.Close()
			return true
		}
	}
	return false
}

// readTarget returns a reader for files under target (yarn.lock decides the yarn command), capped at 64 MiB.
func readTarget(target string) func(rel string) ([]byte, error) {
	return func(rel string) ([]byte, error) {
		return safefile.Read(filepath.Join(target, filepath.FromSlash(rel)), 64<<20)
	}
}

// runInstall installs dependencies, cloning from seed where it can. Output goes to stderr so stdout
// stays machine-readable.
func runInstall(env Env, target string, steps []install.Step, force bool, seed install.Seed) error {
	gitDir, err := git.Dir(target)
	if err != nil {
		return err
	}
	// Per worktree rather than in the slot registry: the source has no slot, and git drops it with the worktree.
	state := filepath.Join(gitDir, installsFile)
	for _, w := range install.Run(target, steps, state, force, seed, env.Stderr) {
		warnf(env, "%s", w)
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
