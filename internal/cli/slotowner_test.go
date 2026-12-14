package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/slots"

	"github.com/sahil-ranpariya/treenv/internal/testutil"
)

func downCallFor(t *testing.T, log, name string) bool {
	t.Helper()
	for _, call := range dockerCalls(t, log) {
		if strings.HasPrefix(call, "compose -p "+name+" ") && strings.HasSuffix(call, " down") {
			return true
		}
	}
	return false
}

// moveAway moves wt to "auth" and frees its branch for a new worktree at the old path.
func moveAway(t *testing.T, src, wt string) (auth string) {
	t.Helper()
	auth = filepath.Join(filepath.Dir(src), "auth")
	testutil.Git(t, src, "worktree", "move", wt, auth)
	testutil.Git(t, auth, "switch", "-c", "auth-v2")
	return auth
}

// The moved worktree's containers hold its slot's ports, so a new worktree at the old path gets another slot.
func TestNewWorktreeAtOldPathGetsAnotherSlot(t *testing.T) {
	src, wt, sd, _ := rmFixture(t)
	slot := slotOf(t, sd, wt)
	auth := moveAndReuse(t, src, wt, sd, false)
	if got := slotOf(t, sd, auth); got != slot {
		t.Errorf("moved worktree has slot %d, want %d", got, slot)
	}
	if got := slotOf(t, sd, wt); got == slot || got == 0 {
		t.Errorf("new worktree has slot %d, want a new one", got)
	}
}

func TestRmMovedWorktreeAfterReuseRemovesItsProject(t *testing.T) {
	src, wt, sd, log := rmFixture(t)
	moved := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	auth := moveAndReuse(t, src, wt, sd, false)
	fresh := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	if err := os.WriteFile(log, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := runCmd(t, src, sd, "rm", "--force", auth); code != 0 {
		t.Fatalf("rm: exit %d: %s", code, errs)
	}
	calls := strings.Join(dockerCalls(t, log), "\n")
	if !downCallFor(t, log, moved) || !strings.Contains(calls, "volume rm "+moved+"_v1") {
		t.Errorf("moved worktree's project not removed; docker calls:\n%s", calls)
	}
	if strings.Contains(calls, fresh) {
		t.Errorf("rm touched the new worktree's project; docker calls:\n%s", calls)
	}
	if slotOf(t, sd, auth) != 0 || slotOf(t, sd, wt) == 0 {
		t.Errorf("slots after rm: auth %d, wt %d", slotOf(t, sd, auth), slotOf(t, sd, wt))
	}
}

// No up has run since the move: the entry is still at the old path.
func TestDownInMovedWorktreeStopsItsProject(t *testing.T) {
	src, wt, sd, log := rmFixture(t)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	auth := moveAway(t, src, wt)
	if code, _, errs := runCmd(t, auth, sd, "down"); code != 0 {
		t.Fatalf("down: exit %d: %s", code, errs)
	}
	if !downCallFor(t, log, name) {
		t.Errorf("project %s not stopped; docker calls: %v", name, dockerCalls(t, log))
	}
}

func TestDownInNewWorktreeLeavesMovedOnesContainers(t *testing.T) {
	src, wt, sd, log := rmFixture(t)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	moveAway(t, src, wt)
	testutil.Git(t, src, "worktree", "add", wt, "feat")
	code, out, errs := runCmd(t, wt, sd, "down")
	if code != 0 || !strings.Contains(out, "nothing to stop") {
		t.Fatalf("down: exit %d: %s%s", code, out, errs)
	}
	if downCallFor(t, log, name) {
		t.Errorf("stopped the moved worktree's project %s", name)
	}
}

func TestLsShowsMovedWorktreesSlot(t *testing.T) {
	src, wt, sd, _ := rmFixture(t)
	slot := slotOf(t, sd, wt)
	auth := moveAway(t, src, wt)
	testutil.Git(t, src, "worktree", "add", wt, "feat")
	_, out, _ := runCmd(t, src, sd, "ls")
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case auth:
			if !strings.Contains(l, "slot") {
				t.Errorf("moved worktree has no slot: %q", l)
			}
		case wt:
			if strings.Contains(l, "slot") {
				t.Errorf("new worktree shows the moved one's slot %d: %q", slot, l)
			}
		}
	}
}

// up in any repository releases entries whose folder is gone; a moved worktree's must follow it instead.
func TestUpInAnotherRepoKeepsMovedWorktreesSlot(t *testing.T) {
	src, wt, sd, log := rmFixture(t)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	slot := slotOf(t, sd, wt)
	auth := moveAway(t, src, wt)
	other := testutil.Repo(t)
	wt3 := filepath.Join(filepath.Dir(other), "wt3")
	testutil.Git(t, other, "worktree", "add", "-b", "x", wt3)
	mustUp(t, wt3, sd)
	if got := slotOf(t, sd, auth); got != slot {
		t.Errorf("moved worktree has slot %d, want %d", got, slot)
	}
	if downCallFor(t, log, name) {
		t.Errorf("stopped the moved worktree's project %s", name)
	}
}

