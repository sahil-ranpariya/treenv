package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sahil-ranpariya/treenv/internal/clone"
	"github.com/sahil-ranpariya/treenv/internal/safefile"
)

// Seed is a worktree whose node_modules an eligible step may clone instead of installing. The zero
// value never clones.
type Seed struct {
	Root  string // the source worktree
	State string // its install record
}

// CloneTree is the clone itself; tests replace it, since most filesystems can't clone.
var CloneTree = clone.Tree

// cloneable are the installs a clone can stand in for, with the file each tool rewrites in
// node_modules on every install ("" when it writes none).
var cloneable = map[string]string{
	"npm ci":                         ".package-lock.json",
	"yarn install --frozen-lockfile": ".yarn-integrity", // Yarn Berry runs --immutable, so it isn't here
	"bun install --frozen-lockfile":  "",
}

// installScripts are the project's own package.json scripts that an install runs and a clone would not.
var installScripts = []string{"preinstall", "install", "postinstall", "prepublish", "preprepare", "prepare", "postprepare"}

// stampSuffix marks the record entry that tells which install a step's node_modules holds.
const stampSuffix = " (node_modules)"

// stamp changes when someone else installs into modules: the tool rewrites its marker file, or
// without one the folder itself changes.
func stamp(modules, marker string) string {
	fi, err := os.Stat(filepath.Join(modules, marker))
	if err != nil {
		fi, err = os.Stat(modules)
	}
	if err != nil {
		return ""
	}
	return fi.ModTime().UTC().Format(time.RFC3339Nano)
}

// fromSeed clones the seed's node_modules for s when the seed's record shows treenv installed them
// from this lockfile. false with a nil error means: install as usual.
func fromSeed(seed Seed, root string, s Step, name, hash string, out io.Writer) (bool, error) {
	marker, ok := cloneable[name]
	if !ok || seed.Root == "" || hash == "" || lockHash(seed.Root, s.Lock) != hash {
		return false, nil
	}
	modules := func(base, dir string) string { return filepath.Join(base, filepath.FromSlash(dir), "node_modules") }
	src := modules(seed.Root, s.Dir)
	before := stamp(src, marker)
	var record map[string]string
	b, err := os.ReadFile(seed.State)
	if err != nil || json.Unmarshal(b, &record) != nil {
		return false, nil
	}
	key := s.Dir + ": " + name
	if record[key] != hash || before == "" || record[key+stampSuffix] != before {
		return false, nil
	}
	dirs, packages := moduleDirs(seed.Root, s.Dir)
	// Read from the worktree being set up: its branch decides what an install here would run.
	if slices.ContainsFunc(packages, func(p string) bool { return runsScripts(filepath.Join(root, filepath.FromSlash(p))) }) {
		return false, nil
	}
	for _, dir := range dirs {
		if _, err := os.Lstat(modules(root, dir)); !errors.Is(err, fs.ErrNotExist) {
			return false, nil // never touch what is already there
		}
	}
	if len(dirs) == 0 {
		return false, nil
	}
	// A clone that is dropped again is only ever a folder this call has just made.
	var made []string
	undo := func(err error) (bool, error) {
		for _, m := range made {
			err = errors.Join(err, os.RemoveAll(m))
		}
		return false, err
	}
	for _, dir := range dirs {
		switch err := CloneTree(modules(seed.Root, dir), modules(root, dir)); {
		case errors.Is(err, errors.ErrUnsupported):
			return undo(nil)
		case err != nil:
			return undo(err)
		}
		made = append(made, modules(root, dir))
	}
	// An install running in the seed meanwhile can leave a copy that looks whole and isn't.
	if stamp(src, marker) != before {
		return undo(errors.New("the main checkout's node_modules changed while cloning"))
	}
	fmt.Fprintf(out, "treenv: node_modules in %s cloned from the main checkout (same lockfile)\n", s.Dir)
	return true, nil
}

// runsScripts reports whether installing the package in dir would run a script of its own. An
// unreadable package.json counts: when in doubt, install.
func runsScripts(dir string) bool {
	b, err := safefile.Read(filepath.Join(dir, "package.json"), 1<<20)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	var pkg struct{ Scripts map[string]string }
	if err != nil || json.Unmarshal(b, &pkg) != nil {
		return true
	}
	return slices.ContainsFunc(installScripts, func(n string) bool { return pkg.Scripts[n] != "" })
}

// moduleDirs returns the folders under root whose node_modules make up the install in dir (dir itself
// and the workspaces it links to), and every package folder of that install. It returns none if any
// link would not survive being copied to another worktree (absolute, or pointing out of this one), or
// if a node_modules is not a real folder.
func moduleDirs(root, dir string) (dirs, packages []string) {
	dirs, packages = []string{dir}, []string{dir}
	for i := 0; i < len(dirs); i++ {
		modules := filepath.Join(root, filepath.FromSlash(dirs[i]), "node_modules")
		if fi, err := os.Lstat(modules); err != nil || !fi.IsDir() {
			return nil, nil
		}
		err := filepath.WalkDir(modules, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.Type()&fs.ModeSymlink == 0 {
				return err
			}
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, filepath.Join(filepath.Dir(p), target))
			if filepath.IsAbs(target) || err != nil || !filepath.IsLocal(rel) {
				return fmt.Errorf("%s points outside the worktree", p)
			}
			to := path.Clean(filepath.ToSlash(rel))
			if slices.Contains(strings.Split(to, "/"), "node_modules") || slices.Contains(packages, to) {
				return nil
			}
			if fi, err := os.Stat(filepath.Join(root, rel)); err != nil || !fi.IsDir() {
				return nil
			}
			packages = append(packages, to)
			if _, err := os.Lstat(filepath.Join(root, rel, "node_modules")); err == nil {
				dirs = append(dirs, to)
			}
			return nil
		})
		if err != nil {
			return nil, nil
		}
	}
	return dirs, packages
}
