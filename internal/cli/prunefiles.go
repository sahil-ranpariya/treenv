package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/sahil-ranpariya/treenv/internal/compose"
	"github.com/sahil-ranpariya/treenv/internal/git"
)

// cacheDirs hold only what a tool can make again, wherever they are.
var cacheDirs = []string{"node_modules", ".venv", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache",
	".tox", ".gradle", ".next", ".nuxt", ".svelte-kit", ".turbo", ".parcel-cache", ".vite"}

// buildDirs could be anyone's, so they count as rebuildable only beside a tracked file of the tool that makes them.
var buildDirs = map[string][]string{
	"vendor":   {"composer.json", "go.mod", "Gemfile"},
	"target":   {"Cargo.toml", "pom.xml"},
	"dist":     {"package.json", "pyproject.toml", "setup.py"},
	"coverage": {"package.json"},
	"htmlcov":  {"pyproject.toml", "setup.py"},
}

// worktreeFiles decides which files of a worktree can be deleted with it.
type worktreeFiles struct {
	root, src string // src is the source worktree
	tracked   map[string]bool
	written   *written
}

// blockers walks every file under target, because `git worktree remove` deletes ignored files without a
// word. why is set when something rules out the removal whatever the files are; paths lists the files that
// may be the only copy of something, a folder holding nothing else once, as "folder/".
func blockers(target, src string, w *written) (why string, paths []string, err error) {
	tracked, err := git.LsFiles(target)
	if err != nil {
		return "", nil, err
	}
	f := worktreeFiles{root: target, src: src, tracked: map[string]bool{}, written: w}
	mixed := map[string]bool{} // folders that hold something tracked or disposable
	mix := func(rel string) {
		for d := path.Dir(rel); d != "." && !mixed[d]; d = path.Dir(d) {
			mixed[d] = true
		}
	}
	for _, rel := range tracked {
		f.tracked[rel] = true
		mix(rel)
	}
	if why, err = mountUnder(target); why != "" || err != nil {
		return why, nil, err
	}
	parent, err := os.Stat(filepath.Dir(target))
	if err != nil {
		return "", nil, err
	}
	device, _ := dirOwner(parent)

	var blocked []string
	stop := func(format string, args ...any) error {
		why = fmt.Sprintf(format, args...)
		return fs.SkipAll
	}
	err = filepath.WalkDir(target, func(p string, d fs.DirEntry, err error) error {
		r, rerr := filepath.Rel(target, p)
		if rerr != nil {
			return rerr
		}
		rel := filepath.ToSlash(r)
		if err != nil {
			return stop("can't read %s", shown(rel))
		}
		if strings.EqualFold(path.Base(rel), ".git") {
			if rel == ".git" {
				return nil
			}
			return stop("holds another git repository: %s", shown(rel))
		}
		if d.IsDir() {
			fi, err := d.Info()
			if err != nil {
				return stop("can't read %s", shown(rel))
			}
			// git stops half-way at a folder it can't empty, with the worktree already off its list.
			dev, mine := dirOwner(fi)
			if !mine {
				return stop("no permission to delete what is in %s", shown(rel))
			}
			if dev != device {
				return stop("%s is on another disk", shown(rel))
			}
			return nil
		}
		if f.tracked[rel] {
			return nil
		}
		if f.disposable(rel, d.Type()) {
			mix(rel)
		} else {
			blocked = append(blocked, rel)
		}
		return nil
	})
	if why != "" || err != nil {
		return why, nil, err
	}
	for _, rel := range blocked {
		for d := path.Dir(rel); d != "." && !mixed[d]; d = path.Dir(d) {
			rel = d + "/"
		}
		if !slices.Contains(paths, rel) {
			paths = append(paths, rel)
		}
	}
	return "", paths, nil
}

// disposable reports whether an untracked file can be made again or is still elsewhere.
func (f *worktreeFiles) disposable(rel string, typ fs.FileMode) bool {
	if strings.Contains("/"+rel, "/.venv/var/") { // an installed Flask app keeps its database there
		return false
	}
	for d := path.Dir(rel); d != "."; d = path.Dir(d) {
		if f.rebuildable(d) {
			return true
		}
	}
	if typ == fs.ModeSymlink { // only the link is deleted
		return f.rebuildable(rel)
	}
	if !typ.IsRegular() {
		return false
	}
	name := path.Base(rel)
	if slices.Contains([]string{".DS_Store", "Thumbs.db", ".eslintcache", ".coverage"}, name) ||
		strings.HasSuffix(name, ".tsbuildinfo") || strings.HasSuffix(name, ".pyc") {
		return true
	}
	p := filepath.Join(f.root, filepath.FromSlash(rel))
	if name == compose.OverrideFile && startsWith(p, compose.OverrideHeader) {
		return true
	}
	// Never equal for a plain copy, whose content only the source can vouch for.
	if sum := f.written.files[rel]; sum != "" && fileHash(p) == sum {
		return true
	}
	return f.sameInSource(rel, p)
}

// rebuildable reports whether the folder at rel is one a tool fills.
func (f *worktreeFiles) rebuildable(rel string) bool {
	dir, name := path.Split(rel)
	beside := func(dir string, names []string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return f.tracked[dir+n] })
	}
	if strings.HasSuffix(name, ".egg-info") {
		python := buildDirs["htmlcov"]
		up, isSrc := strings.CutSuffix("/"+dir, "/src/")
		return beside(dir, python) || isSrc && beside(strings.TrimPrefix(up+"/", "/"), python)
	}
	return slices.Contains(cacheDirs, name) || beside(dir, buildDirs[name])
}

// sameInSource reports whether the source worktree has the same file. One that is really inside this
// worktree, through a link, is not a second copy.
func (f *worktreeFiles) sameInSource(rel, p string) bool {
	q := filepath.Join(f.src, filepath.FromSlash(rel))
	a, errA := os.Lstat(p)
	b, errB := os.Lstat(q)
	if errA != nil || errB != nil || !b.Mode().IsRegular() || a.Size() != b.Size() || os.SameFile(a, b) {
		return false
	}
	real, err := filepath.EvalSymlinks(q)
	if err != nil || within(f.root, real) {
		return false
	}
	sum := fileHash(p)
	return sum != "" && sum == fileHash(q)
}

// within reports whether p is root or below it. Both must be resolved.
func within(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}

// fileHash is the file's SHA-256, or "" if it can't be read.
func fileHash(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func startsWith(p, prefix string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, len(prefix))
	_, err = io.ReadFull(f, b)
	return err == nil && bytes.Equal(b, []byte(prefix))
}

// mountUnder names a mount at or below root on Linux: git would delete what is mounted there. A bind mount
// is on the same device, so only this list shows it.
func mountUnder(root string) (string, error) {
	if runtime.GOOS != "linux" {
		return "", nil
	}
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return "", err
	}
	unescape := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	for _, line := range strings.Split(string(b), "\n") {
		if fields := strings.Fields(line); len(fields) > 4 {
			if at := unescape.Replace(fields[4]); within(root, at) {
				return shown(at) + " is a mount", nil
			}
		}
	}
	return "", nil
}
