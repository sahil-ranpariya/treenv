package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/git"
	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

// matching lists wt's recorded files that still hold what treenv last wrote.
func matching(t *testing.T, wt string) []string {
	t.Helper()
	gitDir, err := git.Dir(wt)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for rel, sum := range readWritten(Env{Stderr: os.Stderr}, gitDir).files {
		b, err := os.ReadFile(filepath.Join(wt, filepath.FromSlash(rel)))
		if h := sha256.Sum256(b); err == nil && hex.EncodeToString(h[:]) == strings.TrimPrefix(sum, copied) {
			out = append(out, rel)
		}
	}
	slices.Sort(out)
	return out
}

func wantMatching(t *testing.T, wt string, want ...string) {
	t.Helper()
	if got := matching(t, wt); !slices.Equal(got, want) {
		t.Errorf("recorded and unchanged: %v, want %v", got, want)
	}
}

func writtenFixture(t *testing.T) (src, wt, sd string) {
	t.Helper()
	src = testutil.Repo(t)
	testutil.Write(t, src, ".gitignore", "/.env\n/local.json\n")
	testutil.Write(t, src, ".worktreeinclude", "local.json\n")
	testutil.Write(t, src, "api/.env.development", "PORT=4000\n") // tracked: its ports go to a .local sibling
	testutil.Commit(t, src, "files")
	testutil.Write(t, src, ".env", "PORT=3000\n")
	testutil.Write(t, src, "local.json", "{}\n")
	wt = filepath.Join(filepath.Dir(src), "wt")
	testutil.Git(t, src, "worktree", "add", "-b", "feat", wt)
	return src, wt, t.TempDir()
}

func TestWrittenRecordsWhatUpWrites(t *testing.T) {
	_, wt, sd := writtenFixture(t)
	mustUp(t, wt, sd)
	all := []string{".env", "api/.env.development.local", "local.json"}
	wantMatching(t, wt, all...)
	mustUp(t, wt, sd)
	wantMatching(t, wt, all...)
}

// Once a file holds someone else's bytes it is never treenv's again, even after treenv rewrites its keys.
func TestWrittenDropsEditedFileForGood(t *testing.T) {
	src, wt, sd := writtenFixture(t)
	mustUp(t, wt, sd)
	b, err := os.ReadFile(filepath.Join(wt, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	testutil.Write(t, wt, ".env", strings.Replace(string(b), "PORT=3100", "PORT=9", 1)+"SECRET=mine\n")
	mustUp(t, wt, sd) // rewrites PORT
	if b, _ := os.ReadFile(filepath.Join(wt, ".env")); !strings.Contains(string(b), "PORT=3100") || !strings.Contains(string(b), "SECRET=mine") {
		t.Fatalf(".env = %s", b)
	}
	wantMatching(t, wt, "api/.env.development.local", "local.json")
	testutil.Write(t, src, ".env", "PORT=3001\n")
	mustUp(t, wt, sd)
	wantMatching(t, wt, "api/.env.development.local", "local.json")
}

// A worktree an older treenv set up has no record, and `up` must not claim the files it finds there.
func TestWrittenDoesNotAdoptExistingFiles(t *testing.T) {
	_, wt, sd := writtenFixture(t)
	testutil.Write(t, wt, ".env", "PORT=1\nSECRET=mine\n")
	mustUp(t, wt, sd)
	wantMatching(t, wt, "api/.env.development.local", "local.json")
}

func TestWrittenSavedWhenUpFails(t *testing.T) {
	_, wt, sd := writtenFixture(t)
	testutil.Write(t, wt, "api/.env.development.local/x", "") // a folder in the way of the second write
	if code, _, _ := runCmd(t, wt, sd, "up"); code != 1 {
		t.Fatalf("up: exit %d, want 1", code)
	}
	if got := matching(t, wt); !slices.Contains(got, "local.json") {
		t.Errorf("recorded: %v", got)
	}
}

// up can be killed while it waits for Docker: by then the record must be on disk.
func TestWrittenSavedBeforeDockerRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake docker is a sh script")
	}
	src, wt, sd := writtenFixture(t)
	testutil.Write(t, src, "compose.yaml", "services: {}\n")
	testutil.Commit(t, src, "compose")
	testutil.Git(t, wt, "merge", "--ff-only", "main")
	gitDir, err := git.Dir(wt)
	if err != nil {
		t.Fatal(err)
	}
	seen := filepath.Join(t.TempDir(), "seen")
	fakeDocker(t, `case "$*" in "compose version --short") echo 2.29.0;;
*" config "*) cat '`+filepath.Join(gitDir, writtenFile)+`' >> '`+seen+`'; echo >> '`+seen+`'; echo '{"services":{}}';; esac`)
	mustUp(t, wt, sd)
	b, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	runs := strings.Split(strings.TrimSpace(string(b)), "\n")
	if !strings.Contains(runs[0], `".env"`) || !strings.Contains(runs[0], `"local.json"`) {
		t.Errorf("at the first docker call: %s", runs[0])
	}
	if last := runs[len(runs)-1]; len(runs) < 2 || !strings.Contains(last, `"api/.env.development.local"`) {
		t.Errorf("after the env files were written: %s", last)
	}
}

func TestWrittenUnreadableRecord(t *testing.T) {
	_, wt, sd := writtenFixture(t)
	gitDir, err := git.Dir(wt)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"null", "{"} {
		testutil.Write(t, gitDir, writtenFile, bad)
		var errs strings.Builder
		if w := readWritten(Env{Stderr: &errs}, gitDir); w.files == nil || !maps.Equal(w.files, map[string]string{}) {
			t.Errorf("%q: %v", bad, w.files)
		}
		if bad == "{" && !strings.Contains(errs.String(), writtenFile) {
			t.Errorf("no warning: %q", errs.String())
		}
	}
	mustUp(t, wt, sd)
	wantMatching(t, wt, ".env", "api/.env.development.local", "local.json")
}
