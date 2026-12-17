package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/sahil-ranpariya/treenv/internal/config"
	"github.com/sahil-ranpariya/treenv/internal/envfile"
)

// writeWorktreeVars names the worktree to services outside Compose (Redis keys, queues): TREENV_SLOT and
// TREENV_NAME in the root .env, or in .env.local when .env is committed. A missing .env is not created:
// setup scripts often copy .env.example only when there is none.
func writeWorktreeVars(env Env, files *written, target string, tracked []string, cfg config.Config, slot int, name string) error {
	vars := slices.DeleteFunc([][2]string{{"TREENV_SLOT", strconv.Itoa(slot)}, {"TREENV_NAME", name}},
		func(v [2]string) bool { return slices.Contains(cfg.Ports.SkipKeys, v[0]) })
	rel := ".env"
	if slices.Contains(tracked, rel) {
		rel = ".env.local"
	}
	if len(vars) == 0 {
		return nil
	}
	if slices.Contains(tracked, rel) {
		warnf(env, "%s is committed; TREENV_SLOT and TREENV_NAME not written", rel)
		return nil
	}
	p := filepath.Join(target, rel)
	fi, err := os.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if rel == ".env" {
			return nil
		}
	case err != nil:
		return err
	case fi.IsDir(): // a virtualenv named .env
		return nil
	case !fi.Mode().IsRegular():
		warnf(env, "%s is not a regular file; TREENV_SLOT and TREENV_NAME not written", rel)
		return nil
	}
	data, err := readOptional(p)
	if err != nil {
		return err
	}
	f := envfile.Parse(data)
	for _, v := range vars {
		f.Set(v[0], v[1])
	}
	err = writeChanged(files, target, rel, f.Bytes())
	// Two optional variables are no reason to fail `up`: a file git would show, or a read-only .env.
	if errors.Is(err, errVisible) || errors.Is(err, fs.ErrPermission) {
		warnf(env, "%v; TREENV_SLOT and TREENV_NAME not written", err)
		return nil
	}
	return err
}
