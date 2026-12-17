//go:build !unix

package cli

import "io/fs"

// dirOwner can't tell here: the device is 0 and every folder counts as deletable.
func dirOwner(fs.FileInfo) (device uint64, mine bool) { return 0, true }
