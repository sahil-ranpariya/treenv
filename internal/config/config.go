// Package config loads the optional, committed .treenv.toml.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

const fileName = ".treenv.toml"

type Config struct {
	Ports struct {
		ExtraKeys []string `toml:"extra_keys"`
		SkipKeys  []string `toml:"skip_keys"`
	} `toml:"ports"`
	Install struct {
		Commands *[][]string `toml:"commands"` // nil = detect; empty = off
	} `toml:"install"`
}

// Load reads <root>/.treenv.toml. A missing file yields the zero Config.
// Unknown keys are errors, so typos fail loudly instead of being ignored.
func Load(root string) (Config, error) {
	var cfg Config
	path := filepath.Join(root, fileName)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	md, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	if undec := md.Undecoded(); len(undec) > 0 {
		keys := make([]string, len(undec))
		for i, k := range undec {
			keys[i] = k.String()
		}
		return Config{}, fmt.Errorf("%s: unknown key(s): %s", path, strings.Join(keys, ", "))
	}
	return cfg, nil
}
