---
title: Troubleshooting
description: Fixes for treenv messages about ports already in use, missing or old Docker Compose, tracked .env files, uncommitted changes and locked worktrees.
---

treenv's errors and warnings start with `treenv:`. You can run `treenv up` again at any time. It rewrites the port keys it manages, plus `COMPOSE_FILE`, `COMPOSE_PROJECT_NAME` and `TREENV_*`, so a hand edit to one of those is lost. To keep a hand-set port, add its key to `skip_keys` in that worktree's `.treenv.toml`.

## port 3100 is already in use

Something already listens on a port this worktree was given, often a dev server you started earlier. treenv never kills processes. Find it with `lsof -i :3100` or `ss -ltnp` and stop it yourself, or ignore the warning if it's this worktree's own server. `up` checks only on a worktree's first run. `down` and `rm` also warn about ports still in use.

## docker compose not found

Docker isn't installed or isn't on your `PATH`. Everything else still ran. Install Docker with the Compose plugin and run `treenv up` again.

## docker compose 2.24 or newer is required

treenv's Compose override needs Compose 2.24. Update Docker Desktop or the `docker-compose-plugin` package.

## .env is tracked; skipping Compose isolation

Compose only reads a folder's `.env`, and treenv never edits committed files. In your main checkout, run `git rm --cached <dir>/.env`, add it to `.gitignore` and commit both. Merge that commit into the worktree's branch, then run `treenv up` there.

**Save the file's values first:** merging or pulling that commit deletes `.env` in other worktrees and clones.

## … is committed; overrides written to ….local

This is expected. Vite, Next.js, dotenv-flow and Rails with `dotenv-rails` load `.local` files automatically. With plain `dotenv`, load the `.local` file too. For a committed `.envrc`, add `source_env_if_exists .envrc.local`.

## `… has uncommitted changes; use --force to remove anyway`

`treenv rm` counts uncommitted and untracked files, so work isn't lost by accident. Commit, stash or move what you need. Use `--force` only to throw the changes away.

## A dependency is broken but the install is skipped

From v0.2.0, treenv skips an install when the lockfile is unchanged and the output folder exists. It can't tell that a package inside is broken, or that you changed your Node or Ruby version. Run `treenv up --reinstall`.

## refusing to remove the source worktree

That is the source worktree: the one with your default branch checked out, or else your main checkout. treenv copies from it and never removes it.

## Containers stopped, but git refused to remove the worktree

treenv keeps the volumes and slot, so nothing is lost.

- **Locked worktree:** run `git worktree unlock <path>`, then `treenv rm` again.
- **Worktree with submodules:** git only removes it with `treenv rm --force <branch>`. That discards uncommitted changes, inside submodules too, so commit and push them first.

## compose project … is already used by …; using …

Another worktree already has that Compose project, usually one you moved away from this path with `git worktree move`. treenv gives this worktree a new project and slot, so its containers and volumes start empty, and the other worktree keeps its data and ports.

## COMPOSE_PROJECT_NAME in .env changed from … to …

Your worktree's `.env` named a different Compose project from the one treenv uses for this worktree, so treenv rewrote it. The new project doesn't share the old one's volumes, so a database you filled under the old name isn't in it. Nothing is deleted. List the old volumes with `docker volume ls --filter label=com.docker.compose.project=<old name>`.

## keeping the volumes of Compose project …

Another worktree uses the same Compose project, or treenv couldn't read another worktree's records to make sure it doesn't. `treenv rm` removed the worktree but left that project's containers and volumes alone. Once nothing uses them, remove them:

```sh
docker compose -p <project> down
docker volume rm $(docker volume ls -q --filter label=com.docker.compose.project=<project>)
```

## treenv prune skips a worktree

A worktree goes only if treenv can show that nothing is lost. Each `skip` line says what stopped it:

| Reason | What to do |
|---|---|
| `not merged` | Its work isn't in the default branch, here or on `origin`. Run `git fetch --prune` first: `prune` never fetches. A squash merge also looks unmerged if it was edited while merging, or if the same or neighbouring lines changed since. If you know it was merged, use `treenv rm`. |
| `no commits of its own (or its reflog expired)` | A new branch looks exactly like a merged one. So does a branch merged more than 90 days ago, since git has dropped its history by then, and one you rebased and then merged by fast-forward or merge commit. If you know it was merged, use `treenv rm`. |
| `no net changes` | Its commits cancel out, so nothing shows whether it was merged. |
| `can't check for a squash or rebase merge` | Needs git 2.43. Also shown when `.git/info/attributes` sets a merge driver, or a partial clone lacks the files. |
| `can't tell the default branch` | Run `git remote set-head origin --auto`. |
| `files that may be the only copy` | The files listed are ignored by git and aren't a dependency or cache folder, an env or Compose file treenv wrote and nobody changed, or the same as in your main checkout. A file `.worktreeinclude` copied is listed once your main checkout's version differs or is gone. Move what you need, delete the rest, and run it again. |
| `uncommitted changes`, `a git operation is in progress`, `detached HEAD` | Commit, finish or switch first. |
| `commits that only its own reflog still holds` | You committed there on a detached HEAD, or on a branch you deleted since. Find them with `git reflog` in the worktree and keep what you need with `git branch <name> <commit>`. |
| `git is told to ignore changes…`, `tracked files go through a git filter…`, `has refs of its own`, `has submodules` | git itself can't show that nothing would be lost (git-crypt and nbstripout are such filters). Check by hand. |
| `holds another git repository`, `… is a mount`, `… is on another disk`, `its path goes through a symlink…` | git would delete what is in there too. |
| `no permission to delete what is in …` | Often a folder a container wrote as root. Take it back with `sudo chown -R "$USER" <folder>`. |
| `you are in it`, `in use by process …`, `something is listening on its port …`, `treenv up is working on it` | Leave or stop it first. |
| `its containers are running` | Run `treenv down <path>` first. |
| `its containers couldn't be removed` | See the warning above it, remove them with `docker rm`, and run it again. If the skip names unnamed volumes, note them down: with the container gone, nothing else says where they came from. |
| `Compose project … was started in it` | Containers were started there under a name treenv doesn't manage, for example because `.env` is committed. Run the command it prints; it keeps the volumes. |
| `can't check for running containers` | Start Docker. |
| `shared Compose project …` | Another worktree uses the same containers and volumes. |
| `locked` | Run `git worktree unlock <path>`. |
| `its folder or .git file is missing` | Run `git worktree repair <path>` if you moved it, or `git worktree prune` if you deleted it. |

Worktrees set up by treenv before v0.4.0 are mostly skipped, because nothing recorded which files treenv wrote in them. Remove those with `treenv rm`.

## partially removed: delete … by hand

git stopped half-way through `treenv prune`, usually at a file it may not delete, and no longer lists the worktree. Your branch and volumes are safe. Check what is left in the folder, then delete it.

## no free slot (max 500)

Remove worktrees you no longer need with `treenv rm`. Slots of deleted folders are freed on the next `up`.

## another treenv is running

Another command is updating the slot registry. Wait a moment and retry. A lock left by a crashed run is cleared automatically after 30 seconds.

## I changed skip_keys but the value didn't go back

`skip_keys` freezes a key at its current value. Edit the value by hand to the one you want.

Still stuck? [Open an issue](https://github.com/sahil-ranpariya/treenv/issues/new/choose) or ask in [Discussions](https://github.com/sahil-ranpariya/treenv/discussions).
