<p align="center">
  <img src="docs/assets/banner.svg" alt="treenv: give every git worktree its own runtime" width="820">
</p>

<p align="center">
  <a href="https://github.com/sahil-ranpariya/treenv/actions/workflows/ci.yml"><img src="https://github.com/sahil-ranpariya/treenv/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/sahil-ranpariya/treenv/releases"><img src="https://img.shields.io/github/v/release/sahil-ranpariya/treenv?label=release" alt="Latest release"></a>
  <a href="https://www.npmjs.com/package/treenv"><img src="https://img.shields.io/npm/v/treenv?label=npm" alt="npm version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/sahil-ranpariya/treenv" alt="MIT license"></a>
</p>

<p align="center">
  Single static binary · npm provenance · SHA-256 checksums · tested on Linux, macOS and Windows<br>
  Never edits a committed file, never deletes your files, never kills a process
</p>

<p align="center">
  <a href="https://sahil-ranpariya.github.io/treenv/">Docs</a> ·
  <a href="#install">Install</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#see-it-in-action">Demos</a> ·
  <a href="#hooks-for-your-tools">Hooks</a> ·
  <a href="#ai-prompts">AI prompts</a> ·
  <a href="#configuration">Config</a> ·
  <a href="#troubleshooting">Troubleshooting</a>
</p>

<p align="center">
  <img src="docs/assets/hero.gif" alt="treenv new creates feat/login and feat/search; the same app then runs in all three folders at once, answering on ports 3000, 3100 and 3200">
  <br>
  <sub>One app, three branches, running at the same time. Every demo here is a real run, recorded in CI from <a href="docs/demo"><code>docs/demo</code></a>.</sub>
</p>

## Why treenv

Git worktrees let you, or several AI coding agents, work on many branches at once. They isolate the **code**, not what it **runs on**:

- every worktree's dev server wants port `3000`, and every `docker compose up` fights over the same containers and database;
- `.env` files are gitignored, so a new worktree starts without them;
- each worktree needs its dependencies installed before anything runs.

`treenv up` fixes all three for any worktree, however it was created:

