// Package slots is the machine-wide worktree slot registry, guarded by a lock file.
package slots

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Project struct {
	Name string `json:"name"`
	Dir  string `json:"dir"` // worktree-relative, slash form, "." = root
}

type Entry struct {
	Path     string    `json:"path"`
	Repo     string    `json:"repo"` // git common dir
	Projects []Project `json:"projects"`
	Ports    []string  `json:"ports"` // display strings, e.g. ".env PORT=3100", "db 5532"
}

type Registry struct {
	Slots map[int]*Entry `json:"slots"`
}

const MaxSlot = 500

// Variables (not consts) so tests can shorten them.
var (
	retryEvery = 50 * time.Millisecond
	lockWait   = 10 * time.Second
	staleAfter = 30 * time.Second
)

// Update runs fn under the machine-wide lock and saves atomically only if fn returns nil.
func Update(stateDir string, fn func(r *Registry) error) error {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	unlock, err := lock(filepath.Join(stateDir, "slots.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	r, err := Read(stateDir)
	if err != nil {
		return err
	}
	if err := fn(r); err != nil {
		return err
	}
	return save(stateDir, r)
}

func lock(path string) (func(), error) {
	// Unique token so unlock and stale-breaking never touch another holder's file.
	token := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	deadline := time.Now().Add(lockWait)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			fmt.Fprint(f, token)
			return func() {
				f.Close()
				// Only remove the lock if it is still ours (it may have been broken as stale).
				if b, err := os.ReadFile(path); err == nil && string(b) == token {
					os.Remove(path)
				}
			}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if fi, serr := os.Stat(path); serr == nil && time.Since(fi.ModTime()) > staleAfter {
			// Rename is atomic: one breaker wins, losers just retry. Failure falls through to the timeout/sleep.
			// shortcut: a breaker holding an old Stat can still rename a lock freshly created by another; unlikely, upgrade if seen.
			stale := path + ".stale-" + token
			if os.Rename(path, stale) == nil {
				os.Remove(stale)
			}
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("another treenv is running (lock: %s)", path)
		}
		time.Sleep(retryEvery)
	}
}

func save(stateDir string, r *Registry) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(stateDir, "slots.json.*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(b)
	if werr == nil {
		werr = tmp.Sync() // else a crash right after the rename can leave an empty registry
	}
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(tmp.Name(), filepath.Join(stateDir, "slots.json"))
	}
	if werr != nil {
		os.Remove(tmp.Name())
	}
	return werr
}

// Read loads the registry without locking; a missing file is an empty registry.
func Read(stateDir string) (*Registry, error) {
	r := &Registry{}
	b, err := os.ReadFile(filepath.Join(stateDir, "slots.json"))
	if err == nil {
		if err = json.Unmarshal(b, r); err != nil {
			err = fmt.Errorf("corrupt slot registry in %s: %w", stateDir, err)
		}
	} else if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	if r.Slots == nil {
		r.Slots = map[int]*Entry{}
	}
	return r, nil
}

// Find returns the slot for an exact path, or 0, nil.
func (r *Registry) Find(path string) (int, *Entry) {
	for s, e := range r.Slots {
		if e.Path == path {
			return s, e
		}
	}
	return 0, nil
}

// Allocate returns path's existing slot or the lowest free one.
func (r *Registry) Allocate(path, repo string) (int, error) {
	if s, e := r.Find(path); e != nil {
		e.Repo = repo
		return s, nil
	}
	for s := 1; s <= MaxSlot; s++ {
		if r.Slots[s] == nil {
			r.Slots[s] = &Entry{Path: path, Repo: repo}
			return s, nil
		}
	}
	return 0, fmt.Errorf("no free slot (max %d)", MaxSlot)
}

func (r *Registry) Release(slot int) { delete(r.Slots, slot) }

// Stale returns entries whose path no longer exists; it does not release them.
func (r *Registry) Stale(exists func(path string) bool) map[int]*Entry {
	out := map[int]*Entry{}
	for s, e := range r.Slots {
		if !exists(e.Path) {
			out[s] = e
		}
	}
	return out
}
