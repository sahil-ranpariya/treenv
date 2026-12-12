package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/compose"
	"github.com/sahil-ranpariya/treenv/internal/names"
	"github.com/sahil-ranpariya/treenv/internal/slots"
	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func TestUpWarnsPortInUse(t *testing.T) {
	_, wt, _ := setupRepo(t)
	l, err := net.Listen("tcp", ":3100")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	sd := t.TempDir()
	code, _, errs := runCmd(t, wt, sd, "up")
	if code != 0 || !strings.Contains(errs, "treenv: warning: port 3100 is already in use\n") {
		t.Fatalf("first up: exit %d: %s", code, errs)
	}
	// A re-run keeps the slot, and the worktree's own services may hold its ports.
	code, _, errs = runCmd(t, wt, sd, "up")
	if code != 0 || strings.Contains(errs, "already in use") {
		t.Fatalf("second up: exit %d: %s", code, errs)
	}
}

func TestComposeFileList(t *testing.T) {
	sep := compose.PathSeparator()
	want := []string{"compose.yaml", "compose.dev.yaml"}
	for _, v := range []string{
		"compose.yaml" + sep + "compose.dev.yaml",
		"compose.yaml" + sep + sep + "compose.dev.yaml" + sep + compose.OverrideFile,
	} {
		if got := composeFileList(v, sep, t.TempDir()); !reflect.DeepEqual(got, want) {
			t.Errorf("composeFileList(%q) = %v, want %v", v, got, want)
		}
	}
	dir := t.TempDir()
	testutil.Write(t, dir, "compose.yml", "")
	if got := composeFileList("", sep, dir); !reflect.DeepEqual(got, []string{"compose.yml"}) {
		t.Errorf("unset COMPOSE_FILE: got %v", got)
	}
}

// A repo may fix COMPOSE_PATH_SEPARATOR in .env so one COMPOSE_FILE works on every OS.
func TestSourceComposeFileSeparator(t *testing.T) {
	src := t.TempDir()
	testutil.Write(t, src, "app/.env", "COMPOSE_PATH_SEPARATOR=|\nCOMPOSE_FILE=compose.yml|compose.dev.yml\n")
	files, sep, err := sourceComposeFile(src, "app")
	if err != nil || sep != "|" {
		t.Fatalf("sep %q, err %v", sep, err)
	}
	if got := composeFileList(files, sep, t.TempDir()); !reflect.DeepEqual(got, []string{"compose.yml", "compose.dev.yml"}) {
		t.Errorf("got %v", got)
	}
	if _, sep, _ := sourceComposeFile(src, "none"); sep != compose.PathSeparator() {
		t.Errorf("default sep %q", sep)
	}
}

