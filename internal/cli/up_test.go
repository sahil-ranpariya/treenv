package cli

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/envfile"
	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/slots"
	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

// setupRepo builds the source worktree described in the plan and adds wt (feat) and wt2 (feat2).
func setupRepo(t *testing.T) (src, wt, wt2 string) {
	t.Helper()
	src = testutil.Repo(t)
	testutil.Write(t, src, ".gitignore", "/.env\n/apps/web/.env\n")
	testutil.Write(t, src, ".env", "PORT=3000\nDB_PORT=5432\nDATABASE_URL=postgres://u:p@localhost:5432/db\nSMTP_HOST=smtp.example.com\nSMTP_PORT=587\n")
	testutil.Write(t, src, "apps/web/.env", "PORT=4000\nAPI_URL=http://localhost:3000\n")
	testutil.Write(t, src, ".env.development", "VITE_PORT=5173\n")
	testutil.Write(t, src, ".env.example", "PORT=3000\n")
	testutil.Commit(t, src, "env")
	wt = filepath.Join(filepath.Dir(src), "wt")
	wt2 = filepath.Join(filepath.Dir(src), "wt2")
	testutil.Git(t, src, "worktree", "add", "-b", "feat", wt)
	testutil.Git(t, src, "worktree", "add", "-b", "feat2", wt2)
	return src, wt, wt2
}

func runCmd(t *testing.T, dir, stateDir string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(Env{Dir: dir, StateDir: stateDir, Stdout: &out, Stderr: &errb}, args)
	return code, out.String(), errb.String()
}

