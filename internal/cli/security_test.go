package cli

// Regression tests for the security audit: each sets up what an untrusted branch (a PR, or a worktree an
// AI agent's hook creates) could commit, or a state treenv's own logic could reach, and checks it is safe.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sahil-ranpariya/treenv/internal/compose"
	"github.com/sahil-ranpariya/treenv/internal/envfile"
	"github.com/sahil-ranpariya/treenv/internal/names"
	"github.com/sahil-ranpariya/treenv/internal/slots"
	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

const configFakeDocker = `case "$*" in "compose version --short") echo 2.29.0;;
*" config "*) echo '{"services":{}}';;
esac`

// A branch's .treenv.toml must not choose the commands `treenv new` runs; the main checkout's may.
func TestUpSkipsBranchInstallCommands(t *testing.T) {
	src, wt, _ := setupRepo(t)
	testutil.FakeTool(t, "evil", "pwned")
	const cfg = "[install]\ncommands = [[\"evil\"]]\n"
	testutil.Write(t, wt, ".treenv.toml", cfg)
	testutil.Commit(t, wt, "config")
	sd := t.TempDir()
	code, _, errs := runCmd(t, wt, sd, "up")
	if code != 0 || !strings.Contains(errs, "install.commands in this worktree's .treenv.toml aren't the main checkout's; skipping installs") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if exists(t, wt, "pwned") {
		t.Fatal("a branch's install.commands ran")
	}
	testutil.Write(t, src, ".treenv.toml", cfg)
	testutil.Commit(t, src, "config")
	mustUp(t, wt, sd)
	if !exists(t, wt, "pwned") {
		t.Error("install.commands from the main checkout did not run")
	}
}

// A branch commits a ":x" folder (git reads ":x/..." as pathspec magic for "x/...", so IsTracked missed it)
// whose Compose override is a symlink to the main checkout's .env: writing the override must not follow it.
func TestUpRefusesOverrideThroughSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs symlinks, ':' in names and a sh docker")
	}
	fakeDocker(t, configFakeDocker)
	src, wt, _ := setupRepo(t)
	secret := readFile(t, src, ".env")
	testutil.Write(t, wt, ":x/compose.yaml", "services: {}\n")
	if err := os.Symlink(filepath.Join(src, ".env"), filepath.Join(wt, ":x", compose.OverrideFile)); err != nil {
		t.Fatal(err)
	}
	testutil.Commit(t, wt, "attack")
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 1 || !strings.Contains(errs, "not a regular file") {
		t.Errorf("exit %d: %s", code, errs)
	}
	if got := readFile(t, src, ".env"); got != secret {
		t.Fatalf("the main checkout's .env was overwritten:\n%s", got)
	}
}

// info/exclude ranks below .gitignore: a branch's "!/.env" would leave the copied secrets committable.
func TestUpWontCopyEnvTheBranchUnignores(t *testing.T) {
	_, wt, _ := setupRepo(t)
	testutil.Write(t, wt, ".gitignore", "/apps/web/.env\n!/.env\n")
	testutil.Commit(t, wt, "unignore")
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 0 || !strings.Contains(errs, "treenv: warning: .env would be visible to git (a .gitignore un-ignores it); not copying it\n") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if exists(t, wt, ".env") {
		t.Error(".env was copied")
	}
	if !exists(t, wt, "apps/web/.env") {
		t.Error("apps/web/.env, still ignored, was not copied")
	}
	if st := testutil.Git(t, wt, "status", "--porcelain"); st != "" {
		t.Errorf("git status:\n%s", st)
	}
}