func exists(t *testing.T, root, rel string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

func TestUpInstalls(t *testing.T) {
	src, wt, wt2 := setupRepo(t)
	testutil.FakeTool(t, "npm", "installed")
	for _, w := range []string{src, wt, wt2} {
		testutil.Write(t, w, "package-lock.json", "{}\n")
		testutil.Write(t, w, "apps/web/package-lock.json", "{}\n")
	}
	testutil.Write(t, wt2, ".treenv.toml", "[install]\ncommands = []\n")
	for _, w := range []string{src, wt, wt2} {
		testutil.Commit(t, w, "lockfiles")
	}
	sd := t.TempDir()
	mustUp(t, wt, sd)
	mustUp(t, src, sd) // source mode only installs
	for _, w := range []string{wt, src} {
		for _, rel := range []string{"installed", "apps/web/installed"} {
			if !exists(t, w, rel) {
				t.Errorf("%s/%s missing", w, rel)
			}
		}
	}
	mustUp(t, wt2, sd)
	for _, rel := range []string{"installed", "apps/web/installed"} {
		if exists(t, wt2, rel) {
			t.Errorf("wt2/%s exists with installs turned off", rel)
		}
	}
}

func TestUpNoDockerSkipsCompose(t *testing.T) {
	if compose.Available() {
		t.Skip("docker compose is available")
	}
	_, wt, _ := setupRepo(t)
	testutil.Write(t, wt, "compose.yaml", "services: {}\n")
	testutil.Write(t, wt, "apps/api/docker-compose.yml", "services: {}\n")
	testutil.Commit(t, wt, "compose")
	sd := t.TempDir()
	code, _, errs := runCmd(t, wt, sd, "up")
	if code != 0 || strings.Count(errs, "treenv: warning: docker compose not found; skipping Compose isolation\n") != 1 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if exists(t, wt, compose.OverrideFile) {
		t.Error("override written without docker")
	}
	r, err := slots.Read(sd)
	if err != nil {
		t.Fatal(err)
	}
	want := []slots.Project{{Name: names.ProjectName("repo", "feat", "apps/api", wt), Dir: "apps/api"}, {Name: names.ProjectName("repo", "feat", "", wt), Dir: "."}}
	if _, e := r.Find(wt); e == nil || !reflect.DeepEqual(e.Projects, want) {
		t.Errorf("entry: %+v", e)
	}
}

// A service with `env_file: .env` makes `compose config` fail until the gitignored .env is copied (R12).
func TestUpCopiesEnvBeforeComposeConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake docker is a sh script")
	}
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in\n" +
		"\"compose version --short\") echo 2.29.0;;\n" +
		"*\" config \"*) [ -f \"$3/.env\" ] || { echo \"env file $3/.env not found\" >&2; exit 1; }; echo '{\"services\":{}}';;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, wt, _ := setupRepo(t)
	testutil.Write(t, wt, "compose.yaml", "services: {}\n")
	testutil.Commit(t, wt, "compose")
	mustUp(t, wt, t.TempDir())
	wantEnv(t, wt, ".env", map[string]string{"PORT": "3100", "COMPOSE_PROJECT_NAME": names.ProjectName("repo", "feat", "", wt)})
}

// fakeDocker puts a sh `docker` on PATH that logs each call's arguments, one per line, then runs body.
// It returns the log file's path.
func fakeDocker(t *testing.T, body string) string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func dockerCompose(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("docker", append([]string{"compose"}, args...)...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("docker compose %s in %s: %v\n%s", strings.Join(args, " "), dir, err, stderr.String())
	}
	return string(out)
}

func TestUpComposeDocker(t *testing.T) {
	if runtime.GOOS != "linux" || !compose.Available() {
		t.Skip("needs docker compose with Linux containers")
	}
	src := testutil.Repo(t)
	testutil.Write(t, src, ".gitignore", "/.env\n")
	testutil.Write(t, src, "compose.yaml", "services:\n  web:\n    image: busybox:stable\n    command: [\"sleep\", \"3600\"]\n"+
		"    ports:\n      - \"${WEB_PORT:-18080}:8080\"\n      - \"18081:8081\"\n    volumes:\n      - data:/data\nvolumes:\n  data:\n")
	testutil.Write(t, src, "compose.override.yaml", "services:\n  web:\n    labels:\n      x: \"1\"\n")
	testutil.Commit(t, src, "compose")
	testutil.Write(t, src, ".env", "WEB_PORT=18080\n")
	wt := filepath.Join(filepath.Dir(src), "wt")
	testutil.Git(t, src, "worktree", "add", "-b", "feat", wt)
	t.Cleanup(func() {
		for _, d := range []string{wt, src} {
			cmd := exec.Command("docker", "compose", "down", "-v")
			cmd.Dir = d
			_ = cmd.Run()
		}
	})
	sd := t.TempDir()

	mustUp(t, wt, sd)
	sep := compose.PathSeparator()
	wantEnv(t, wt, ".env", map[string]string{
		"COMPOSE_PROJECT_NAME": names.ProjectName("repo", "feat", "", wt),
		"COMPOSE_FILE":         "compose.yaml" + sep + "compose.override.yaml" + sep + compose.OverrideFile,
	})
	override := readFile(t, wt, compose.OverrideFile)
	dockerCompose(t, wt, "up", "-d")
	dockerCompose(t, src, "up", "-d")
	mustUp(t, wt, sd)

	dec := json.NewDecoder(strings.NewReader(dockerCompose(t, wt, "ps", "--format", "json")))
	published, labeled := map[int]bool{}, false
	for dec.More() {
		var c struct {
			Labels     string
			Publishers []struct{ PublishedPort int }
		}
		if err := dec.Decode(&c); err != nil {
			t.Fatal(err)
		}
		for _, p := range c.Publishers {
			published[p.PublishedPort] = true
		}
		for _, l := range strings.Split(c.Labels, ",") {
			labeled = labeled || l == "x=1"
		}
	}
	if !published[18180] || !published[18181] || published[18080] || !labeled {
		t.Errorf("published %v, labeled %v", published, labeled)
	}
	if got := readFile(t, wt, compose.OverrideFile); got != override {
		t.Errorf("override changed on second up:\n%s\n---\n%s", override, got)
	}
	if st := testutil.Git(t, wt, "status", "--porcelain"); st != "" {
		t.Errorf("git status not clean:\n%s", st)
	}
}

