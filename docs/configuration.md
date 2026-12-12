---
title: Configuration and port rules
nav_title: Configuration
description: Which ports treenv moves in .env and Docker Compose files, what it never touches, and every .treenv.toml option for extra keys and install commands.
---

treenv needs no config for the common case. This page covers what it changes and how to adjust it.

## Which ports move

treenv moves these ports. A `*_PORT` key with no matching `*_HOST` key is assumed to be local, so use `skip_keys` if it isn't:

- **`PORT`, `PGPORT` and `*_PORT` keys** whose value is a port number, as long as the matching host key (such as `DB_HOST` for `DB_PORT`) is absent, empty or local.
- **Published host ports** in tracked compose files (see [Compose](#compose)).
- **Local URLs** (`localhost`, `127.0.0.1`, `0.0.0.0`, `::1`, `::`, `host.docker.internal`) on one of those ports, such as `DATABASE_URL`.
- **Keys you list** in `extra_keys`.

Slot *n* adds *n* × 100 to each port.

| In your main `.env` | In slot 1 |
|---|---|
| `PORT=3000` | `PORT=3100` |
| `DB_PORT=5432`, no `DB_HOST` | `DB_PORT=5532` |
| `DATABASE_URL=postgres://…@localhost:5432/app` | `…@localhost:5532/app` |
| `SMTP_PORT=587` with a remote `SMTP_HOST` | unchanged |
| `REDIS_URL=redis://cache.internal:6379` | unchanged |

A committed env file is never edited. Its overrides go in a `.local` sibling, such as `.env.development.local`.

A local URL with no port, such as `postgres://…@localhost/app`, can't be moved. Write the port out.

## Compose

treenv reads tracked files named `compose.yaml`, `compose.yml`, `docker-compose.yaml` or `docker-compose.yml`. It gives each worktree its own project name and moves the published host ports.

A fixed `container_name:` stops a second worktree from starting (Docker reports a name conflict), and a volume with a fixed `name:` or `external: true` is shared between worktrees. Remove those to isolate them. `treenv rm` keeps such shared volumes.

## `.treenv.toml`

Optional. Commit it at the repo root. This is the whole schema, and an unknown key is an error:

```toml
[ports]
extra_keys = ["VITE_HMR"]   # also move these keys
skip_keys  = ["DB_PORT"]    # never move these keys

[install]
commands = [["pnpm", "install"]]   # replaces lockfile detection; [] turns installs off
```

`[ports]` settings are read from the `.treenv.toml` in the worktree being set up. Commit changes on your default branch so new worktrees get them; an existing worktree needs them merged into its branch.

Custom install commands only run when your main checkout's `.treenv.toml` has the same ones, so a branch can't change the command. (Here and in the next section, "main checkout" means the source worktree: the one with your default branch checked out, or else your main checkout.) The command still runs in the branch's checkout, so a script it calls is the branch's version.

## Dependency installs

treenv installs for each tracked lockfile: npm, pnpm, Yarn, Bun, uv, Poetry, Pipenv, Bundler and Composer. Go and Cargo are skipped because their caches are already shared.

Installing runs the branch's own package scripts, so only create worktrees for branches you would run.

## Other ignored files: `.worktreeinclude`

From v0.2.0. For ignored files that aren't env files, such as `.npmrc` or local configs, list them in a `.worktreeinclude` at the root of your **main checkout**, in `.gitignore` syntax:

```gitignore
.npmrc
.claude/settings.local.json
config/*.local.json
```

treenv copies from the *source worktree*: the one with your default branch checked out, or else your main checkout. Keep your main checkout on the default branch.

`treenv up` copies each match that git ignores and the worktree doesn't have yet. It copies regular files up to 64 MiB, never symlinks, and nothing from `node_modules`, `.venv` or `vendor`. Claude Code skips this file when a `WorktreeCreate` hook creates the worktree, so treenv's copy keeps your list working.

## Shared services: `TREENV_SLOT` and `TREENV_NAME`

From v0.2.0, `treenv up` writes these two into each worktree's root `.env` (`.env.local` if `.env` is committed). Use them to keep worktrees apart in a Redis, queue or bucket they all share:

Put these lines in your main checkout's `.env`, with `TREENV_NAME=main` above the first use. treenv rewrites it in place in each worktree:

```sh
TREENV_NAME=main
REDIS_PREFIX=${TREENV_NAME}
```

`TREENV_SLOT` is unique per worktree on your machine. `TREENV_NAME` comes from the branch name, so `feature/x` and `feature-x` get the same one. Without a root `.env` they aren't written, unless treenv creates one for a root compose file.

## Where things live

| What | Where |
|---|---|
| Worktrees made by `treenv new` | `../<repo>.treenv/<branch-slug>` |
| Slot registry on Linux | `~/.config/treenv/` |
| Slot registry on macOS | `~/Library/Application Support/treenv/` |
| Slot registry on Windows | `%AppData%\treenv\` |

Something not working? See [troubleshooting](troubleshooting.md).
