# treenv

Give every git worktree its own runtime.

> **Status: pre-release.** treenv works today when built from source (`go install …@latest` or `go build`), but it isn't tagged or released yet, so there are no binaries, Homebrew or Scoop packages. Expect rough edges and please report them.

## The problem

Git worktrees let you, or several AI coding agents, work on many branches at once. They isolate the code, but not what it runs on:

- Every worktree's dev server wants port 3000. Every `docker compose up` fights over the same containers, ports and database.
- `.env` files are gitignored, so new worktrees start without them.
- Each worktree needs its dependencies installed before anything runs.

## What treenv does

Run `treenv up` in any worktree, however it was created. It:

- **Copies your env files.** Every gitignored `.env`, `.env.*` and `.envrc` in the source worktree, at any depth (each app in a monorepo too), is copied if the worktree doesn't have it yet. Templates (`.example`, `.sample`, `.template`, `.dist`) are skipped.
- **Moves the worktree's ports.** Each worktree gets a numbered slot on this machine, and every port treenv owns (see below) becomes its base + slot × 100: `PORT=3000` becomes `3100` in slot 1 and `3200` in slot 2. That includes hard-coded Docker Compose host ports and `localhost` URLs such as `DATABASE_URL`. A worktree keeps its slot until `treenv rm` or until its folder is deleted.
- **Gives each Compose folder its own project**, so each worktree gets its own containers, networks and volumes (and so its own database).
- **Installs dependencies** for each tracked lockfile, in its own folder (`npm ci`, `pnpm install --frozen-lockfile`, `uv sync --frozen` and others). Go and Cargo are skipped because their caches are already shared.

The **source worktree** is the one on the default branch (`origin/HEAD`, else `main` or `master`), or else the first non-bare one. Env files and base ports come from it, and it keeps the original ports. Running `treenv up` there only installs dependencies.

Slots keep treenv worktrees from colliding with each other. If something else already listens on an assigned port, treenv warns; it never kills anything. A port hard-coded in your app's source isn't seen, so move it to an env file.

## Commands

```sh
treenv new feature/login   # create a worktree in ../<repo>.treenv/feature-login, then run up
treenv up                  # set up the current worktree (safe to re-run)
treenv down                # stop its containers; keeps volumes, ports and env files
treenv rm feature/login    # stop containers, git worktree remove, then delete volumes and free the slot
treenv ls                  # this repo's worktrees with slot, ports and Compose projects
treenv init                # print hook snippets for the tools this repo uses
```

`treenv rm` refuses the source worktree, and refuses uncommitted or untracked changes unless you pass `--force`. Volumes are deleted and the slot freed only after `git worktree remove` succeeds; if git refuses (a locked worktree, for example), the containers are stopped but the data and slot are kept. The branch is never deleted.

## Requirements

- git 2.31 or newer.
- Docker Compose 2.24 or newer, only if the repo has a compose file. Without Docker, treenv skips Compose isolation with a warning and does everything else.
- The package managers for your lockfiles. A missing one is skipped with a warning.
- macOS, Linux or Windows.

## Which ports treenv owns

- **`*PORT` keys** in env files: `PORT`, or any name ending in `_PORT` (`DB_PORT`, not `SUPPORT`), whose value is a port number. Only when the matching `*_HOST` key (`DB_HOST` for `DB_PORT`) is absent, empty, `localhost`, `127.0.0.1` or `0.0.0.0`. So `SMTP_PORT=587` with `SMTP_HOST=smtp.sendgrid.net` is left alone.
- **Keys listed in `extra_keys`** in `.treenv.toml`, whatever their name.
- **Compose host ports:** every published host port in each tracked `compose.y(a)ml` or `docker-compose.y(a)ml`. treenv writes a hidden `.treenv.compose.yaml` override and sets `COMPOSE_PROJECT_NAME` and `COMPOSE_FILE` in that folder's `.env`, so plain `docker compose up` picks it up.
- **Local URLs:** in any env value, a `localhost`, `127.0.0.1` or `0.0.0.0` URL whose port is one of the base ports above moves with it (`postgres://…@localhost:5432/db` becomes `…:5532/db`). Other hosts are untouched.

Base values always come from the source worktree. Owned keys are recalculated on every `up`, so a hand edit to one is overwritten; to pin a value, list its key in `skip_keys`. Besides those keys, treenv only writes the URL ports above and the two `COMPOSE_*` keys, and it leaves a URL you've edited by hand alone.

Where values go:

- Keys that already exist are rewritten in place. Missing keys go in a block between `# >>> treenv` and `# <<< treenv`.
- A committed env file is never modified. Its overrides go in its `.local` sibling (`.env.development` → `.env.development.local`), the convention Vite, Next.js, dotenv-flow and Rails follow. Apps that load the file with plain `dotenv`, or a `.envrc` without `source_env_if_exists .envrc.local`, won't see them; treenv warns.
- Files treenv creates are hidden from `git status` through `.git/info/exclude`.

## Configuration

Optional. Commit a `.treenv.toml` at the repo root. This is the whole schema:

```toml
[ports]
extra_keys = ["VITE_HMR"]   # also shift these keys
skip_keys  = ["DB_PORT"]    # never shift these keys: the way to pin a value

[install]
commands = [["pnpm", "install"]]   # replaces lockfile detection; runs at the worktree root. [] turns installs off
```

Unknown keys are an error, so a typo fails loudly.

## Hooks for your tools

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

Claude Code also has a `WorktreeRemove` hook, but treenv doesn't ship a snippet for it. If Claude Code removes a worktree itself, the next `treenv up` or `treenv new` in another worktree frees its slot and, if Docker is available, stops its containers, keeping its volumes. (`treenv up` in the main checkout skips this cleanup.) To delete the volumes too, remove the worktree with `treenv rm <branch>` instead.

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

- **Zero config for the common case.** `.treenv.toml` covers the rest.
- **Real installs, not symlinks.** Symlinked `node_modules` can break tools like Vite and pnpm, so each worktree gets its own.
- **Never edits a committed file.** Overrides for one go in its `.local` sibling.
- **Never deletes files itself.** Removal only goes through `git worktree remove`, and `treenv rm` refuses uncommitted work unless you pass `--force`.
- **Mac, Linux and Windows**, from a single Go binary.

## Install

Today, build from source with Go 1.24 or newer:

```sh
go install github.com/sahil-ranpariya/treenv/cmd/treenv@latest
```

Or clone the repo and run `go build ./cmd/treenv`.

After the first release (v0.1.0), these will also work:

```sh
# Homebrew (macOS)
brew install sahil-ranpariya/tap/treenv

# Scoop (Windows)
scoop bucket add sahil-ranpariya https://github.com/sahil-ranpariya/scoop-bucket
scoop install treenv
```

Linux and other platforms: download an archive from [GitHub Releases](https://github.com/sahil-ranpariya/treenv/releases).

The released binaries won't be signed or notarized at first. If macOS blocks it, allow it in System Settings > Privacy & Security, or run `xattr -dr com.apple.quarantine "$(brew --prefix)/bin/treenv"`.

## Design

The full v1 design is in [docs/superpowers/specs/2026-12-08-treenv-design.md](docs/superpowers/specs/2026-12-08-treenv-design.md).

## License

[MIT](LICENSE)
