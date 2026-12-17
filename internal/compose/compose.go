// Package compose reads published ports from `docker compose config` and
// renders a port-shifting override file. It never invokes a shell.
package compose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sahil-ranpariya/treenv/internal/envfile"
	"github.com/sahil-ranpariya/treenv/internal/safefile"
)

// OverrideFile is the generated Compose override written next to the project.
const OverrideFile = ".treenv.compose.yaml"

// Port is one port mapping of a service.
type Port struct {
	Service, HostIP, Published string
	Target                     uint32
	Protocol                   string
}

// Available reports whether `docker compose` works (any version).
func Available() bool {
	_, err := Version()
	return err == nil
}

// Version returns the trimmed output of `docker compose version --short`.
func Version() (string, error) {
	out, err := exec.Command("docker", "compose", "version", "--short").Output()
	return strings.TrimSpace(string(out)), err
}

// VersionOK reports whether short is Compose >= 2.24.
func VersionOK(short string) bool {
	s := strings.TrimPrefix(strings.TrimSpace(short), "v")
	s, _, _ = strings.Cut(s, "-")
	maj, min, ok := strings.Cut(s, ".")
	if !ok {
		return false
	}
	min, _, _ = strings.Cut(min, ".")
	M, err1 := strconv.Atoi(maj)
	m, err2 := strconv.Atoi(min)
	return err1 == nil && err2 == nil && (M > 2 || (M == 2 && m >= 24))
}

// Compose's own default and override file names, in its order (compose-go cli.DefaultFileNames).
var (
	primaries = []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml"}
	overrides = []string{"compose.override.yml", "compose.override.yaml", "docker-compose.override.yml", "docker-compose.override.yaml"}
)

// IsComposeFile reports whether rel's basename is a primary Compose file.
func IsComposeFile(rel string) bool {
	b := filepath.Base(filepath.FromSlash(rel))
	for _, p := range primaries {
		if b == p {
			return true
		}
	}
	return false
}

func exists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular() // a symlink to a device would hang `compose config`
}

// Files returns the basenames Compose loads by default in dir: the first primary file plus the first
// override file, whatever its prefix; nil when there is no primary.
func Files(dir string) []string {
	for _, p := range primaries {
		if !exists(filepath.Join(dir, p)) {
			continue
		}
		for _, o := range overrides {
			if exists(filepath.Join(dir, o)) {
				return []string{p, o}
			}
		}
		return []string{p}
	}
	return nil
}

// ConfigArgs builds the `docker` arguments that print the resolved config as JSON.
func ConfigArgs(dir string, files []string, envFile string) []string {
	args := []string{"compose", "--project-directory", dir}
	for _, f := range files {
		if !filepath.IsAbs(f) {
			f = filepath.Join(dir, f)
		}
		args = append(args, "-f", f)
	}
	if envFile != "" {
		args = append(args, "--env-file", envFile)
	}
	// --profile "*" so services in inactive profiles are included and shifted too.
	return append(args, "--profile", "*", "config", "--format", "json")
}

