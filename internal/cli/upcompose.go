package cli

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sahil-ranpariya/treenv/internal/compose"
	"github.com/sahil-ranpariya/treenv/internal/config"
	"github.com/sahil-ranpariya/treenv/internal/envfile"
	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/names"
	"github.com/sahil-ranpariya/treenv/internal/ports"
	"github.com/sahil-ranpariya/treenv/internal/slots"
)

// composeProjects names one Compose project per folder holding a tracked compose file.
func composeProjects(tracked []string, common, target, slug string) []slots.Project {
	var out []slots.Project
	seen := map[string]bool{}
	for _, rel := range tracked {
		dir := path.Dir(rel)
		if !compose.IsComposeFile(rel) || seen[dir] {
			continue
		}
		seen[dir] = true
		folder := dir
		if dir == "." {
			folder = ""
		}
		out = append(out, slots.Project{Name: names.ProjectName(git.RepoName(common), slug, folder, target), Dir: dir})
	}
	return out
}

// keepProjectNames gives each project the name already stored for its folder, so a renamed
// branch or a detached HEAD doesn't orphan the worktree's containers and volumes.
func keepProjectNames(projects, stored []slots.Project) {
	for i := range projects {
		for _, s := range stored {
			if s.Dir == projects[i].Dir {
				projects[i].Name = s.Name
			}
		}
	}
}

// composePorts checks Docker and reads each project's published ports, resolved with the source
// folder's .env and .envrc, plus their base ports. Without projects or Docker it returns no ports.
func composePorts(env Env, src, target string, projects []slots.Project, available func() bool, cfg config.Config) (published [][]compose.Port, bases []int, err error) {
	if len(projects) == 0 {
		return nil, nil, nil
	}
	if !available() {
		warnf(env, "docker compose not found; skipping Compose isolation")
		return nil, nil, nil
	}
	if v, _ := compose.Version(); !compose.VersionOK(v) {
		return nil, nil, fmt.Errorf("docker compose 2.24 or newer is required (found %s)", v)
	}
	for _, p := range projects {
		dir := filepath.Join(target, filepath.FromSlash(p.Dir))
		envFile := filepath.Join(src, filepath.FromSlash(p.Dir), ".env")
		if _, err := os.Stat(envFile); err != nil {
			envFile = ""
		}
		srcFiles, sep, err := sourceComposeFile(src, p.Dir)
		if err != nil {
			return nil, nil, err
		}
		vars, err := direnvPorts(src, p.Dir, cfg)
		if err != nil {
			return nil, nil, err
		}
		ps, err := compose.Published(dir, composeFileList(srcFiles, sep, dir), envFile, vars)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", p.Dir, err)
		}
		published = append(published, ps)
		bases = append(bases, compose.BasePorts(ps)...)
	}
	return published, bases, nil
}

// direnvPorts returns the port keys treenv owns in the .envrc direnv loads for dir under root (the
// nearest one up to root, plus its .envrc.local), at their values there. `compose config` gets them in
// place of the shell's: run from a worktree, the shell holds that worktree's shifted ports.
func direnvPorts(root, dir string, cfg config.Config) (map[string]string, error) {
	for d := dir; ; d = path.Dir(d) {
		at := filepath.Join(root, filepath.FromSlash(d))
		rc, err := readOptional(filepath.Join(at, ".envrc"))
		if err != nil {
			return nil, err
		}
		if rc != nil {
			local, err := readOptional(filepath.Join(at, ".envrc.local"))
			if err != nil {
				return nil, err
			}
			vals := envfile.Parse(rc).Map()
			maps.Copy(vals, envfile.Parse(local).Map())
			out := map[string]string{}
			for k, p := range ports.Owned(vals, cfg.Ports.ExtraKeys, cfg.Ports.SkipKeys) {
				out[k] = strconv.Itoa(p)
			}
			return out, nil
		}
		if d == "." {
			return nil, nil
		}
	}
}

// sourceComposeFile returns the COMPOSE_FILE set by the source folder's .env ("" if unset) and the
// separator Compose splits it on: that .env's COMPOSE_PATH_SEPARATOR, else the OS default.
func sourceComposeFile(src, dir string) (files, sep string, err error) {
	data, err := readOptional(filepath.Join(src, filepath.FromSlash(dir), ".env"))
	f := envfile.Parse(data)
	files, _ = f.Get("COMPOSE_FILE")
	if sep, _ = f.Get("COMPOSE_PATH_SEPARATOR"); sep == "" {
		sep = compose.PathSeparator()
	}
	return files, sep, err
}

