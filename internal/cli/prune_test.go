package cli

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/slots"
	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func TestUpWaitsForPrune(t *testing.T) {
	_, wt, _ := setupRepo(t)
	sd := t.TempDir()
	c, err := slots.NewClaim(sd, wt, "prune")
	if err != nil {
		t.Fatal(err)
	}
	code, _, errs := runCmd(t, wt, sd, "up")
	if code != 1 || !strings.Contains(errs, "treenv prune is working on") {
		t.Errorf("exit %d: %s", code, errs)
	}
	if _, err := os.Stat(filepath.Join(wt, ".env")); !os.IsNotExist(err) || slotOf(t, sd, wt) != 0 {
		t.Errorf("up changed the worktree: .env %v, slot %d", err, slotOf(t, sd, wt))
	}
	c.Release()
	mustUp(t, wt, sd)
	if left, _ := filepath.Glob(filepath.Join(sd, "busy", "*")); left != nil {
		t.Errorf("up left its claim: %v", left)
	}
}

// mergedFixture has wt set up by treenv, with a commit of its own merged into main.
func mergedFixture(t *testing.T) (src, wt, sd string) {
	t.Helper()
	src, wt, _ = setupRepo(t)
	sd = t.TempDir()
	mustUp(t, wt, sd)
	mergeWork(t, src, wt, "feat")
	return src, wt, sd
}

func mergeWork(t *testing.T, src, wt, branch string) {
	t.Helper()
	testutil.Write(t, wt, branch+".txt", "work\n")
	testutil.Commit(t, wt, "work on "+branch)
	testutil.Git(t, src, "merge", branch)
}

// wantSkip runs `prune --yes` and checks that wt stays, with slot and reason.
func wantSkip(t *testing.T, src, wt, sd, reason string) {
	t.Helper()
	slot := slotOf(t, sd, wt)
	code, out, errs := runCmd(t, src, sd, "prune", "--yes")
	if code != 0 || !strings.Contains(out, "skip "+wt) || !strings.Contains(out, reason) || !strings.Contains(out, "0 removed, ") {
		t.Errorf("exit %d, want a skip for %q:\n%s%s", code, reason, out, errs)
	}
	if _, err := os.Lstat(wt); err != nil || slotOf(t, sd, wt) != slot {
		t.Errorf("worktree: %v, slot %d, was %d", err, slotOf(t, sd, wt), slot)
	}
}

func TestPruneDryRunThenYes(t *testing.T) {
	src, wt, sd := mergedFixture(t)
	wt2 := filepath.Join(filepath.Dir(src), "wt2") // set up, not merged
	mustUp(t, wt2, sd)
	testutil.Write(t, wt2, "open.txt", "work\n")
	testutil.Commit(t, wt2, "open work")
	plain := filepath.Join(filepath.Dir(src), "plain") // merged, but made without treenv
	testutil.Git(t, src, "worktree", "add", "-b", "plain", plain)
	mergeWork(t, src, plain, "plain")

	state := func() string {
		reg, err := os.ReadFile(filepath.Join(sd, "slots.json"))
		if err != nil {
			t.Fatal(err)
		}
		busy, _ := filepath.Glob(filepath.Join(sd, "busy", "*"))
		return fmt.Sprint(string(reg), busy, testutil.Git(t, src, "worktree", "list"), testutil.Git(t, src, "count-objects", "-v"), testutil.Git(t, src, "for-each-ref"))
	}
	before := state()
	code, out, errs := runCmd(t, src, sd, "prune")
	want := "remove " + wt + " feat merged\nskip " + wt2 + " feat2 not merged\nrun `treenv prune --yes` to do it\n"
	if code != 0 || out != want || errs != "" {
		t.Errorf("exit %d:\n%s%s\nwant:\n%s", code, out, errs, want)
	}
	if after := state(); after != before {
		t.Errorf("the dry run changed something:\n%s\nwas:\n%s", after, before)
	}

	code, out, errs = runCmd(t, src, sd, "prune", "--yes")
	want = "removed " + wt + " feat merged\nskip " + wt2 + " feat2 not merged\n1 removed, 1 skipped, 0 failed\n"
	if code != 0 || out != want || errs != "" {
		t.Errorf("--yes: exit %d:\n%s%s\nwant:\n%s", code, out, errs, want)
	}
	if !gone(t, wt) || slotOf(t, sd, wt) != 0 || gone(t, wt2) || slotOf(t, sd, wt2) == 0 || gone(t, plain) {
		t.Error("wrong worktrees or slots left")
	}
	testutil.Git(t, src, "rev-parse", "--verify", "refs/heads/feat") // the branch stays
	if left, _ := filepath.Glob(filepath.Join(sd, "busy", "*")); left != nil {
		t.Errorf("claims left: %v", left)
	}
}

