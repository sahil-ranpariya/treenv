// Package safefile reads small files at paths a repository's contents can point anywhere.
package safefile

import (
	"fmt"
	"io"
	"os"
)

// Read returns path's contents. It follows symlinks but refuses anything that is not a regular file
// (a committed symlink to /dev/zero would never stop reading) or is larger than max bytes.
// A missing file's error wraps fs.ErrNotExist, as os.ReadFile's does.
func Read(path string, max int64) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if fi.Size() > max {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, max)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1)) // the file may grow after Stat
	if err == nil && int64(len(b)) > max {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, max)
	}
	return b, err
}
