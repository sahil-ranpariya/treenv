package cli

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sahil-ranpariya/treenv/internal/compose"
	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/slots"
)

const pruneUsage = "usage: treenv prune [--yes]\n"

// prune removes the worktrees whose branch is merged and that hold nothing that could be lost. Without
// --yes it only says what it would do. No flag weakens a check, and branches and volumes are always kept.
func prune(env Env, args []string) int {
	fs := flag.NewFlagSet("prune", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	fs.Usage = func() { fmt.Fprint(env.Stderr, pruneUsage) }
	yes := fs.Bool("yes", false, "remove them")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		if err == nil {
			fs.Usage()
		}
		return usageExit(err)
	}
	failed, err := runPrune(env, *yes)
	if err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
	}
	if err != nil || failed > 0 {
		return 1
	}
	return 0
}

func runPrune(env Env, yes bool) (failed int, err error) {
	ws, err := git.List(env.Dir)
	if err != nil {
		return 0, err
	}
	reg, err := slots.Read(env.StateDir)
	if err != nil {
		return 0, err
	}
	followOwners(reg, "") // in memory
	removed, skipped := 0, 0
	for _, w := range ws {
		if _, e := reg.Find(w.Path); e == nil { // not treenv's
			continue
		}
		v := judge(env, w.Path, nil, false)
		if v.why == "" && yes {
			var ok bool
			if v, ok = pruneOne(env, w.Path); !ok {
				failed++
				continue
			}
		}
		if v.why != "" {
			skipped++
			fmt.Fprintf(env.Stdout, "skip %s %s %s\n", shown(w.Path), shown(w.Branch), shown(strings.Join(strings.Fields(v.why), " ")))
			for _, p := range v.paths {
				fmt.Fprintf(env.Stdout, "  %s\n", shown(p))
			}
			printUnnamed(env, v)
			continue
		}
		removed++
		if !yes {
			fmt.Fprintf(env.Stdout, "remove %s %s %s\n", shown(w.Path), shown(w.Branch), v.merged)
			if kept := append(slices.Clone(v.volumes), v.unlisted...); len(kept) > 0 {
				fmt.Fprintf(env.Stdout, "  keeps volumes: %s\n", strings.Join(kept, " "))
			}
			continue
		}
		fmt.Fprintf(env.Stdout, "removed %s %s %s\n", shown(w.Path), shown(w.Branch), v.merged)
		printKept(env, v)
	}
	switch {
	case removed+skipped+failed == 0:
		fmt.Fprintln(env.Stdout, "no worktrees set up by treenv here")
	case yes:
		fmt.Fprintf(env.Stdout, "%d removed, %d skipped, %d failed\n", removed, skipped, failed)
	case removed == 0:
		fmt.Fprintln(env.Stdout, "nothing to remove")
	default:
		fmt.Fprintln(env.Stdout, "run `treenv prune --yes` to do it")
	}
	return failed, nil
}

// printKept says how to delete the volumes a removed worktree leaves behind.
func printKept(env Env, v verdict) {
	if len(v.volumes) > 0 {
		fmt.Fprintf(env.Stdout, "  volumes kept; to delete their data for good:\n  docker volume rm %s\n", strings.Join(v.volumes, " "))
	}
	for _, p := range v.unlisted {
		fmt.Fprintf(env.Stdout, "  any volumes of Compose project %s were kept; to list them:\n  docker volume ls --filter label=com.docker.compose.project=%s\n", p, p)
	}
}

// printUnnamed names the volumes nothing can link to a worktree that stays, now that its stopped
// containers may be gone. It gives no command to delete them: the worktree may still need the data.
func printUnnamed(env Env, v verdict) {
	if len(v.unnamed) > 0 {
		fmt.Fprintf(env.Stdout, "  unnamed volumes of its stopped containers, kept: %s\n", strings.Join(v.unnamed, " "))
	}
}

