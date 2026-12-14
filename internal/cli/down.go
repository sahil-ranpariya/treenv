package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/sahil-ranpariya/treenv/internal/compose"
	"github.com/sahil-ranpariya/treenv/internal/slots"
)

const downUsage = "usage: treenv down [path]\n"

// down stops a worktree's Compose projects (keeping volumes). Its slot and env files stay.
func down(env Env, args []string) int {
	fs := flag.NewFlagSet("down", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	fs.Usage = func() { fmt.Fprint(env.Stderr, downUsage) }
	pos, err := parseInterspersed(fs, args)
	if err != nil || len(pos) > 1 {
		if err == nil {
			fs.Usage()
		}
		return usageExit(err)
	}
	arg := ""
	if len(pos) == 1 {
		arg = pos[0]
	}
	target, _, _, err := resolveWorktree(env, arg)
	if err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
		return 1
	}
	reg, err := slots.Read(env.StateDir)
	if err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
		return 1
	}
	followOwners(reg, target) // in memory: up and rm save it
	_, e := reg.Find(target)
	if e == nil {
		fmt.Fprintln(env.Stdout, "nothing to stop")
		return 0
	}
	composeDown(env, target, e)
	warnEntryPorts(env, e)
	return 0
}

// composeDown stops the entry's Compose projects, keeping volumes, when Docker is available. Failures are warnings.
func composeDown(env Env, target string, e *slots.Entry) {
	if len(e.Projects) == 0 || !compose.Available() {
		return
	}
	for _, p := range e.Projects {
		dir := filepath.Join(target, filepath.FromSlash(p.Dir))
		if compose.Files(dir) == nil {
			dir = "" // no compose file (folder gone, or another branch): -p alone still finds the containers
		}
		if err := compose.Down(dir, p.Name); err != nil {
			warnf(env, "%v", err)
		}
	}
}

var trailingPort = regexp.MustCompile(`\d+$`)

// warnEntryPorts warns about the entry's ports that something still listens on.
func warnEntryPorts(env Env, e *slots.Entry) {
	var ps []int
	for _, d := range e.Ports {
		if n, err := strconv.Atoi(trailingPort.FindString(d)); err == nil {
			ps = append(ps, n)
		}
	}
	warnBusyPorts(env, ps)
}
