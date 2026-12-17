package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/sahil-ranpariya/treenv/internal/config"
	"github.com/sahil-ranpariya/treenv/internal/envfile"
	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/ports"
	"github.com/sahil-ranpariya/treenv/internal/safefile"
	"github.com/sahil-ranpariya/treenv/internal/slots"
)

// isEnvCandidate reports whether rel names an env file treenv copies and rewrites.
func isEnvCandidate(rel string) bool {
	b := path.Base(rel)
	if b != ".env" && b != ".envrc" && !strings.HasPrefix(b, ".env.") {
		return false
	}
	for _, s := range []string{".example", ".sample", ".template", ".dist", ".swp", ".swo", "~", ".bak", ".orig"} {
		if strings.HasSuffix(b, s) {
			return false
		}
	}
	return true
}

// envCandidates lists dir's env files with git ls-files args.
func envCandidates(dir string, args ...string) ([]string, error) {
	files, err := git.LsFiles(dir, args...)
	return envOnly(files), err
}

// envOnly keeps the env files of ls-files output; entries ending in "/" are collapsed ignored folders.
func envOnly(files []string) []string {
	var out []string
	for _, f := range files {
		if !strings.HasSuffix(f, "/") && isEnvCandidate(f) {
			out = append(out, f)
		}
	}
	return out
}

var ignoredArgs = []string{"-o", "-i", "--exclude-standard", "--directory"}

// maxEnvFile caps env, config and override reads: a committed symlink can point at anything.
const maxEnvFile = 1 << 20

func readOptional(p string) ([]byte, error) {
	b, err := safefile.Read(p, maxEnvFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

// copyEnvFiles copies the source's ignored env files that are missing in target, hiding new ones from git.
func copyEnvFiles(env Env, files *written, src, target string) error {
	rels, err := envCandidates(src, ignoredArgs...)
	if err != nil {
		return err
	}
	for _, rel := range rels {
		if err := copyMissing(env, files, src, target, rel, maxEnvFile); err != nil {
			return err
		}
	}
	return nil
}

// copyMissing copies src's rel to target unless something is already there, hiding it from git.
func copyMissing(env Env, files *written, src, target, rel string, max int64) error {
	dst := filepath.Join(target, filepath.FromSlash(rel))
	if _, err := os.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if outsideTarget(target, rel) {
		warnf(env, "%s is outside the worktree (symlinked folder); leaving it alone", rel)
		return nil
	}
	from := filepath.Join(src, filepath.FromSlash(rel))
	fi, err := os.Stat(from)
	if err != nil {
		return err
	}
	data, err := safefile.Read(from, max)
	if err != nil {
		return err
	}
	if err := excludeIfVisible(target, rel); errors.Is(err, errVisible) {
		warnf(env, "%v; not copying it", err)
		return nil
	} else if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	// Mode is the source's permission bits minus umask, like cp.
	if err := os.WriteFile(dst, data, fi.Mode().Perm()); err != nil {
		return err
	}
	files.created(rel, data)
	return nil
}

// errVisible: a file treenv would create stays visible to git, so `git add -A` would commit it.
var errVisible = errors.New("a .gitignore un-ignores it")

// excludeIfVisible hides a file treenv is about to create via info/exclude unless gitignore already covers it.
// info/exclude ranks below .gitignore, so a branch's "!/.env" still shows the file: that returns errVisible.
func excludeIfVisible(target, rel string) error {
	if git.IsIgnored(target, rel) {
		return nil
	}
	if err := git.AddExclude(target, excludePattern(rel)); err != nil {
		return err
	}
	if !git.IsIgnored(target, rel) {
		return fmt.Errorf("%s would be visible to git (%w)", rel, errVisible)
	}
	return nil
}

// excludePattern is the info/exclude pattern matching exactly the path rel: "/" plus rel with the
// gitignore specials \ * ? [ and spaces escaped, so a committed name can't match other files.
func excludePattern(rel string) string {
	var b strings.Builder
	b.WriteByte('/')
	for i := 0; i < len(rel); i++ { // bytes, not runes: a name need not be valid UTF-8
		if strings.IndexByte(`\*?[ `, rel[i]) >= 0 {
			b.WriteByte('\\')
		}
		b.WriteByte(rel[i])
	}
	return b.String()
}

// outsideTarget reports whether rel's folder under target resolves outside target, through a
// symlinked folder. A folder that doesn't exist yet is judged by its nearest existing ancestor.
func outsideTarget(target, rel string) bool {
	root, err := filepath.EvalSymlinks(target)
	if err != nil {
		return true
	}
	for dir := filepath.Dir(filepath.Join(target, filepath.FromSlash(rel))); ; dir = filepath.Dir(dir) {
		real, err := filepath.EvalSymlinks(dir)
		if errors.Is(err, fs.ErrNotExist) && dir != filepath.Dir(dir) {
			continue
		}
		if err != nil {
			return true
		}
		r, err := filepath.Rel(root, real)
		return err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator))
	}
}

