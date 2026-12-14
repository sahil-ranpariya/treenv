//go:build !linux && !darwin

package clone

import (
	"errors"
	"fmt"
)

func cloneInto(src, _ string) error { return fmt.Errorf("clone %s: %w", src, errors.ErrUnsupported) }