// Renaming the branch or detaching HEAD must not orphan the worktree's containers and volumes.
func TestUpKeepsProjectNamesAcrossBranchRename(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake docker is a sh script")
	}
	fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;; *" config "*) echo '{"services":{}}';; esac`)
	src, wt, _ := setupRepo(t)
	testutil.Write(t, src, "compose.yaml", "services: {}\n")
	testutil.Commit(t, src, "compose")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	sd := t.TempDir()
	mustUp(t, wt, sd)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	testutil.Git(t, wt, "branch", "-m", "renamed")
	mustUp(t, wt, sd)
	testutil.Git(t, wt, "checkout", "--detach")
	testutil.Write(t, wt, "apps/api/compose.yaml", "services: {}\n")
	testutil.Commit(t, wt, "api compose")
	mustUp(t, wt, sd)
	if got := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME"); got != name {
		t.Errorf("project renamed %q -> %q", name, got)
	}
	r, err := slots.Read(sd)
	if err != nil {
		t.Fatal(err)
	}
	want := []slots.Project{{Name: names.ProjectName("repo", "wt", "apps/api", wt), Dir: "apps/api"}, {Name: name, Dir: "."}}
	if _, e := r.Find(wt); e == nil || !reflect.DeepEqual(e.Projects, want) {
		t.Errorf("entry projects %+v, want %+v", e, want)
	}
}

// `ports: ["${PORT}:${PORT}"]`: the host port shifts from the source's 3000, and the container port
// must match what the worktree's own .env (PORT=3100) makes the app listen on (R22).
func TestUpOverrideTargetFromWorktreeEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake docker is a sh script")
	}
	src, wt, _ := setupRepo(t)
	ports := func(p int) string {
		return fmt.Sprintf(`echo '{"services":{"api":{"ports":[{"target":%d,"published":"%d","protocol":"tcp"}]}}}'`, p, p)
	}
	log := fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;;
*"--env-file `+src+`/.env "*) `+ports(3000)+`;;
*"--env-file `+wt+`/.env "*) `+ports(3100)+`;;
*) echo "unexpected: $*" >&2; exit 1;; esac`)
	testutil.Write(t, src, "compose.yaml", "services: {}\n")
	testutil.Commit(t, src, "compose")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	mustUp(t, wt, t.TempDir())
	if o := readFile(t, wt, compose.OverrideFile); !strings.Contains(o, `- "3100:3100/tcp"`) {
		t.Errorf("override:\n%s", o)
	}
	calls := readFile(t, filepath.Dir(log), filepath.Base(log))
	if strings.Contains(calls, compose.OverrideFile) || !strings.Contains(calls, "--env-file "+wt+"/.env ") {
		t.Errorf("docker calls:\n%s", calls)
	}
}

