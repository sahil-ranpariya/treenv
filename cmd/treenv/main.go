// Treenv gives each git worktree its own ports, env files, Docker Compose
// project and installed dependencies, so several branches, or several AI coding
// agents, run side by side without colliding.
//
// Install it with:
//
//	go install github.com/sahil-ranpariya/treenv/cmd/treenv@latest
//
// Usage:
//
//	treenv new <branch> [--base <ref>]   create a worktree and set it up
//	treenv up [--reinstall] [path]       set up an existing worktree
//	treenv down [path]                   stop its containers and keep its data
//	treenv rm [--force] <branch|path>    remove a worktree and its Compose volumes
//	treenv prune [--yes]                 list merged worktrees, or remove them with --yes
//	treenv ls [--json]                   list worktrees, slots and ports
//	treenv init                          print hook snippets for your tools
//
// Full documentation: https://github.com/sahil-ranpariya/treenv#readme
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/sahil-ranpariya/treenv/internal/cli"
)

// version is set by goreleaser via -X main.version.
var version = "dev"

// buildVersion returns the goreleaser-stamped version, else the module version `go install …@v`
// recorded in the binary, else "dev".
func buildVersion(stamped string, read func() (*debug.BuildInfo, bool)) string {
	if stamped != "dev" {
		return stamped
	}
	if info, ok := read(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return stamped
}

func main() {
	cli.Version = buildVersion(version, debug.ReadBuildInfo)
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "treenv:", err)
		os.Exit(1)
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "treenv:", err)
		os.Exit(1)
	}
	os.Exit(cli.Run(cli.Env{
		Dir:      dir,
		StateDir: filepath.Join(cfg, "treenv"),
		Stdin:    os.Stdin,
		Stdout:   os.Stdout,
		Stderr:   os.Stderr,
	}, os.Args[1:]))
}