// verdict is whether a worktree can go: why is the reason to keep it, "" if it can.
type verdict struct {
	why      string
	paths    []string // the files behind why
	merged   string   // how its branch was merged
	volumes  []string // what removing it leaves behind
	unnamed  []string // those of volumes that only their containers lead to
	unlisted []string // Compose projects whose volumes couldn't be listed
}

// skipped carries a verdict reached just before the removal out of removeWorktree.
type skipped struct{ verdict }

func (s skipped) Error() string { return s.why }

// pruneOne removes the worktree at path, after checking everything again under a claim: before stopping
// its containers and once more before git removes it. ok is false if the removal failed.
func pruneOne(env Env, path string) (v verdict, ok bool) {
	src, err := git.Source(env.Dir) // later git calls need a worktree that stays
	if err != nil {
		return verdict{why: err.Error()}, true
	}
	claim, err := slots.NewClaim(env.StateDir, path, "prune")
	if err != nil {
		return verdict{why: err.Error()}, true
	}
	defer claim.Release()
	if v = judge(env, path, claim, false); v.why != "" {
		return v, true
	}
	err = removeWorktree(env, src.Path, path, false, func() error {
		if last := judge(env, path, claim, true); last.why != "" {
			return skipped{last}
		}
		return nil
	})
	var s skipped
	if errors.As(err, &s) {
		s.unnamed = v.unnamed
		return s.verdict, true
	}
	if err == nil {
		return v, true
	}
	warnf(env, "%v", err)
	ws, lerr := git.List(src.Path)
	switch {
	case lerr != nil || slices.ContainsFunc(ws, func(w git.Worktree) bool { return w.Path == path }):
		printUnnamed(env, v)
		return v, false
	case folderExists(path): // git has forgotten it, so nothing but a person can finish the job
		fmt.Fprintf(env.Stdout, "partially removed: delete %s by hand\n", shown(path))
		printKept(env, v)
		return v, false
	}
	// Someone else removed it. A slot not freed here is freed by the next up.
	err = slots.Update(env.StateDir, func(r *slots.Registry) error {
		if s, e := r.Find(path); e != nil {
			r.Release(s)
		}
		return nil
	})
	if err != nil {
		warnf(env, "%v", err)
	}
	return v, true
}

