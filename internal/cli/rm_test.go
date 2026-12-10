package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/compose"
	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func gone(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	return os.IsNotExist(err)
}

func TestDownKeepsSlot(t *testing.T) {
	src, wt, _ := setupRepo(t)
	sd := t.TempDir()
	mustUp(t, wt, sd)
	before := readFile(t, wt, ".env")
	if code, _, errs := runCmd(t, src, sd, "down", wt); code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if slotOf(t, sd, wt) == 0 || readFile(t, wt, ".env") != before {
		t.Error("down must keep the slot and env files")
	}
}

func TestDownFromSubfolderAndNoSlot(t *testing.T) {
	_, wt, _ := setupRepo(t)
	sd := t.TempDir()
	code, out, _ := runCmd(t, wt, sd, "down")
	if code != 0 || out != "nothing to stop\n" {
		t.Errorf("no slot: exit %d, stdout %q", code, out)
	}
	mustUp(t, wt, sd)
	if code, _, errs := runCmd(t, filepath.Join(wt, "apps", "web"), sd, "down"); code != 0 || slotOf(t, sd, wt) == 0 {
		t.Errorf("down from subfolder: exit %d: %s", code, errs)
	}
}

func TestDownUsage(t *testing.T) {
	_, wt, _ := setupRepo(t)
	if code, _, errs := runCmd(t, wt, t.TempDir(), "down", "a", "b"); code != 2 || !strings.Contains(errs, "usage: treenv down [path]") {
		t.Errorf("exit %d: %s", code, errs)
	}
	if code, _, errs := runCmd(t, wt, t.TempDir(), "rm"); code != 2 || !strings.Contains(errs, "usage: treenv rm [--force] <branch|path>") {
		t.Errorf("exit %d: %s", code, errs)
	}
}

func TestRmRefusesSource(t *testing.T) {
	src, _, _ := setupRepo(t)
	code, _, errs := runCmd(t, src, t.TempDir(), "rm", "main")
	if code != 1 || !strings.Contains(errs, "refusing to remove the source worktree") || gone(t, src) {
		t.Errorf("exit %d: %s", code, errs)
	}
}

func TestRmRefusesDirty(t *testing.T) {
	src, wt, _ := setupRepo(t)
	sd := t.TempDir()
	mustUp(t, wt, sd)
	testutil.Write(t, wt, "notes.txt", "mine\n")
	code, _, errs := runCmd(t, src, sd, "rm", "feat")
	if code != 1 || !strings.Contains(errs, "uncommitted changes") || gone(t, wt) || slotOf(t, sd, wt) == 0 {
		t.Errorf("exit %d: %s", code, errs)
	}
}

