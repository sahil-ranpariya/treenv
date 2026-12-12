package cli

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/slots"
	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func TestLs(t *testing.T) {
	src, wt, wt2 := setupRepo(t)
	sd := t.TempDir()
	mustUp(t, wt, sd)
	mustUp(t, wt2, sd)
	if err := slots.Update(sd, func(r *slots.Registry) error {
		_, e := r.Find(wt)
		e.Projects = []slots.Project{{Name: "wt-proj", Dir: "."}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	code, out, errs := runCmd(t, src, sd, "ls")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("want 3 lines, got %d:\n%s", len(lines), out)
	}
	for i, want := range [][]string{{"main", "source"}, {"feat", "slot 1", "3100", "wt-proj"}, {"feat2", "slot 2", "3200"}} {
		for _, w := range want {
			if !strings.Contains(lines[i], w) {
				t.Errorf("line %d %q lacks %q", i, lines[i], w)
			}
		}
	}
}

// Every row has the same five cells, so columns line up; empty cells show "-".
func TestLsRowsHaveAllCells(t *testing.T) {
	src, wt, _ := setupRepo(t)
	testutil.Git(t, wt, "checkout", "--detach")
	_, out, _ := runCmd(t, src, t.TempDir(), "ls")
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if cells := regexp.MustCompile(`  +`).Split(l, -1); len(cells) != 5 {
			t.Errorf("want 5 cells, got %d in %q", len(cells), l)
		}
	}
}

func TestLsUnregisteredAndDetached(t *testing.T) {
	src, wt, _ := setupRepo(t)
	testutil.Git(t, wt, "checkout", "--detach")
	_, out, _ := runCmd(t, src, t.TempDir(), "ls")
	var found bool
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if strings.Contains(l, "(detached)") && len(f) == 5 && f[2] == "-" && f[3] == "-" && f[4] == "-" {
			found = true
		}
	}
	if !found {
		t.Errorf("want a (detached) line ending in -:\n%s", out)
	}
}

func TestLsUsage(t *testing.T) {
	src, _, _ := setupRepo(t)
	if code, _, errs := runCmd(t, src, t.TempDir(), "ls", "x"); code != 2 || !strings.Contains(errs, "usage: treenv ls") {
		t.Errorf("exit %d: %s", code, errs)
	}
}

