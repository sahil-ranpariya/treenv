<p align="center">
  <img src="https://raw.githubusercontent.com/sahil-ranpariya/treenv/main/docs/assets/banner.svg" alt="treenv: give every git worktree its own runtime" width="820">
</p>

<p align="center">
  <a href="https://www.npmjs.com/package/treenv"><img src="https://img.shields.io/npm/v/treenv?label=npm" alt="npm version"></a>
  <a href="https://github.com/sahil-ranpariya/treenv/actions/workflows/ci.yml"><img src="https://github.com/sahil-ranpariya/treenv/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/sahil-ranpariya/treenv/blob/main/LICENSE"><img src="https://img.shields.io/npm/l/treenv" alt="MIT license"></a>
</p>

<p align="center">
  Single static binary · npm provenance · SHA-256 checksums · tested on Linux, macOS and Windows<br>
  Never edits a committed file, never deletes your files, never kills a process
</p>

**Run every branch of your app at the same time.** Git worktrees isolate your code, but not what it runs on: every checkout wants port 3000, the same Docker database, and a `.env` that git never copied. `treenv` gives each worktree its own **ports**, **env files**, **Docker Compose project** and **installed dependencies**, so several branches, or several AI coding agents, run side by side without colliding.

<p align="center">
  <img src="https://raw.githubusercontent.com/sahil-ranpariya/treenv/main/docs/assets/hero.gif" alt="treenv new creates feat/login and feat/search; the same app then runs in all three folders at once, answering on ports 3000, 3100 and 3200">
</p>

## What you get

| | `main` (your checkout) | `feature/login` | `feature/search` |
|---|---|---|---|
| `.env` and `.worktreeinclude` files | yours | copied | copied |
| `PORT` | 3000 | **3100** | **3200** |
| Postgres (Compose) | 5432 | **5532**, own volume | **5632**, own volume |
| `DATABASE_URL` | `…localhost:5432/app` | `…localhost:5532/app` | `…localhost:5632/app` |
| `node_modules` & co. | installed | installed | installed |

- **No config needed** for the common case. An optional `.treenv.toml` covers the rest.
- **Works with your tools:** Claude Code, Cursor, Codex, worktrunk, gtr or plain `git worktree add`.
- **Safe by default:** never edits a committed file, never deletes your files, never kills a process.
- **One native binary** for macOS, Linux and Windows (x64 and arm64).

## Install

```sh
npm install -g treenv
treenv --version
```

You need **git 2.31+**. **Docker Compose 2.24+** is needed only if your repo has a compose file; without it, treenv skips Compose isolation with a warning and does everything else. Not using npm? `brew install sahil-ranpariya/tap/treenv` installs the same binary.

To try it without installing, run this inside any git repo. It prints the hook config for the tools it finds and **writes nothing**:

```sh
npx treenv@latest init
```

## Quick start

**1. Create a worktree** from your main checkout:

```console
$ cd ~/code/myapp
$ treenv new feature/login
slot 1 (+100)
.env DB_PORT=5532
.env PORT=3100
/home/you/code/myapp.treenv/feature-login
```

treenv creates the worktree next to your repo, copies your gitignored env files, gives it a free **slot** (slot *n* shifts its ports by *n* × 100) and installs dependencies from your lockfiles. The last line is always the new path.

**2. Work in it as usual.** Its env files already point at its own ports:

```console
$ cd ../myapp.treenv/feature-login
$ cat .env
PORT=3100
DB_PORT=5532
DATABASE_URL=postgres://app:app@localhost:5532/app
STRIPE_KEY=sk_test_123

# >>> treenv
TREENV_SLOT=1
TREENV_NAME=feature-login
# <<< treenv
$ npm run dev        # listens on 3100 while main keeps 3000
```

`git status` stays clean: the files treenv creates are hidden through `.git/info/exclude`.

**3. See every worktree, and clean up when you're done:**

```console
$ treenv ls
/home/you/code/myapp                        main            source  -                                              -
/home/you/code/myapp.treenv/feature-login   feature/login   slot 1  DB_PORT=5532 down, http://localhost:3100 live  -
/home/you/code/myapp.treenv/feature-search  feature/search  slot 2  DB_PORT=5632 down, http://localhost:3200 down  -

$ treenv rm feature/login
```

`treenv rm` stops the worktree's containers, removes it with `git worktree remove` (deleting its ignored files too, such as an edited `.env`), then deletes its Compose volumes (its database data) and frees its slot. It keeps the branch, and refuses your main checkout or a worktree with uncommitted changes.

Already have a worktree, or another tool made it? Run **`treenv up`** inside it. It's safe to run again (it resets the ports it manages), and skips installs whose lockfile hasn't changed, so you can put it in a `"predev"` script.

## Commands

