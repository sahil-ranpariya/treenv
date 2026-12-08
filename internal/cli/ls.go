package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/slots"
)

// ls lists this repo's worktrees with their slot and ports.
func ls(env Env, args []string) int {
	if len(args) > 0 {
		fmt.Fprint(env.Stderr, "usage: treenv ls\n")
		return 2
	}
	ws, err := git.List(env.Dir)
	if err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
		return 1
	}
	reg, err := slots.Read(env.StateDir)
	if err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
		return 1
	}
	srcPath := ""
	if src, err := git.Source(env.Dir); err == nil {
		srcPath = src.Path
	}
	tw := tabwriter.NewWriter(env.Stdout, 0, 0, 2, ' ', 0)
	for _, w := range ws {
		if w.Bare {
			continue
		}
		branch := w.Branch
		if w.Detached || branch == "" {
			branch = "(detached)"
		}
		role, ports := "-", ""
		if s, e := reg.Find(w.Path); e != nil {
			role, ports = fmt.Sprintf("slot %d", s), strings.Join(e.Ports, ", ")
		} else if w.Path == srcPath {
			role = "source"
		}
		if ports == "" {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", w.Path, branch, role)
		} else {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", w.Path, branch, role, ports)
		}
	}
	if err := tw.Flush(); err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
		return 1
	}
	return 0
}