func initRepo(t *testing.T, dirs ...string) string {
	t.Helper()
	src, _, _ := setupRepo(t)
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(src, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return src
}

func TestInitDetected(t *testing.T) {
	src := initRepo(t, ".claude", ".cursor")
	before := snapshot(t, src)
	status := testutil.Git(t, src, "status", "--porcelain")
	code, out, errs := runCmd(t, src, t.TempDir(), "init")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if !strings.Contains(out, "WorktreeCreate") || !strings.Contains(out, "setup-worktree") {
		t.Errorf("missing claude/cursor snippet:\n%s", out)
	}
	if strings.Contains(out, "Codex") || strings.Contains(out, "No tools detected") {
		t.Errorf("unexpected codex snippet or fallback header:\n%s", out)
	}
	after := snapshot(t, src)
	if len(after) != len(before) || testutil.Git(t, src, "status", "--porcelain") != status {
		t.Error("init must write nothing")
	}
}

func TestInitNone(t *testing.T) {
	src := initRepo(t)
	code, out, _ := runCmd(t, src, t.TempDir(), "init")
	if code != 0 || !strings.HasPrefix(out, "No tools detected; snippets for all supported tools:\n") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for _, s := range snippets {
		if !strings.Contains(out, s.Text) {
			t.Errorf("missing snippet for %s", s.Tool)
		}
	}
}

func TestInitDetectsConfigFiles(t *testing.T) {
	src := initRepo(t, ".config")
	testutil.Write(t, src, ".config/wt.toml", "")
	testutil.Write(t, src, ".gtrconfig", "")
	_, out, _ := runCmd(t, src, t.TempDir(), "init")
	if !strings.Contains(out, "pre-start") || !strings.Contains(out, "postCreate") || strings.Contains(out, "WorktreeCreate") {
		t.Errorf("want worktrunk+gtr only:\n%s", out)
	}
}

func TestInitUsage(t *testing.T) {
	src := initRepo(t)
	if code, _, errs := runCmd(t, src, t.TempDir(), "init", "x"); code != 2 || !strings.Contains(errs, "usage: treenv init") {
		t.Errorf("exit %d: %s", code, errs)
	}
}

// The README must show each snippet exactly as `treenv init` prints it.
func TestReadmeHasSnippets(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := strings.ReplaceAll(string(b), "\r\n", "\n") // a Windows checkout may have CRLF
	for _, s := range snippets {
		if !strings.Contains(readme, s.Text) {
			t.Errorf("README lacks the %s snippet", s.Tool)
		}
	}
}

func TestParsePort(t *testing.T) {
	tests := []struct {
		display string
		want    lsPort
		ok      bool
	}{
		{".env PORT=3100", lsPort{File: ".env", Key: "PORT", Port: 3100, URL: "http://localhost:3100"}, true},
		{"my app/.env.local VITE_PORT=5273", lsPort{File: "my app/.env.local", Key: "VITE_PORT", Port: 5273, URL: "http://localhost:5273"}, true},
		{".env APP_PORT=8180", lsPort{File: ".env", Key: "APP_PORT", Port: 8180, URL: "http://localhost:8180"}, true},
		{".env DB_PORT=5532", lsPort{File: ".env", Key: "DB_PORT", Port: 5532}, true},
		{".env REDIS_PORT=6479", lsPort{File: ".env", Key: "REDIS_PORT", Port: 6479}, true},
		{".env PGPORT=5532", lsPort{File: ".env", Key: "PGPORT", Port: 5532}, true},
		{"repo-feat-1a2b3c db 5532", lsPort{Project: "repo-feat-1a2b3c", Service: "db", Port: 5532}, true},
		{"nonsense", lsPort{}, false},
		{".env PORT=abc", lsPort{}, false},
	}
	for _, tt := range tests {
		got, ok := parsePort(tt.display)
		if ok != tt.ok || ok && got != tt.want {
			t.Errorf("parsePort(%q) = %+v, %v; want %+v, %v", tt.display, got, ok, tt.want, tt.ok)
		}
	}
}

// A dev server on localhost only must count: macOS and Windows let a wildcard bind succeed beside it.
func TestPortBusyOnLoopbackOnly(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "::1", ""} {
		l, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
		if err != nil {
			t.Logf("no %q here: %v", host, err)
			continue
		}
		port := l.Addr().(*net.TCPAddr).Port
		if !portBusy(port) {
			t.Errorf("%q: port %d reported free while listening", host, port)
		}
		l.Close()
		if portBusy(port) {
			t.Errorf("%q: port %d reported busy after closing", host, port)
		}
	}
}

// lsFixture registers wt with a live app port, a database port that is down and a Compose port.
func lsFixture(t *testing.T) (src, wt, wt2, sd string, live int) {
	t.Helper()
	src, wt, wt2 = setupRepo(t)
	testutil.Git(t, wt2, "checkout", "--detach")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	live = l.Addr().(*net.TCPAddr).Port
	sd = t.TempDir()
	if err := slots.Update(sd, func(r *slots.Registry) error {
		r.Slots[1] = &slots.Entry{Path: wt, Projects: []slots.Project{{Name: "wt-proj", Dir: "."}},
			Ports: []string{".env PORT=" + strconv.Itoa(live), "apps/web/.env DB_PORT=1", "wt-proj db 2"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return src, wt, wt2, sd, live
}

func TestLsJSON(t *testing.T) {
	src, wt, wt2, sd, live := lsFixture(t)
	code, out, errs := runCmd(t, src, sd, "ls", "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	var got []map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v:\n%s", err, out)
	}
	n := float64(live)
	want := []map[string]any{
		{"path": src, "branch": "main", "role": "source", "slot": 0.0, "ports": []any{}, "projects": []any{}},
		{"path": wt, "branch": "feat", "role": "slot", "slot": 1.0, "projects": []any{"wt-proj"}, "ports": []any{
			map[string]any{"port": n, "live": true, "file": ".env", "key": "PORT", "url": "http://localhost:" + strconv.Itoa(live)},
			map[string]any{"port": 1.0, "live": false, "file": "apps/web/.env", "key": "DB_PORT"},
			map[string]any{"port": 2.0, "live": false, "project": "wt-proj", "service": "db"},
		}},
		{"path": wt2, "branch": "", "role": "-", "slot": 0.0, "ports": []any{}, "projects": []any{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got:\n%s", out)
	}
}

func TestLsShowsURLsAndLiveness(t *testing.T) {
	src, _, _, sd, live := lsFixture(t)
	_, out, _ := runCmd(t, src, sd, "ls")
	want := "http://localhost:" + strconv.Itoa(live) + " live, apps/web/.env DB_PORT=1 down, db 2 down"
	if !strings.Contains(out, want) {
		t.Errorf("want %q in:\n%s", want, out)
	}
}
