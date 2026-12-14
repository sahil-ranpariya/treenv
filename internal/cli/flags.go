package cli

import (
	"errors"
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

// usageExit is the exit code after a flag parse error or a wrong argument count: asking for help
// is not a usage error.
func usageExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}

// warnf prints a warning to stderr.
func warnf(env Env, format string, a ...any) {
	fmt.Fprintf(env.Stderr, "treenv: warning: "+format+"\n", a...)
}
