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
)

// Seed is a worktree whose node_modules an eligible step may clone instead of installing. The zero
// value never clones.
type Seed struct {
	Root  string // the source worktree
	State string // its install record
}

var cloneTree = clone.Tree // replaced by tests: most filesystems can't clone

// cloneable are the installs a clone can stand in for, with the file each tool rewrites in
// node_modules on every install ("" when it writes none).
var cloneable = map[string]string{
	"npm ci":                         ".package-lock.json",
	"yarn install --frozen-lockfile": ".yarn-integrity", // Yarn Berry runs --immutable, so it isn't here
	"bun install --frozen-lockfile":  "",
}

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
	dirs := moduleDirs(seed.Root, s.Dir)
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
		switch err := cloneTree(modules(seed.Root, dir), modules(root, dir)); {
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

// moduleDirs returns the folders under root whose node_modules make up the install in dir: dir itself
// and the workspaces it links to. It returns none if any link would not survive being copied to another
// worktree (absolute, or pointing out of this one), or if a node_modules is not a real folder.
func moduleDirs(root, dir string) []string {
	dirs := []string{dir}
	for i := 0; i < len(dirs); i++ {
		modules := filepath.Join(root, filepath.FromSlash(dirs[i]), "node_modules")
		if fi, err := os.Lstat(modules); err != nil || !fi.IsDir() {
			return nil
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
			if slices.Contains(strings.Split(to, "/"), "node_modules") || slices.Contains(dirs, to) {
				return nil
			}
			if _, err := os.Lstat(filepath.Join(root, rel, "node_modules")); err == nil {
				dirs = append(dirs, to)
			}
			return nil
		})
		if err != nil {
			return nil
		}
	}
	return dirs
}
