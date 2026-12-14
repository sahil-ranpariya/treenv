package clone

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// cloneInto clones the whole tree in one call (APFS).
func cloneInto(src, dst string) error {
	err := unix.Clonefile(src, dst, unix.CLONE_NOFOLLOW)
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EXDEV) {
		return fmt.Errorf("clone %s: %w", src, errors.ErrUnsupported)
	}
	if err != nil {
		return fmt.Errorf("clone %s: %w", src, err)
	}
	return nil
}
