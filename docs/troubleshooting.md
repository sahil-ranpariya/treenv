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

## no free slot (max 500)

Remove worktrees you no longer need with `treenv rm`. Slots of deleted folders are freed on the next `up`.

## another treenv is running

Another command is updating the slot registry. Wait a moment and retry. A lock left by a crashed run is cleared automatically after 30 seconds.

## I changed skip_keys but the value didn't go back

`skip_keys` freezes a key at its current value. Edit the value by hand to the one you want.

Still stuck? [Open an issue](https://github.com/sahil-ranpariya/treenv/issues/new/choose) or ask in [Discussions](https://github.com/sahil-ranpariya/treenv/discussions).
