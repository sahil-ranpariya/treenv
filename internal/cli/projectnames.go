package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sahil-ranpariya/treenv/internal/envfile"
	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/names"
	"github.com/sahil-ranpariya/treenv/internal/slots"
)

// namesFile records a worktree's Compose project names in its git directory, which `git worktree
// move` and `repair` keep. rm deletes volumes by project name, so a name must belong to one worktree.
const namesFile = "treenv-projects.json"

// readNames returns gitDir's recorded projects and whether it has the file at all.
func readNames(gitDir string) ([]slots.Project, bool, error) {
	b, err := os.ReadFile(filepath.Join(gitDir, namesFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	var ps []slots.Project
	if err == nil {
		err = json.Unmarshal(b, &ps)
	}
	return ps, true, err
}

func writeNames(gitDir string, ps []slots.Project) error {
	b, err := json.Marshal(ps)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(gitDir, namesFile+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(b)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(tmp.Name(), filepath.Join(gitDir, namesFile))
	}
	if werr != nil {
		os.Remove(tmp.Name())
	}
	return werr
}

// envProjectName is the COMPOSE_PROJECT_NAME of an untracked .env in the worktree's folder dir, or "".
// A tracked one comes from a branch, which must not get to claim or take a project.
func envProjectName(worktree, dir string) string {
	rel := path.Join(dir, ".env")
	data, err := readOptional(filepath.Join(worktree, filepath.FromSlash(rel)))
	if err != nil || data == nil || git.IsTracked(worktree, rel) {
		return ""
	}
	name, _ := envfile.Parse(data).Get("COMPOSE_PROJECT_NAME")
	return name
}

// nameClaims is what the repository's other worktrees say their Compose projects are.
type nameClaims struct {
	recorded   map[string]string // project name -> the worktree whose names file lists it
	fileless   []string          // worktrees without one (made by treenv v0.2): their .env speaks for them
	unreadable string            // why some claim can't be known, "" if all are
}

// otherClaims reads the claims of every worktree but target. The git directories are read directly,
// so a worktree moved with a plain `mv`, which git still lists at its old path, keeps its claim.
func otherClaims(common, target string) nameClaims {
	c := nameClaims{recorded: map[string]string{}}
	self, err := git.Dir(target)
	ws, lerr := git.List(target)
	if err != nil || lerr != nil {
		c.unreadable = "git can't list the worktrees"
		return c
	}
	dirs := []string{common}
	entries, err := os.ReadDir(filepath.Join(common, "worktrees"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		c.unreadable = "cannot read " + filepath.Join(common, "worktrees")
	}
	for _, e := range entries {
		if e.IsDir() { // skip stray files such as .DS_Store
			dirs = append(dirs, filepath.Join(common, "worktrees", e.Name()))
		}
	}
	for _, d := range dirs {
		if sameFile(d, self) {
			continue
		}
		ps, _, err := readNames(d)
		if err != nil {
			c.unreadable = "cannot read " + filepath.Join(d, namesFile)
		}
		at := d
		if b, err := os.ReadFile(filepath.Join(d, "gitdir")); err == nil { // "<worktree>/.git"
			p := filepath.FromSlash(strings.TrimSpace(string(b)))
			if !filepath.IsAbs(p) { // worktree.useRelativePaths: relative to d
				p = filepath.Join(d, p)
			}
			at = filepath.Dir(p)
		}
		for _, p := range ps {
			c.recorded[p.Name] = at
		}
	}
	for _, w := range ws {
		if w.Bare || w.Path == target {
			continue
		}
		if d, err := git.Dir(w.Path); err == nil {
			if _, has, err := readNames(d); !has || err != nil {
				c.fileless = append(c.fileless, w.Path)
			}
		}
	}
	return c
}

func sameFile(a, b string) bool {
	x, errX := os.Stat(a)
	y, errY := os.Stat(b)
	return errX == nil && errY == nil && os.SameFile(x, y)
}

// by returns the worktree that claims p, or "".
func (c nameClaims) by(p slots.Project) string {
	if at := c.recorded[p.Name]; at != "" {
		return at
	}
	for _, w := range c.fileless {
		if envProjectName(w, p.Dir) == p.Name {
			return w
		}
	}
	return ""
}

// sharedWith says why p, a project of the worktree at target, may not be its alone, or "". own is target's
// names file: an entry left at a folder that is gone doesn't dispute a name recorded there.
func sharedWith(r *slots.Registry, c nameClaims, target string, own []slots.Project, p slots.Project) string {
	if c.unreadable != "" {
		return c.unreadable + ", so another worktree may use it too"
	}
	if at := c.by(p); at != "" {
		return at + " uses it too"
	}
	mine := slices.ContainsFunc(own, func(o slots.Project) bool { return o.Name == p.Name })
	for _, e := range r.Slots {
		if e == nil || e.Path == target || (mine && !folderExists(e.Path)) {
			continue
		}
		if slices.ContainsFunc(e.Projects, func(o slots.Project) bool { return o.Name == p.Name }) {
			return e.Path + " uses it too"
		}
	}
	return ""
}

// freeName returns p with a name nobody else claims or lists: p's own, else one hashed with a counter.
func freeName(r *slots.Registry, c nameClaims, common, target, slug string, p slots.Project) (slots.Project, string) {
	taken := func(q slots.Project) string {
		if at := c.by(q); at != "" {
			return at
		}
		return projectUser(r, target, q.Name) // every entry left exists: up has released the stale ones
	}
	first := taken(p)
	folder := p.Dir
	if folder == "." {
		folder = ""
	}
	for n := 1; taken(p) != ""; n++ {
		p.Name = names.ProjectName(git.RepoName(common), slug, folder, target+"\x00"+strconv.Itoa(n))
	}
	return p, first
}
