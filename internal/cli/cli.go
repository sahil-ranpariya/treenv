// Package cli implements the treenv command line.
package cli

import (
	"fmt"
	"io"
)

// Version is set by main (goreleaser ldflags).
var Version = "dev"

// Env carries the process context so commands are testable.
type Env struct {
	Dir      string // working directory
	StateDir string // directory holding the slot registry
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
}

const usage = "usage: treenv <new|up|down|rm|ls|init> [args]\n"

// Run executes the CLI and returns the process exit code (0 ok, 1 error, 2 usage).
func Run(env Env, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(env.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "--version", "-version", "version":
		fmt.Fprintf(env.Stdout, "treenv %s\n", Version)
		return 0
	case "up":
		return up(env, args[1:])
	case "new":
		return newCmd(env, args[1:])
	case "down":
		return down(env, args[1:])
	case "rm":
		return rm(env, args[1:])
	case "ls", "init":
		fmt.Fprintf(env.Stderr, "treenv: %s: not implemented\n", args[0])
		return 1
	}
	fmt.Fprintf(env.Stderr, "treenv: unknown command %q\n%s", args[0], usage)
	return 2
}
