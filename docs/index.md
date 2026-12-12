---
title: A dev environment for every git worktree
description: treenv gives each git worktree its own ports, .env files, Docker Compose project and dependencies, so branches and AI coding agents run side by side.
---

Git worktrees let you check out several branches at once. They don't give you a way to **run** them all: the second dev server finds port 3000 taken, the second `docker compose up` collides with the first database, and the new folder has no `.env` because git never tracked it.

treenv is a small command-line tool that sets all of that up for each worktree.

![One app running from three worktrees at once, on ports 3000, 3100 and 3200]({{ '/assets/hero.gif' | relative_url }})

## What each worktree gets

- **Its own ports.** Every worktree takes a numbered slot, which moves its ports by 100, 200, 300 and so on.
- **Its own env files.** Your gitignored `.env` files are copied in and rewritten to those ports.
- **Its own containers and data.** A separate Docker Compose project with its own volumes, unless your compose file [fixes a name](configuration.md#compose).
- **Installed dependencies,** from the lockfiles in the repo.

## What makes it different

- **It is the setup step, not another worktree manager.** Keep using Claude Code, Cursor, Codex, worktrunk, gtr or plain `git worktree add`, and [call treenv as a hook](hooks.md).
- **It is a single native binary** for macOS, Linux and Windows, with no config needed for the common case.
- **It is careful with your files.** It never edits a committed file, never deletes files itself and never kills a process.

## Try it

Run this inside any git repo. It prints the hook config for your tools and writes nothing:

```sh
npx treenv@latest init
```

Then [install treenv](install.md) and follow the [quick start](quick-start.md). The source is on [GitHub](https://github.com/sahil-ranpariya/treenv), under the MIT license.
