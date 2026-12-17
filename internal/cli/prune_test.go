package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sahil-ranpariya/treenv/internal/slots"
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
