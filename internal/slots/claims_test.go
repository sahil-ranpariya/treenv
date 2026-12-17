package slots

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func claim(t *testing.T, sd, path, kind string) *Claim {
	t.Helper()
	c, err := NewClaim(sd, path, kind)
	if err != nil {
		t.Fatalf("%s claim on %s: %v", kind, path, err)
	}
	t.Cleanup(c.Release)
	return c
}

func claimFiles(t *testing.T, sd string) []string {
	t.Helper()
	fs, err := filepath.Glob(filepath.Join(sd, "busy", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func TestClaimExclusion(t *testing.T) {
	sd := t.TempDir()
	a, b := claim(t, sd, "/w", "up"), claim(t, sd, "/w", "up") // two ups run side by side, as before
	if _, err := NewClaim(sd, "/w", "prune"); err == nil {
		t.Error("prune claimed a worktree that up holds")
	}
	a.Release()
	if len(claimFiles(t, sd)) != 1 {
		t.Errorf("releasing one up left %v", claimFiles(t, sd))
	}
	if _, err := NewClaim(sd, "/w", "prune"); err == nil {
		t.Error("prune claimed a worktree the second up still holds")
	}
	b.Release()
	p := claim(t, sd, "/w", "prune")
	if !p.Held() {
		t.Error("a new claim isn't held")
	}
	for _, kind := range []string{"up", "prune"} {
		if _, err := NewClaim(sd, "/w", kind); err == nil {
			t.Errorf("%s claimed a worktree that prune holds", kind)
		}
	}
	claim(t, sd, "/other", "up")
	p.Release()
	p.Release() // a second call is harmless
	claim(t, sd, "/w", "up")
}

func TestClaimStale(t *testing.T) {
	sd := t.TempDir()
	old := claim(t, sd, "/w", "prune")
	past := time.Now().Add(-2 * claimStale)
	if err := os.Chtimes(old.file, past, past); err != nil {
		t.Fatal(err)
	}
	if old.Held() {
		t.Error("a stale claim is still held")
	}
	claim(t, sd, "/w", "up") // what a killed prune left behind doesn't block
	// Back from sleep, the first holder must not count as holding it again.
	now := time.Now()
	if err := os.Chtimes(old.file, now, now); err != nil {
		t.Fatal(err)
	}
	if old.Held() {
		t.Error("prune holds a worktree that up has claimed since")
	}
	long := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(old.file, long, long); err != nil {
		t.Fatal(err)
	}
	claim(t, sd, "/else", "up")
	if _, err := os.Stat(old.file); !os.IsNotExist(err) {
		t.Error("a claim left two days ago is still there")
	}
}

func TestClaimRefresh(t *testing.T) {
	defer func(d time.Duration) { claimEvery = d }(claimEvery)
	claimEvery = 10 * time.Millisecond
	c := claim(t, t.TempDir(), "/w", "prune")
	almost := time.Now().Add(-claimStale + 5*time.Second)
	if err := os.Chtimes(c.file, almost, almost); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if fi, err := os.Stat(c.file); err == nil && time.Since(fi.ModTime()) < claimStale/2 {
			return
		}
		if time.Now().After(end) {
			t.Fatal("the claim was never refreshed")
		}
	}
}
