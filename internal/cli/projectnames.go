package cli

import (
	"encoding/json"
	"errors"
	"maps"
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

func writeNames(gitDir string, ps []slots.Project) error { return writeJSON(gitDir, namesFile, ps) }

// writeJSON replaces gitDir's file name with v in one step, so a reader never sees half of it.
func writeJSON(gitDir, name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(gitDir, name+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(b)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(tmp.Name(), filepath.Join(gitDir, name))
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
	recs, unreadable := allNames(common)
	c.unreadable = unreadable
	for _, rec := range recs {
		if sameFile(rec.gitDir, self) {
			continue
		}
		at := rec.worktree
		if at == "" {
			at = rec.gitDir
		}
		for _, p := range rec.projects {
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

type namesRecord struct {
	gitDir   string
	worktree string // "" if unknown
	projects []slots.Project
	has      bool // a names file exists, readable or not
}

// allNames reads the names file of every git directory of the repository at common. unreadable says
// why one couldn't be read, "" if all could.
func allNames(common string) (recs []namesRecord, unreadable string) {
	dirs := []string{common}
	entries, err := os.ReadDir(filepath.Join(common, "worktrees"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		unreadable = "cannot read " + filepath.Join(common, "worktrees")
	}
	for _, e := range entries {
		if e.IsDir() { // skip stray files such as .DS_Store
			dirs = append(dirs, filepath.Join(common, "worktrees", e.Name()))
		}
	}
	for _, d := range dirs {
		ps, has, err := readNames(d)
		if err != nil {
			unreadable = "cannot read " + filepath.Join(d, namesFile)
		}
		recs = append(recs, namesRecord{gitDir: d, worktree: worktreeOf(d, common), projects: ps, has: has})
	}
	return recs, unreadable
}

// worktreeOf returns the folder of the worktree whose git directory is d, or "" if unknown.
func worktreeOf(d, common string) string {
	if d == common { // the main worktree; a bare repository or --separate-git-dir leaves it unknown
		if filepath.Base(common) == ".git" {
			return filepath.Dir(common)
		}
		return ""
	}
	b, err := os.ReadFile(filepath.Join(d, "gitdir")) // "<worktree>/.git"
	if err != nil {
		return ""
	}
	p := filepath.FromSlash(strings.TrimSpace(string(b)))
	if !filepath.IsAbs(p) { // worktree.useRelativePaths: relative to d
		p = filepath.Join(d, p)
	}
	return filepath.Dir(p)
}

// followOwners gives each slot entry to the worktree that claims its projects, when that is not the
// folder at the entry's path. After `git worktree move` the entry must go with the worktree, whose
// containers hold the slot's ports, and not to a new worktree at the old path. All owners are found
// before any entry moves, so worktrees moved past each other keep their entries. self is the caller's
// worktree as the registry spells it, or "". It returns the entries nobody alive claims whose path
// holds a folder, which Stale misses: those whose owner is gone stay in r, the others are released.
func followOwners(r *slots.Registry, self string) map[int]*slots.Entry {
	recs := map[string][]namesRecord{}
	orphaned := map[int]*slots.Entry{}
	final := map[int]string{} // where each entry ends up
	alive := map[int]bool{}   // claimed by a worktree whose folder exists
	for s, e := range r.Slots {
		if e == nil {
			continue
		}
		final[s] = e.Path
		o := ""
		if e.Repo != "" {
			if _, ok := recs[e.Repo]; !ok {
				recs[e.Repo], _ = allNames(e.Repo)
			}
			o = ownerOf(recs[e.Repo], e)
		}
		switch {
		case o == "":
		case !folderExists(o):
			if folderExists(e.Path) {
				orphaned[s] = e
			}
		default:
			alive[s] = true
			if self != "" && sameFile(o, self) {
				o = self
			}
			if !sameFile(o, e.Path) {
				final[s] = o
			}
		}
	}
	// One entry per path: a claimed one wins, then one already there (the worktree's .env has its ports),
	// then the lowest slot. A loser that is claimed is a leftover from before a move, and its owner's
	// entry lists the same names.
	// shortcut: a project only the leftover lists keeps running; stop it by hand if that is ever seen.
	better := func(a, b int) bool {
		if alive[a] != alive[b] {
			return alive[a]
		}
		return final[a] == r.Slots[a].Path && final[b] != r.Slots[b].Path
	}
	winner := map[string]int{}
	for _, s := range slices.Sorted(maps.Keys(final)) {
		w, taken := winner[final[s]]
		if !taken {
			winner[final[s]] = s
			continue
		}
		if better(s, w) {
			winner[final[s]] = s
			s, w = w, s
		}
		if !alive[s] {
			orphaned[s] = r.Slots[s]
		}
		r.Release(s)
	}
	for s, p := range final {
		if e := r.Slots[s]; e != nil {
			e.Path = p
		}
	}
	return orphaned
}

// ownerOf returns the worktree of recs that claims one of e's projects, or "". A names file decides; a
// worktree without one (made by treenv v0.2) claims by its untracked .env, the one at e's path first,
// as a .env may have been copied.
func ownerOf(recs []namesRecord, e *slots.Entry) string {
	var fileless []string
	for _, rec := range recs {
		if rec.worktree == "" {
			continue
		}
		for _, p := range e.Projects {
			if slices.ContainsFunc(rec.projects, func(q slots.Project) bool { return q.Name == p.Name }) {
				return rec.worktree
			}
		}
		if !rec.has {
			if sameFile(rec.worktree, e.Path) {
				fileless = append([]string{rec.worktree}, fileless...)
			} else {
				fileless = append(fileless, rec.worktree)
			}
		}
	}
	for _, w := range fileless {
		for _, p := range e.Projects {
			if envClaims(w, p) {
				return w
			}
		}
	}
	return ""
}

// envClaims reports whether the untracked .env in worktree's folder p.Dir names project p.
func envClaims(worktree string, p slots.Project) bool {
	rel := path.Join(p.Dir, ".env")
	data, err := readOptional(filepath.Join(worktree, filepath.FromSlash(rel)))
	if err != nil || data == nil {
		return false
	}
	name, _ := envfile.Parse(data).Get("COMPOSE_PROJECT_NAME")
	return name == p.Name && !git.IsTracked(worktree, rel) // git only for a match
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
		if envClaims(w, p) {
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
