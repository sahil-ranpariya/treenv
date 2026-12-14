package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/slots"
)

const lsUsage = "usage: treenv ls [--json]\n"

// appKey matches the env keys of HTTP servers, which get a URL; DB_PORT and friends must not.
var appKey = regexp.MustCompile(`^((APP|WEB|API|SERVER|HTTP|UI|FRONTEND|BACKEND|VITE)_)?PORT$`)

// lsPort is one assigned port: an env file key or a Compose service's published port.
type lsPort struct {
	Port    int    `json:"port"`
	Live    bool   `json:"live"`
	File    string `json:"file,omitempty"`
	Key     string `json:"key,omitempty"`
	URL     string `json:"url,omitempty"`
	Project string `json:"project,omitempty"`
	Service string `json:"service,omitempty"`
}

type lsWorktree struct {
	Path     string   `json:"path"`
	Branch   string   `json:"branch"` // "" when detached
	Role     string   `json:"role"`   // "source", "slot" or "-"
	Slot     int      `json:"slot"`   // 0 unless role is "slot"
	Ports    []lsPort `json:"ports"`
	Projects []string `json:"projects"`
}

// parsePort reads a registry port line, "<file> KEY=<port>" or "<project> <service> <port>".
// It splits from the right: keys and service names have no spaces, a file path may.
func parsePort(s string) (p lsPort, ok bool) {
	i := strings.LastIndexByte(s, ' ')
	if i < 0 {
		return p, false
	}
	head, num := s[:i], s[i+1:]
	if key, val, isEnv := strings.Cut(num, "="); isEnv {
		p.File, p.Key, num = head, key, val
	} else {
		j := strings.LastIndexByte(head, ' ')
		if j < 0 {
			return p, false
		}
		p.Project, p.Service = head[:j], head[j+1:]
	}
	n, err := strconv.Atoi(num)
	if err != nil {
		return p, false
	}
	p.Port = n
	if appKey.MatchString(p.Key) {
		p.URL = "http://localhost:" + num
	}
	return p, true
}

// String is the port's cell in the table: compact, so the root .env and project names are left out.
func (p lsPort) String() string {
	var s string
	switch {
	case p.Service != "":
		s = fmt.Sprintf("%s %d", p.Service, p.Port)
	case p.URL != "":
		s = p.URL
	default:
		s = fmt.Sprintf("%s=%d", p.Key, p.Port)
	}
	if p.File != "" && p.File != ".env" {
		s = p.File + " " + s
	}
	if p.Live {
		return s + " live"
	}
	return s + " down"
}

// ls lists this repo's worktrees with their slot and ports.
func ls(env Env, args []string) int {
	fs := flag.NewFlagSet("ls", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	fs.Usage = func() { fmt.Fprint(env.Stderr, lsUsage) }
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		if err == nil {
			fs.Usage()
		}
		return usageExit(err)
	}
	list, err := worktrees(env)
	if err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
		return 1
	}
	if *asJSON {
		enc := json.NewEncoder(env.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		err = enc.Encode(list)
	} else {
		err = lsTable(env, list)
	}
	if err != nil {
		fmt.Fprintf(env.Stderr, "treenv: %v\n", err)
		return 1
	}
	return 0
}

// worktrees joins `git worktree list` with the slot registry and checks which ports are live.
func worktrees(env Env) ([]lsWorktree, error) {
	ws, err := git.List(env.Dir)
	if err != nil {
		return nil, err
	}
	reg, err := slots.Read(env.StateDir)
	if err != nil {
		return nil, err
	}
	followOwners(reg, "") // in memory: up and rm save it
	srcPath := ""
	if src, err := git.Source(env.Dir); err == nil {
		srcPath = src.Path
	}
	out := []lsWorktree{}
	for _, w := range ws {
		if w.Bare {
			continue
		}
		row := lsWorktree{Path: w.Path, Branch: w.Branch, Role: "-", Ports: []lsPort{}, Projects: []string{}}
		if s, e := reg.Find(w.Path); e != nil {
			row.Role, row.Slot = "slot", s
			for _, d := range e.Ports {
				if p, ok := parsePort(d); ok {
					p.Live = portBusy(p.Port)
					row.Ports = append(row.Ports, p)
				}
			}
			for _, p := range e.Projects {
				row.Projects = append(row.Projects, p.Name)
			}
		} else if w.Path == srcPath {
			row.Role = "source"
		}
		out = append(out, row)
	}
	return out, nil
}

func lsTable(env Env, list []lsWorktree) error {
	tw := tabwriter.NewWriter(env.Stdout, 0, 0, 2, ' ', 0)
	for _, w := range list {
		branch := w.Branch
		if branch == "" {
			branch = "(detached)"
		}
		role := w.Role
		if role == "slot" {
			role = fmt.Sprintf("slot %d", w.Slot)
		}
		ports := make([]string, len(w.Ports))
		for i, p := range w.Ports {
			ports[i] = p.String()
		}
		cell := func(s []string) string {
			if len(s) == 0 {
				return "-"
			}
			return strings.Join(s, ", ")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", w.Path, branch, role, cell(ports), cell(w.Projects))
	}
	return tw.Flush()
}