func TestPruneUsageAndEmpty(t *testing.T) {
	src, _, _ := setupRepo(t)
	sd := t.TempDir()
	for _, args := range [][]string{{"prune", "--force"}, {"prune", "feat"}} {
		if code, _, errs := runCmd(t, src, sd, args...); code != 2 || !strings.Contains(errs, "usage: treenv prune") {
			t.Errorf("%v: exit %d: %s", args, code, errs)
		}
	}
	if code, out, _ := runCmd(t, src, sd, "prune", "--yes"); code != 0 || out != "no worktrees set up by treenv here\n" {
		t.Errorf("exit %d: %s", code, out)
	}
	if code, _, _ := runCmd(t, t.TempDir(), sd, "prune"); code != 1 {
		t.Errorf("outside a repository: exit %d", code)
	}
}

func TestPruneSkips(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		do           func(t *testing.T, src, wt, sd string)
	}{
		{"uncommitted", "uncommitted changes", func(t *testing.T, src, wt, sd string) { testutil.Write(t, wt, "new", "") }},
		{"edited env", "files that may be the only copy\n  .env\n", func(t *testing.T, src, wt, sd string) {
			testutil.Write(t, wt, ".env", readFile(t, wt, ".env")+"SECRET=1\n")
		}},
		{"locked", "locked", func(t *testing.T, src, wt, sd string) { testutil.Git(t, src, "worktree", "lock", wt) }},
		{"detached", "detached HEAD", func(t *testing.T, src, wt, sd string) { testutil.Git(t, wt, "checkout", "--detach") }},
		{"being set up", "treenv up is working on it", func(t *testing.T, src, wt, sd string) {
			c, err := slots.NewClaim(sd, wt, "up")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(c.Release)
		}},
		{"its app runs", "something is listening on its port 3100 (PORT)", func(t *testing.T, src, wt, sd string) {
			l, err := net.Listen("tcp", "127.0.0.1:3100")
			if err != nil {
				t.Skip(err)
			}
			t.Cleanup(func() { l.Close() })
		}},
		{"no .git file", "its folder or .git file is missing", func(t *testing.T, src, wt, sd string) { os.Remove(filepath.Join(wt, ".git")) }},
		{"corrupt project names", "can't read its Compose project names", func(t *testing.T, src, wt, sd string) {
			d, err := git.Dir(wt)
			if err != nil {
				t.Fatal(err)
			}
			testutil.Write(t, d, namesFile, "{")
		}},
		{"commit after the merge", "not merged", func(t *testing.T, src, wt, sd string) {
			testutil.Write(t, wt, "more", "")
			testutil.Commit(t, wt, "more")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, wt, sd := mergedFixture(t)
			tc.do(t, src, wt, sd)
			wantSkip(t, src, wt, sd, tc.reason)
		})
	}
}