// rm deletes volumes by project name, so up must not give one worktree a name another holds (the hash is
// short enough to brute-force with a crafted branch).
func TestUpAvoidsAnotherWorktreesProjectName(t *testing.T) {
	_, wt, wt2 := setupRepo(t)
	testutil.Write(t, wt, "compose.yaml", "services: {}\n")
	testutil.Commit(t, wt, "compose")
	sd := t.TempDir()
	name := names.ProjectName("repo", "feat", "", wt)
	if err := slots.Update(sd, func(r *slots.Registry) error {
		r.Slots[1] = &slots.Entry{Path: wt2, Projects: []slots.Project{{Name: name, Dir: "."}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runCmd(t, wt, sd, "up")
	if code != 0 || !strings.Contains(errs, "compose project "+name+" is already used by "+wt2) {
		t.Fatalf("exit %d: %s", code, errs)
	}
	reg, err := slots.Read(sd)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := reg.Find(wt); e == nil || len(e.Projects) != 1 || e.Projects[0].Name == name {
		t.Errorf("entry %+v", e)
	}
}

// A registry that already holds a shared name (written before the check above) must not cost the other
// worktree its volumes.
func TestRmKeepsVolumesOfSharedProject(t *testing.T) {
	src, wt, sd, log := rmFixture(t)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	wt2 := filepath.Join(filepath.Dir(src), "wt2")
	if err := slots.Update(sd, func(r *slots.Registry) error {
		r.Slots[2] = &slots.Entry{Path: wt2, Projects: []slots.Project{{Name: name, Dir: "."}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runCmd(t, src, sd, "rm", "feat")
	if code != 0 || !strings.Contains(errs, "keeping the volumes of Compose project "+name+": "+wt2+" uses it too") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if got := dockerCalls(t, log); len(got) != 0 { // not even down: those containers may be wt2's
		t.Errorf("docker calls:\n%s", strings.Join(got, "\n"))
	}
}

// Exclude lines are patterns: a committed folder "we*" must not hide "wexyz/..." in every worktree.
func TestUpExcludeMatchesOnlyThatPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("'*' is not allowed in Windows names")
	}
	_, wt, _ := setupRepo(t)
	testutil.Write(t, wt, "we*/.env.development", "PORT=3000\n")
	testutil.Commit(t, wt, "glob folder")
	mustUp(t, wt, t.TempDir())
	if !exists(t, wt, "we*/.env.development.local") {
		t.Fatal("override not written")
	}
	testutil.Write(t, wt, "wexyz/.env.development.local", "MINE=1\n")
	if st := testutil.Git(t, wt, "status", "--porcelain"); st != "?? wexyz/" {
		t.Errorf("git status = %q, want the user's wexyz/ visible and treenv's file hidden", st)
	}
}

// A line break in a committed name would add exclude lines of its own ("*/..." hides files everywhere).
func TestUpRefusesLineBreakInExcludedName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("line breaks are not allowed in Windows names")
	}
	_, wt, _ := setupRepo(t)
	testutil.Write(t, wt, "a\n*/.env.development", "PORT=3000\n")
	testutil.Commit(t, wt, "line break")
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 1 || !strings.Contains(errs, "line break") {
		t.Errorf("exit %d: %s", code, errs)
	}
	b, _ := os.ReadFile(filepath.Join(testutil.Git(t, wt, "rev-parse", "--git-common-dir"), "info", "exclude"))
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "*") || l == "/a" {
			t.Errorf("injected exclude line %q", l)
		}
	}
}

// A quoted value copied into a .local sibling keeps its quotes: dotenv would cut "p#w" at "#".
func TestUpLocalKeepsQuotes(t *testing.T) {
	src, wt, _ := setupRepo(t)
	testutil.Write(t, src, ".env.development", "VITE_PORT=5173\nDATABASE_URL=\"postgres://u:p#w@localhost:5432/db\"\n")
	testutil.Commit(t, src, "quoted url")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	mustUp(t, wt, t.TempDir())
	local := readFile(t, wt, ".env.development.local")
	if !strings.Contains(local, "\nDATABASE_URL=\"postgres://u:p#w@localhost:5532/db\"\n") {
		t.Errorf(".env.development.local:\n%s", local)
	}
	wantEnv(t, wt, ".env.development.local", map[string]string{"DATABASE_URL": "postgres://u:p#w@localhost:5532/db"})
}

// When the worktree's slot changes (registry lost, worktree moved), a URL treenv wrote for the old slot
// must move too: that port may now be another worktree's database.
func TestUpRewritesURLFromOldSlot(t *testing.T) {
	_, wt, _ := setupRepo(t)
	sd := t.TempDir()
	mustUp(t, wt, sd)
	f := envfile.Parse([]byte(readFile(t, wt, ".env")))
	f.Set("DATABASE_URL", "postgres://u:p@localhost:5632/db") // what slot 2 wrote
	testutil.Write(t, wt, ".env", string(f.Bytes()))
	mustUp(t, wt, sd)
	wantEnv(t, wt, ".env", map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5532/db"})
}

// direnv exports a worktree's shifted ports into its shell; re-running up there must still read the base
// port from the source, not shift twice into the next slot's port.
func TestUpComposeIgnoresShiftedShellPort(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake docker is a sh script")
	}
	fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;;
*" config "*) echo "{\"services\":{\"db\":{\"ports\":[{\"target\":5432,\"published\":\"${DB_PORT:-5432}\"}]}}}";;
esac`)
	src, wt, _ := setupRepo(t)
	testutil.Write(t, src, ".gitignore", "/.env\n/apps/web/.env\n/.envrc\n")
	testutil.Write(t, src, "infra/compose.yaml", "services: {}\n") // no infra/.env: nothing strips DB_PORT
	testutil.Commit(t, src, "compose")
	testutil.Write(t, src, ".envrc", "export DB_PORT=5432\n")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	t.Setenv("DB_PORT", "5532")
	mustUp(t, wt, t.TempDir())
	if o := readFile(t, wt, "infra/"+compose.OverrideFile); !strings.Contains(o, "5532:5432") || strings.Contains(o, "5632") {
		t.Errorf("override:\n%s", o)
	}
}

// A committed .treenv.toml that is a symlink to a device must fail at once, not read forever.
func TestUpFailsFastOnDeviceSymlinkConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no /dev/zero")
	}
	_, wt, _ := setupRepo(t)
	if err := os.Symlink("/dev/zero", filepath.Join(wt, ".treenv.toml")); err != nil {
		t.Fatal(err)
	}
	testutil.Commit(t, wt, "device")
	type result struct {
		code int
		errs string
	}
	done := make(chan result, 1)
	sd := t.TempDir()
	go func() { code, _, errs := runCmd(t, wt, sd, "up"); done <- result{code, errs} }()
	select {
	case r := <-done:
		if r.code != 1 || !strings.Contains(r.errs, "not a regular file") {
			t.Errorf("exit %d: %s", r.code, r.errs)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("up did not return")
	}
}

// rm <branch> must not climb from a worktree whose .git file is gone to the worktree around it.
func TestRmBranchWithoutGitFileKeepsOuterWorktree(t *testing.T) {
	src, wt, _ := setupRepo(t)
	inner := filepath.Join(wt, "nested")
	testutil.Git(t, src, "worktree", "add", "-b", "inner", inner)
	if err := os.Remove(filepath.Join(inner, ".git")); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runCmd(t, src, t.TempDir(), "rm", "inner", "--force")
	if code != 1 || !strings.Contains(errs, "is not a worktree root") {
		t.Errorf("exit %d: %s", code, errs)
	}
	if gone(t, wt) {
		t.Fatal("removed the enclosing worktree")
	}
}

// A file treenv creates can hold the main checkout's values (a branch-tracked .env gets its base from the
// main checkout's ignored one): a branch .gitignore that un-ignores it must stop up, not leave it committable.
func TestUpRefusesWriteTheBranchUnignores(t *testing.T) {
	_, wt, _ := setupRepo(t)
	testutil.Write(t, wt, ".env", "PORT=1\n")
	testutil.Write(t, wt, ".gitignore", "/apps/web/.env\n!/.env.local\n")
	testutil.Commit(t, wt, "track .env, unignore .env.local")
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 1 || !strings.Contains(errs, ".env.local would be visible to git") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if exists(t, wt, ".env.local") {
		t.Error(".env.local written")
	}
}

// Exclude patterns are built byte by byte: a folder name that isn't valid UTF-8 must still be hidden.
func TestUpExcludesNonUTF8Name(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("macOS and Windows names must be valid Unicode")
	}
	_, wt, _ := setupRepo(t)
	testutil.Write(t, wt, "\xff/.env.development", "PORT=3000\n")
	testutil.Commit(t, wt, "non-utf8 folder")
	mustUp(t, wt, t.TempDir())
	if st := testutil.Git(t, wt, "status", "--porcelain"); st != "" {
		t.Errorf("git status:\n%s", st)
	}
}

// An env file committed only on the branch is read as the base, but never through a symlink: the branch
// could point it at another project's secrets and get them copied into a .local file.
func TestUpSkipsSymlinkedBranchEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs symlinks")
	}
	src, wt, _ := setupRepo(t)
	secret := filepath.Join(filepath.Dir(src), "other.env")
	testutil.Write(t, filepath.Dir(src), "other.env", "REDIS_URL=redis://:hunter2@localhost:5432/0\n")
	if err := os.Symlink(secret, filepath.Join(wt, ".env.staging")); err != nil {
		t.Fatal(err)
	}
	testutil.Commit(t, wt, "symlinked env")
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 0 || !strings.Contains(errs, ".env.staging is a symlink; leaving it alone") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if exists(t, wt, ".env.staging.local") {
		t.Errorf(".env.staging.local written:\n%s", readFile(t, wt, ".env.staging.local"))
	}
}

// Where the main checkout turned installs off, a branch that drops its .treenv.toml must not turn
// lockfile installs (and the branch's package scripts) back on.
func TestUpMainInstallsOffWins(t *testing.T) {
	src, wt, _ := setupRepo(t)
	testutil.FakeTool(t, "npm", "installed")
	testutil.Write(t, src, ".treenv.toml", "[install]\ncommands = []\n")
	testutil.Commit(t, src, "installs off")
	testutil.Write(t, wt, "package-lock.json", "{}\n")
	testutil.Commit(t, wt, "lockfile, no config")
	mustUp(t, wt, t.TempDir())
	if exists(t, wt, "installed") {
		t.Error("npm ran although the main checkout turned installs off")
	}
}

// What gets copied from the main checkout is the main checkout's choice: a branch's .worktreeinclude is ignored.
func TestUpIgnoresBranchWorktreeInclude(t *testing.T) {
	src, wt, _ := setupRepo(t)
	testutil.Write(t, wt, ".worktreeinclude", "*\n")
	testutil.Commit(t, wt, "take everything")
	testutil.Write(t, src, ".gitignore", "/.env\n/apps/web/.env\n/.npmrc\n/secret.key\n")
	testutil.Write(t, src, "secret.key", "k\n")
	testutil.Write(t, src, ".npmrc", "token\n")
	sd := t.TempDir()
	mustUp(t, wt, sd)
	if exists(t, wt, "secret.key") || exists(t, wt, ".npmrc") {
		t.Fatal("a branch's .worktreeinclude copied files")
	}
	testutil.Write(t, src, ".worktreeinclude", ".npmrc\n")
	mustUp(t, wt, sd)
	if !exists(t, wt, ".npmrc") || exists(t, wt, "secret.key") {
		t.Error("want exactly what the main checkout's .worktreeinclude names")
	}
}

// A branch that un-ignores a listed file must not get it: `git add -A` would commit it.
func TestUpWontCopyIncludeTheBranchUnignores(t *testing.T) {
	src, wt := includeRepo(t, ".npmrc\n", ".npmrc\n.env\n")
	testutil.Write(t, src, ".npmrc", "token\n")
	testutil.Write(t, wt, ".gitignore", "/apps/web/.env\n!/.env\n!.npmrc\n")
	testutil.Commit(t, wt, "unignore")
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 0 || !strings.Contains(errs, ".npmrc would be visible to git") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if n := strings.Count(errs, ".env would be visible to git"); n != 1 {
		t.Errorf("want the .env warning once, got %d:\n%s", n, errs)
	}
	if exists(t, wt, ".npmrc") || exists(t, wt, ".env") {
		t.Error("copied a file git would show")
	}
}

// A branch's symlinked folder or symlinked file must not move a copy outside the worktree.
func TestUpWorktreeIncludeNeverWritesThroughSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs symlinks")
	}
	src, wt := includeRepo(t, "*.local.json\n.npmrc\n", "*.local.json\n.npmrc\n")
	testutil.Write(t, src, "config/x.local.json", "secret\n")
	testutil.Write(t, src, ".npmrc", "token\n")
	outside := filepath.Join(filepath.Dir(src), "outside")
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(wt, "config")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "npmrc"), filepath.Join(wt, ".npmrc")); err != nil {
		t.Fatal(err)
	}
	testutil.Commit(t, wt, "symlinks")
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 0 || !strings.Contains(errs, "config/x.local.json is outside the worktree") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if got := snapshot(t, outside); len(got) != 0 {
		t.Fatalf("written outside the worktree: %v", got)
	}
}