func mustUp(t *testing.T, dir, stateDir string) string {
	t.Helper()
	code, out, errs := runCmd(t, dir, stateDir, "up")
	if code != 0 {
		t.Fatalf("up in %s: exit %d\nstdout:\n%s\nstderr:\n%s", dir, code, out, errs)
	}
	return out
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wantEnv(t *testing.T, root, rel string, want map[string]string) {
	t.Helper()
	f := envfile.Parse([]byte(readFile(t, root, rel)))
	for k, v := range want {
		if got, _ := f.Get(k); got != v {
			t.Errorf("%s %s = %q, want %q", rel, k, got, v)
		}
	}
}

// snapshot returns every file under dir (outside .git) with its content.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Name() == ".git" {
			if err == nil && d.IsDir() {
				return filepath.SkipDir
			}
			return err
		}
		if !d.IsDir() {
			b, err := os.ReadFile(p)
			m[p] = string(b)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func slotOf(t *testing.T, stateDir, path string) int {
	t.Helper()
	r, err := slots.Read(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := r.Find(path)
	return s
}

func TestUpCopiesAndShifts(t *testing.T) {
	src, wt, _ := setupRepo(t)
	sd := t.TempDir()
	code, out, errs := runCmd(t, wt, sd, "up")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	const warn = "treenv: warning: .env.development is committed; overrides written to .env.development.local (apps that load only .env.development with plain dotenv won't see them)\n"
	if strings.Count(errs, "treenv: warning: ") != 1 || !strings.Contains(errs, warn) {
		t.Errorf("first up stderr:\n%s", errs)
	}
	if _, _, errs := runCmd(t, wt, sd, "up"); errs != "" {
		t.Errorf("second up should be quiet, stderr:\n%s", errs)
	}
	wantEnv(t, wt, ".env", map[string]string{
		"PORT": "3100", "DB_PORT": "5532", "DATABASE_URL": "postgres://u:p@localhost:5532/db", "SMTP_PORT": "587",
	})
	wantEnv(t, wt, "apps/web/.env", map[string]string{"PORT": "4100", "API_URL": "http://localhost:3100"})
	if readFile(t, wt, ".env.development") != readFile(t, src, ".env.development") {
		t.Error(".env.development was modified")
	}
	if !strings.Contains(readFile(t, wt, ".env.development.local"), "VITE_PORT=5273") {
		t.Error(readFile(t, wt, ".env.development.local"))
	}
	if st := testutil.Git(t, wt, "status", "--porcelain"); st != "" {
		t.Errorf("git status not clean:\n%s", st)
	}
	if !strings.Contains(out, "slot 1") {
		t.Error(out)
	}
	r, err := slots.Read(sd)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := r.Find(wt); e == nil || !strings.Contains(strings.Join(e.Ports, "\n"), ".env PORT=3100") {
		t.Errorf("entry: %+v", e)
	}
}

func TestUpIdempotentAndSecondWorktree(t *testing.T) {
	_, wt, wt2 := setupRepo(t)
	sd := t.TempDir()
	mustUp(t, wt, sd)
	before := snapshot(t, wt)
	common, _ := git.CommonDir(wt)
	exclude := readFile(t, common, "info/exclude")
	mustUp(t, wt, sd)
	after := snapshot(t, wt)
	if len(before) != len(after) {
		t.Errorf("file set changed: %d -> %d", len(before), len(after))
	}
	for p, b := range before {
		if after[p] != b {
			t.Errorf("%s changed on second up:\n%q\n%q", p, b, after[p])
		}
	}
	if readFile(t, common, "info/exclude") != exclude {
		t.Error("info/exclude changed on second up")
	}
	if s := slotOf(t, sd, wt); s != 1 {
		t.Errorf("wt slot %d", s)
	}
	mustUp(t, wt2, sd)
	if s := slotOf(t, sd, wt2); s != 2 {
		t.Errorf("wt2 slot %d", s)
	}
	wantEnv(t, wt2, ".env", map[string]string{"PORT": "3200"})
}

func TestUpSkipsTemplates(t *testing.T) {
	src, wt, _ := setupRepo(t)
	mustUp(t, wt, t.TempDir())
	if _, err := os.Stat(filepath.Join(wt, ".env.example.local")); !os.IsNotExist(err) {
		t.Errorf(".env.example.local exists: %v", err)
	}
	if readFile(t, wt, ".env.example") != readFile(t, src, ".env.example") {
		t.Error(".env.example changed")
	}
}

func TestUpSamePathIdentity(t *testing.T) {
	_, wt, _ := setupRepo(t)
	sd := t.TempDir()
	sub := filepath.Join(wt, "apps", "web")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	mustUp(t, sub, sd)
	one := func() int {
		t.Helper()
		r, err := slots.Read(sd)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Slots) != 1 {
			t.Fatalf("want one entry, got %d", len(r.Slots))
		}
		for s, e := range r.Slots {
			if e.Path != wt {
				t.Fatalf("entry path %q, want %q", e.Path, wt)
			}
			return s
		}
		return 0
	}
	slot := one()
	if runtime.GOOS == "windows" {
		return
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(wt, link); err != nil {
		t.Fatal(err)
	}
	mustUp(t, link, sd)
	if s := one(); s != slot {
		t.Errorf("slot via symlink %d, want %d", s, slot)
	}
}

// Installs can take minutes: with something to install, the source worktree's message must not say "nothing to do".
func TestUpInSourceSaysItInstalls(t *testing.T) {
	src, _, _ := setupRepo(t)
	testutil.FakeTool(t, "npm", "installed")
	testutil.Write(t, src, "package-lock.json", "{}\n")
	testutil.Commit(t, src, "lockfile")
	out := mustUp(t, src, t.TempDir())
	if out != "source worktree: nothing to isolate; installing dependencies\n" {
		t.Errorf("stdout = %q", out)
	}
	if !exists(t, src, "installed") {
		t.Error("npm did not run")
	}
	testutil.Write(t, src, ".treenv.toml", "[install]\ncommands = []\n")
	testutil.Commit(t, src, "installs off")
	if out := mustUp(t, src, t.TempDir()); out != "source worktree: nothing to isolate\n" {
		t.Errorf("installs off: stdout = %q", out)
	}
}

func TestUpInSourceIsNoop(t *testing.T) {
	src, _, _ := setupRepo(t)
	sd := t.TempDir()
	before := snapshot(t, src)
	out := mustUp(t, src, sd)
	if !strings.Contains(out, "source worktree: nothing to isolate") {
		t.Error(out)
	}
	after := snapshot(t, src)
	for p, b := range before {
		if after[p] != b {
			t.Errorf("%s changed", p)
		}
	}
	if len(before) != len(after) {
		t.Errorf("file set changed: %d -> %d", len(before), len(after))
	}
	r, err := slots.Read(sd)
	if err != nil || len(r.Slots) != 0 {
		t.Errorf("registry: %+v %v", r, err)
	}
}

func TestUpFreesStaleSlot(t *testing.T) {
	src, wt, wt2 := setupRepo(t)
	sd := t.TempDir()
	mustUp(t, wt, sd)
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, src, "worktree", "prune")
	mustUp(t, wt2, sd)
	r, err := slots.Read(sd)
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := r.Find(wt); s != 0 {
		t.Errorf("stale wt still holds slot %d", s)
	}
	if s, _ := r.Find(wt2); s != 1 {
		t.Errorf("wt2 slot %d, want 1", s)
	}
}

func TestUpUserEditsSurvive(t *testing.T) {
	_, wt, _ := setupRepo(t)
	sd := t.TempDir()
	mustUp(t, wt, sd)
	// A user-edited URL in a key treenv doesn't own must survive too (ruling R7).
	const remote = "postgres://u:p@db.remote.example.com:6543/feat"
	f := envfile.Parse([]byte(readFile(t, wt, ".env")))
	f.Set("DATABASE_URL", remote)
	testutil.Write(t, wt, ".env", string(f.Bytes())+"FOO=bar\n")
	mustUp(t, wt, sd)
	wantEnv(t, wt, ".env", map[string]string{"FOO": "bar", "PORT": "3100", "DATABASE_URL": remote})
}

func TestUpLeavesSymlinkedEnvAlone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	src, wt, _ := setupRepo(t)
	before := readFile(t, src, ".env")
	if err := os.Symlink(filepath.Join(src, ".env"), filepath.Join(wt, ".env")); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 0 || !strings.Contains(errs, "treenv: warning: .env is a symlink; leaving it alone") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if readFile(t, src, ".env") != before {
		t.Error("source .env was written through the symlink")
	}
	wantEnv(t, wt, "apps/web/.env", map[string]string{"PORT": "4100"})
	if !strings.Contains(readFile(t, wt, ".env.development.local"), "VITE_PORT=5273") {
		t.Error(readFile(t, wt, ".env.development.local"))
	}
}