func TestPruneNeverRemovesSourceOrMain(t *testing.T) {
	src, wt, sd := mergedFixture(t)
	err := slots.Update(sd, func(r *slots.Registry) error {
		_, err := r.Allocate(src, filepath.Join(src, ".git"))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// main moves to wt, so wt is now what new worktrees are copied from and src is still git's main worktree.
	testutil.Git(t, src, "checkout", "-b", "other")
	testutil.Git(t, wt, "checkout", "main")
	code, out, _ := runCmd(t, src, sd, "prune", "--yes")
	if code != 0 || !strings.Contains(out, "skip "+src+" other main worktree\n") || !strings.Contains(out, "skip "+wt+" main source worktree\n") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestPruneSkipsWhereSomeoneWorks(t *testing.T) {
	src, wt, sd := mergedFixture(t)
	sub := filepath.Join(wt, "apps")
	if code, out, _ := runCmd(t, sub, sd, "prune", "--yes"); code != 0 || !strings.Contains(out, "you are in it") || gone(t, wt) {
		t.Errorf("from inside: exit %d:\n%s", code, out)
	}
	if runtime.GOOS != "linux" {
		return
	}
	cmd := exec.Command("sleep", "60")
	cmd.Dir = sub
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	wantSkip(t, src, wt, sd, fmt.Sprintf("in use by process %d", cmd.Process.Pid))
}

// git lists the old path, which now leads somewhere else: it would empty that folder.
func TestPruneSecuritySymlinkedWorktree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need a privilege")
	}
	src, wt, sd := mergedFixture(t)
	real := wt + "-real"
	if err := os.Rename(wt, real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, wt); err != nil {
		t.Fatal(err)
	}
	wantSkip(t, src, wt, sd, "its path goes through a symlink to "+real)
	if _, err := os.Stat(filepath.Join(real, "feat.txt")); err != nil {
		t.Error(err)
	}
}

func TestPruneSecurityForgedLine(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no line breaks in file names")
	}
	src, wt, sd := mergedFixture(t)
	testutil.Write(t, src, ".git/info/exclude", readFile(t, src, ".git/info/exclude")+"*.db\n")
	testutil.Write(t, wt, "x\nremoved \x1b[2K.db", "")
	code, out, _ := runCmd(t, src, sd, "prune")
	if code != 0 || !strings.Contains(out, `  "x\nremoved \x1b[2K.db"`+"\n") || strings.Contains(out, "\nremoved") {
		t.Errorf("exit %d:\n%q", code, out)
	}
}

// What a branch commits must not make the user's files look disposable.
func TestPruneSecurityBranchCantWidenDisposable(t *testing.T) {
	src, wt, _ := setupRepo(t)
	sd := t.TempDir()
	testutil.Write(t, wt, ".gitignore", "*.db\n/.env\n/apps/web/.env\n")
	testutil.Write(t, wt, ".treenv.toml", "[ports]\nskip_keys = [\"PORT\"]\n")
	testutil.Write(t, wt, ".worktreeinclude", "data.db\n")
	testutil.Write(t, wt, "treenv-files.json", `{"data.db": "`+hashOf([]byte("mine\n"))+`"}`)
	testutil.Write(t, wt, ".gitattributes", "* merge=ours\n")
	testutil.Commit(t, wt, "config")
	testutil.Git(t, src, "merge", "feat")
	testutil.Write(t, wt, "data.db", "mine\n")
	mustUp(t, wt, sd)
	wantSkip(t, src, wt, sd, "files that may be the only copy\n  data.db\n")
}

// pruneDocker is mergedFixture with a Compose project in wt and a fake docker. containers is what
// `docker ps` prints; extra is sh run on each call, with $* its arguments.
func pruneDocker(t *testing.T, containers, extra string) (src, wt, sd, log string) {
	t.Helper()
	src, wt, sd, _ = rmFixture(t)
	mergeWork(t, src, wt, "feat")
	log = fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;;
"ps -a --filter label=com.docker.compose.project.working_dir "*) printf "$ELSEWHERE";;
"ps -a"*) [ -e "$0.down" ] || printf '`+containers+`';;
*" down") : > "$0.down";;
"container inspect"*) printf '`+strings.Repeat("ab", 32)+`\nnamed\n';;
"volume ls"*) p=${5#label=com.docker.compose.project=}; printf '%s_db\nshared_db\n' "$p";;
esac
`+extra)
	return src, wt, sd, log
}

func TestPruneKeepsVolumes(t *testing.T) {
	src, wt, sd, log := pruneDocker(t, `c1 exited\n`, "")
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	vols := name + "_db " + strings.Repeat("ab", 32)
	code, out, errs := runCmd(t, src, sd, "prune")
	if code != 0 || !strings.Contains(out, "\n  keeps volumes: "+vols+"\n") || strings.Contains(out, "docker volume rm") {
		t.Errorf("dry run: exit %d:\n%s%s", code, out, errs)
	}
	code, out, errs = runCmd(t, src, sd, "prune", "--yes")
	if code != 0 || !strings.Contains(out, "\n  docker volume rm "+vols+"\n") || !gone(t, wt) {
		t.Errorf("exit %d:\n%s%s", code, out, errs)
	}
	for _, c := range dockerCalls(t, log) {
		if strings.HasPrefix(c, "volume rm") {
			t.Errorf("prune ran docker %s", c)
		}
	}
}

func TestPruneDockerStates(t *testing.T) {
	src, wt, sd, log := pruneDocker(t, `c1 exited\nc2 running\n`, "")
	wantSkip(t, src, wt, sd, "its containers are running")
	fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;; *) echo "daemon is down" >&2; exit 1;; esac`)
	wantSkip(t, src, wt, sd, "can't check for running containers")
	for _, c := range dockerCalls(t, log) {
		if strings.HasSuffix(c, " down") {
			t.Errorf("a skipped worktree had its containers removed: %s", c)
		}
	}
}

