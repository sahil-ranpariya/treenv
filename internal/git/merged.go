package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const cantCheckSquash = "can't check for a squash or rebase merge"

// Merged reports whether the work on branch is in the default branch def, here or on origin, and why or
// why not. It reads only what is already fetched and writes nothing to the repository.
func Merged(dir, def, branch string) (ok bool, why string, err error) {
	if branch == def {
		return false, "on the default branch", nil
	}
	ref := "refs/heads/" + branch // never the short name: a tag may have it too
	var targets []string
	for _, r := range []string{"refs/heads/" + def, "refs/remotes/origin/" + def} {
		if def != "" && refExists(dir, r) {
			targets = append(targets, r)
		}
	}
	if targets == nil {
		return false, "can't tell the default branch", nil
	}
	for _, target := range targets {
		anc, err := isAncestor(dir, ref, target)
		if err != nil {
			return false, "", err
		}
		if !anc {
			continue
		}
		// A branch nobody has worked on yet is an ancestor too.
		own, err := hasOwnCommit(dir, ref)
		if err != nil {
			return false, "", err
		}
		if !own {
			return false, "no commits of its own (or its reflog expired)", nil
		}
		return true, "merged", nil
	}
	for _, target := range targets { // origin is last: its reason is the one reported
		if ok, why, err = mergedByContent(dir, ref, target); ok || err != nil {
			return ok, why, err
		}
	}
	if why == "not merged" {
		track, err := Run(dir, "for-each-ref", "--format=%(upstream:track)", ref)
		if err != nil {
			return false, "", err
		}
		if track == "[gone]" {
			why += " (upstream deleted; check whether it was merged)"
		}
	}
	return false, why, nil
}

// exitCode is the exit status of a git that ran and failed, or -1.
func exitCode(err error) int {
	var e *exec.ExitError
	if errors.As(err, &e) {
		return e.ExitCode()
	}
	return -1
}

func isAncestor(dir, a, b string) (bool, error) {
	_, err := Run(dir, "--no-replace-objects", "merge-base", "--is-ancestor", a, b)
	if exitCode(err) == 1 {
		return false, nil
	}
	return err == nil, err
}

// reflog returns the commits in ref's reflog, newest first, those of them that were made there, and those
// that a rebase finished on.
func reflog(dir, ref string) (all, made, rebased []string, err error) {
	out, err := Run(dir, "--no-replace-objects", "log", "-g", "--no-show-signature", "--format=%H %gs", ref, "--")
	if err != nil {
		return nil, nil, nil, err
	}
	var msgs []string
	var isMade []bool
	for _, line := range strings.Split(out, "\n") {
		hash, msg, _ := strings.Cut(line, " ")
		m := slices.ContainsFunc([]string{"commit", "cherry-pick", "revert", "am:"}, func(p string) bool { return strings.HasPrefix(msg, p) })
		all, msgs, isMade = append(all, hash), append(msgs, msg), append(isMade, m)
		if m {
			made = append(made, hash)
		}
	}
	worked := false // walk oldest first
	for i := len(all) - 1; i >= 0; i-- {
		switch {
		case isMade[i]:
			worked = true
		case strings.HasPrefix(msgs[i], "reset:"):
			worked = false // the work is gone: a later rebase of what is left proves nothing
		case worked && strings.Contains(msgs[i], "rebase") && strings.Contains(msgs[i], "(finish)"):
			rebased = append(rebased, all[i])
		}
	}
	return all, made, rebased, nil
}

// hasOwnCommit reports whether ref's reflog records a commit made on it that it still contains, or, after
// a rebase has replaced it, the rebased result. A rebase alone proves nothing: an empty branch rebases too.
func hasOwnCommit(dir, ref string) (bool, error) {
	_, made, rebased, err := reflog(dir, ref)
	if len(made) == 0 {
		return false, err
	}
	for _, hash := range append(made, rebased...) {
		if own, err := isAncestor(dir, hash, ref); own || err != nil {
			return own, err
		}
	}
	return false, err
}

// tree returns ref's tree id. It comes from the commit, so a partial clone needs no tree object for it.
func tree(dir, ref string) (string, error) {
	return Run(dir, "--no-replace-objects", "log", "-1", "--no-show-signature", "--format=%T", ref, "--")
}

// mergedByContent reports whether merging ref into target would change nothing: its work got there
// under other commits.
func mergedByContent(dir, ref, target string) (bool, string, error) {
	base, err := Run(dir, "--no-replace-objects", "merge-base", target, ref)
	if exitCode(err) == 1 { // unrelated histories
		return false, cantCheckSquash, nil
	} else if err != nil {
		return false, "", err
	}
	base, _, _ = strings.Cut(base, "\n")
	var trees [3]string
	for i, r := range []string{base, ref, target} {
		if trees[i], err = tree(dir, r); err != nil {
			return false, "", err
		}
	}
	if trees[0] == trees[1] {
		return false, "no net changes", nil
	}
	common, err := CommonDir(dir)
	if err != nil {
		return false, "", err
	}
	// The one attributes source that can't be switched off below; a merge driver named there could hide changes.
	attrs, err := os.ReadFile(filepath.Join(common, "info", "attributes"))
	if err != nil && !os.IsNotExist(err) || strings.Contains(string(attrs), "merge") {
		return false, cantCheckSquash, nil
	}
	tmp, err := os.MkdirTemp("", "treenv-objects-")
	if err != nil {
		return false, "", err
	}
	defer os.RemoveAll(tmp)
	empty, err := Run(dir, "hash-object", "-t", "tree", "--stdin") // not a constant: SHA-256 repositories
	if err != nil {
		return false, "", err
	}
	var args []string
	if promisor, _ := Run(dir, "config", "--get-regexp", `^remote\..*\.promisor$`); promisor != "" {
		args = append(args, "--no-lazy-fetch") // git before 2.45 fails on it, which is the safe answer
	}
	args = append(args, "--no-replace-objects", "--attr-source="+empty, "-c", "core.attributesFile=/dev/null",
		"-c", "merge.default=text", "merge-tree", "--write-tree", target, ref)
	// Quoted: the list is split on ":" (";" on Windows), which a path can hold.
	objects := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(filepath.ToSlash(filepath.Join(common, "objects")))
	out, err := runEnv(dir, []string{"GIT_ATTR_NOSYSTEM=1", "GIT_OBJECT_DIRECTORY=" + tmp,
		`GIT_ALTERNATE_OBJECT_DIRECTORIES="` + objects + `"`}, args...)
	switch {
	case err == nil && strings.TrimSpace(out) == trees[2]:
		return true, "merged by squash or rebase", nil
	case err == nil, exitCode(err) == 1: // another tree, or a conflict
		return false, "not merged", nil
	}
	return false, cantCheckSquash, nil
}