// The moved worktree was deleted by hand: its containers hold the slot's ports and nobody owns them.
func TestUpAtOldPathStopsADeletedMovedWorktreesProject(t *testing.T) {
	src, wt, sd, log := rmFixture(t)
	name := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME")
	auth := moveAway(t, src, wt)
	if err := os.RemoveAll(auth); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, src, "worktree", "add", wt, "feat")
	mustUp(t, wt, sd)
	if !downCallFor(t, log, name) {
		t.Errorf("project %s left running; docker calls: %v", name, dockerCalls(t, log))
	}
	if got := readFileEnv(t, wt, "COMPOSE_PROJECT_NAME"); got == name {
		t.Errorf("new worktree took the deleted one's project %s", name)
	}
}

// A worktree moved and brought up before entries followed their worktree got a second entry.
func TestFollowOwnersDropsALeftoverEntry(t *testing.T) {
	src, wt, sd, _ := rmFixture(t)
	auth := moveAway(t, src, wt)
	reg, err := slots.Read(sd)
	if err != nil {
		t.Fatal(err)
	}
	old, e := reg.Find(wt)
	reg.Slots[7] = &slots.Entry{Path: auth, Repo: e.Repo, Projects: e.Projects}
	followOwners(reg, "")
	if reg.Slots[old] != nil || reg.Slots[7] == nil || reg.Slots[7].Path != auth {
		t.Errorf("slots %v", reg.Slots)
	}
}

// Entries are visited in map order, so each scenario runs a few times.
func TestUpAfterChainOrSwapMoveKeepsBothSlots(t *testing.T) {
	for name, swap := range map[string]bool{"chain": false, "swap": true} {
		t.Run(name, func(t *testing.T) {
			for i := 0; i < 4; i++ {
				src, wt, sd, _ := rmFixture(t)
				wt2 := filepath.Join(filepath.Dir(src), "wt2")
				testutil.Git(t, wt2, "merge", "-q", "main") // a compose project, so its entry has an owner
				mustUp(t, wt2, sd)
				s1, s2 := slotOf(t, sd, wt), slotOf(t, sd, wt2)
				a, b := wt2, filepath.Join(filepath.Dir(src), "p3") // where wt and wt2 end up
				if swap {
					tmp := filepath.Join(filepath.Dir(src), "tmp")
					testutil.Git(t, src, "worktree", "move", wt, tmp)
					testutil.Git(t, src, "worktree", "move", wt2, wt)
					testutil.Git(t, src, "worktree", "move", tmp, wt2)
					b = wt
				} else {
					testutil.Git(t, src, "worktree", "move", wt2, b)
					testutil.Git(t, src, "worktree", "move", wt, a)
				}
				other := testutil.Repo(t)
				wt3 := filepath.Join(filepath.Dir(other), "wt3")
				testutil.Git(t, other, "worktree", "add", "-b", "x", wt3)
				mustUp(t, wt3, sd)
				if slotOf(t, sd, a) != s1 || slotOf(t, sd, b) != s2 {
					t.Fatalf("slots: %d and %d, want %d and %d", slotOf(t, sd, a), slotOf(t, sd, b), s1, s2)
				}
			}
		})
	}
}

// rm deletes the git directory, names file included, before it releases the slot.
func TestRmMovedWorktreeBeforeAnyUpReleasesItsSlot(t *testing.T) {
	src, wt, sd, _ := rmFixture(t)
	slot := slotOf(t, sd, wt)
	auth := moveAway(t, src, wt)
	testutil.Git(t, src, "worktree", "add", wt, "feat")
	if code, _, errs := runCmd(t, src, sd, "rm", "--force", auth); code != 0 {
		t.Fatalf("rm: exit %d: %s", code, errs)
	}
	reg, err := slots.Read(sd)
	if err != nil {
		t.Fatal(err)
	}
	if reg.Slots[slot] != nil {
		t.Errorf("slot %d kept: %+v", slot, reg.Slots[slot])
	}
}

func TestV02WorktreeAtOldPathGetsAnotherSlot(t *testing.T) {
	src, wt, sd, _ := rmFixture(t)
	slot := slotOf(t, sd, wt)
	auth := moveAndReuse(t, src, wt, sd, true)
	if got := slotOf(t, sd, auth); got != slot {
		t.Errorf("moved worktree has slot %d, want %d", got, slot)
	}
	if got := slotOf(t, sd, wt); got == slot || got == 0 {
		t.Errorf("new worktree has slot %d, want a new one", got)
	}
}

// A worktree deleted by hand left its entry at the path another worktree is then moved to.
func TestRmReleasesItsOwnSlotNotADeadWorktrees(t *testing.T) {
	src, wt, sd, _ := rmFixture(t)
	wt2 := filepath.Join(filepath.Dir(src), "wt2")
	testutil.Git(t, wt2, "merge", "-q", "main")
	mustUp(t, wt2, sd)
	dead, mine := slotOf(t, sd, wt), slotOf(t, sd, wt2)
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, src, "worktree", "prune")
	testutil.Git(t, src, "worktree", "move", wt2, wt)
	if code, _, errs := runCmd(t, src, sd, "rm", "--force", wt); code != 0 {
		t.Fatalf("rm: exit %d: %s", code, errs)
	}
	reg, err := slots.Read(sd)
	if err != nil {
		t.Fatal(err)
	}
	if reg.Slots[mine] != nil || reg.Slots[dead] == nil {
		t.Errorf("slot %d (removed worktree) %+v, slot %d (dead worktree, left for up to stop) %+v",
			mine, reg.Slots[mine], dead, reg.Slots[dead])
	}
}
