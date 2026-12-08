package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/sahil-ranpariya/treenv/internal/cli"
)

// version is set by goreleaser via -X main.version.
var version = "dev"

func main() {
	cli.Version = version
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
