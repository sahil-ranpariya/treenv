# treenv

Give every git worktree its own runtime.

> **Status: in development.** Nothing here works yet. This README describes what v1 will do. Watch the repo to follow along.

## The problem

Git worktrees let you, or several AI coding agents, work on many branches at once. They isolate the code, but not what it runs on:

- Every worktree's dev server wants port 3000. Every `docker compose up` fights over the same containers, ports and database.
- `.env` files are gitignored, so new worktrees start without them.
- Each worktree needs its dependencies installed before anything runs.

## What treenv will do

Run `treenv up` in any worktree, however it was created, and it will:

- **Copy your `.env` files** from the main checkout, at any depth (including each app in a monorepo).
- **Give the worktree its own ports.** Each worktree gets a numbered slot, and every port setting treenv owns moves by slot × 100 (`PORT=3000` becomes `3100`). That includes hard-coded Docker Compose host ports and `localhost` URLs such as `DATABASE_URL`.
- **Give it its own Docker Compose project**, so containers, volumes and databases never collide.
- **Install dependencies** from each lockfile it finds (`npm ci`, `pnpm install`, `uv sync` and others).

## Planned commands

```sh
treenv new feature/login   # create a worktree next to the repo, then set it up
treenv up                  # set up the current worktree (safe to re-run)
treenv down                # stop its containers; keeps its data and ports
treenv rm feature/login    # tear down and remove; refuses if there's uncommitted work
treenv ls                  # every worktree with its ports and Compose projects
treenv init                # print hook snippets for the tools this repo uses
```

## Built to work with your tools

treenv doesn't replace your worktree manager. It is the setup step any of them can call. `treenv init` prints the snippets below for the tools it finds in your repo (it never writes anything). With plain `git worktree add`, run `treenv up` inside the new worktree.

**Claude Code** (`.claude/settings.json`; the hook replaces Claude's own worktree creation; remove with `treenv rm <branch>`)

```json
{
  "hooks": {
    "WorktreeCreate": [
      { "hooks": [{ "type": "command", "command": "treenv new --stdin-json" }] }
    ]
  }
}
```

The hook prints the new worktree's path as its last line of stdout, which is what Claude Code reads. Command hooks time out after 600 seconds by default, enough for most installs; raise `timeout` on the hook if yours is slower.

If Claude Code removes a worktree itself (there is no `WorktreeRemove` hook), the next `treenv up` in any worktree frees its ports and stops its containers. Use `treenv rm <branch>` to also delete its volumes.

**Cursor** (`.cursor/worktrees.json`)

```json
{
  "setup-worktree": ["treenv up"]
}
```

**Codex** (unverified — check https://learn.chatgpt.com/docs/environments/local-environment: the docs name no config file, so paste this as the local environment's setup script in the Codex app settings)

```
treenv up
```

**worktrunk** (`.config/wt.toml`)

```toml
pre-start = "treenv up"
```

**gtr** (`.gtrconfig`; then run `git gtr trust`)

```ini
[hooks]
    postCreate = treenv up
```

## Design principles

- **Zero config for the common case.** An optional `.treenv.toml` covers the rest.
- **Real installs, not symlinks.** Symlinked `node_modules` can break tools like Vite and pnpm, so each worktree gets its own.
- **Never edits a committed file.** Overrides for a committed env file go in its `.local` sibling. Files treenv creates are hidden from `git status`.
- **Never deletes uncommitted work.** Removal only goes through `git worktree remove`.
- **Mac, Linux and Windows**, from a single Go binary.

## Install

Not released yet. Once v0.1.0 is tagged, these will work:

```sh
# Homebrew (macOS)
brew install sahil-ranpariya/tap/treenv

# Scoop (Windows)
scoop bucket add sahil-ranpariya https://github.com/sahil-ranpariya/scoop-bucket
scoop install treenv

# Go
go install github.com/sahil-ranpariya/treenv/cmd/treenv@latest
```

The binary is not signed or notarized yet. If macOS blocks it, allow it in System Settings > Privacy & Security, or run `xattr -dr com.apple.quarantine "$(brew --prefix)/bin/treenv"`.

Linux: use the GitHub Releases archive or `go install`.

Or download a binary from [GitHub Releases](https://github.com/sahil-ranpariya/treenv/releases).

## Design

The full v1 design is in [docs/superpowers/specs/2026-12-08-treenv-design.md](docs/superpowers/specs/2026-12-08-treenv-design.md).

## License

[MIT](LICENSE)
