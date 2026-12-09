# Terminal demo for the README, rendered by .github/workflows/demo.yml (VHS: https://github.com/charmbracelet/vhs).
# Everything runs for real: treenv is built from the commit, Docker and git are the runner's.
# Re-record after output changes: open a PR touching docs/demo/ or run the "demo" workflow, then commit its demo.gif
# artifact to docs/assets/demo.gif.
#
# Each chapter clears the screen while hidden and prints a caption (what the command does and when it's useful),
# then types the real command. `c` is the caption helper defined in the hidden setup.

Output docs/assets/demo.gif

Require git
Require docker
Require treenv

Set Shell "bash"
Set FontSize 15
Set Width 1520
Set Height 820
Set Padding 24
Set Framerate 24
Set Theme "GitHub Dark"
Set TypingSpeed 30ms
# Wait for the next prompt instead of guessing how long a command takes.
Set WaitPattern /\$\s*$/
Set WaitTimeout 120s

# Setup (not recorded): a repo with a gitignored .env, Postgres in Compose on a hard-coded 5432, and Claude Code config.
Hide
Type `export PS1='\[\e[32m\]\W\[\e[0m\] $ '` Enter
Type `c() { printf '\n\e[1;36m▶ %s\e[0m\n\e[90m  %s\e[0m\n\n' "$1" "$2"; }` Enter
Type `docker pull -q postgres:16-alpine >/dev/null` Enter
Wait
Type `rm -rf /tmp/d && mkdir -p /tmp/d && cd /tmp/d && git init -q -b main myapp && cd myapp && mkdir .claude` Enter
Type `git config user.email demo@example.com && git config user.name demo` Enter
Type `printf '.env\n' > .gitignore && printf 'PORT=3000\nDATABASE_URL=postgres://postgres:app@localhost:5432/app\n' > .env` Enter
Type `printf 'services:\n  db:\n    image: postgres:16-alpine\n    environment:\n      POSTGRES_PASSWORD: app\n    ports:\n      - "5432:5432"\n' > compose.yaml` Enter
Type `git add .gitignore compose.yaml && git commit -qm init` Enter
Wait

# 1. The starting point.
Type `clear; c "treenv: give every git worktree its own runtime" "A real run on a small app: a gitignored .env, and Postgres in Docker Compose on a hard-coded 5432."` Enter
Wait
Show
Sleep 2s
Type "treenv --version" Sleep 300ms Enter
Wait
Sleep 800ms
Type "cat .env compose.yaml" Sleep 300ms Enter
Wait
Sleep 3.5s

# 2. init
Hide
Type `clear; c "treenv init" "Prints the hook for each AI tool it finds in the repo (here: Claude Code). It never writes files."` Enter
Wait
Show
Sleep 2s
Type "treenv init" Sleep 300ms Enter
Wait
Sleep 4.5s

# 3. new
Hide
Type `clear; c "treenv new <branch>" "Start a task in its own worktree: copies .env, shifts its ports (+100 per slot), own Compose project, installs deps."` Enter
Wait
Show
Sleep 2.5s
Type "treenv new feature/login" Sleep 300ms Enter
Wait
Sleep 2s
Type "treenv new feature/search" Sleep 300ms Enter
Wait
Sleep 3.5s

# 4. ls
Hide
Type `clear; c "treenv ls" "Every worktree of this repo with its slot, ports and Compose project."` Enter
Wait
Show
Sleep 2s
Type "treenv ls" Sleep 300ms Enter
Wait
Sleep 4.5s

# 5. Real use inside a worktree.
Hide
Type `clear; c "Work in it as usual" "Its .env and plain docker compose already point at its own ports and containers, so it runs next to main."` Enter
Wait
Show
Sleep 2.5s
Type "cd ../myapp.treenv/feature-login && cat .env" Sleep 300ms Enter
Wait
Sleep 2.5s
Type "docker compose up -d" Sleep 300ms Enter
Wait
Sleep 1.5s
Type `docker compose ps --format "table {{.Name}}\t{{.Ports}}"` Sleep 300ms Enter
Wait
Sleep 4s

# 6. up
Hide
Type `clear; c "treenv up [path]" "A worktree made by another tool or plain git? up sets it up the same way. Safe to re-run any time."` Enter
Wait
Show
Sleep 2.5s
Type "cd ../../myapp && git worktree add -q -b hotfix ../hotfix" Sleep 300ms Enter
Wait
Sleep 800ms
Type "treenv up ../hotfix" Sleep 300ms Enter
Wait
Sleep 3.5s

# 7. new --stdin-json
Hide
Type `clear; c "treenv new --stdin-json" "What Claude Code's WorktreeCreate hook runs: JSON in, progress on stderr, the new path as the last line."` Enter
Wait
Show
Sleep 2.5s
Type `echo '{"name": "agent/fix-typo"}' | treenv new --stdin-json` Sleep 300ms Enter
Wait
Sleep 3.5s

# 8. down
Hide
Type `clear; c "treenv down [path]" "Pause a worktree: stops its containers but keeps its data, slot and env files."` Enter
Wait
Show
Sleep 2.5s
Type `docker ps --format "table {{.Names}}\t{{.Status}}"` Sleep 300ms Enter
Wait
Sleep 1.5s
Type "treenv down ../myapp.treenv/feature-login" Sleep 300ms Enter
Wait
Sleep 1s
Type `docker ps --format "table {{.Names}}\t{{.Status}}"` Sleep 300ms Enter
Wait
Sleep 3s

# 9. rm, and its safety checks.
Hide
Type `echo wip > ../myapp.treenv/feature-search/notes.md` Enter
Type `clear; c "treenv rm <branch>" "Done with a task? Removes the worktree through git, deletes its volumes, frees its slot. The branch is kept."` Enter
Wait
Show
Sleep 2.5s
Type "treenv rm feature/login" Sleep 300ms Enter
Wait
Sleep 1s
Type `git branch --list "feature/*"` Sleep 300ms Enter
Wait
Sleep 2s
Type "treenv rm main" Sleep 300ms Enter
Wait
Sleep 2s
Type "treenv rm feature/search" Sleep 300ms Enter
Wait
Sleep 3s
Type "treenv ls" Sleep 300ms Enter
Wait
Sleep 5s

# End on an empty prompt so the loop restarts cleanly on the first caption.
Hide
Type "clear" Enter
Wait
Show
Sleep 700ms
