// Package ports decides which env vars are owned ports and shifts them per worktree slot.
package ports

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Step is the port offset between consecutive slots.
const Step = 100

const maxPort = 65535

var (
	ownedKey = regexp.MustCompile(`^(PG|[A-Z0-9_]*_)?PORT$`) // PGPORT: libpq's own variable
	localURL = regexp.MustCompile(`(^|[^A-Za-z0-9.-])(localhost|host\.docker\.internal|127\.0\.0\.1|0\.0\.0\.0|\[::1?\]):(\d+)`)
)

// Shift returns base + slot*Step, or an error if the result exceeds 65535.
func Shift(base, slot int) (int, error) {
	p := base + slot*Step
	if p > maxPort {
		return 0, fmt.Errorf("port %d + slot %d exceeds %d", base, slot, maxPort)
	}
	return p, nil
}

// Owned returns the base port for each env key treenv should shift.
// Keys whose value is not an integer in 1..65535 are skipped, as are keys
// whose sibling host (PORT->HOST) is set to a non-local host; an empty host counts as absent.
func Owned(env map[string]string, extraKeys, skipKeys []string) map[string]int {
	extra := make(map[string]bool, len(extraKeys))
	for _, k := range extraKeys {
		extra[k] = true
	}
	skip := make(map[string]bool, len(skipKeys))
	for _, k := range skipKeys {
		skip[k] = true
	}

	out := map[string]int{}
	for k, v := range env {
		if skip[k] || !(ownedKey.MatchString(k) || extra[k]) {
			continue
		}
		if strings.HasSuffix(k, "PORT") {
			host := strings.TrimSpace(env[strings.TrimSuffix(k, "PORT")+"HOST"])
			if host != "" && !isLocalHost(host) {
				continue
			}
		}
		p, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || p < 1 || p > maxPort {
			continue
		}
		out[k] = p
	}
	return out
}

// ShiftURLs shifts the port of every local-host URL (localhost, host.docker.internal, 127.0.0.1, 0.0.0.0, [::1], [::])
// whose port is in bases, adding slot*Step. Other hosts and ports are left unchanged.
func ShiftURLs(value string, bases map[int]bool, slot int) (string, error) {
	var b strings.Builder
	last := 0
	for _, m := range localURL.FindAllStringSubmatchIndex(value, -1) {
		// m[6:8] is the port digits; m[0] is the start of the whole match.
		port, err := strconv.Atoi(value[m[6]:m[7]])
		if err != nil || !bases[port] {
			continue
		}
		shifted, err := Shift(port, slot)
		if err != nil {
			return "", err
		}
		b.WriteString(value[last:m[6]])
		b.WriteString(strconv.Itoa(shifted))
		last = m[7]
	}
	b.WriteString(value[last:])
	return b.String(), nil
}

func isLocalHost(h string) bool {
	switch h {
	case "localhost", "host.docker.internal", "127.0.0.1", "0.0.0.0", "::1", "::", "[::1]", "[::]":
		return true
	}
	return false
}
