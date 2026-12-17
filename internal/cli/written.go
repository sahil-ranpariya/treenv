package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
)

// writtenFile records, in a worktree's git directory, the files treenv wrote there and their hashes,
// so prune can tell them from the user's.
const writtenFile = "treenv-files.json"

// written maps a worktree's files (slash-form paths) to the SHA-256 of what treenv last wrote. A file
// not listed, or whose hash differs, holds someone else's bytes.
type written struct {
	gitDir       string
	files, saved map[string]string
}

// readWritten loads gitDir's record. One that can't be read counts as empty: then every file is the user's.
func readWritten(env Env, gitDir string) *written {
	w := &written{gitDir: gitDir}
	b, err := os.ReadFile(filepath.Join(gitDir, writtenFile))
	if err == nil {
		err = json.Unmarshal(b, &w.files)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		warnf(env, "ignoring %s: %v", writtenFile, err)
		w.files = nil
	}
	if w.files == nil {
		w.files = map[string]string{}
	}
	w.saved = maps.Clone(w.files)
	return w
}

func hashOf(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func (w *written) created(rel string, data []byte) { w.files[rel] = hashOf(data) }

// replaced keeps the file treenv's only if it was until now: rewriting some keys of a file the user
// edited doesn't make the rest treenv's.
func (w *written) replaced(rel string, old, data []byte) {
	if w.files[rel] == hashOf(old) {
		w.created(rel, data)
	} else {
		delete(w.files, rel)
	}
}

// save writes the record if it changed. A failure only keeps prune away from the worktree.
func (w *written) save(env Env) {
	if maps.Equal(w.files, w.saved) {
		return
	}
	if err := writeJSON(w.gitDir, writtenFile, w.files); err != nil {
		warnf(env, "%v", err)
		return
	}
	w.saved = maps.Clone(w.files)
}
