// Package names derives filesystem- and Compose-safe names from branches and repos.
package names

import (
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

// ProjectName builds a Compose project name from the repo, worktree slug and optional folder.
func ProjectName(repo, worktreeSlug, folder string) string {
	parts := []string{repo, worktreeSlug}
	if folder != "" {
		parts = append(parts, strings.ReplaceAll(folder, "/", "-"))
	}
	s := strings.ToLower(strings.Join(parts, "-"))
	s = dashes.ReplaceAllString(nonProject.ReplaceAllString(s, "-"), "-")
	return strings.Trim(s, "-_")
}
