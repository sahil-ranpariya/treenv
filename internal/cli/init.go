package cli

import (
	"fmt"

	"github.com/sahil-ranpariya/treenv/internal/git"
)

// initCmd prints hook snippets for the tools it detects (all of them when none). It writes nothing.
func initCmd(env Env, args []string) int {
	if len(args) > 0 {
		fmt.Fprint(env.Stderr, "usage: treenv init\n")
		if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
			return 0
		}
		return 2
	}
	root, err := git.Toplevel(env.Dir)
	if err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
		return 1
	}
	var found []snippet
	for _, s := range snippets {
		if s.Detect(root) {
			found = append(found, s)
		}
	}
	if len(found) == 0 {
		fmt.Fprintln(env.Stdout, "No tools detected; snippets for all supported tools:")
		found = snippets
	}
	for _, s := range found {
		fmt.Fprintf(env.Stdout, "\n%s:\n%s\n", s.Tool, s.Text)
	}
	return 0
}
