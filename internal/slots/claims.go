package slots

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const claimStale = time.Minute // a holder that was killed blocks others no longer than this

var claimEvery = 10 * time.Second // a variable so tests can shorten it

// Claim marks a worktree as being worked on, so prune never removes one that up is setting up. slots.lock
// can't do this: it is meant to be held for moments, and an up can run for minutes.
type Claim struct {
	dir, key, kind, file string
	release              func()
}

func claimOn(stateDir, path, kind string) *Claim {
	h := sha256.Sum256([]byte(path))
	return &Claim{dir: filepath.Join(stateDir, "busy"), key: hex.EncodeToString(h[:8]), kind: kind}
}

// Busy returns what holds the worktree at path, "up" or "prune", or "". It changes nothing.
func Busy(stateDir, path string) (string, error) { return claimOn(stateDir, path, "prune").conflict() }

// NewClaim claims the worktree at path for kind, "up" or "prune". Ups don't exclude each other; a prune
// excludes everyone.
func NewClaim(stateDir, path, kind string) (*Claim, error) {
	c := claimOn(stateDir, path, kind)
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return nil, err
	}
	unlock, err := lock(filepath.Join(stateDir, "slots.lock"))
	if err != nil {
		return nil, err
	}
	defer unlock()
	if es, err := os.ReadDir(c.dir); err == nil {
		for _, e := range es {
			if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > 24*time.Hour {
				os.Remove(filepath.Join(c.dir, e.Name())) // left by a killed treenv
			}
		}
	}
	if by, err := c.conflict(); err != nil {
		return nil, err
	} else if by != "" {
		return nil, fmt.Errorf("treenv %s is working on %s; try again in a minute", by, path)
	}
	f, err := os.CreateTemp(c.dir, c.key+"."+kind+".*")
	if err != nil {
		return nil, err
	}
	f.Close()
	c.file = f.Name()
	done, every := make(chan struct{}), claimEvery
	c.release = sync.OnceFunc(func() {
		close(done)
		os.Remove(c.file)
	})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(every):
			}
			if !fresh(c.file) { // the machine slept: someone else may have started since
				return
			}
			now := time.Now()
			os.Chtimes(c.file, now, now)
		}
	}()
	return c, nil
}

// Release gives the worktree up. It removes only this holder's claim.
func (c *Claim) Release() { c.release() }

// Held reports whether the claim still keeps others out.
func (c *Claim) Held() bool {
	by, err := c.conflict()
	return err == nil && by == "" && fresh(c.file)
}

func fresh(file string) bool {
	fi, err := os.Stat(file)
	return err == nil && time.Since(fi.ModTime()) < claimStale
}

// conflict returns the kind of another fresh claim that excludes c, or "".
func (c *Claim) conflict() (string, error) {
	es, err := os.ReadDir(c.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	for _, e := range es {
		file := filepath.Join(c.dir, e.Name())
		if file == c.file {
			continue
		}
		key, rest, _ := strings.Cut(e.Name(), ".")
		kind, _, _ := strings.Cut(rest, ".")
		if key == c.key && (c.kind == "prune" || kind == "prune") && fresh(file) {
			return kind, nil
		}
	}
	return "", nil
}
