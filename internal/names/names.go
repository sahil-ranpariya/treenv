// Package names derives filesystem- and Compose-safe names from branches and repos.
package names

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

var (
	nonSlug    = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
	nonProject = regexp.MustCompile(`[^a-z0-9_-]+`)
	dashes     = regexp.MustCompile(`-{2,}`)
)

// BranchSlug turns a branch name into a single path-safe segment.
func BranchSlug(branch string) string {
	s := nonSlug.ReplaceAllString(branch, "-")
	return strings.Trim(dashes.ReplaceAllString(s, "-"), "-")
}

// ProjectName builds a Compose project name from the repo, worktree slug, optional folder and
// the first 6 hex chars of sha256(worktree path, folder). The readable part is lossy ("feat" +
// "apps" reads like "feat-apps"), so the hash over the raw worktree path and folder is what keeps
// every worktree's projects distinct: rm deletes volumes by project name.
func ProjectName(repo, worktreeSlug, folder, worktree string) string {
	parts := []string{repo, worktreeSlug}
	if folder != "" {
		parts = append(parts, strings.ReplaceAll(folder, "/", "-"))
	}
	sum := sha256.Sum256([]byte(worktree + "\x00" + folder))
	parts = append(parts, hex.EncodeToString(sum[:3]))
	s := strings.ToLower(strings.Join(parts, "-"))
	s = dashes.ReplaceAllString(nonProject.ReplaceAllString(s, "-"), "-")
	return strings.Trim(s, "-_")
}