func TestRmDirtyCheckErrorIsNotClean(t *testing.T) {
	src, wt, _ := setupRepo(t)
	gitdir := strings.TrimSpace(testutil.Git(t, wt, "rev-parse", "--absolute-git-dir"))
	if err := os.WriteFile(filepath.Join(gitdir, "index"), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runCmd(t, src, t.TempDir(), "rm", "feat")
	if code != 1 || gone(t, wt) || !strings.Contains(errs, "status") {
		t.Errorf("exit %d (worktree gone: %v): %s", code, gone(t, wt), errs)
	}
}

func TestRmCleanAfterUp(t *testing.T) {
	src, wt, _ := setupRepo(t)
	sd := t.TempDir()
	mustUp(t, wt, sd)
	if code, _, errs := runCmd(t, src, sd, "rm", "feat"); code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if !gone(t, wt) {
		t.Error("worktree still exists")
	}
	testutil.Git(t, src, "show-ref", "--verify", "refs/heads/feat")
	if slotOf(t, sd, wt) != 0 {
		t.Error("slot not released")
	}
}

func TestRmForceAndByPath(t *testing.T) {
	src, _, wt2 := setupRepo(t)
	testutil.Write(t, wt2, "notes.txt", "dirty\n")
	if code, _, errs := runCmd(t, src, t.TempDir(), "rm", "--force", wt2); code != 0 || !gone(t, wt2) {
		t.Errorf("exit %d: %s", code, errs)
	}
}

func TestRmFlagAfterArg(t *testing.T) {
	src, wt, _ := setupRepo(t)
	testutil.Write(t, wt, "notes.txt", "dirty\n")
	if code, _, errs := runCmd(t, src, t.TempDir(), "rm", "feat", "--force"); code != 0 || !gone(t, wt) {
		t.Errorf("exit %d: %s", code, errs)
	}
}

func TestRmUnknown(t *testing.T) {
	src, _, _ := setupRepo(t)
	code, _, errs := runCmd(t, src, t.TempDir(), "rm", "nope")
	if code != 1 || !strings.Contains(errs, `no worktree for "nope"`) {
		t.Errorf("exit %d: %s", code, errs)
	}
}

func volumes(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("docker", "volume", "ls", "-q").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestDownRmVolumesDocker(t *testing.T) {
	if runtime.GOOS != "linux" || !compose.Available() {
		t.Skip("needs docker compose with Linux containers")
	}
	src := testutil.Repo(t)
	testutil.Write(t, src, ".gitignore", "/.env\n")
	testutil.Write(t, src, "compose.yaml", "services:\n  web:\n    image: busybox:stable\n    command: [\"sleep\", \"3600\"]\n"+
		"    ports:\n      - \"${WEB_PORT:-18080}:8080\"\n    volumes:\n      - data:/data\nvolumes:\n  data:\n")
	testutil.Commit(t, src, "compose")
	testutil.Write(t, src, ".env", "WEB_PORT=18080\n")
	wt := filepath.Join(filepath.Dir(src), "wt")
	testutil.Git(t, src, "worktree", "add", "-b", "feat", wt)
	t.Cleanup(func() {
		cmd := exec.Command("docker", "compose", "down", "-v")
		cmd.Dir = wt
		_ = cmd.Run()
	})
	sd := t.TempDir()
	mustUp(t, wt, sd)
	dockerCompose(t, wt, "up", "-d")
	vol := strings.TrimSpace(readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")) + "_data"

	if code, _, errs := runCmd(t, src, sd, "down", wt); code != 0 {
		t.Fatalf("down: exit %d: %s", code, errs)
	}
	if !strings.Contains(volumes(t), vol) {
		t.Errorf("down removed volume %s", vol)
	}
	// git refuses a locked worktree even with --force: the volume must survive that failed rm (R20).
	testutil.Git(t, src, "worktree", "lock", wt)
	if code, _, _ := runCmd(t, src, sd, "rm", "feat", "--force"); code != 1 || !strings.Contains(volumes(t), vol) {
		t.Errorf("rm of a locked worktree: exit %d, volume kept: %v", code, strings.Contains(volumes(t), vol))
	}
	testutil.Git(t, src, "worktree", "unlock", wt)
	if code, _, errs := runCmd(t, src, sd, "rm", "feat", "--force"); code != 0 {
		t.Fatalf("rm: exit %d: %s", code, errs)
	}
	if strings.Contains(volumes(t), vol) {
		t.Errorf("rm left volume %s", vol)
	}
}

// rmFixture gives wt a Compose project via a fake docker that logs its calls; volume ls lists the
// project's two volumes plus a custom-named one another worktree may share, and records whether wt
// still exists at that point. It returns the log path, cleared.
func rmFixture(t *testing.T) (src, wt, sd, log string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake docker is a sh script")
	}
	src, wt, _ = setupRepo(t)
	log = fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;;
*" config "*) echo '{"services":{}}';;
"volume ls"*) [ -d '`+wt+`' ] && echo "worktree present" >> "$0.log" || echo "worktree gone" >> "$0.log"; p=${5#label=com.docker.compose.project=}; printf '%s_v1\n%s_v2\nshared_db\n' "$p" "$p";;
esac`)
	testutil.Write(t, src, "compose.yaml", "services: {}\n")
	testutil.Commit(t, src, "compose")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	sd = t.TempDir()
	mustUp(t, wt, sd)
	if err := os.WriteFile(log, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return src, wt, sd, log
}

// dockerCalls returns the logged calls other than the version probe, plus the "$0.log" notes.
func dockerCalls(t *testing.T, log string) []string {
	t.Helper()
	var out []string
	for _, f := range []string{log, filepath.Join(filepath.Dir(log), "docker.log")} {
		b, err := os.ReadFile(f)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			if l != "" && l != "compose version --short" {
				out = append(out, l)
			}
		}
	}
	return out
}

func TestRmOrderDownRemoveThenVolumes(t *testing.T) {
	src, wt, sd, log := rmFixture(t)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	if code, _, errs := runCmd(t, src, sd, "rm", "feat"); code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	want := []string{
		"compose -p " + name + " --project-directory " + wt + " down",
		"volume ls -q --filter label=com.docker.compose.project=" + name,
		"volume rm " + name + "_v1 " + name + "_v2", // never shared_db: a custom name may be in use elsewhere
		"worktree gone",
	}
	if got := dockerCalls(t, log); !reflect.DeepEqual(got, want) {
		t.Errorf("docker calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !gone(t, wt) || slotOf(t, sd, wt) != 0 {
		t.Errorf("worktree gone %v, slot %d", gone(t, wt), slotOf(t, sd, wt))
	}
}

func TestRmLockedKeepsSlotAndVolumes(t *testing.T) {
	src, wt, sd, log := rmFixture(t)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	testutil.Git(t, src, "worktree", "lock", wt)
	code, _, errs := runCmd(t, src, sd, "rm", "feat", "--force")
	if code != 1 || !strings.Contains(errs, "locked") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	want := []string{"compose -p " + name + " --project-directory " + wt + " down"}
	if got := dockerCalls(t, log); !reflect.DeepEqual(got, want) {
		t.Errorf("docker calls:\n%s", strings.Join(got, "\n"))
	}
	if gone(t, wt) || slotOf(t, sd, wt) == 0 {
		t.Errorf("worktree gone %v, slot %d", gone(t, wt), slotOf(t, sd, wt))
	}
}

func readFileEnv(t *testing.T, root, key string) string {
	t.Helper()
	for _, l := range strings.Split(readFile(t, root, ".env"), "\n") {
		if v, ok := strings.CutPrefix(l, key+"="); ok {
			return strings.Trim(v, `"'`)
		}
	}
	t.Fatalf("%s not in .env", key)
	return ""
}

