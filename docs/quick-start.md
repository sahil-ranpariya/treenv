---
title: Quick start
description: Create a git worktree with its own ports, copied .env files and installed dependencies, work in it, then remove it safely. A three-step treenv guide.
---

You need [treenv installed](install.md) and a repo with at least one commit.

## 1. Create a worktree

From your main checkout, on your default branch:

```console
$ cd ~/code/myapp
$ treenv new feature/login
slot 1 (+100)
.env DB_PORT=5532
.env PORT=3100
/home/you/code/myapp.treenv/feature-login
```

treenv creates the worktree next to your repo, copies your gitignored env files, takes a free slot, moves the ports and installs dependencies. The last line it prints is the new worktree's path.

## 2. Work in it as usual

Its env files already point at its own ports:

```console
$ cd ../myapp.treenv/feature-login
$ npm run dev        # listens on 3100 while main keeps 3000
$ docker compose up  # its own Compose project
```

Two things in a compose file aren't isolated: a fixed `container_name:` makes the second worktree's `docker compose up` fail with a name conflict, and a volume with a fixed `name:` or `external: true` is shared by every worktree. Remove those to isolate them.

Your app has to read the port from the env file. A port written into the source code can't be moved.

`git status` stays clean, because treenv hides the files it creates through `.git/info/exclude`.

## 3. Look around and clean up

```sh
treenv ls                     # every worktree with its slot and ports
treenv down                   # remove this worktree's containers, keep its volumes
treenv rm feature/login       # remove the worktree
treenv prune                  # list the merged worktrees; add --yes to remove them
```

`treenv rm` stops the containers, removes the worktree with `git worktree remove`, deletes its Compose volumes (with Docker running) and frees its slot. That also deletes the worktree's ignored files, such as an edited `.env` or a local SQLite database. It keeps the branch, and it refuses your main checkout or a worktree with uncommitted changes. A Compose project another worktree also uses keeps its containers and volumes.

`treenv prune` (from v0.4.0) is for cleaning up many at once. It removes only worktrees whose branch is merged and that hold no file that may be the only copy, and it keeps their volumes. Run `git fetch --prune` first. If it skips one, [the reason says why](troubleshooting.md#treenv-prune-skips-a-worktree).

## Already have a worktree?

Run `treenv up` inside it, however it was created. You can run `treenv up` again at any time. It rewrites the port keys it manages, plus `COMPOSE_FILE`, `COMPOSE_PROJECT_NAME` and `TREENV_*`, so a hand edit to one of those is lost. To keep a hand-set port, add its key to `skip_keys` in that worktree's `.treenv.toml`.

From v0.2.0 it skips installs whose lockfile hasn't changed. `treenv up --reinstall` runs them all.

Next: [run treenv automatically from your tool](hooks.md).