| | `main` (your checkout) | `feature/login` | `feature/search` |
|---|---|---|---|
| `.env` and [`.worktreeinclude`](#more-ignored-files-worktreeinclude) files | yours | copied | copied |
| `PORT` | 3000 | **3100** | **3200** |
| Postgres (Compose) | 5432 | **5532**, own volume | **5632**, own volume |
| `DATABASE_URL` | `…localhost:5432/app` | `…localhost:5532/app` | `…localhost:5632/app` |
| `node_modules` & co. | installed | installed | installed |

It is a single Go binary for macOS, Linux and Windows. It needs no config for the common case and works with Claude Code, Cursor, Codex, worktrunk, gtr or plain `git worktree`.

## Install

| | Command |
|---|---|
| **Homebrew** (macOS, Linux) | `brew install sahil-ranpariya/tap/treenv` |
| **npm** (macOS, Linux, Windows) | `npm install -g treenv` |
| **Go** 1.24+ | `go install github.com/sahil-ranpariya/treenv/cmd/treenv@latest` |
| **Binary** | download an archive from [GitHub Releases](https://github.com/sahil-ranpariya/treenv/releases) and put `treenv` on your `PATH` |

Check it works with `treenv --version`.

From v0.2.1, release archives carry signed build provenance. Check one with `gh attestation verify <archive> -R sahil-ranpariya/treenv`.

To try it without installing, run this inside any git repo. It prints the hook config for the tools it finds and **writes nothing**:

```sh
npx treenv@latest init
```

<details>
<summary><b>Requirements</b></summary>

- **git 2.31** or newer.
- **Docker Compose 2.24** or newer, only if your repo has a compose file. Without Docker, treenv skips Compose isolation with a warning and does everything else.
- The **package managers** for your lockfiles (npm, pnpm, yarn, bun, uv, poetry, pipenv, bundler, composer). A missing one is skipped with a warning.
- The npm package needs **Node 18+**. It's a thin launcher around the same native binary.

</details>

## Quick start

**1. Create a worktree from your main checkout.** treenv creates it next to your repo, copies your env files, gives it a free slot, shifts its ports and installs dependencies:

```console
$ cd ~/code/myapp
$ treenv new feature/login
slot 1 (+100)
.env DB_PORT=5532
.env PORT=3100
/home/you/code/myapp.treenv/feature-login
```

The last line is always the new worktree's path. Install output, if any, goes to stderr, so the path stays easy to script.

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

`git status` stays clean. treenv hides the files it creates through `.git/info/exclude`.

**3. See everything at a glance, and clean up when done:**

```console
$ treenv ls
/home/you/code/myapp                        main            source  -                                              -
/home/you/code/myapp.treenv/feature-login   feature/login   slot 1  DB_PORT=5532 down, http://localhost:3100 live  -
/home/you/code/myapp.treenv/feature-search  feature/search  slot 2  DB_PORT=5632 down, http://localhost:3200 down  -

$ treenv rm feature/login     # stops its containers, removes the worktree, deletes its volumes, frees the slot; keeps the branch
```

`live` means something is listening on that port right now. `treenv ls --json` prints the same for scripts and agents.

Already have worktrees, or does another tool create them? Run **`treenv up`** inside any worktree instead of `treenv new`. It's safe to run again at any time, though it resets the [ports it manages](#which-ports-treenv-owns).

## See it in action

### A database per worktree

Each worktree gets its own Compose project and host ports, so plain `docker compose up` works in all of them at once. A fixed `container_name:` stops a second worktree from starting (Docker reports a name conflict), and a volume with a fixed `name:` or `external: true` is shared between worktrees. `treenv down` removes a worktree's containers and keeps its volumes.

<img src="docs/assets/compose.gif" alt="docker compose up in the main checkout and in feat/login runs two Postgres containers on 5432 and 5532; treenv down then stops the worktree's one">

### Hooked into your AI coding tool

`treenv init` prints the hook for the tools it finds. Claude Code's hook runs `treenv new --stdin-json`; Cursor, worktrunk, gtr or a plain `git worktree add` run `treenv up`. [Set up the hooks](#hooks-for-your-tools).

<img src="docs/assets/agents.gif" alt="treenv init prints the Claude Code hook; the hook's treenv new --stdin-json prints the new worktree's path last; treenv up sets up a worktree made with git worktree add">

### Clean up without losing work

`treenv rm` removes a finished worktree, deletes its volumes and frees its slot. It refuses your main checkout and any worktree with uncommitted changes.

<img src="docs/assets/cleanup.gif" alt="treenv rm removes feat/login, then refuses feat/search because it has uncommitted changes and refuses main because it is the source worktree">

## How it works

```mermaid
flowchart LR
    src["<b>myapp</b> · main<br/>slot 0 · the source<br/>PORT=3000 · db :5432"]
    w1["<b>myapp.treenv/feature-login</b><br/>slot 1 · +100<br/>PORT=3100 · db :5532"]
    w2["<b>myapp.treenv/feature-search</b><br/>slot 2 · +200<br/>PORT=3200 · db :5632"]
    src -- "copy .env, shift ports,<br/>own Compose project, install" --> w1
    src -- "copy .env, shift ports,<br/>own Compose project, install" --> w2
```

- **The source worktree** supplies the env files and base ports, and keeps slot 0. It's the worktree on your default branch (`origin/HEAD`, else `main` or `master`), or else the first non-bare one. `treenv up` there only installs dependencies.
- **Slots** are numbered per machine. Slot *n* shifts every port treenv owns by *n* × 100. A worktree keeps its slot until `treenv rm` or until its folder is deleted, so its ports never change while it exists.

<details>
<summary><b>What <code>treenv up</code> does, step by step</b></summary>

1. **Copies env files.** Every gitignored `.env`, `.env.*` and `.envrc` in the source worktree, at any depth (each app of a monorepo too), is copied to the same place if it's missing here. Templates (`.example`, `.sample`, `.template`, `.dist`) are skipped.
2. **Copies the files [`.worktreeinclude`](#more-ignored-files-worktreeinclude) names**, if the source worktree has one.
3. **Reads Compose ports.** For every tracked `compose.y(a)ml` or `docker-compose.y(a)ml`, it asks Docker for the published ports.
4. **Takes a slot.** It reuses this worktree's slot, or takes the lowest free one. Slots whose folders were deleted are freed, and their containers are stopped, keeping their volumes.
5. **Rewrites the ports it owns** in the env files ([which ones](#which-ports-treenv-owns)). Base values always come from the source worktree.
6. **Isolates Compose.** Each Compose folder gets its own project name and a hidden `.treenv.compose.yaml` that moves its host ports. `COMPOSE_PROJECT_NAME` and `COMPOSE_FILE` in that folder's `.env` make plain `docker compose up` use both.
7. **Names the worktree:** writes [`TREENV_SLOT` and `TREENV_NAME`](#treenv_slot-and-treenv_name) into the root env file.
8. **Warns about busy ports** the first time, if something else already listens on one. It never kills anything.
9. **Prints a summary:** the slot, then each port as `<file> <KEY>=<port>` or `<compose project> <service> <port>`.
10. **Installs dependencies** for each tracked lockfile, in its own folder, skipping those whose lockfile is unchanged since the last successful install:

    | Lockfile | Command |
    |---|---|
    | `package-lock.json` | `npm ci` |
    | `pnpm-lock.yaml` | `pnpm install --frozen-lockfile` |
    | `yarn.lock` | `yarn install --frozen-lockfile` (`--immutable` on Yarn Berry) |
    | `bun.lock` / `bun.lockb` | `bun install --frozen-lockfile` |
    | `uv.lock` | `uv sync --frozen` |
    | `poetry.lock` | `poetry install` |
    | `Pipfile.lock` | `pipenv sync` |
    | `Gemfile.lock` | `bundle install` |
    | `composer.lock` | `composer install` |

    Go and Cargo are skipped because their caches are already shared.

    A skipped install also needs its output folder to still be there: `node_modules` (or `.pnp.cjs` for Yarn PnP), `.venv` for uv, `vendor` for Composer. For Poetry, Pipenv and Bundler only the lockfile counts, so after deleting their environment run `treenv up --reinstall`. `treenv up --reinstall` runs everything, and your own `install.commands` always run.

    **`node_modules` is cloned when it can be.** From v0.3.0, for `npm ci`, Yarn classic and `bun install`, a new worktree gets a copy-on-write clone of the main checkout's `node_modules` (workspaces' too) instead of an install. All of this must hold:

    - the filesystem can clone: APFS (macOS), Btrfs or XFS. On ext4, NTFS and Windows treenv installs as before;
    - treenv installed the main checkout from the same lockfile, and nothing has installed there since. Run `treenv up --reinstall` in the main checkout once, and again after installing by hand;
    - neither the project nor a workspace has a `preinstall`, `install`, `postinstall` or `prepare` script (also `prepublish`, `preprepare`, `postprepare`), which a clone would not run;
    - every link in `node_modules` stays inside the worktree.

    Native packages are built for the Node version the main checkout used. `treenv up --reinstall` in a worktree installs fresh instead.

</details>

## Use it with your AI coding tool

### Hooks for your tools

treenv doesn't replace your worktree manager. It's the setup step any of them can call. Run **`treenv init`** in your repo to print the snippet for each tool it finds (it never writes anything), or copy it from below.

<details>
<summary><b>Claude Code</b>: <code>.claude/settings.json</code></summary>

The hook replaces Claude Code's own worktree creation. treenv creates the worktree and prints its path as the last line of stdout, which is what Claude Code reads.

This also fixes a gap: [Claude Code doesn't process `.worktreeinclude` when a `WorktreeCreate` hook replaces its worktree creation](https://code.claude.com/docs/en/worktrees#non-git-version-control). treenv does, so [your list](#more-ignored-files-worktreeinclude) keeps working.

```json
{
  "hooks": {
    "WorktreeCreate": [
      { "hooks": [{ "type": "command", "command": "treenv new --stdin-json" }] }
    ]
  }
}
```

Command hooks time out after 600 seconds by default, which is enough for most installs; raise `timeout` on the hook if yours is slower.
treenv ships no `WorktreeRemove` snippet. Remove worktrees with `treenv rm <branch>` so their volumes are deleted too. If Claude Code removes one itself, the next `treenv up` or `treenv new` in another worktree frees its slot and, if Docker is available then, stops its containers, keeping its volumes (`treenv up` in the main checkout skips this cleanup). Without Docker the containers keep running and may hold the freed slot's ports: list them with `docker ps --filter label=com.docker.compose.project` and stop leftovers with `docker compose -p <project> down`.

</details>

<details>
<summary><b>Cursor</b>: <code>.cursor/worktrees.json</code></summary>

```json
{
  "setup-worktree": ["treenv up"]
}
```

</details>

<details>
<summary><b>Codex</b>: local environment setup script (unverified)</summary>

Codex's docs name no config file for this. Paste this as the local environment's setup script in the Codex app settings, and check [the Codex docs](https://learn.chatgpt.com/docs/environments/local-environment):

```
treenv up
```

</details>

<details>
<summary><b>worktrunk</b>: <code>.config/wt.toml</code></summary>

```toml
pre-start = "treenv up"
```

</details>

<details>
<summary><b>gtr</b>: <code>.gtrconfig</code></summary>

```ini
[hooks]
    postCreate = treenv up
```

Then run `git gtr trust`.

</details>

<details>
<summary><b>Plain git</b></summary>

```sh
git worktree add -b hotfix ../myapp-hotfix
cd ../myapp-hotfix && treenv up
```

</details>

### Run it on every dev start

Hooks don't always fire, and a worktree made by hand has none. Repeating `treenv up` is cheap, because unchanged installs are skipped, so your dev command can run it first:

```json
{
  "scripts": {
    "predev": "treenv up"
  }
}
```

If your package manager skips `pre` scripts (Yarn 2+ does), write `"dev": "treenv up && <your dev command>"`. With [direnv](https://direnv.net), run it from `.envrc` instead:

```sh
treenv up
dotenv_if_exists   # load .env after treenv has written it
```

Everyone who runs the script needs `treenv` installed globally, not as a dev dependency, since `npm ci` replaces `node_modules`. The first run in a checkout, your main one included, installs once: treenv has nothing recorded for it yet.

### AI prompts

Let your coding agent (Claude Code, Cursor, Codex, Copilot, …) do the typing. Copy a prompt, fill in the `<…>` parts and paste it into the chat. Each prompt tells the agent the same safety rules treenv follows: never `--force` without asking, never delete folders by hand, never kill processes.

<details>
<summary><b>1. Set up treenv in this repo</b></summary>

```text
Set up treenv (https://github.com/sahil-ranpariya/treenv) for this repository.

1. Run `treenv --version`. If it isn't installed, ask me first, then install it with
   `brew install sahil-ranpariya/tap/treenv` if Homebrew is available, otherwise `npm install -g treenv`.
2. Run `treenv init` in the repo root and pick the snippet for the tool you are running in.
3. Add that snippet to the config file it names (for example .claude/settings.json or
   .cursor/worktrees.json). Merge it with what is already there; don't overwrite other settings.
4. Show me the diff and explain in two sentences what happens the next time a worktree is created.
   Don't commit.
Never use --force without asking me, never delete worktree folders by hand, never kill processes.
```

</details>

<details>
<summary><b>2. Start a task in its own worktree</b></summary>

```text
Start a new task in its own isolated worktree using treenv. Branch: <feature/my-task>

Run `treenv new <branch>` from the main checkout. The last line it prints is the worktree path;
the lines before it are the slot and the ports it assigned. Tell me the path, the slot and each
port as a list. From now on, work only inside that path, and run dev servers and
`docker compose` from there so they use its own ports and containers.
Never use --force without asking me, never delete worktree folders by hand, never kill processes.
```

</details>

<details>
<summary><b>3. Show what's running where</b></summary>

```text
Run `treenv ls --json` and show the result as a table with the columns Worktree, Branch, Slot, URLs,
Other ports, Live and Compose projects. A port with a "url" is an app; "live": true means something is
listening on it now. "role" is "source" for my main checkout. Point out any worktree whose role is "-"
(not set up by treenv yet) and offer to run `treenv up <path>` for it.
Never use --force without asking me, never delete worktree folders by hand, never kill processes.
```

</details>

<details>
<summary><b>4. Stop a worktree's containers but keep its volumes</b></summary>

```text
Stop the Docker Compose services of the worktree at <path> with `treenv down <path>`.
Keep its volumes: don't run `docker compose down -v` and don't delete volumes.
If treenv warns that a port is still in use, tell me which process holds it (read-only checks
such as `lsof -i :<port>` or `ss -ltnp`), but don't kill anything.
Never use --force without asking me and never delete worktree folders by hand.
```

</details>

<details>
<summary><b>5. Finish a branch and clean up</b></summary>

```text
I'm done with the branch <feature/my-task>. Remove its worktree with `treenv rm <feature/my-task>`.
If treenv refuses because of uncommitted changes, stop and show me `git -C <path> status --short`;
only re-run with --force if I explicitly say so.
`treenv rm` deletes the worktree's ignored files too (an edited .env, a local database), so first
list them with `git -C <path> status --short --ignored` and ask me whether anything needs saving.
Never delete the worktree folder yourself and never run `git worktree remove` directly:
`treenv rm` also deletes the worktree's Docker volumes and frees its slot.
The branch itself is kept. Ask me whether to push it or delete it. Never kill processes.
```

To clean up every merged worktree instead:

```text
Run `git fetch --prune`, then `treenv prune`, and show me what it would remove and what it skips.
Only run `treenv prune --yes` after I agree. Don't work around a skipped worktree with `treenv rm`
or --force. If it prints a `docker volume rm` command, ask me before running it: that deletes data.
```

</details>

<details>
<summary><b>6. Configure ports or installs</b></summary>

```text
Configure treenv for this repo by creating or editing `.treenv.toml` at the repo root.
This is the whole schema; unknown keys are an error:

  [ports]
  extra_keys = [...]   # also shift these env keys, whatever their name
  skip_keys  = [...]   # never shift these keys (pins their current value)
  [install]
  commands = [["pnpm", "install"]]   # replaces lockfile detection; runs at the repo root; [] turns installs off

My goal: <e.g. "also shift VITE_HMR" / "never touch SMTP_PORT" / "don't run installs">.
treenv reads `.treenv.toml` from the worktree it runs in, so make the change inside one worktree
that treenv set up (not the main checkout), run `treenv up` in that same worktree to check it,
and show me the output. Custom install commands only run once the main checkout's `.treenv.toml`
has the same ones, so until the change is on the default branch, a warning that installs were
skipped is expected. Commit only if I ask.
Never use --force without asking me, never delete worktree folders by hand, never kill processes.
```

</details>

<details>
<summary><b>7. Troubleshoot</b></summary>

```text
treenv isn't doing what I expect: <describe the problem>.
Re-run `treenv up` in the affected worktree and read every line that starts with
"treenv: warning:" or "treenv:". Match them against the Troubleshooting section of
https://github.com/sahil-ranpariya/treenv#troubleshooting and explain the cause and the fix.
Don't kill processes, don't use --force, don't delete worktree folders by hand, and don't edit
committed env files: treenv writes overrides to their `.local` sibling on purpose.
```

</details>

<details>
<summary><b>8. Teach your agent about treenv permanently</b></summary>

Paste this once. The agent adds the rules to your project's instructions file, so every future session follows them:

```text
Add the following section to this repo's agent instructions file (AGENTS.md, CLAUDE.md or
.cursor/rules/treenv.mdc, whichever this project uses; create AGENTS.md if none exists).
Show me the diff and don't commit.

## Worktrees and dev environments (treenv)

This repo uses treenv to isolate git worktrees: each one gets its own ports, .env files,
Docker Compose project and installed dependencies.

- Parallel task: `treenv new <branch>`; work only inside the path it prints last.
- A worktree created another way: run `treenv up` inside it before starting anything.
- Overview of worktrees, slots, ports and what is live: `treenv ls` (`--json` to parse it).
- Remove a worktree's containers but keep its volumes: `treenv down`.
- Remove a finished worktree: `treenv rm <branch>`, or `treenv prune` to list all merged ones. Never delete worktree folders by hand and
  never add --force without asking.
- Never hard-code ports; read them from the env files. Prefix Redis keys and queue names with `TREENV_NAME`. Don't edit the `# >>> treenv` block or
  `.treenv.compose.yaml`: treenv regenerates them.
- treenv never kills processes, and neither should you: if a port is in use, report it.
```

</details>

## Commands

| Command | What it does |
|---|---|
| `treenv new <branch> [--base <ref>]` | Creates a worktree in `../<repo>.treenv/<branch-slug>` (`feature/login` → `feature-login`), then runs `up` in it. Checks out the local branch if it exists, tracks `origin/<branch>` if only the remote has it, and otherwise creates the branch from `--base` (default: `HEAD`). Prints the path as the last line. |
| `treenv new --stdin-json` | The same, reading `{"name": "<branch>", "cwd": "<repo dir>"}` from stdin (`cwd` is optional). Progress goes to stderr and stdout carries only the path, so it can serve as Claude Code's `WorktreeCreate` hook. |
| `treenv up [--reinstall] [path]` | Sets up the worktree containing `path` (default: the current folder). Safe to re-run: installs whose lockfile is unchanged are skipped unless `--reinstall`. |
| `treenv down [path]` | Stops the worktree's Compose projects (`docker compose down`, without `-v`). Keeps volumes, slot and env files, and warns about ports still in use. |
| `treenv rm [--force] <branch\|path>` | Stops containers, runs `git worktree remove` (which also deletes the worktree's ignored files, such as an edited `.env` or a local SQLite database), and only if git succeeds deletes the worktree's volumes and frees its slot. A volume with a custom `name:` that doesn't include the worktree's project name is kept, since other worktrees may share it. A Compose project another worktree also uses keeps its containers and volumes. Refuses the source worktree, and refuses uncommitted or untracked changes unless `--force`. Never deletes your files itself; keeps the branch. |
| `treenv prune [--yes]` | Lists the worktrees set up by treenv whose branch is merged and that hold nothing you could lose, and why each other one stays. Changes nothing until you add `--yes`. Keeps branches and volumes. See [Clean up merged worktrees](#clean-up-merged-worktrees). |
| `treenv ls [--json]` | Lists this repo's worktrees: path, branch, `source` / `slot N` / `-`, ports, Compose projects. Each port is `live` or `down`; `PORT`, and `APP_`, `WEB_`, `API_`, `SERVER_`, `HTTP_`, `UI_`, `FRONTEND_`, `BACKEND_` or `VITE_PORT`, show as `http://localhost:<port>`. `--json` prints `[{path, branch, role, slot, ports, projects}]`, each port as `{port, live, file, key, url}` or `{port, live, project, service}`. The source worktree lists no ports. |
| `treenv init` | Prints hook snippets for the tools it detects (`.claude/`, `.cursor/`, `.codex/`, `.config/wt.toml`, `.gtrconfig`), or for all of them. Writes nothing. |
| `treenv --version` | Prints the version. |
| `treenv --help` | Lists the commands. `treenv <command> --help` shows one command's usage. |

Exit codes: `0` success, `1` error, `2` wrong usage. Errors and warnings start with `treenv:` on stderr.

## Clean up merged worktrees

```console
$ git fetch --prune
$ treenv prune
remove /home/you/app.treenv/login login merged by squash or rebase
  keeps volumes: app-login-ab12cd_db
skip /home/you/app.treenv/search search files that may be the only copy
  data.db
run `treenv prune --yes` to do it
```

`git worktree remove` deletes ignored files without a word, and that can be the only copy of a local database. `treenv prune` looks at every file first, and skips a worktree unless it can show that nothing is lost:

- **Its branch is merged** into the default branch, here or on `origin`: by merge commit, fast-forward, squash or rebase (the last two need git 2.43). It never fetches, so run `git fetch --prune` first. In a `git clone --bare` layout, set `remote.origin.fetch` to `+refs/heads/*:refs/remotes/origin/*`, or merges on the server are never seen.
- **Its files can be made again:** dependency and cache folders, env and Compose files treenv wrote that you haven't changed, and exact copies of what your main checkout has now.
- **Nobody is using it:** no running Compose containers, no app on its ports and, on Linux, no process working in it.

With `--yes` it checks everything again and then removes the worktree. It also removes its stopped containers, with anything they wrote outside a volume, as `treenv down` does. It never deletes a branch or a volume; it prints the `docker volume rm` command instead. There is no option to skip a check: to remove a worktree it won't, use `treenv rm`.

[What each skip reason means](https://sahil-ranpariya.github.io/treenv/troubleshooting/#treenv-prune-skips-a-worktree).

## Which ports treenv owns

treenv only touches ports it can prove are local:

- **`*PORT` keys:** `PORT`, `PGPORT`, or any key ending in `_PORT`, whose value is a port number, but only when the matching host key (`DB_HOST` for `DB_PORT`, `PGHOST` for `PGPORT`) is absent, empty, `localhost`, `host.docker.internal`, `127.0.0.1`, `0.0.0.0`, `::1` or `::`.
- **Keys you list** in `extra_keys`, whatever their name.
- **Compose host ports:** every published host port in a tracked compose file.
- **Local URLs:** a `localhost`, `host.docker.internal`, `127.0.0.1`, `0.0.0.0`, `[::1]` or `[::]` URL in any env value whose port is one of the owned base ports above moves with it.

| In the source's `.env` | In slot 1 | Why |
|---|---|---|
| `PORT=3000` | `PORT=3100` | `PORT` key |
| `DB_PORT=5432` (no `DB_HOST`) | `DB_PORT=5532` | `_PORT` key with a local host |
| `DATABASE_URL=postgres://…@localhost:5432/app` | `…@localhost:5532/app` | local URL on an owned port |
| `SMTP_PORT=587` with `SMTP_HOST=smtp.sendgrid.net` | unchanged | remote host |
| `SUPPORT=1` | unchanged | not `PORT` / `_PORT` |
| `REDIS_URL=redis://cache.internal:6379` | unchanged | not a local host |

Where the values go:

- Keys that already exist are rewritten in place; missing ones go in a block between `# >>> treenv` and `# <<< treenv`. Besides owned keys, treenv writes only those URL ports and the two `COMPOSE_*` keys.
- Owned keys are recalculated on every `up`, so a hand edit to one is overwritten. A URL you edited by hand is left alone, unless it is exactly what treenv would write for another slot (the worktree's slot changed). To pin a key, add it to `skip_keys`.
- **A committed env file is never modified.** Its overrides go in its `.local` sibling (`.env.development` → `.env.development.local`), the convention Vite, Next.js, dotenv-flow and `dotenv-rails` follow.

A port hard-coded in your app's source code can't be seen. Move it to an env file. The same goes for a local URL without a port (`postgres://…@localhost/app` uses the default 5432): write the port out (`localhost:5432`) so treenv can shift it.

## Configuration

Optional. Commit a `.treenv.toml` at the repo root. This is the whole schema:

```toml
[ports]
extra_keys = ["VITE_HMR"]   # also shift these keys
skip_keys  = ["DB_PORT"]    # never shift these keys: the way to pin a value

[install]
commands = [["pnpm", "install"]]   # replaces lockfile detection; runs at the worktree root. [] turns installs off
```

Port settings come from the worktree's own `.treenv.toml`. `install.commands` only run if the main checkout's `.treenv.toml` has the same commands: otherwise treenv warns and skips installs, so a branch (a pull request, say) can't choose what runs on your machine. If the main checkout has `commands = []`, installs are off in every worktree. Commit command changes to your default branch.

Unknown keys are an error, so a typo fails loudly:

```console
$ treenv up
treenv: /home/you/code/myapp.treenv/feature-login/.treenv.toml: unknown key(s): ports.skip_key
```

### More ignored files: `.worktreeinclude`

For ignored files that aren't env files (`.npmrc`, local configs, tool settings), list them in a `.worktreeinclude` at the root of your **main checkout**, in `.gitignore` syntax. Claude Code and other worktree tools read the same file.

```gitignore
.npmrc
.tool-versions
.claude/settings.local.json
config/*.local.json
```

`treenv up` copies a file when it matches, git ignores it in your main checkout, and the worktree doesn't have it yet. Copies aren't port-shifted. Only regular files up to 64 MiB are copied, never symlinks, and nothing from `node_modules`, `.venv` or `vendor`. Only the main checkout's list counts, so a branch can't choose what gets copied.

A `**/` pattern follows git: it also reaches into folders that are ignored as a whole, where Claude Code is stricter.

### `TREENV_SLOT` and `TREENV_NAME`

Ports and Compose projects don't help with a Redis, queue or bucket that every worktree shares. For those, `treenv up` writes `TREENV_SLOT` (unique per worktree on this machine) and `TREENV_NAME` (the branch name made path-safe, or `<folder>-<slot>` when detached, which includes during a rebase or bisect; branches such as `feature/x` and `feature-x` end up with the same one, so use `TREENV_SLOT` where it must be unique) into each worktree's root `.env`, or `.env.local` if `.env` is committed. Put your own default above the first use in your main checkout's `.env`; treenv rewrites it in place in worktrees:

```sh
TREENV_NAME=main
REDIS_PREFIX=${TREENV_NAME}
```

treenv doesn't create a root `.env` that isn't there (setup scripts often copy `.env.example` only when it's missing), so add one, even empty, to get the variables (for a root compose file, treenv creates it). To stop treenv writing a variable, add it to `skip_keys`.

## Where things live

| What | Where |
|---|---|
| Worktrees made by `treenv new` | `../<repo>.treenv/<branch-slug>`, next to your repo |
| Slot registry (machine-wide) | Linux `~/.config/treenv/` · macOS `~/Library/Application Support/treenv/` · Windows `%AppData%\treenv\` |
| Files treenv creates (a missing `.env`, `.treenv.compose.yaml`, `.local` siblings) | in the worktree, hidden from `git status` through `.git/info/exclude` |
| Per-repo config | `.treenv.toml` (optional, committed), `.worktreeinclude` (optional, read from the main checkout) |
| Which installs are up to date | `treenv-installs.json` in the worktree's git directory, removed with the worktree |
| The worktree's Compose project names | `treenv-projects.json` in the worktree's git directory, kept by `git worktree move`, removed with the worktree |

## Troubleshooting

<details>
<summary><code>treenv: warning: port 3100 is already in use</code></summary>

Something else already listens on a port this worktree was given, often a dev server you started earlier. treenv never kills processes. Stop it yourself (`lsof -i :3100` or `ss -ltnp` shows what it is), or ignore the warning if it's this worktree's own server. `up` checks only on a worktree's first run; `down` and `rm` also warn about ports still in use.

</details>

<details>
<summary><code>treenv: warning: docker compose not found; skipping Compose isolation</code></summary>

Docker isn't installed or isn't on your `PATH`. Everything else still ran. Install Docker (with the Compose plugin) and run `treenv up` again.

</details>

<details>
<summary><code>treenv: docker compose 2.24 or newer is required (found …)</code></summary>

treenv's Compose override uses `!override`, which needs Compose 2.24. Update Docker Desktop or the `docker-compose-plugin` package.

</details>

<details>
<summary><code>… .env is tracked; skipping Compose isolation for …</code></summary>

Compose only reads a folder's `.env`, and treenv never edits committed files. In your main checkout, run `git rm --cached <dir>/.env`, add it to `.gitignore` and commit both; merge that commit into the worktree's branch, then run `treenv up` again. Save the file's values first: merging or pulling that commit deletes `.env` in other worktrees and clones.

</details>

<details>
<summary><code>… is committed; overrides written to ….local</code></summary>

Expected: the committed file is left alone and the new ports went to its `.local` sibling. Vite, Next.js, dotenv-flow and Rails with `dotenv-rails` load `.local` files automatically. If your app uses plain `dotenv`, load the `.local` file too. For a committed `.envrc`, add `source_env_if_exists .envrc.local` to it so direnv picks up the overrides.

</details>

<details>
<summary><code>treenv: … has uncommitted changes; use --force to remove anyway</code></summary>

`treenv rm` counts both uncommitted and untracked files, so work isn't lost by accident. Commit, stash or move what you need first. Use `--force` only if you really want to throw the changes away.

</details>

<details>
<summary><code>treenv: refusing to remove the source worktree</code></summary>

The source worktree is the one with your default branch checked out, or else your main checkout. treenv never removes it.

</details>

<details>
<summary><code>treenv rm</code> stopped the containers but git refused to remove the worktree</summary>

Git refuses locked worktrees and worktrees with initialized submodules. treenv then keeps the volumes and the slot, so nothing is lost. Unlock a locked one (`git worktree unlock <path>`) and run `treenv rm` again. Git only removes a worktree with submodules with `treenv rm --force`, which discards uncommitted changes, so commit and push them first.

</details>

<details>
<summary><code>treenv prune</code> skips a worktree you want gone</summary>

Each `skip` line gives the reason; [this table](https://sahil-ranpariya.github.io/treenv/troubleshooting/#treenv-prune-skips-a-worktree) says what to do about each. Worktrees set up before v0.4.0 are mostly skipped, because nothing recorded which files treenv wrote in them. To remove one anyway, use `treenv rm`.

</details>

<details>
<summary><code>treenv: no free slot (max 500)</code></summary>

Remove worktrees you no longer need with `treenv rm`. Slots of worktree folders that were deleted are freed automatically on the next `up`.

</details>

<details>
<summary><code>treenv: another treenv is running (lock: …)</code></summary>

Another treenv command is updating the slot registry. Wait a moment and retry. A lock left behind by a crashed run is cleared automatically after a while.

</details>

<details>
<summary><code>treenv: … skipped: lockfile unchanged</code>, but I need the install</summary>

Run `treenv up --reinstall`. treenv compares the lockfile and looks for the output folder; it can't tell that a package inside it is broken, or that you changed your Node or Ruby version.

</details>

<details>
<summary>A file in <code>.worktreeinclude</code> wasn't copied</summary>

Check that the list is in your main checkout, that git ignores the file there (`git check-ignore -v <file>`), that it's a regular file outside `node_modules`, `.venv` and `vendor`, and that the worktree doesn't already have it: treenv never overwrites a copy.

</details>

<details>
<summary><code>TREENV_NAME</code> is empty or missing</summary>

It's only set in worktrees, and only when the root `.env` exists or is committed. If `REDIS_PREFIX=${TREENV_NAME}` expands to nothing, define `TREENV_NAME=main` above that line in your main checkout's `.env`: Docker Compose, shells and python-dotenv read the file top to bottom. Then run `treenv up` in a new worktree, or add the line to an existing one.

</details>

<details>
<summary>I changed <code>skip_keys</code> but the value didn't go back</summary>

`skip_keys` freezes a key at whatever value it has now. It doesn't restore the source's value. Edit the value by hand to the one you want.

</details>

<details>
<summary>macOS says the binary can't be opened</summary>

That only happens with a manually downloaded archive, because the binaries aren't notarized yet. Allow it in System Settings → Privacy & Security, or run `xattr -dr com.apple.quarantine /path/to/treenv`. Installing with Homebrew or npm avoids this.

</details>

## Security

treenv runs on branches you didn't write: a pull request you check out, or a worktree your AI agent creates. What it does with them:

- **Installs run the branch's code.** `npm ci`, `pnpm install`, `bundle install` and the like run the branch's own package scripts, as they would if you ran them. Only create worktrees for branches you'd run.
- **Custom commands come from your main checkout.** A branch's `install.commands` run only if your main checkout's `.treenv.toml` has the same ones, and where your main checkout turns installs off (`commands = []`) a branch can't turn them back on. The commands still run in the branch's checkout, so a script they call (`./bin/setup`) is the branch's version.
- **What gets copied is your main checkout's choice.** `.worktreeinclude` is read only from there.
- **Your secrets stay out of git.** Copied files are hidden from `git status`; if a branch's `.gitignore` would show one, treenv doesn't copy it. treenv never writes through a symlink, never writes a tracked file, and refuses names that could add lines to `.git/info/exclude`.
- **`rm` deletes data, by design.** It deletes the worktree's Compose volumes and, through `git worktree remove`, its ignored files (an edited `.env`, a local SQLite database). It keeps a volume with a custom `name:` or `external: true`, since every worktree shares those.

Found a vulnerability? Report it privately through [GitHub's security advisories](https://github.com/sahil-ranpariya/treenv/security/advisories/new), not in a public issue.

## Uninstall

```sh
brew uninstall treenv          # or: npm uninstall -g treenv
```

Your worktrees are ordinary git worktrees and keep working. Run `treenv prune` to clean up the merged ones first. Remove the others with `treenv rm <branch>` *before* uninstalling if you want their Docker volumes deleted too, with Docker running: if Compose isn't available, `rm` still removes the worktree and frees its slot but can't stop containers or delete volumes. List what's left with `docker volume ls --filter label=com.docker.compose.project` (names start with the project name) and remove leftovers by hand. You can delete the slot registry folder listed in [Where things live](#where-things-live) afterwards.

## Design principles

- **Zero config for the common case.** `.treenv.toml` covers the rest.
- **Real installs, not symlinks.** Symlinked `node_modules` can break tools like Vite and pnpm, so each worktree gets its own.
- **Never edits a committed file, never deletes your files, never kills a process.** Removal only goes through `git worktree remove`.
- **One binary for macOS, Linux and Windows.**

The full design is in [docs/superpowers/specs/2026-12-08-treenv-design.md](docs/superpowers/specs/2026-12-08-treenv-design.md).

## Contributing

Issues and pull requests are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md). Using treenv? [Show your setup in Discussions](https://github.com/sahil-ranpariya/treenv/discussions). You need Go 1.24+:

```sh
go vet ./... && go test ./...          # Docker tests skip when Docker isn't available
node --test npm/test/launcher.test.js  # the npm launcher (macOS, Linux)
```

CI runs the same on Linux, macOS and Windows.

## License

[MIT](LICENSE)
