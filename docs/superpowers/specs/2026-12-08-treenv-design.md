# treenv v1 design

Status: implemented; released as v0.1.0.

## Why

Running several AI agents or features at once in git worktrees isolates **code** but not the **runtime**. The worktrees:
- fight over port 3000 and the same database and Docker Compose project;
- are missing `.env` files, which git never copies;
- need dependencies installed in each one.

AI coding tools (Claude Code, Cursor, Codex) and worktree managers (worktrunk, gtr) create worktrees and can run setup hooks. None of them gives each worktree its own ports, Compose project and database. The one tool that does (workz, Rust):
- is Unix-only;
- symlinks `node_modules`, which its README notes can break Vite, Vitest and pnpm;
- doesn't handle monorepos.

**treenv** is a Go single binary that turns **any** git worktree into a runnable, isolated environment, whoever created it.

## Goals, non-goals, anti-goals

### Goals (v1)
1. Copy `.env` files.
2. Give each worktree unique ports, including hard-coded Compose host ports and `localhost` URLs.
3. Give each worktree its own Compose project.
4. Install dependencies.
5. Run on Mac, Linux and Windows.
6. Handle monorepos.
7. Work with no config in the common case.

### Non-goals (v1)
- Renaming databases on a shared host DB server. Per-worktree databases come from the separate Compose project.
- Symlinked or shared `node_modules`.
- Killing processes.
- Config writers for other tools' hooks.
- TUI or GUI.
- Multi-repo orchestration.
- Its own worktree list: git already tracks worktrees.

### Anti-goals (failure even if it "works")
- Losing uncommitted work.
- Deleting anything except through `git worktree remove`.
- Modifying a tracked file.
- Needing config for the common case.
- Needing Docker when the repo has no compose file.
- Clobbering keys in a worktree's `.env` that treenv doesn't own.

## Approaches considered
1. **A thin worktree manager** (create, list, remove). Rejected: `git worktree` already does this.
2. **Contribute to or fork workz.** Rejected:
   - it's in Rust, and Go was chosen;
   - it's Unix-only;
   - its symlink model is the main gap to close.
3. **Chosen: a Go setup layer that any tool's hooks can call.** It sets itself apart by running on Windows too, doing real installs, handling monorepos and working with any tool.

## Decisions
| Topic | Decision |
|---|---|
| Name | `treenv`, with optional repo config in `.treenv.toml` |
| Language and distribution | Go. goreleaser publishes GitHub Releases and a Homebrew tap formula; an npm package bundles the binaries; `go install` also works. Scoop, winget and notarized binaries are deferred until users ask |
| Plug-in point | `up` and `down` work on any worktree; `new` is a convenience |
| Worktree location | A sibling folder: `<parent>/<repo>.treenv/<branch-slug>` (`feature/login` becomes `feature-login`) |
| How values reach the app | Written into the worktree's env files. Existing keys are rewritten in place; missing keys go in a marked `# >>> treenv` … `# <<< treenv` block |
| Ports | Numbered slots per machine; every owned port becomes its base + slot×100. A worktree keeps its slot until `rm` or until its folder is gone, so its ports never change while it exists |
| Hard-coded Compose ports | Remapped automatically with a generated, hidden Compose override. `localhost` URLs in env files are moved to match |
| Teardown | `down` stops Compose and keeps volumes and the slot. `rm` stops Compose, runs `git worktree remove`, and only then deletes the volumes and frees the slot; it refuses dirty worktrees unless `--force` |
| Dependencies | Each tracked lockfile, at any depth, gets one install in its folder. Config can override or disable this |
| Hooks | Copy-paste snippets in the README; `treenv init` prints the ones for tools it detects |
| Running dev servers | Warn which ports are still in use. Never kill |
| License | MIT |

## Design

### The source worktree
The **source worktree** supplies the env files and base ports, and takes slot 0. It is the worktree checked out on the default branch (`origin/HEAD`, falling back to `main` or `master`). If there is none, it's the first worktree that isn't bare. If neither exists, treenv stops with a clear error.

This also covers the "bare repo + worktrees" layout. `rm` refuses to remove the source worktree.