func TestComposeProjectsUniquePerWorktree(t *testing.T) {
	// Same clone: worktree "feat" with apps/compose.yaml vs worktree "feat-apps" with a root compose.yaml.
	common := "/r/.git"
	a := composeProjects([]string{"apps/compose.yaml"}, common, "/r.treenv/feat", "feat")
	b := composeProjects([]string{"compose.yaml"}, common, "/r.treenv/feat-apps", "feat-apps")
	if a[0].Name == b[0].Name {
		t.Errorf("two worktrees share project %q; rm on one would delete the other's volumes", a[0].Name)
	}
}

// A tracked Compose folder that isn't checked out here (outside a sparse-checkout cone) is skipped,
// instead of running `compose config` on a folder that doesn't exist.
func TestUpSkipsComposeFolderNotCheckedOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake docker is a sh script")
	}
	src, wt, _ := setupRepo(t)
	log := fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;; *) exit 1;; esac`)
	testutil.Write(t, src, "apps/legacy/compose.yaml", "services: {}\n")
	testutil.Commit(t, src, "legacy compose")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	if err := os.RemoveAll(filepath.Join(wt, "apps", "legacy")); err != nil {
		t.Fatal(err)
	}
	sd := t.TempDir()
	mustUp(t, wt, sd)
	if calls := dockerCalls(t, log); len(calls) != 0 {
		t.Errorf("unexpected docker calls: %v", calls)
	}
	// It stays in the registry, so down (and rm) still stop its containers, by project name alone.
	reg, err := slots.Read(sd)
	if err != nil {
		t.Fatal(err)
	}
	_, e := reg.Find(wt)
	if e == nil || len(e.Projects) != 1 || e.Projects[0].Dir != "apps/legacy" {
		t.Fatalf("registry entry %+v", e)
	}
	if code, _, errs := runCmd(t, wt, sd, "down"); code != 0 {
		t.Fatalf("down: exit %d: %s", code, errs)
	}
	if calls := dockerCalls(t, log); !reflect.DeepEqual(calls, []string{"compose -p " + e.Projects[0].Name + " down"}) {
		t.Errorf("down calls: %v", calls)
	}
}

// COMPOSE_FILE is joined with the separator Compose will split it on in this worktree: its own .env's
// COMPOSE_PATH_SEPARATOR, which may differ from the source's.
func TestUpJoinsComposeFileWithWorktreeSeparator(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake docker is a sh script")
	}
	fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;; *" config "*) echo '{"services":{}}';; esac`)
	_, wt, _ := setupRepo(t)
	testutil.Write(t, wt, "compose.yaml", "services: {}\n")
	testutil.Commit(t, wt, "compose")
	testutil.Write(t, wt, ".env", "COMPOSE_PATH_SEPARATOR=|\n")
	mustUp(t, wt, t.TempDir())
	wantEnv(t, wt, ".env", map[string]string{"COMPOSE_FILE": "compose.yaml|" + compose.OverrideFile})
}

func TestUpSkipsUnchangedInstall(t *testing.T) {
	src, wt, _ := setupRepo(t)
	testutil.FakeTool(t, "npm", "installed")
	for _, w := range []string{src, wt} {
		testutil.Write(t, w, ".gitignore", "/.env\n/apps/web/.env\n/installed\nnode_modules/\n")
		testutil.Write(t, w, "package-lock.json", "{}\n")
		testutil.Commit(t, w, "lockfile")
		testutil.Write(t, w, "node_modules/x", "")
	}
	sd := t.TempDir()
	for _, w := range []string{wt, src} {
		reran := func(args ...string) bool {
			t.Helper()
			_ = os.Remove(filepath.Join(w, "installed"))
			if code, _, errs := runCmd(t, w, sd, args...); code != 0 {
				t.Fatalf("%v: exit %d: %s", args, code, errs)
			}
			return exists(t, w, "installed")
		}
		if !reran("up") {
			t.Fatalf("%s: first up did not install", w)
		}
		if reran("up") {
			t.Errorf("%s: unchanged lockfile reinstalled", w)
		}
		if !reran("up", "--reinstall") {
			t.Errorf("%s: --reinstall did not install", w)
		}
		if st := testutil.Git(t, w, "status", "--porcelain"); st != "" {
			t.Errorf("git status:\n%s", st)
		}
	}
}