// judge runs every check on the worktree at path, reading everything anew. claim is the caller's, if it has
// one. With final, containers that are merely stopped count too: they should be gone by then.
func judge(env Env, path string, claim *slots.Claim, final bool) verdict {
	keep := func(format string, a ...any) verdict { return verdict{why: fmt.Sprintf(format, a...)} }
	ws, err := git.List(env.Dir)
	if err != nil {
		return keep("%v", err)
	}
	i := slices.IndexFunc(ws, func(w git.Worktree) bool { return w.Path == path })
	if i < 0 {
		return keep("already removed")
	}
	src, err := git.Source(env.Dir)
	if err != nil {
		return keep("%v", err)
	}
	w := ws[i]
	switch {
	case i == 0:
		return keep("main worktree")
	case path == src.Path:
		return keep("source worktree")
	case w.Locked:
		return keep("locked")
	case w.Prunable:
		return keep("its folder or .git file is missing")
	case w.Detached:
		return keep("detached HEAD")
	}
	if real, err := filepath.EvalSymlinks(path); err != nil {
		return keep("%v", err)
	} else if real != path { // git would empty the folder the link points at
		return keep("its path goes through a symlink to %s", real)
	}
	if !isWorktreeRoot(path) {
		return keep("not a worktree root (its .git file is missing?)")
	}
	if why := inUse(env, path); why != "" {
		return keep("%s", why)
	}
	if claim == nil {
		if by, err := slots.Busy(env.StateDir, path); err != nil {
			return keep("%v", err)
		} else if by != "" {
			return keep("treenv %s is working on it", by)
		}
	} else if !claim.Held() {
		return keep("another treenv may have started working on it")
	}
	if why, err := git.Unsaved(path); err != nil {
		return keep("%v", err)
	} else if why != "" {
		return keep("%s", why)
	}
	ok, merged, err := git.Merged(path, git.DefaultBranch(path), w.Branch)
	if err != nil {
		return keep("%v", err)
	} else if !ok {
		return keep("%s", merged)
	}
	v := verdict{merged: merged}

	reg, err := slots.Read(env.StateDir)
	if err != nil {
		return keep("%v", err)
	}
	followOwners(reg, path)
	_, e := reg.Find(path)
	if e == nil {
		return keep("no longer has a slot")
	}
	gitDir, err := git.Dir(path)
	if err != nil {
		return keep("%v", err)
	}
	own, _, err := readNames(gitDir)
	if err != nil {
		return keep("can't read its Compose project names: %v", err)
	}
	var projects []slots.Project
	for _, p := range append(slices.Clone(e.Projects), own...) {
		if !slices.ContainsFunc(projects, func(q slots.Project) bool { return q.Name == p.Name }) {
			projects = append(projects, p)
		}
	}
	if len(projects) > 0 {
		common, err := git.CommonDir(path)
		if err != nil {
			return keep("%v", err)
		}
		claims := otherClaims(common, path)
		for _, p := range projects {
			if why := sharedWith(reg, claims, path, own, p); why != "" {
				return keep("shared Compose project %s: %s", p.Name, why)
			}
		}
	}
	for _, p := range projects {
		ids, running, err := compose.ProjectContainers(p.Name)
		switch {
		case err != nil:
			return keep("can't check for running containers: %v", err)
		case running:
			return keep("its containers are running")
		case final && len(ids) > 0:
			return keep("its containers couldn't be removed")
		}
		names, err := compose.ProjectVolumes(p.Name)
		anon, aerr := compose.AnonymousVolumes(ids)
		v.volumes = append(append(v.volumes, names...), anon...)
		v.unnamed = append(v.unnamed, anon...)
		if err != nil || aerr != nil {
			v.unlisted = append(v.unlisted, p.Name)
		}
	}
	// Compose uses a name of its own where treenv couldn't set one (a committed .env) or with -p.
	started, err := compose.StartedIn()
	if err != nil && len(projects) > 0 {
		return keep("can't check for running containers: %v", err)
	}
	for _, name := range slices.Sorted(maps.Keys(started)) {
		if slices.ContainsFunc(projects, func(p slots.Project) bool { return p.Name == name }) {
			continue // judged above
		}
		if slices.ContainsFunc(started[name], func(dir string) bool {
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				dir = real
			}
			return within(path, dir)
		}) {
			return keep("Compose project %s was started in it; run `docker compose -p %s down` first", name, name)
		}
	}
	for _, d := range e.Ports {
		if p, ok := parsePort(d); ok && p.Key != "" && portBusy(p.Port) {
			return keep("something is listening on its port %d (%s)", p.Port, p.Key)
		}
	}
	// Last, so a file written while the rest ran is seen.
	why, paths, err := blockers(path, src.Path, readWritten(env, gitDir))
	if err != nil {
		return keep("%v", err)
	} else if why != "" {
		return keep("%s", why)
	} else if len(paths) > 0 {
		return verdict{why: "files that may be the only copy", paths: paths}
	}
	return v
}

// inUse says who works inside the worktree: this shell, or on Linux any process of this user.
func inUse(env Env, path string) string {
	if dir, err := filepath.EvalSymlinks(env.Dir); err != nil || within(path, dir) {
		return "you are in it"
	}
	if runtime.GOOS != "linux" {
		return ""
	}
	cwds, _ := filepath.Glob("/proc/[0-9]*/cwd")
	for _, c := range cwds { // other users' can't be read
		if dir, err := os.Readlink(c); err == nil && within(path, dir) {
			return "in use by process " + filepath.Base(filepath.Dir(c))
		}
	}
	return ""
}

// shown puts text from the repository on one line and quotes it if it could break out of that line or
// hide part of itself on a terminal.
func shown(s string) string {
	if !utf8.ValidString(s) || strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.Quote(s)
	}
	return s
}