// Compose uses another project name than treenv's when .env is committed, or with -p: the folder the
// containers were started in still gives them away.
func TestPruneSeesContainersUnderAnotherName(t *testing.T) {
	src, wt, sd, _ := pruneDocker(t, "", "")
	for _, dir := range []string{wt, filepath.Join(wt, "apps", "web")} {
		t.Setenv("ELSEWHERE", "other\t"+dir+"\n")
		wantSkip(t, src, wt, sd, "Compose project other was started in it; run `docker compose -p other down` first")
	}
	t.Setenv("ELSEWHERE", "garbage\n")
	wantSkip(t, src, wt, sd, "can't check for running containers")
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	t.Setenv("ELSEWHERE", name+"\t"+wt+"\nx\t"+src+"\ny\t"+wt+"2\n")
	if code, out, errs := runCmd(t, src, sd, "prune", "--yes"); code != 0 || !strings.Contains(out, "1 removed") {
		t.Errorf("other folders' containers: exit %d:\n%s%s", code, out, errs)
	}
}

func TestPruneCommittedEnvDocker(t *testing.T) {
	if _, err := exec.Command("docker", "compose", "version").Output(); err != nil || runtime.GOOS != "linux" {
		t.Skip("needs docker compose with Linux containers")
	}
	src := testutil.Repo(t)
	testutil.Write(t, src, ".env", "X=1\n")
	testutil.Write(t, src, "compose.yaml", "services:\n  web:\n    image: busybox:stable\n    command: [\"sleep\", \"600\"]\n    network_mode: none\n")
	testutil.Commit(t, src, "compose")
	wt := filepath.Join(filepath.Dir(src), "treenv-test-"+strconv.Itoa(os.Getpid()))
	testutil.Git(t, src, "worktree", "add", "-b", "feat", wt)
	sd := t.TempDir()
	mustUp(t, wt, sd)
	mergeWork(t, src, wt, "feat")
	t.Cleanup(func() { exec.Command("docker", "compose", "-p", filepath.Base(wt), "down", "-t", "0").Run() })
	dockerCompose(t, wt, "up", "-d")
	wantSkip(t, src, wt, sd, "Compose project "+filepath.Base(wt)+" was started in it")
	dockerCompose(t, wt, "down", "-t", "0")
	if code, out, errs := runCmd(t, src, sd, "prune", "--yes"); code != 0 || !gone(t, wt) {
		t.Errorf("after down: exit %d:\n%s%s", code, out, errs)
	}
}

// The unnamed volume can't be found again once its container is gone, so the skip must name it.
func TestPruneContainerLeftAfterDown(t *testing.T) {
	src, wt, sd, _ := pruneDocker(t, `c1 exited\n`, `rm -f "$0.down"`)
	wantSkip(t, src, wt, sd, "its containers couldn't be removed\n  unnamed volumes of its stopped containers, kept: "+strings.Repeat("ab", 32)+"\n")
}

