package slots

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAllocateReuseRelease(t *testing.T) {
	r := &Registry{Slots: map[int]*Entry{}}
	for _, c := range []struct {
		p    string
		want int
	}{{"a", 1}, {"b", 2}, {"a", 1}} {
		if got, err := r.Allocate(c.p, "repo"); err != nil || got != c.want {
			t.Fatalf("Allocate(%q) = %d, %v; want %d", c.p, got, err, c.want)
		}
	}
	r.Release(1)
	if got, _ := r.Allocate("c", "repo"); got != 1 {
		t.Fatalf("after release, c got %d; want 1", got)
	}
}

func TestUpdatePersists(t *testing.T) {
	dir := t.TempDir()
	err := Update(dir, func(r *Registry) error { _, err := r.Allocate("a", "repo"); return err })
	if err != nil {
		t.Fatal(err)
	}
	r, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if slot, e := r.Find("a"); slot != 1 || e == nil || e.Repo != "repo" {
		t.Fatalf("Find(a) = %d, %v", slot, e)
	}
}

func TestUpdateErrorSavesNothing(t *testing.T) {
	dir := t.TempDir()
	want := fmt.Errorf("boom")
	err := Update(dir, func(r *Registry) error { r.Allocate("a", "repo"); return want })
	if err != want {
		t.Fatalf("err = %v", err)
	}
	r, _ := Read(dir)
	if len(r.Slots) != 0 {
		t.Fatalf("saved despite error: %v", r.Slots)
	}
}

func TestReadMissingAndCorrupt(t *testing.T) {
	dir := t.TempDir()
	r, err := Read(dir)
	if err != nil || r.Slots == nil || len(r.Slots) != 0 {
		t.Fatalf("missing: %v, %v", r, err)
	}
	os.WriteFile(filepath.Join(dir, "slots.json"), []byte("{nope"), 0o600)
	if _, err := Read(dir); err == nil {
		t.Fatal("corrupt file should error")
	}
}

func TestUpdateConcurrent(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			err := Update(dir, func(r *Registry) error { _, err := r.Allocate(fmt.Sprint(i), "repo"); return err })
			if err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	r, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Slots) != 20 {
		t.Fatalf("got %d slots", len(r.Slots))
	}
	for s := 1; s <= 20; s++ {
		if r.Slots[s] == nil {
			t.Fatalf("slot %d missing", s)
		}
	}
}

func TestUpdateBreaksStaleLock(t *testing.T) {
	dir := t.TempDir()
	lock := filepath.Join(dir, "slots.lock")
	if err := os.WriteFile(lock, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := Update(dir, func(r *Registry) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v", d)
	}
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Fatal("lock not released")
	}
}

func TestStale(t *testing.T) {
	dir := t.TempDir()
	r := &Registry{Slots: map[int]*Entry{}}
	r.Allocate(dir, "repo")
	r.Allocate(filepath.Join(dir, "gone"), "repo")
	st := r.Stale(func(p string) bool { _, err := os.Stat(p); return err == nil })
	if len(st) != 1 || st[2] == nil {
		t.Fatalf("stale = %v", st)
	}
	if len(r.Slots) != 2 {
		t.Fatal("Stale must not release")
	}
}

func TestMaxSlot(t *testing.T) {
	r := &Registry{Slots: map[int]*Entry{}}
	var err error
	for i := 0; i <= MaxSlot; i++ {
		_, err = r.Allocate(fmt.Sprint(i), "repo")
		if i < MaxSlot && err != nil {
			t.Fatal(err)
		}
	}
	if err == nil {
		t.Fatal("501st allocation should fail")
	}
}

func TestUnlockLeavesForeignLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slots.lock")
	unlock, err := lock(path)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate our lock having been broken and re-taken by someone else.
	os.WriteFile(path, []byte("other-token"), 0o600)
	unlock()
	if b, err := os.ReadFile(path); err != nil || string(b) != "other-token" {
		t.Fatalf("foreign lock removed or changed: %q, %v", b, err)
	}
}

func TestStaleBreakFailureTimesOut(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a read-only directory that is enforced")
	}
	dir := t.TempDir()
	lockPath := filepath.Join(dir, "slots.lock")
	os.WriteFile(lockPath, []byte("x"), 0o600)
	old := time.Now().Add(-time.Minute)
	os.Chtimes(lockPath, old, old)
	os.Chmod(dir, 0o500) // rename/remove of the stale lock now fails
	defer os.Chmod(dir, 0o700)
	oldWait := lockWait
	lockWait = 300 * time.Millisecond
	defer func() { lockWait = oldWait }()

	start := time.Now()
	err := Update(dir, func(r *Registry) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "another treenv is running") {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v", d)
	}
}