// ParsePorts parses `docker compose config --format json` output, sorted by
// service then original order.
func ParsePorts(configJSON []byte) ([]Port, error) {
	var cfg struct {
		Services map[string]struct {
			Ports []struct {
				HostIP    string          `json:"host_ip"`
				Target    uint32          `json:"target"`
				Published json.RawMessage `json:"published"`
				Protocol  string          `json:"protocol"`
			} `json:"ports"`
		} `json:"services"`
	}
	if err := json.Unmarshal(configJSON, &cfg); err != nil {
		return nil, fmt.Errorf("parse compose config: %w", err)
	}
	names := make([]string, 0, len(cfg.Services))
	for n := range cfg.Services {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []Port
	for _, n := range names {
		for _, p := range cfg.Services[n].Ports {
			pub := strings.Trim(string(p.Published), `"`) // string in Compose v2, number tolerated
			if pub == "null" {
				pub = ""
			}
			out = append(out, Port{Service: n, HostIP: p.HostIP, Published: pub, Target: p.Target, Protocol: p.Protocol})
		}
	}
	return out, nil
}

// Published runs `docker compose config` and returns the parsed ports. vars replace the shell's
// values of those variables.
func Published(dir string, files []string, envFile string, vars map[string]string) ([]Port, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("docker", ConfigArgs(dir, files, envFile)...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// Shell variables beat --env-file in Compose; a shifted one exported by direnv would shift twice.
	drop := map[string]string{}
	if data, err := safefile.Read(envFile, 1<<20); err == nil { // envFile "" fails to read
		drop = envfile.Parse(data).Map()
	}
	maps.Copy(drop, vars)
	if len(drop) > 0 {
		cmd.Env = withoutVars(os.Environ(), drop)
		for _, k := range slices.Sorted(maps.Keys(vars)) {
			cmd.Env = append(cmd.Env, k+"="+vars[k])
		}
	}
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("docker compose config: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return ParsePorts(stdout.Bytes())
}

// WithTargets returns ports with each container (target) port taken from resolved, the same
// files resolved with the worktree's own env, paired by service and port index. A service whose
// port count differs keeps its own targets and is listed in mismatched (sorted).
func WithTargets(ports, resolved []Port) (out []Port, mismatched []string) {
	bySvc := map[string][]Port{}
	for _, p := range resolved {
		bySvc[p.Service] = append(bySvc[p.Service], p)
	}
	count := map[string]int{}
	for _, p := range ports {
		count[p.Service]++
	}
	out = make([]Port, len(ports))
	seen := map[string]int{}
	for i, p := range ports {
		if r := bySvc[p.Service]; len(r) == count[p.Service] {
			p.Target = r[seen[p.Service]].Target
		} else if seen[p.Service] == 0 {
			mismatched = append(mismatched, p.Service)
		}
		seen[p.Service]++
		out[i] = p
	}
	sort.Strings(mismatched)
	return out, mismatched
}

// withoutVars returns the KEY=VALUE entries of environ whose name is not a key of drop.
func withoutVars(environ []string, drop map[string]string) []string {
	out := []string{} // never nil: a nil cmd.Env inherits everything
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		if _, ok := drop[name]; !ok {
			out = append(out, kv)
		}
	}
	return out
}

// parseRange splits "8000" or "8000-8001" into its ends.
func parseRange(s string) (lo, hi int, err error) {
	a, b, isRange := strings.Cut(s, "-")
	if lo, err = strconv.Atoi(a); err != nil {
		return
	}
	if hi = lo; isRange {
		hi, err = strconv.Atoi(b)
	}
	return
}

// BasePorts returns every published host port (ranges expanded), sorted and deduped.
func BasePorts(ports []Port) []int {
	seen := map[int]bool{}
	var out []int
	for _, p := range ports {
		if p.Published == "" {
			continue
		}
		lo, hi, err := parseRange(p.Published)
		if err != nil {
			continue
		}
		for i := lo; i <= hi; i++ {
			if !seen[i] {
				seen[i] = true
				out = append(out, i)
			}
		}
	}
	sort.Ints(out)
	return out
}

// RenderOverride renders the override YAML shifting published ports by slot*100.
func RenderOverride(ports []Port, slot int) ([]byte, error) {
	const header = "# generated by treenv; do not edit\n"
	bySvc := map[string][]Port{}
	published := map[string]bool{}
	for _, p := range ports {
		bySvc[p.Service] = append(bySvc[p.Service], p)
		if p.Published != "" {
			published[p.Service] = true
		}
	}
	names := make([]string, 0, len(published))
	for n := range published {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return []byte(header + "services: {}\n"), nil
	}
	var b strings.Builder
	b.WriteString(header + "services:\n")
	for _, n := range names {
		fmt.Fprintf(&b, "  %s:\n    ports: !override\n", n)
		for _, p := range bySvc[n] {
			proto := p.Protocol
			if proto == "" {
				proto = "tcp"
			}
			spec := fmt.Sprintf("%d/%s", p.Target, proto)
			host := "" // the published part; empty means a random host port
			if p.Published != "" {
				lo, hi, err := parseRange(p.Published)
				if err != nil {
					return nil, fmt.Errorf("service %s: bad published port %q", n, p.Published)
				}
				lo, hi = lo+slot*100, hi+slot*100
				if hi > 65535 {
					return nil, fmt.Errorf("service %s: port %s shifted by slot %d exceeds 65535", n, p.Published, slot)
				}
				host = strconv.Itoa(lo)
				if hi != lo {
					host += "-" + strconv.Itoa(hi)
				}
			}
			// Keep host_ip even without a host port ("127.0.0.1::9229"), or the port opens on every interface.
			if p.HostIP != "" {
				ip := p.HostIP
				if strings.Contains(ip, ":") { // IPv6 needs brackets in short syntax
					ip = "[" + ip + "]"
				}
				host = ip + ":" + host
			}
			if host != "" {
				spec = host + ":" + spec
			}
			fmt.Fprintf(&b, "      - %q\n", spec)
		}
	}
	return []byte(b.String()), nil
}

// Down runs `docker compose -p project down`, keeping volumes. A non-empty
// dir is passed as --project-directory and used as cwd so its .env is read.
func Down(dir, project string) error {
	args := []string{"compose", "-p", project}
	if dir != "" {
		args = append(args, "--project-directory", dir)
	}
	cmd := exec.Command("docker", append(args, "down")...)
	cmd.Dir = dir
	if dir == "" { // by name alone: keep Compose off whatever .env or COMPOSE_FILE is at hand
		empty, err := os.MkdirTemp("", "treenv-down-")
		if err != nil {
			return err
		}
		defer os.Remove(empty)
		cmd.Dir = empty
		cmd.Env = withoutVars(os.Environ(), map[string]string{"COMPOSE_FILE": ""})
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("docker compose down: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// docker runs a docker command and returns its output split on white space.
func docker(args ...string) ([]string, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("docker", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("docker %s %s: %w: %s", args[0], args[1], err, strings.TrimSpace(stderr.String()))
	}
	return strings.Fields(string(out)), nil
}

// ProjectVolumes lists the project's own volumes (see ownVolumes), found by Compose's project label.
// It needs no compose file, so it works after the project's folder is gone.
func ProjectVolumes(project string) ([]string, error) {
	names, err := docker("volume", "ls", "-q", "--filter", "label=com.docker.compose.project="+project)
	return ownVolumes(project, names), err
}

// RemoveProjectVolumes deletes the volumes ProjectVolumes lists.
func RemoveProjectVolumes(project string) error {
	names, err := ProjectVolumes(project)
	if err != nil || len(names) == 0 {
		return err
	}
	_, err = docker(append([]string{"volume", "rm"}, names...)...)
	return err
}

// ProjectContainers lists the project's containers, stopped ones included, and whether any may be
// running. Without a docker command there are none.
func ProjectContainers(project string) (ids []string, running bool, err error) {
	out, err := docker("ps", "-a", "--filter", "label=com.docker.compose.project="+project, "--format", "{{.ID}} {{.State}}")
	if errors.Is(err, exec.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if len(out)%2 != 0 {
		return nil, false, fmt.Errorf("docker ps: unexpected output %q", out)
	}
	for i := 0; i < len(out); i += 2 {
		ids = append(ids, out[i])
		running = running || !slices.Contains([]string{"exited", "created", "dead"}, out[i+1])
	}
	return ids, running, nil
}

// AnonymousVolumes lists the unnamed volumes the containers use. Docker puts no project label on them,
// so nothing finds them once the containers are gone.
func AnonymousVolumes(containers []string) ([]string, error) {
	if len(containers) == 0 {
		return nil, nil
	}
	names, err := docker(append([]string{"container", "inspect", "--format",
		`{{range .Mounts}}{{if eq .Type "volume"}}{{println .Name}}{{end}}{{end}}`}, containers...)...)
	return slices.DeleteFunc(names, func(n string) bool { return !anonymousVolume.MatchString(n) }), err
}

var anonymousVolume = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ownVolumes keeps the volumes only this worktree uses: names containing the project name (which ends in a
// per-worktree hash, e.g. <project>_db or ${COMPOSE_PROJECT_NAME}-pg) and anonymous ones. Compose also labels
// a volume with any other custom `name:` for the project that created it, but other worktrees may reuse it.
func ownVolumes(project string, names []string) []string {
	var own []string
	for _, n := range names {
		if strings.Contains(n, project) || anonymousVolume.MatchString(n) {
			own = append(own, n)
		}
	}
	return own
}

// PathSeparator is the COMPOSE_PATH_SEPARATOR for this OS.
func PathSeparator() string {
	return string(os.PathListSeparator)
}
