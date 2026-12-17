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

const usage = "usage: treenv <new|up|down|rm|prune|ls|init> [args]\n"

// help is the command list, matching the usage block in cmd/treenv's package comment.
const help = `usage: treenv <command> [args]

  treenv new <branch> [--base <ref>]   create a worktree and set it up
  treenv up [--reinstall] [path]       set up an existing worktree
  treenv down [path]                   stop its containers and keep its data
  treenv rm [--force] <branch|path>    remove a worktree and its Compose volumes
  treenv prune [--yes]                 list merged worktrees, or remove them with --yes
  treenv ls [--json]                   list worktrees, slots and ports
  treenv init                          print hook snippets for your tools
  treenv --version                     print the version

Docs: https://sahil-ranpariya.github.io/treenv/
`

// Run executes the CLI and returns the process exit code (0 ok, 1 error, 2 usage).
func Run(env Env, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(env.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "--help", "-h", "help":
		fmt.Fprint(env.Stdout, help)
		return 0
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
	case "prune":
		return prune(env, args[1:])
	case "ls":
		return ls(env, args[1:])
	case "init":
		return initCmd(env, args[1:])
	}
	fmt.Fprintf(env.Stderr, "treenv: unknown command %q\n%srun treenv --help for the commands\n", args[0], usage)
	return 2
}
