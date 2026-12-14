package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/slots"
	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func dropNamesFile(t *testing.T, wt string) {
	t.Helper()
	gitDir := testutil.Git(t, wt, "rev-parse", "--absolute-git-dir")
	if err := os.Remove(filepath.Join(gitDir, namesFile)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// moveAndReuse moves wt to "auth" without running up there, then creates a new worktree for wt's
// branch at the old path and runs up in it.
func moveAndReuse(t *testing.T, src, wt, sd string, v02 bool) (auth string) {
	t.Helper()
	if v02 {
		dropNamesFile(t, wt) // a worktree treenv v0.2 made has only its .env
	}
	auth = filepath.Join(filepath.Dir(src), "auth")
	testutil.Git(t, src, "worktree", "move", wt, auth)
	testutil.Git(t, auth, "switch", "-c", "auth-v2")
	testutil.Git(t, src, "worktree", "add", wt, "feat")
	mustUp(t, wt, sd)
	return auth
}

func TestRmAfterMoveLeavesTheMovedWorktreesVolumes(t *testing.T) {
	for name, v02 := range map[string]bool{"names file": false, "v0.2 .env only": true} {
		t.Run(name, func(t *testing.T) {
			src, wt, sd, log := rmFixture(t)
			moved := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
			moveAndReuse(t, src, wt, sd, v02)
			fresh := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
			if fresh == moved {
				t.Fatalf("the new worktree took the moved one's project %s", moved)
			}
			if err := os.WriteFile(log, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if code, _, errs := runCmd(t, src, sd, "rm", "--force", wt); code != 0 {
				t.Fatalf("rm: exit %d: %s", code, errs)
			}
			for _, call := range dockerCalls(t, log) {
				if strings.Contains(call, moved) {
					t.Errorf("rm touched the moved worktree's project: %s", call)
				}
			}
		})
	}
}

func TestUpKeepsNameAfterMove(t *testing.T) {
	for name, v02 := range map[string]bool{"names file": false, "v0.2 .env only": true} {
		t.Run(name, func(t *testing.T) {
			src, wt, sd, _ := rmFixture(t)
			want := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
			if v02 {
				dropNamesFile(t, wt)
			}
			auth := filepath.Join(filepath.Dir(src), "auth")
			testutil.Git(t, src, "worktree", "move", wt, auth)
			mustUp(t, auth, sd)
			if got := readFileEnv(t, auth, "COMPOSE_PROJECT_NAME"); got != want {
				t.Errorf("project renamed %q -> %q", want, got)
			}
		})
	}
}

// A .env copied into another worktree must not take the name away from the worktree that owns it.
func TestUpKeepsOwnNameDespiteACopiedEnv(t *testing.T) {
	src, wt, sd, _ := rmFixture(t)
	want := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	testutil.Write(t, filepath.Join(filepath.Dir(src), "wt2"), ".env", readFile(t, wt, ".env"))
	mustUp(t, wt, sd)
	if got := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME"); got != want {
		t.Errorf("project renamed %q -> %q", want, got)
	}
}

// A branch can commit a .env; it must not adopt the project of a worktree that is gone.
func TestUpIgnoresTrackedEnvProjectName(t *testing.T) {
	src, wt, sd, _ := rmFixture(t)
	other := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	wt2 := filepath.Join(filepath.Dir(src), "wt2")
	testutil.Git(t, wt2, "merge", "--ff-only", "main")
	testutil.Write(t, wt2, ".env", "COMPOSE_PROJECT_NAME="+other+"\n")
	testutil.Git(t, wt2, "add", "-f", ".env")
	testutil.Git(t, wt2, "commit", "-m", "env")
	mustUp(t, wt2, sd)
	reg, err := slots.Read(sd)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := reg.Find(wt2); e == nil || len(e.Projects) != 1 || e.Projects[0].Name == other {
		t.Errorf("entry %+v", e)
	}
}

// Releasing the moved worktree's old slot must not stop its containers.
func TestUpLeavesMovedWorktreesContainersRunning(t *testing.T) {
	src, wt, sd, log := rmFixture(t)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	testutil.Git(t, src, "worktree", "move", wt, filepath.Join(filepath.Dir(src), "auth"))
	wt2 := filepath.Join(filepath.Dir(src), "wt2")
	mustUp(t, wt2, sd)
	for _, call := range dockerCalls(t, log) {
		if strings.Contains(call, name) && strings.HasSuffix(call, " down") {
			t.Errorf("stopped the moved worktree's project: %s", call)
		}
	}
}

func TestUpKeepsProjectOfABranchWithoutComposeFile(t *testing.T) {
	_, wt, sd, _ := rmFixture(t)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	testutil.Git(t, wt, "rm", "-q", "compose.yaml")
	testutil.Git(t, wt, "commit", "-m", "no compose")
	mustUp(t, wt, sd)
	reg, err := slots.Read(sd)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := reg.Find(wt); e == nil || len(e.Projects) != 1 || e.Projects[0].Name != name {
		t.Errorf("entry %+v", e)
	}
}

func TestRmKeepsVolumesWhenAnotherNamesFileIsUnreadable(t *testing.T) {
	src, _, sd, log := rmFixture(t)
	gitDir := testutil.Git(t, filepath.Join(filepath.Dir(src), "wt2"), "rev-parse", "--absolute-git-dir")
	testutil.Write(t, gitDir, namesFile, "not json")
	code, _, errs := runCmd(t, src, sd, "rm", "feat")
	if code != 0 || !strings.Contains(errs, "so another worktree may use it too") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if got := dockerCalls(t, log); len(got) != 0 {
		t.Errorf("docker calls: %v", got)
	}
}

// A stray file such as .DS_Store in .git/worktrees is no worktree and must not block rm's cleanup.
func TestRmIgnoresFilesInWorktreesDir(t *testing.T) {
	src, wt, sd, log := rmFixture(t)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	testutil.Write(t, filepath.Join(testutil.Git(t, src, "rev-parse", "--absolute-git-dir"), "worktrees"), ".DS_Store", "x")
	code, _, errs := runCmd(t, src, sd, "rm", "--force", wt)
	if code != 0 || strings.Contains(errs, "keeping the volumes") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	for _, call := range dockerCalls(t, log) {
		if strings.HasPrefix(call, "compose -p "+name+" ") && strings.HasSuffix(call, " down") {
			return
		}
	}
	t.Errorf("containers left running; docker calls: %v", dockerCalls(t, log))
}

// With worktree.useRelativePaths, a gitdir file holds a path relative to the worktree's git directory.
func TestOtherClaimsResolvesRelativeGitdir(t *testing.T) {
	src, wt, _, _ := rmFixture(t)
	wt2 := filepath.Join(filepath.Dir(src), "wt2")
	gitDir := testutil.Git(t, wt2, "rev-parse", "--absolute-git-dir")
	rel, err := filepath.Rel(gitDir, filepath.Join(wt2, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	testutil.Write(t, gitDir, "gitdir", filepath.ToSlash(rel)+"\n")
	if err := writeNames(gitDir, []slots.Project{{Dir: ".", Name: "claimed"}}); err != nil {
		t.Fatal(err)
	}
	c := otherClaims(testutil.Git(t, src, "rev-parse", "--path-format=absolute", "--git-common-dir"), wt)
	if got := c.recorded["claimed"]; !sameFile(got, wt2) || !filepath.IsAbs(got) {
		t.Errorf("claimed by %q, want %s", got, wt2)
	}
}

// The worktree's .env still names the compose file the branch no longer has, so `down` must not read it.
func TestDownStopsProjectOfABranchWithoutComposeFile(t *testing.T) {
	_, wt, sd, log := rmFixture(t)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	testutil.Git(t, wt, "rm", "-q", "compose.yaml")
	testutil.Git(t, wt, "commit", "-m", "no compose")
	mustUp(t, wt, sd)
	t.Setenv("COMPOSE_FILE", "elsewhere.yaml")
	if err := os.WriteFile(log, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := runCmd(t, wt, sd, "down"); code != 0 {
		t.Fatalf("down: exit %d: %s", code, errs)
	}
	if got := dockerCalls(t, log); len(got) != 1 || got[0] != "compose -p "+name+" down" {
		t.Errorf("docker calls: %v", got)
	}
}

// A folder deleted by hand stays in git's records until `git worktree prune`; its containers must
// still be stopped, or they hold ports of a slot that is handed out again.
func TestUpStopsContainersOfADeletedWorktree(t *testing.T) {
	src, wt, sd, log := rmFixture(t)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	mustUp(t, filepath.Join(filepath.Dir(src), "wt2"), sd)
	for _, call := range dockerCalls(t, log) {
		if call == "compose -p "+name+" down" {
			return
		}
	}
	t.Errorf("containers left running; docker calls: %v", dockerCalls(t, log))
}

// envNameFixture is rmFixture before the first up: wt has a Compose file but no .env and no slot.
func envNameFixture(t *testing.T) (src, wt, sd string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake docker is a sh script")
	}
	src, wt, _ = setupRepo(t)
	fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;; *" config "*) echo '{"services":{}}';; esac`)
	testutil.Write(t, src, "compose.yaml", "services: {}\n")
	testutil.Commit(t, src, "compose")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	return src, wt, t.TempDir()
}

func upStderr(t *testing.T, wt, sd string) string {
	t.Helper()
	code, _, errs := runCmd(t, wt, sd, "up")
	if code != 0 {
		t.Fatalf("up: exit %d: %s", code, errs)
	}
	return errs
}

func TestUpWarnsWhenItReplacesTheEnvProjectName(t *testing.T) {
	t.Run("replaced", func(t *testing.T) {
		_, wt, sd := envNameFixture(t)
		testutil.Write(t, wt, ".env", "COMPOSE_PROJECT_NAME=legacy_db\n")
		errs := upStderr(t, wt, sd)
		now := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
		if now == "legacy_db" {
			t.Fatal("name kept; this test needs the replaced case")
		}
		for _, want := range []string{"legacy_db", now, "docker volume ls --filter label=com.docker.compose.project=legacy_db"} {
			if !strings.Contains(errs, want) {
				t.Errorf("warning lacks %q:\n%s", want, errs)
			}
		}
		if errs = upStderr(t, wt, sd); strings.Contains(errs, "docker volume ls") {
			t.Errorf("second up warned again:\n%s", errs)
		}
	})
	t.Run("committed .env", func(t *testing.T) {
		_, wt, sd := envNameFixture(t)
		testutil.Write(t, wt, ".env", "COMPOSE_PROJECT_NAME=legacy_db\n")
		testutil.Git(t, wt, "add", "-f", ".env")
		testutil.Git(t, wt, "commit", "-qm", "env")
		if errs := upStderr(t, wt, sd); strings.Contains(errs, "legacy_db") {
			t.Errorf("warned about a committed .env:\n%s", errs)
		}
	})
	t.Run("no name in .env", func(t *testing.T) {
		_, wt, sd := envNameFixture(t)
		testutil.Write(t, wt, ".env", "PORT=3000\n")
		if errs := upStderr(t, wt, sd); strings.Contains(errs, "docker volume ls") {
			t.Errorf("warned without an old name:\n%s", errs)
		}
	})
	t.Run(".env edited after up", func(t *testing.T) {
		_, wt, sd := envNameFixture(t)
		upStderr(t, wt, sd)
		testutil.Write(t, wt, ".env", "COMPOSE_PROJECT_NAME=legacy_db\n")
		errs := upStderr(t, wt, sd) // puts the recorded name back
		if !strings.Contains(errs, "from legacy_db to") || strings.Contains(errs, "empty") {
			t.Errorf("want the change reported without calling the database empty:\n%s", errs)
		}
	})
	t.Run("symlinked .env is not rewritten", func(t *testing.T) {
		_, wt, sd := envNameFixture(t)
		shared := filepath.Join(t.TempDir(), "shared.env")
		if err := os.WriteFile(shared, []byte("COMPOSE_PROJECT_NAME=legacy_db\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(shared, filepath.Join(wt, ".env")); err != nil {
			t.Fatal(err)
		}
		if errs := upStderr(t, wt, sd); strings.Contains(errs, "docker volume ls") {
			t.Errorf("reported a change that did not happen:\n%s", errs)
		}
	})
	t.Run("no Docker on the first up", func(t *testing.T) {
		_, wt, sd := envNameFixture(t)
		testutil.Write(t, wt, ".env", "COMPOSE_PROJECT_NAME=legacy_db\n")
		fakeDocker(t, `exit 1`)
		if errs := upStderr(t, wt, sd); strings.Contains(errs, "docker volume ls") {
			t.Errorf("reported a change that did not happen:\n%s", errs)
		}
		fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;; *" config "*) echo '{"services":{}}';; esac`)
		errs := upStderr(t, wt, sd)
		if now := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME"); !strings.Contains(errs, "from legacy_db to "+now) {
			t.Errorf("the switch to %s went unreported:\n%s", now, errs)
		}
	})
	t.Run("name used by another worktree", func(t *testing.T) {
		src, wt, sd, _ := rmFixture(t)
		moved := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
		auth := filepath.Join(filepath.Dir(src), "auth")
		testutil.Git(t, src, "worktree", "move", wt, auth)
		testutil.Git(t, auth, "switch", "-c", "auth-v2")
		testutil.Git(t, src, "worktree", "add", wt, "feat")
		testutil.Write(t, wt, ".env", "COMPOSE_PROJECT_NAME="+moved+"\n")
		errs := upStderr(t, wt, sd)
		if n := strings.Count(errs, "compose project"); n != 1 || !strings.Contains(errs, "is already used by") {
			t.Errorf("want only the collision warning, got %d:\n%s", n, errs)
		}
	})
}