func TestUpSkipsCommittedLocal(t *testing.T) {
	src, wt, _ := setupRepo(t)
	testutil.Write(t, src, ".env.local", "PORT=3000\n")
	testutil.Commit(t, src, "committed local")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 0 || !strings.Contains(errs, "treenv: warning: .env.local is committed and already a .local file; skipping its overrides") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if _, err := os.Lstat(filepath.Join(wt, ".env.local.local")); !os.IsNotExist(err) {
		t.Errorf(".env.local.local exists: %v", err)
	}
	if readFile(t, wt, ".env.local") != "PORT=3000\n" {
		t.Error(".env.local changed")
	}
}

func TestUpSkipKeys(t *testing.T) {
	_, wt, _ := setupRepo(t)
	testutil.Write(t, wt, ".treenv.toml", "[ports]\nskip_keys = [\"DB_PORT\"]\n")
	testutil.Commit(t, wt, "config")
	mustUp(t, wt, t.TempDir())
	wantEnv(t, wt, ".env", map[string]string{
		"PORT": "3100", "DB_PORT": "5432", "DATABASE_URL": "postgres://u:p@localhost:5432/db",
	})
}

func TestUpRefusesTrackedLocal(t *testing.T) {
	_, wt, _ := setupRepo(t)
	testutil.Write(t, wt, ".env.development.local", "X=1\n")
	testutil.Commit(t, wt, "tracked local")
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 1 || !strings.Contains(errs, "refusing to write .env.development.local") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if readFile(t, wt, ".env.development.local") != "X=1\n" {
		t.Error("tracked file modified")
	}
}

func TestIsEnvCandidate(t *testing.T) {
	for rel, want := range map[string]bool{
		".env": true, "apps/web/.env": true, ".envrc": true, ".env.development.local": true,
		".env.example": false, "a/.env.sample": false, ".env.template": false, ".env.dist": false,
		"env": false, ".environment": false, "x.env": false,
	} {
		if got := isEnvCandidate(rel); got != want {
			t.Errorf("isEnvCandidate(%q) = %v", rel, got)
		}
	}
}

func TestWorktreeSlug(t *testing.T) {
	if s := worktreeSlug(git.Worktree{Path: "/x/feature-login", Branch: "feature/login"}); s != "feature-login" {
		t.Error(s)
	}
	if s := worktreeSlug(git.Worktree{Path: filepath.Join("x", "det"), Detached: true}); s != "det" {
		t.Error(s)
	}
}

