package cli

import (
	"flag"
	"fmt"
)

// parseInterspersed parses flags that may appear before, between or after positional arguments.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// warnf prints a warning to stderr.
func warnf(env Env, format string, a ...any) {
	fmt.Fprintf(env.Stderr, "treenv: warning: "+format+"\n", a...)
}
