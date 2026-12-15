// Package clone copies a folder copy-on-write: the copy is made quickly and shares the source's disk
// space until one of them changes.
package clone

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Tree clones the folder src to dst, which must not exist. Where the filesystem can't clone, the
// error wraps errors.ErrUnsupported. On any error dst does not exist.
func Tree(src, dst string) error {
	switch _, err := os.Lstat(dst); {
	case err == nil:
		return fmt.Errorf("clone %s: %w", dst, fs.ErrExist)
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	// Built aside and renamed, so a failed clone never looks like a finished one.
	// shortcut: a killed treenv leaves this folder behind; sweep old ones if anyone hits that.
	tmp, err := os.MkdirTemp(filepath.Dir(dst), ".treenv-clone-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	built := filepath.Join(tmp, "t")
	if err := cloneInto(src, built); err != nil {
		return err
	}
	return os.Rename(built, dst)
}