func TestFolderExists(t *testing.T) {
	dir := t.TempDir()
	if !folderExists(dir) || folderExists(filepath.Join(dir, "gone")) {
		t.Error("existing folder must exist, missing one must not")
	}
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return // permission bits don't block root or Windows
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	if !folderExists(locked) {
		t.Error("a folder that can't be stat'ed (EACCES) must not count as gone")
	}
}

func TestUpCommittedEnvrcWarning(t *testing.T) {
	src, wt, _ := setupRepo(t)
	testutil.Write(t, src, ".envrc", "export API_PORT=8000\n")
	testutil.Commit(t, src, "envrc")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	const want = "treenv: warning: .envrc is committed; overrides written to .envrc.local, which direnv loads only if .envrc runs `source_env_if_exists .envrc.local`\n"
	if code != 0 || !strings.Contains(errs, want) || strings.Contains(errs, ".envrc with plain dotenv") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	wantEnv(t, wt, ".envrc.local", map[string]string{"API_PORT": "8100"})
}

// A tracked env file outside a sparse-checkout cone is absent from disk; up must skip it.
func TestUpSkipsTrackedEnvMissingFromWorktree(t *testing.T) {
	src, wt, _ := setupRepo(t)
	testutil.Write(t, src, "apps/api/.env.staging", "API_PORT=8000\n")
	testutil.Commit(t, src, "api env")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	testutil.Git(t, wt, "update-index", "--skip-worktree", "apps/api/.env.staging")
	if err := os.RemoveAll(filepath.Join(wt, "apps", "api")); err != nil {
		t.Fatal(err)
	}
	mustUp(t, wt, t.TempDir())
	if exists(t, wt, "apps/api/.env.staging.local") {
		t.Error("wrote overrides for a tracked file that isn't checked out")
	}
	wantEnv(t, wt, ".env", map[string]string{"PORT": "3100"})
}

// A symlinked parent folder must not let up write outside the worktree (here: into the source).
func TestUpRefusesWritesThroughSymlinkedParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows; fake docker is a sh script")
	}
	fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;; *" config "*) echo '{"services":{}}';; esac`)
	src, wt, _ := setupRepo(t)
	testutil.Write(t, src, "apps/web/compose.yaml", "services: {}\n")
	testutil.Write(t, src, "apps/web/.env.development", "WEB_PORT=4000\n")
	testutil.Commit(t, src, "web")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	if err := os.RemoveAll(filepath.Join(wt, "apps")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(src, "apps"), filepath.Join(wt, "apps")); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, src)
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	for _, w := range []string{
		"apps/web/.env.development.local is outside the worktree (symlinked folder); leaving it alone",
		"apps/web/.env is outside the worktree (symlinked folder); skipping Compose isolation for apps/web",
	} {
		if !strings.Contains(errs, "treenv: warning: "+w+"\n") {
			t.Errorf("missing warning %q", w)
		}
	}
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	after := snapshot(t, src)
	if len(after) != len(before) {
		t.Errorf("files appeared in the source: %d -> %d", len(before), len(after))
	}
	for p, b := range before {
		if after[p] != b {
			t.Errorf("%s in the source changed:\n%s", p, after[p])
		}
	}
	wantEnv(t, wt, ".env", map[string]string{"PORT": "3100"})
}

// Copying an env file must not create folders or files behind a symlinked folder either.
func TestUpCopyRefusesSymlinkedParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	_, wt, _ := setupRepo(t)
	other := t.TempDir()
	if err := os.Symlink(other, filepath.Join(wt, "apps")); err != nil {
		t.Fatal(err)
	}
	code, _, errs := runCmd(t, wt, t.TempDir(), "up")
	if code != 0 || !strings.Contains(errs, "treenv: warning: apps/web/.env is outside the worktree (symlinked folder); leaving it alone\n") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if got := snapshot(t, other); len(got) != 0 {
		t.Errorf("wrote behind the symlink: %v", got)
	}
}

// A committed env file that only this branch has still gets its ports shifted, using its own
// committed values as the base.
func TestUpShiftsEnvFileCommittedOnlyOnBranch(t *testing.T) {
	_, wt, _ := setupRepo(t)
	testutil.Write(t, wt, "apps/new/.env.development", "PORT=5000\n")
	testutil.Commit(t, wt, "new app")
	mustUp(t, wt, t.TempDir())
	if got := readFile(t, wt, "apps/new/.env.development.local"); !strings.Contains(got, "PORT=5100") {
		t.Errorf("apps/new/.env.development.local = %q", got)
	}
}