### Port ownership
treenv owns these ports:
- **`*PORT` keys:** keys matching `^([A-Z0-9_]*_)?PORT$` (so `SUPPORT` doesn't match), but only when the sibling `<prefix>_HOST` key is missing, empty or local (`localhost`, `127.0.0.1`, `0.0.0.0`, `::1`, `::`). `SMTP_PORT` with `SMTP_HOST=smtp.sendgrid.net` is left alone.
- **`ports.extra_keys`:** any keys listed there.
- **Compose host ports:** every published host port in a compose file.

How they're handled:
- **Excluding a key:** listing it in `ports.skip_keys` stops treenv from shifting it.
- **URLs:** a `localhost`, `127.0.0.1`, `0.0.0.0`, `[::1]` or `[::]` URL in any env value whose port is an owned *base* port gets the same shift (`DATABASE_URL=…@localhost:5432` → `5532`). Other URLs are untouched.
- **Ownership on re-runs:** owned keys, owned URL ports and `COMPOSE_*` keys are recalculated on every `up`. Since slots are stable, that is a no-op unless someone changed one by hand. To pin a value, add the key to `skip_keys`. treenv never writes any other key.

### Tracked files are never written
- **Tracked env files:** if an env file is tracked (e.g. a committed `.env.development`), its overrides go in its `.local` sibling (`.env.development.local`). That's the Vite, Next, dotenv-flow and Rails convention. treenv warns that apps using plain `dotenv` won't read it.
- **Files treenv creates:** a missing `.env`, `.treenv.compose.yaml` and similar are hidden through `$GIT_COMMON_DIR/info/exclude`. They never appear in `git status`, so `rm`'s dirty check isn't triggered.

### Commands
- **`treenv new <branch> [--base <ref>]`**
  - **Which branch:** an existing local branch is checked out. If the branch only exists on `origin`, it gets a tracking branch. Otherwise a new branch is created from `--base` or HEAD.
  - **Where:** the sibling folder above.
  - Then runs `up`. The worktree path is printed as the **last stdout line**.
  - **`--stdin-json`:** reads `{"name": ...}` from stdin, so `new` can serve as Claude Code's `WorktreeCreate` hook. In this mode all progress goes to stderr and stdout carries only the path.
- **`treenv up [path]`** (defaults to the worktree containing the current folder). Safe to re-run:
  1. **Find the source worktree** (above). If you're in the source worktree, `up` only installs.
  2. **Free stale slots** whose worktree folder is gone, and run `docker compose -p <project> down` for their projects, keeping volumes.
  3. **Take a slot:** reuse this worktree's slot if it has one; otherwise take the lowest free slot ≥ 1, machine-wide.
  4. **Copy env files:** every gitignored `.env*` and `.envrc` in the source worktree, at any depth, goes to the same relative path, but **only if it's missing** in the target. To list them, use `git ls-files -o -i --exclude-standard --directory`; it collapses ignored folders such as `node_modules/`.
  5. **Rewrite owned ports and URL ports** in env files (rules above). Base values always come from the source worktree's files. Ports above 65535 are an error.
  6. **Set up Compose.** Each folder with a tracked compose file (`compose.y(a)ml` or `docker-compose.y(a)ml`, any depth) gets its **own project**: `<repo>-<slug>-<h6>` at the root, `<repo>-<slug>-<folder-slug>-<h6>` when nested, all made Compose-safe (lowercase, `[a-z0-9_-]`). `<h6>` is the first 6 hex characters of sha256 of the worktree path (as git reports it, OS-native) and the raw folder. The readable part is lossy (`feat` + `apps` reads like `feat-apps`), so the hash is what keeps every worktree's projects distinct, across clones and within one clone; `rm` deletes volumes by project name. A worktree keeps the project names stored in its slot entry for folders it already has, so renaming its branch or detaching HEAD doesn't orphan its containers and volumes. For each folder:
     - Read the resolved ports with `docker compose config --format json` (Docker's own parser, so no YAML library is needed). **Host ports** come from a run with the source folder's `.env`, so they are the base values. **Container ports** come from a second run in the target folder after its env files are written: the same base `-f` files (never `.treenv.compose.yaml`) with `--env-file` set to the target folder's `.env`. That way `"${PORT}:${PORT}"` maps the shifted host port to the port the app actually listens on. The two runs are paired by service and port index; if a service's port count differs, it keeps the source run's container ports and treenv warns.
     - Write `.treenv.compose.yaml` with `ports: !override [...]`, host ports shifted by slot×100. This needs Compose ≥ 2.24; treenv checks `docker compose version` and stops with a clear error if it's older.
     - Write `COMPOSE_PROJECT_NAME` and `COMPOSE_FILE=<original files><sep>.treenv.compose.yaml` into that folder's `.env`. `<sep>` comes from `COMPOSE_PATH_SEPARATOR`: `:` on Unix, `;` on Windows.
     - If that `.env` is tracked, warn and skip, because Compose only reads `.env`.
     - If Docker is missing, skip with a note.
  7. **Check ports:** warn about any assigned port that's already in use.
  8. **Install dependencies:** each tracked lockfile (`git ls-files`) runs its command in its own folder. If the tool isn't installed, warn and skip.

     | Lockfile | Command |
     |---|---|
     | `package-lock.json` | `npm ci` |
     | `pnpm-lock.yaml` | `pnpm install --frozen-lockfile` |
     | `yarn.lock` | `yarn install --frozen-lockfile`, or `--immutable` for Yarn Berry |
     | `bun.lock` / `bun.lockb` | `bun install --frozen-lockfile` |
     | `uv.lock` | `uv sync --frozen` |
     | `poetry.lock` | `poetry install` |
     | `Pipfile.lock` | `pipenv sync` |
     | `Gemfile.lock` | `bundle install` |
     | `composer.lock` | `composer install` |

     Go and Cargo are skipped: their caches are already shared.
  9. **Print a summary:** slot, ports and Compose projects.
- **`treenv down [path]`:** `docker compose -p <project> down` for each of the worktree's projects (only if Docker is present). Volumes and the slot are kept. Then it warns about ports still in use. Env files are left alone.
- **`treenv rm <branch|path> [--force]`:**
  - **Refuses** if the target is the source worktree, or if `git status --porcelain` shows changes and `--force` isn't set.
  - Then, in this order: `docker compose -p <project> down` (without `-v`) in each project's folder, if Docker is present; `git worktree remove [--force]`; **only if git succeeded**, delete each project's volumes by label (`docker volume ls -q --filter label=com.docker.compose.project=<project>`, then `docker volume rm` on those whose name contains the project name, or anonymous ones; never another custom `name:` volume, which other worktrees may share; failures are warnings) and free the slot.
  - If git refuses (for example a locked worktree or one with initialized submodules), `rm` exits 1 with the containers stopped but the volumes and the slot kept.
  - The **branch is kept**. It **never** deletes files itself.
- **`treenv ls`:** this repo's worktrees from `git worktree list`, with slot, ports and projects.
- **`treenv init`:** prints hook snippets for tools it detects (`.claude/`, `.cursor/`, `.codex/`, worktrunk and gtr config files). It writes nothing.

### State
- **Slot file:** `os.UserConfigDir()/treenv/slots.json`, mapping slot → `{path, repo, projects: []}`.
- **Locking:** a create-exclusive `slots.lock` file, retried with a timeout. This works the same on Windows, with no `flock`.
- **Nothing per repo** is stored besides the optional `.treenv.toml`.

### Config (`.treenv.toml`, optional, committed)
```toml
[ports]
extra_keys = ["VITE_HMR"]     # shift keys that don't end in PORT
skip_keys  = ["SMTP_PORT"]    # never shift these
[install]
commands = [["pnpm", "install"]]   # replaces detection; [] turns it off
```
That's the whole schema in v1.

### Code layout
- `cmd/treenv/main.go`: dispatch with the stdlib `flag` package. Six subcommands don't need cobra.
- `internal/git` (porcelain parsing, ls-files, source-worktree detection, info/exclude)
- `internal/slots` (registry and lock)
- `internal/envfile` (parse, in-place rewrite, managed block, URL ports)
- `internal/ports` (ownership rules)
- `internal/install` (lockfile table)
- `internal/compose` (config JSON in, override out)
- Only dependency: `github.com/BurntSushi/toml`.
- Module path: `github.com/sahil-ranpariya/treenv`.

## Left to the implementer
- Exact output wording.
- How to tell Yarn Berry from classic.
- The slot cap.
- How `init` detects worktrunk and gtr.
- Hook details: check each tool's current docs for timeouts during long installs, the stdout rules, and whether Claude's `WorktreeRemove` should call `rm`.
- goreleaser config.
- CI matrix: ubuntu, macos and windows.

## Test plan
- **Unit tests:**
  - env rewrite: in-place keys, managed block, a re-run is a no-op, non-owned keys untouched, port overflow;
  - port ownership: `SUPPORT` and a remote `SMTP_HOST` aren't shifted, `skip_keys` and `extra_keys` work, a URL is shifted only when its port is an owned base;
  - slug and project-name rules;
  - lockfile → command mapping;
  - slot allocation, reuse and freeing of stale slots under the lock;
  - compose override generated from sample `docker compose config` JSON.
- **Integration tests** (temporary repo, real git):
  - **Branches:** `new` with a branch containing `/`, an existing branch and a remote-only branch.
  - **Env files:** `up` copies a nested `apps/web/.env` and shifts `PORT` and `DATABASE_URL`. A second `up` is idempotent. A tracked `.env.development` is never modified, and `.env.development.local` gets the override.
  - **Hidden files:** generated files don't show in `git status`.
  - **Installs:** lockfiles in two subfolders each get installed (a fake `npm` on PATH).
  - **Safety and layouts:** `rm` refuses a dirty tree and the source worktree, and `rm --force` works. A bare repo + worktrees layout picks the default-branch worktree as the source. A deleted worktree folder frees its slot on the next `up`.
- **Docker tests** are skipped when Docker is missing: a compose file with a literal `"5432:5432"` runs in two worktrees at once, on different host ports and with separate volumes. `down` keeps the volumes and `rm` deletes them.
- **CI:** all of the above passes on Linux, macOS and Windows.
- **Manual:** use `treenv new --stdin-json` as Claude Code's `WorktreeCreate` hook and in `.cursor/worktrees.json` on a real repo.