func TestPruneNamesUnnamedVolumesWhenGitRefuses(t *testing.T) {
	src, _, sd, _ := pruneDocker(t, `c1 exited\n`, "")
	fakeGit(t, src, "exit 1")
	if code, out, _ := runCmd(t, src, sd, "prune", "--yes"); code != 1 || !strings.Contains(out, "kept: "+strings.Repeat("ab", 32)+"\n") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

// A file treenv copied can outlive the original: then the worktree's is the last one.
func TestPruneKeepsLastCopyOfIncludedFile(t *testing.T) {
	src, wt, _ := setupRepo(t)
	sd := t.TempDir()
	testutil.Write(t, src, ".git/info/exclude", "data.db\n")
	testutil.Write(t, src, ".worktreeinclude", "data.db\n")
	testutil.Commit(t, src, "include")
	testutil.Write(t, src, "data.db", "old data\n")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	mustUp(t, wt, sd)
	mergeWork(t, src, wt, "feat")
	testutil.Write(t, src, "data.db", "migrated\n")
	wantSkip(t, src, wt, sd, "files that may be the only copy\n  data.db\n")
	if err := os.Remove(filepath.Join(src, "data.db")); err != nil {
		t.Fatal(err)
	}
	wantSkip(t, src, wt, sd, "files that may be the only copy\n  data.db\n")
	testutil.Write(t, src, "data.db", "old data\n")
	if code, out, _ := runCmd(t, src, sd, "prune", "--yes"); code != 0 || !strings.Contains(out, "1 removed") {
		t.Errorf("with the original in place: exit %d:\n%s", code, out)
	}
}

func TestPruneInactiveProfileDocker(t *testing.T) {
	if _, err := exec.Command("docker", "compose", "version").Output(); err != nil || runtime.GOOS != "linux" {
		t.Skip("needs docker compose with Linux containers")
	}
	src := testutil.Repo(t)
	testutil.Write(t, src, ".gitignore", "/.env\n")
	testutil.Write(t, src, "compose.yaml", "services:\n  debug:\n    image: busybox:stable\n    command: [\"true\"]\n    network_mode: none\n    profiles: [debug]\n")
	testutil.Commit(t, src, "compose")
	testutil.Write(t, src, ".env", "X=1\n")
	wt := filepath.Join(filepath.Dir(src), "wt")
	testutil.Git(t, src, "worktree", "add", "-b", "feat", wt)
	sd := t.TempDir()
	mustUp(t, wt, sd)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	t.Cleanup(func() { exec.Command("docker", "compose", "-p", name, "down", "-t", "0").Run() })
	dockerCompose(t, wt, "--profile", "debug", "up", "-d")
	dockerCompose(t, wt, "--profile", "debug", "stop") // not wait, which fails once it has exited
	mergeWork(t, src, wt, "feat")
	if code, out, errs := runCmd(t, src, sd, "prune", "--yes"); code != 0 || !gone(t, wt) {
		t.Errorf("exit %d:\n%s%s", code, out, errs)
	}
}

// A container's shutdown can write to a bind mount: the files are checked again after it.
func TestPruneSeesFileWrittenDuringDown(t *testing.T) {
	src, wt, sd, _ := pruneDocker(t, `c1 exited\n`, "")
	testutil.Write(t, src, ".git/info/exclude", readFile(t, src, ".git/info/exclude")+"*.db\n")
	fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;; *" down") echo x > '`+wt+`/late.db';; esac`)
	wantSkip(t, src, wt, sd, "files that may be the only copy\n  late.db\n")
}

// After a sleep longer than a claim lasts, an up may have started in the middle of a prune.
func TestPruneStopsWhenUpTookOver(t *testing.T) {
	src, wt, sd, _ := pruneDocker(t, `c1 exited\n`, `case "$*" in *" down") for f in "$BUSY"/*.prune.*; do : > "${f%%.prune.*}.up.1"; done;; esac`)
	t.Setenv("BUSY", filepath.Join(sd, "busy"))
	wantSkip(t, src, wt, sd, "another treenv may have started working on it")
}

func TestPruneSharedProject(t *testing.T) {
	src, wt, sd, _ := pruneDocker(t, "", "")
	wt2 := filepath.Join(filepath.Dir(src), "wt2")
	testutil.Write(t, wt2, ".env", "COMPOSE_PROJECT_NAME="+readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")+"\n")
	wantSkip(t, src, wt, sd, "shared Compose project")
}

func TestPruneWithoutDocker(t *testing.T) {
	src, wt, sd, _ := pruneDocker(t, "", "")
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(real, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	code, out, errs := runCmd(t, src, sd, "prune", "--yes")
	if code != 0 || !strings.Contains(out, "docker volume ls --filter label=com.docker.compose.project="+name+"\n") {
		t.Errorf("exit %d:\n%s%s", code, out, errs)
	}
}

// fakeGit makes `git worktree remove` run script instead; $common is the repository's git folder.
func fakeGit(t *testing.T, src, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake git is a sh script")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	body := "#!/bin/sh\ncase \"$*\" in *\"worktree remove\"*) common='" + filepath.Join(src, ".git") + "'; " + script + ";; esac\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestPruneFailures(t *testing.T) {
	for _, tc := range []struct {
		name, script, out string
		code              int
		keepsSlot         bool
	}{
		{"git refuses", "echo no >&2; exit 1", "0 removed, 0 skipped, 1 failed\n", 1, true},
		{"half removed", `rm -r "$common/worktrees/wt"; exit 1`, "partially removed: delete ", 1, true},
		{"someone else removed it", `rm -r "$common/worktrees/wt" "$common/../../wt"; exit 1`, "1 removed, 0 skipped, 0 failed\n", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, wt, sd := mergedFixture(t)
			fakeGit(t, src, tc.script)
			code, out, errs := runCmd(t, src, sd, "prune", "--yes")
			if code != tc.code || !strings.Contains(out, tc.out) || !strings.Contains(errs, "worktree remove") {
				t.Errorf("exit %d:\n%s%s", code, out, errs)
			}
			if kept := slotOf(t, sd, wt) != 0; kept != tc.keepsSlot {
				t.Errorf("slot kept: %v, want %v", kept, tc.keepsSlot)
			}
		})
	}
}

func TestPruneNeverForces(t *testing.T) {
	src, _, sd := mergedFixture(t)
	log := filepath.Join(t.TempDir(), "log")
	fakeGit(t, src, `echo "$*" >> '`+log+`'`)
	if code, out, errs := runCmd(t, src, sd, "prune", "--yes"); code != 0 || !strings.Contains(out, "1 removed") {
		t.Fatalf("exit %d:\n%s%s", code, out, errs)
	}
	if b, err := os.ReadFile(log); err != nil || regexp.MustCompile(`(^| )(-f|--force)`).Match(b) {
		t.Errorf("git ran with: %s (%v)", b, err)
	}
}

// Needs a real Docker. The volume must outlive the worktree, and the printed command must delete it.
func TestPruneVolumesDocker(t *testing.T) {
	if _, err := exec.Command("docker", "compose", "version").Output(); err != nil || runtime.GOOS != "linux" {
		t.Skip("needs docker compose with Linux containers")
	}
	src := testutil.Repo(t)
	testutil.Write(t, src, ".gitignore", "/.env\n")
	shared := "treenv-test-shared-" + strconv.Itoa(os.Getpid())
	testutil.Write(t, src, "compose.yaml", "services:\n  web:\n    image: busybox:stable\n    command: [\"true\"]\n"+
		"    ports: [\"${WEB_PORT:-18081}:8080\"]\n    volumes: [\"data:/data\", \"/anon\", \"shared:/shared\"]\n"+
		"volumes:\n  data:\n  shared:\n    name: "+shared+"\n")
	testutil.Commit(t, src, "compose")
	testutil.Write(t, src, ".env", "WEB_PORT=18081\n")
	wt := filepath.Join(filepath.Dir(src), "wt")
	testutil.Git(t, src, "worktree", "add", "-b", "feat", wt)
	sd := t.TempDir()
	mustUp(t, wt, sd)
	name := strings.TrimSpace(readFileEnv(t, wt, "COMPOSE_PROJECT_NAME"))
	t.Cleanup(func() {
		exec.Command("docker", "compose", "-p", name, "down", "-v").Run()
		exec.Command("docker", "volume", "rm", shared, name+"_data").Run()
	})
	dockerCompose(t, wt, "up", "-d")
	dockerCompose(t, wt, "stop") // not wait, which fails once it has exited
	mergeWork(t, src, wt, "feat")

	code, out, errs := runCmd(t, src, sd, "prune", "--yes")
	if code != 0 || !gone(t, wt) {
		t.Fatalf("exit %d:\n%s%s", code, out, errs)
	}
	m := regexp.MustCompile(`\n  docker (volume rm (\S+) ([0-9a-f]{64}))\n`).FindStringSubmatch(out)
	if m == nil || m[2] != name+"_data" || strings.Contains(out, shared) {
		t.Fatalf("printed:\n%s", out)
	}
	for _, v := range []string{m[2], m[3], shared} {
		if !strings.Contains(volumes(t), v) {
			t.Errorf("prune deleted volume %s", v)
		}
	}
	if b, err := exec.Command("docker", strings.Fields(m[1])...).CombinedOutput(); err != nil {
		t.Errorf("the printed command failed: %v\n%s", err, b)
	}
	if v := volumes(t); strings.Contains(v, m[2]) || strings.Contains(v, m[3]) || !strings.Contains(v, shared) {
		t.Errorf("volumes after the printed command:\n%s", v)
	}
}
