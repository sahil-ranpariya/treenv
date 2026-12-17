---
title: treenv and other git worktree tools
nav_title: Compare
description: What treenv adds to git worktrees, what it does not do, and how it fits next to port, worktrunk, git-worktree-runner (gtr) and gwq.
---

A git worktree isolates your **code**. It does not isolate what the code **runs on**. treenv is built for that gap, and this page says what it adds, where it stops, and how it sits next to other worktree tools.

## What treenv adds

For any worktree, however it was created, `treenv up` does these in one step:

- **Ports.** Gives the worktree a numbered slot on your machine and shifts every port treenv owns by `slot × 100`, in the env files it copies. A worktree keeps its slot until `treenv rm`.
- **Env files.** Copies your git-ignored `.env` files into the new worktree, plus any extra files listed in `.worktreeinclude`. Copies listed in `.worktreeinclude` are not port-shifted.
- **Docker Compose.** Gives each Compose folder its own project name and moves its host ports, so plain `docker compose up` works in every worktree at once, each with its own database volume. Without Docker, this step is skipped with a warning.
- **Dependencies.** Runs the install for each lockfile it finds (npm, pnpm, yarn, bun, uv, poetry, pipenv, bundler, composer) and skips installs whose lockfile has not changed.
- **Faster `node_modules`.** From v0.3.0, a new worktree can get a copy-on-write clone of the main checkout's `node_modules` instead of a fresh install. This works on APFS, Btrfs and XFS, for `npm ci`, Yarn classic and `bun install`, when the lockfile matches and no install scripts need to run. Everywhere else treenv installs as usual.
- **Cleanup.** `treenv rm` stops the worktree's containers, deletes its volumes, removes the worktree and frees the slot. From v0.4.0, `treenv prune` removes the worktrees whose branch is merged, but skips any that hold a file that may be the only copy, such as a local database, and keeps their volumes.
- **One binary for macOS, Linux and Windows,** with no config needed for the common case.

## What treenv does not do

- It does not see a port hard-coded in your source code. Move it to an env file.
- Ports and Compose projects do not help with a Redis, queue or bucket that every worktree shares. treenv writes `TREENV_SLOT` and `TREENV_NAME` so your own setup can tell worktrees apart.
- It gives no branch hostnames. Each worktree is reached by its shifted port.
- It has no merge workflow, editor launcher or interactive picker.
- `treenv rm` deletes the worktree's Docker volumes and ignored files, by design.

## Next to other tools

These projects solve neighbouring problems. This is a one-line summary of each, taken from its own README on 2026-12-16. Read their pages for what they do today.

- **[worktrunk](https://github.com/max-sixty/worktrunk):** a CLI for managing worktrees for parallel AI agent workflows, with hooks and a merge workflow.
- **[git-worktree-runner (gtr)](https://github.com/coderabbitai/git-worktree-runner):** a worktree manager with editor and AI tool integration, config copying and hooks.
- **[gwq](https://github.com/d-kuro/gwq):** a worktree manager with a fuzzy finder, file copying and tmux support.
- **[port](https://github.com/jdtzmn/port):** runs Docker Compose services in parallel worktrees and routes each branch to its own local domain.

treenv works on a worktree made by any of them, or by Claude Code, Cursor, Codex or plain `git worktree`. Create the worktree your usual way, then run `treenv up` in it.

## Try treenv

```console
$ brew install sahil-ranpariya/tap/treenv
$ treenv new feature/login
```

See [Install](install/) and [Quick start](quick-start/).
