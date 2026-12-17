package git

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Unsaved says what `git worktree remove` would lose or leave half-done in the worktree at dir, or "".
// Ignored files are not looked at. git itself checks only for some of this.
func Unsaved(dir string) (string, error) {
	gitDir, err := Dir(dir)
	if err != nil {
		return "", err
	}
	for _, f := range []string{"MERGE_HEAD", "BISECT_LOG", "rebase-merge", "rebase-apply", "sequencer", "NOTES_MERGE_WORKTREE", "modules"} {
		p := filepath.Join(gitDir, f)
		if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return "", err
		}
		switch f {
		case "modules":
			return "has submodules", nil
		case "NOTES_MERGE_WORKTREE": // `git notes merge --abort` leaves it behind, empty
			if es, err := os.ReadDir(p); err != nil {
				return "", err
			} else if len(es) == 0 {
				continue
			}
		}
		return "a git operation is in progress", nil
	}
	for _, ref := range []string{"CHERRY_PICK_HEAD", "REVERT_HEAD"} { // not files in a reftable repository
		if _, err := Run(dir, "rev-parse", "-q", "--verify", ref); err == nil {
			return "a git operation is in progress", nil
		} else if exitCode(err) != 1 {
			return "", err
		}
	}
	refs, err := Run(dir, "for-each-ref", "refs/worktree", "refs/bisect", "refs/rewritten")
	if err != nil {
		return "", err
	}
	if refs != "" {
		return "has refs of its own (refs/worktree)", nil
	}
	files, err := LsFiles(dir, "-v")
	if err != nil {
		return "", err
	}
	for _, f := range files {
		tag, rel, _ := strings.Cut(f, " ")
		hidden := tag != strings.ToUpper(tag) // assume-unchanged
		if tag == "S" {                       // skip-worktree: in a sparse checkout the file is simply absent
			_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel)))
			hidden = !errors.Is(err, fs.ErrNotExist)
		}
		if hidden {
			return "git is told to ignore changes to some tracked files (assume-unchanged or skip-worktree)", nil
		}
	}
	// A clean filter can strip local content, and git then calls the file clean. LFS's doesn't.
	if files, err = LsFiles(dir, "--", ".", ":(exclude,attr:!filter)", ":(exclude,attr:-filter)", ":(exclude,attr:filter=lfs)"); err != nil {
		return "", err
	}
	if len(files) > 0 {
		return "tracked files go through a git filter, which can hide changes", nil
	}
	// A faulty fsmonitor can hide edits, and looking for renames could download files in a partial clone.
	out, err := Run(dir, "-c", "core.fsmonitor=false", "--no-optional-locks", "status", "--porcelain",
		"--untracked-files=normal", "--ignore-submodules=none", "--no-renames")
	if err != nil {
		return "", err
	}
	if out != "" {
		return "uncommitted changes", nil
	}
	lost, err := onlyInHeadLog(dir)
	if err != nil {
		return "", err
	}
	if lost {
		return "commits that only its own reflog still holds", nil
	}
	return "", nil
}

// onlyInHeadLog reports whether a commit made in the worktree at dir, on a detached HEAD or a branch since
// deleted, is in no branch or tag and not in its branch's reflog. git deletes HEAD's reflog with the worktree.
func onlyInHeadLog(dir string) (bool, error) {
	_, made, _, err := reflog(dir, "HEAD")
	if err != nil {
		return false, err
	}
	ref, err := Run(dir, "rev-parse", "--symbolic-full-name", "HEAD")
	if err != nil {
		return false, err
	}
	if ref != "HEAD" { // not detached
		kept, _, _, err := reflog(dir, ref)
		if err != nil {
			return false, err
		}
		made = slices.DeleteFunc(made, func(h string) bool { return slices.Contains(kept, h) })
	}
	if len(made) == 0 {
		return false, nil
	}
	out, err := Run(dir, append(append([]string{"--no-replace-objects", "rev-list", "--max-count=1"}, made...), "--not", "--all")...)
	return out != "", err
}