func TestRmSubfolderNamedLikeBranch(t *testing.T) {
	src, wt, wt2 := setupRepo(t)
	testutil.Git(t, src, "worktree", "add", "-b", "api", filepath.Join(filepath.Dir(src), "wt3"))
	wt3 := filepath.Join(filepath.Dir(src), "wt3")
	testutil.Write(t, wt, "api/x.txt", "x\n")
	testutil.Commit(t, wt, "api folder")
	if code, _, errs := runCmd(t, wt, t.TempDir(), "rm", "api"); code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if !gone(t, wt3) || gone(t, wt) || gone(t, wt2) {
		t.Errorf("wt3 gone=%v wt gone=%v wt2 gone=%v", gone(t, wt3), gone(t, wt), gone(t, wt2))
	}
	// From the source root a top-level folder named like a branch must not shadow it either.
	testutil.Git(t, src, "worktree", "add", "-b", "apps", filepath.Join(filepath.Dir(src), "wt4"))
	testutil.Write(t, src, "apps/y.txt", "y\n")
	if code, _, errs := runCmd(t, src, t.TempDir(), "rm", "apps"); code != 0 || !gone(t, filepath.Join(filepath.Dir(src), "wt4")) || gone(t, src) {
		t.Errorf("from source: exit %d: %s", code, errs)
	}
}

func TestRmRefusesUntrackedWithShowUntrackedNo(t *testing.T) {
	src, wt, _ := setupRepo(t)
	testutil.Git(t, src, "config", "status.showUntrackedFiles", "no")
	testutil.Write(t, wt, "notes.txt", "mine\n")
	code, _, errs := runCmd(t, src, t.TempDir(), "rm", "feat")
	if code != 1 || !strings.Contains(errs, "uncommitted changes") || gone(t, wt) {
		t.Errorf("exit %d: %s", code, errs)
	}
}
