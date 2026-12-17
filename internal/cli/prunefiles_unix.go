//go:build unix

package cli

import (
	"io/fs"
	"os"
	"syscall"
)

// dirOwner returns the device the folder is on and whether this user can delete what is in it.
func dirOwner(fi fs.FileInfo) (device uint64, mine bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	uid := os.Geteuid()
	return uint64(st.Dev), uid == 0 || int(st.Uid) == uid && fi.Mode().Perm()&0o700 == 0o700
}