| Command | What it does |
|---|---|
| `treenv new <branch> [--base <ref>]` | Creates a worktree in `../<repo>.treenv/<branch-slug>` and sets it up. Uses the local branch if it exists, else tracks `origin/<branch>`, else creates it from `--base` (default `HEAD`). |
| `treenv up [--reinstall] [path]` | Sets up an existing worktree, however it was created. `--reinstall` installs even if the lockfile is unchanged. |
| `treenv down [path]` | Stops the worktree's Compose containers. Keeps its volumes, slot and env files. |
| `treenv rm [--force] <branch\|path>` | Stops containers, removes the worktree, deletes its volumes, frees its slot. `--force` removes it even with uncommitted changes. |
| `treenv prune [--yes]` | Lists worktrees whose branch is merged and that hold nothing you could lose; `--yes` removes them. Keeps branches and volumes. |
| `treenv ls [--json]` | Lists this repo's worktrees with their slots, URLs and ports (`live` or `down`) and Compose projects. |
| `treenv init` | Prints the hook config for the tools it finds in your repo. Writes nothing. |

## Other local files and shared services

- A [`.worktreeinclude`](https://github.com/sahil-ranpariya/treenv#more-ignored-files-worktreeinclude) in your main checkout names more ignored files to copy (`.npmrc`, local configs).
- Each worktree's root `.env` gets `TREENV_SLOT` and `TREENV_NAME`, to prefix Redis keys or queues that all worktrees share: [details](https://github.com/sahil-ranpariya/treenv#treenv_slot-and-treenv_name).

## A database per worktree

If your repo has a compose file, each worktree gets its own Compose project and shifted host ports. Plain `docker compose up` then works in every worktree at once, each with its own Compose project. A fixed `container_name:` stops a second worktree from starting (Docker reports a name conflict), and a volume with a fixed `name:` or `external: true` is shared between worktrees. `treenv down` removes a worktree's containers and keeps its volumes.

<p align="center">
  <img src="https://raw.githubusercontent.com/sahil-ranpariya/treenv/main/docs/assets/compose.gif" alt="docker compose up in the main checkout and in feat/login runs two Postgres containers on 5432 and 5532; treenv down then stops the worktree's one">
</p>

## Use it with AI coding agents

Run `treenv init` in your repo to print the hook for each tool it detects. For Claude Code, add this to `.claude/settings.json`, and every worktree Claude creates comes from `treenv new`, with its own ports:

```json
{
  "hooks": {
    "WorktreeCreate": [
      { "hooks": [{ "type": "command", "command": "treenv new --stdin-json" }] }
    ]
  }
}
```

Cursor, Codex, worktrunk and gtr hooks run `treenv up` instead. All snippets, plus copy-paste prompts that let your agent set up and manage treenv for you, are in the [full README](https://github.com/sahil-ranpariya/treenv#use-it-with-your-ai-coding-tool).

<p align="center">
  <img src="https://raw.githubusercontent.com/sahil-ranpariya/treenv/main/docs/assets/agents.gif" alt="treenv init prints the Claude Code hook; the hook's treenv new --stdin-json prints the new worktree's path last; treenv up sets up a worktree made with git worktree add">
</p>

## Which ports it changes

treenv only shifts ports it can prove are local:

- `PORT` and `*_PORT` keys, unless the matching `*_HOST` points somewhere else;
- published host ports in your tracked compose files;
- `localhost` URLs on those ports, such as `DATABASE_URL`;
- any key you list in `.treenv.toml`.

Remote services (`SMTP_HOST=smtp.sendgrid.net`) are left alone. A committed env file is never edited: its overrides go in a `.local` sibling (`.env.development.local`). Ports hard-coded in your source code can't be seen, so move them to an env file.

## Configuration

Optional. Commit a `.treenv.toml` at the repo root:

```toml
[ports]
extra_keys = ["VITE_HMR"]   # also shift these keys
skip_keys  = ["DB_PORT"]    # never shift these keys

[install]
commands = [["pnpm", "install"]]   # replaces lockfile detection; [] turns installs off
```

## About this package

This package bundles the native treenv binaries for macOS, Linux and Windows (x64 and arm64), taken from the [GitHub release](https://github.com/sahil-ranpariya/treenv/releases) and checked against its checksums, behind a small Node 18+ launcher. It has no dependencies and no install scripts.

## Learn more

[Documentation](https://sahil-ranpariya.github.io/treenv/) · [How it works](https://github.com/sahil-ranpariya/treenv#how-it-works) · [Hooks for every tool](https://github.com/sahil-ranpariya/treenv#hooks-for-your-tools) · [AI prompts](https://github.com/sahil-ranpariya/treenv#ai-prompts) · [Troubleshooting](https://github.com/sahil-ranpariya/treenv#troubleshooting) · [Report an issue](https://github.com/sahil-ranpariya/treenv/issues)

Using treenv? [Show your setup in Discussions](https://github.com/sahil-ranpariya/treenv/discussions).

MIT licensed.