// writeChanged writes data to rel under target unless it already holds it. It refuses tracked
// files and paths outside target, and hides a file it creates from git.
func writeChanged(files *written, target, rel string, data []byte) error {
	if outsideTarget(target, rel) {
		return fmt.Errorf("refusing to write %s: it is outside the worktree", rel)
	}
	p := filepath.Join(target, filepath.FromSlash(rel))
	// Never through a symlink: a branch can commit one under a name IsTracked misses (case on macOS).
	if fi, err := os.Lstat(p); err == nil && !fi.Mode().IsRegular() {
		return fmt.Errorf("refusing to write %s: not a regular file", rel)
	}
	old, rerr := safefile.Read(p, maxEnvFile)
	switch {
	case rerr == nil && bytes.Equal(old, data):
		return nil
	case git.IsTracked(target, rel):
		return fmt.Errorf("refusing to write %s: it is tracked", rel)
	case errors.Is(rerr, fs.ErrNotExist):
		if err := excludeIfVisible(target, rel); err != nil {
			return err
		}
	case rerr != nil:
		return rerr
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return err
	}
	if rerr != nil {
		files.created(rel, data)
	} else {
		files.replaced(rel, old, data)
	}
	return nil
}

// envPlan computes the env file contents for slot. writes maps slash-form paths (relative to
// target) to new bytes and holds only files whose bytes change. shifted and display list the
// shifted ports, display as "<file> KEY=<port>" sorted by file and key; warnings are for the caller to print.
// Base values always come from src; tracked files get their overrides in a ".local" sibling.
func envPlan(src, target string, trackedFiles []string, cfg config.Config, extraBases []int, slot int) (writes map[string][]byte, shifted []int, display, warnings []string, err error) {
	tracked := envOnly(trackedFiles)
	ignored, err := envCandidates(target, ignoredArgs...)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	type source struct {
		rel, write string
		file       *envfile.File // for each value's quote
		vals       map[string]string
		owned      map[string]int
	}
	bases := map[int]bool{}
	for _, b := range extraBases {
		bases[b] = true
	}
	var srcs []source
	warned := map[string]bool{} // write paths already warned about
	// Tracked first, so an ignored .env.X.local's own values win over .env.X's in the shared .local file.
	for i, rel := range append(tracked, ignored...) {
		data, err := readOptional(filepath.Join(src, filepath.FromSlash(rel)))
		if err == nil && data == nil && i < len(tracked) {
			// Committed only on this branch: treenv never writes tracked files, so this copy is the base.
			// Not through a symlink: the branch could point it at another project's secrets.
			p := filepath.Join(target, filepath.FromSlash(rel))
			if fi, lerr := os.Lstat(p); lerr == nil && !fi.Mode().IsRegular() {
				warnings = append(warnings, rel+" is a symlink; leaving it alone")
				continue
			}
			data, err = readOptional(p)
		}
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if data == nil {
			continue
		}
		write := rel
		if i < len(tracked) {
			// Not checked out here (e.g. outside a sparse-checkout cone): nothing to override.
			if _, err := os.Lstat(filepath.Join(target, filepath.FromSlash(rel))); errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if strings.HasSuffix(rel, ".local") {
				warnings = append(warnings, rel+" is committed and already a .local file; skipping its overrides")
				continue
			}
			write = rel + ".local"
		}
		// Never read or write through a symlink: it may point into the source worktree.
		if fi, err := os.Lstat(filepath.Join(target, filepath.FromSlash(write))); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			if !warned[write] {
				warned[write] = true
				warnings = append(warnings, write+" is a symlink; leaving it alone")
			}
			continue
		}
		if outsideTarget(target, write) {
			if !warned[write] {
				warned[write] = true
				warnings = append(warnings, write+" is outside the worktree (symlinked folder); leaving it alone")
			}
			continue
		}
		parsed := envfile.Parse(data)
		vals := parsed.Map()
		s := source{rel: rel, write: write, file: parsed, vals: vals, owned: ports.Owned(vals, cfg.Ports.ExtraKeys, cfg.Ports.SkipKeys)}
		for _, p := range s.owned {
			bases[p] = true
		}
		srcs = append(srcs, s)
	}

	skip := map[string]bool{}
	for _, k := range cfg.Ports.SkipKeys {
		skip[k] = true
	}
	files, orig, byKey := map[string]*envfile.File{}, map[string][]byte{}, map[string]int{}
	for _, s := range srcs {
		f := files[s.write]
		if f == nil {
			data, err := readOptional(filepath.Join(target, filepath.FromSlash(s.write)))
			if err != nil {
				return nil, nil, nil, nil, err
			}
			f, orig[s.write] = envfile.Parse(data), data
			files[s.write] = f
		}
		for _, k := range sortedKeys(s.vals) {
			if base, ok := s.owned[k]; ok {
				p, err := ports.Shift(base, slot)
				if err != nil {
					return nil, nil, nil, nil, fmt.Errorf("%s %s: %w", s.rel, k, err)
				}
				f.SetQuoted(k, strconv.Itoa(p), s.file.Quote(k))
				byKey[s.write+" "+k] = p
			} else if !skip[k] {
				v, err := ports.ShiftURLs(s.vals[k], bases, slot)
				if err != nil {
					return nil, nil, nil, nil, fmt.Errorf("%s %s: %w", s.rel, k, err)
				}
				// Replace only a value treenv would have set itself (for any slot: the worktree may have
				// moved); anything else is a user edit.
				if cur, ok := f.Get(k); v != s.vals[k] && (!ok || cur == s.vals[k] || shiftedForSomeSlot(s.vals[k], cur, bases)) {
					f.SetQuoted(k, v, s.file.Quote(k))
				}
			}
		}
	}

	writes = map[string][]byte{}
	for w, f := range files {
		if b := f.Bytes(); !bytes.Equal(b, orig[w]) {
			if git.IsTracked(target, w) {
				return nil, nil, nil, nil, fmt.Errorf("refusing to write %s: it is tracked", w)
			}
			writes[w] = b
		}
	}
	for _, s := range srcs {
		if _, ok := writes[s.write]; !ok || s.write == s.rel {
			continue
		}
		if path.Base(s.rel) == ".envrc" {
			warnings = append(warnings, fmt.Sprintf("%s is committed; overrides written to %s, which direnv loads only if .envrc runs `source_env_if_exists .envrc.local`", s.rel, s.write))
		} else {
			warnings = append(warnings, fmt.Sprintf("%s is committed; overrides written to %s (apps that load only %s with plain dotenv won't see them)", s.rel, s.write, path.Base(s.rel)))
		}
	}
	for _, k := range sortedKeys(byKey) {
		shifted = append(shifted, byKey[k])
		display = append(display, k+"="+strconv.Itoa(byKey[k]))
	}
	return writes, shifted, display, warnings, nil
}

// shiftedForSomeSlot reports whether cur is src with its URL ports shifted for some slot: a value
// treenv wrote before the worktree's slot changed, not a hand edit.
func shiftedForSomeSlot(src, cur string, bases map[int]bool) bool {
	for n := 1; n <= slots.MaxSlot; n++ {
		v, err := ports.ShiftURLs(src, bases, n)
		if err != nil {
			return false
		}
		if v == cur {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
