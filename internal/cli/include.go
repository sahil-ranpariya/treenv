package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sahil-ranpariya/treenv/internal/git"
)

// includeFile lists, in gitignore syntax, the ignored files to copy into new worktrees.
const includeFile = ".worktreeinclude"

// maxIncluded caps one copied file: it is read into memory.
const maxIncluded = 64 << 20

// dependencyDirs are never walked or copied from: they are large, and installs rebuild them.
var dependencyDirs = []string{"node_modules", ".venv", "vendor"}

// copyIncluded copies the source's gitignored files that its .worktreeinclude names and target lacks.
// Only the main checkout's list is read: a branch must not widen what gets copied.
func copyIncluded(env Env, files *written, src, target string) error {
	list, err := readOptional(filepath.Join(src, includeFile))
	if err != nil || list == nil {
		return err
	}
	paths := []string{"--", "."}
	for _, d := range dependencyDirs {
		paths = append(paths, ":(exclude,glob)**/"+d+"/**")
	}
	matched, err := git.LsFiles(src, append([]string{"-o", "-i", "--exclude-from=" + includeFile}, paths...)...)
	if err != nil {
		return err
	}
	warnDependencyPattern(env, string(list))
	if len(matched) == 0 {
		return nil
	}
	ignored, err := git.LsFiles(src, append([]string{"-o", "-i", "--exclude-standard"}, paths...)...)
	if err != nil {
		return err
	}
	isIgnored := map[string]bool{}
	for _, rel := range ignored {
		isIgnored[rel] = true
	}
	// Only the env files the env logic lists are its business: it never looks inside a wholly ignored folder.
	envRels, err := envCandidates(src, ignoredArgs...)
	if err != nil {
		return err
	}
	for _, rel := range matched {
		if !isIgnored[rel] || slices.Contains(envRels, rel) {
			continue
		}
		fi, err := os.Lstat(filepath.Join(src, filepath.FromSlash(rel)))
		switch {
		case err != nil:
			return err
		case fi.IsDir(): // a nested repository or worktree
		case !fi.Mode().IsRegular():
			warnf(env, "%s is not a regular file; not copying it", rel)
		case fi.Size() > maxIncluded:
			warnf(env, "%s is larger than %d MiB; not copying it", rel, maxIncluded>>20)
		default:
			err := copyMissing(env, files, src, target, rel, maxIncluded)
			if errors.Is(err, fs.ErrPermission) {
				warnf(env, "%v; not copying it", err)
			} else if err != nil {
				return err
			}
		}
	}
	return nil
}

// warnDependencyPattern says once that a listed dependency folder is not copied.
func warnDependencyPattern(env Env, list string) {
	for _, line := range strings.Split(list, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == '!' {
			continue
		}
		if slices.ContainsFunc(strings.Split(line, "/"), func(s string) bool { return slices.Contains(dependencyDirs, s) }) {
			warnf(env, "%s: %s: treenv doesn't copy from dependency folders (%s)", includeFile, line, strings.Join(dependencyDirs, ", "))
			return
		}
	}
}