// composeFileList returns the files Compose loads in dir: the source's COMPOSE_FILE entries
// (minus empty ones and treenv's override), else the folder's default files.
func composeFileList(composeFile, sep, dir string) []string {
	var files []string
	for _, f := range strings.Split(composeFile, sep) {
		if f != "" && f != compose.OverrideFile {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return compose.Files(dir)
	}
	return files
}

// downStale stops the Compose projects of freed stale slots, keeping volumes, except those a
// worktree still uses (it was moved). Failures are warnings.
func downStale(env Env, stale map[int]*slots.Entry, available func() bool, inUse func(slots.Project) bool) {
	for _, e := range stale {
		for _, p := range e.Projects {
			if inUse(p) {
				continue
			}
			if !available() {
				return
			}
			if err := compose.Down("", p.Name); err != nil {
				warnf(env, "%v", err)
			}
		}
	}
}

// isolateCompose writes each project's port override and the COMPOSE_* keys of its folder's .env.
// It returns the shifted ports and their "<project> <service> <port>" display lines.
func isolateCompose(env Env, wrote *written, src, target string, projects []slots.Project, published [][]compose.Port, slot int) (shifted []int, display []string, err error) {
	for i, ps := range published {
		p := projects[i]
		envRel := path.Join(p.Dir, ".env")
		if git.IsTracked(target, envRel) {
			warnf(env, "%s is tracked; skipping Compose isolation for %s", envRel, p.Dir)
			continue
		}
		if fi, err := os.Lstat(filepath.Join(target, filepath.FromSlash(envRel))); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			warnf(env, "%s is a symlink; skipping Compose isolation for %s", envRel, p.Dir)
			continue
		}
		if outsideTarget(target, envRel) {
			warnf(env, "%s is outside the worktree (symlinked folder); skipping Compose isolation for %s", envRel, p.Dir)
			continue
		}
		dir := filepath.Join(target, filepath.FromSlash(p.Dir))
		files, sep, err := sourceComposeFile(src, p.Dir)
		if err != nil {
			return nil, nil, err
		}
		list := composeFileList(files, sep, dir)
		// Host ports come from the source's values; container ports from this worktree's own .env
		// (just written), since `${PORT}:${PORT}` makes the app listen on the shifted port.
		targetEnv := filepath.Join(dir, ".env")
		if _, err := os.Stat(targetEnv); err != nil {
			targetEnv = ""
		}
		resolved, err := compose.Published(dir, list, targetEnv, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", p.Dir, err)
		}
		withTargets, mismatched := compose.WithTargets(ps, resolved)
		for _, svc := range mismatched {
			warnf(env, "%s: service %s has a different number of ports in this worktree; keeping the source's container ports", p.Dir, svc)
		}
		override, err := compose.RenderOverride(withTargets, slot)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", p.Dir, err)
		}
		if err := writeChanged(wrote, target, path.Join(p.Dir, compose.OverrideFile), override); err != nil {
			return nil, nil, err
		}

		cur, err := readOptional(filepath.Join(target, filepath.FromSlash(envRel)))
		if err != nil {
			return nil, nil, err
		}
		f := envfile.Parse(cur)
		f.Set("COMPOSE_PROJECT_NAME", p.Name)
		join, _ := f.Get("COMPOSE_PATH_SEPARATOR") // what Compose splits on in this worktree
		if join == "" {
			join = compose.PathSeparator()
		}
		f.Set("COMPOSE_FILE", strings.Join(append(list, compose.OverrideFile), join))
		if err := writeChanged(wrote, target, envRel, f.Bytes()); err != nil {
			return nil, nil, err
		}

		for _, port := range ps {
			for _, b := range compose.BasePorts([]compose.Port{port}) {
				s := b + slot*ports.Step // RenderOverride already rejected overflow
				shifted = append(shifted, s)
				display = append(display, fmt.Sprintf("%s %s %d", p.Name, port.Service, s))
			}
		}
	}
	return shifted, display, nil
}
