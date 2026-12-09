# Terminal demo for the README, rendered by .github/workflows/demo.yml (VHS: https://github.com/charmbracelet/vhs).
# Re-record after output changes: open a PR touching docs/demo/ or run the "demo" workflow, then commit its demo.gif artifact
# to docs/assets/demo.gif.

Output docs/assets/demo.gif

Require git
Require docker
Require treenv

Set Shell "bash"
Set FontSize 15
Set Width 1520
Set Height 820
Set Padding 24
Set Theme "GitHub Dark"
Set TypingSpeed 35ms
# Wait for the next prompt instead of guessing how long a command takes.
Set WaitPattern /\$\s*$/
Set WaitTimeout 60s

# A throwaway repo: a gitignored .env and a Compose file with a hard-coded host port.
Hide
Type `export PS1='\[\e[32m\]myapp\[\e[0m\] $ ' && mkdir -p /tmp/d && cd /tmp/d && git init -q -b main myapp && cd myapp` Enter
Type `git config user.email demo@example.com && git config user.name demo` Enter
Type `printf '.env\n' > .gitignore && printf 'PORT=3000\nDATABASE_URL=postgres://app:app@localhost:5432/app\n' > .env` Enter
Type `printf 'services:\n  db:\n    image: postgres:16\n    ports:\n      - "5432:5432"\n' > compose.yaml` Enter
Type `git add .gitignore compose.yaml && git commit -qm init && clear` Enter
Sleep 500ms
Show

Type "cat .env" Sleep 300ms Enter
Wait
Sleep 1.5s

Type "treenv new feature/login" Sleep 300ms Enter
Wait
Sleep 2s

Type "treenv new feature/search" Sleep 300ms Enter
Wait
Sleep 2s

Type "treenv ls" Sleep 300ms Enter
Wait
Sleep 3.5s

Type "cat ../myapp.treenv/feature-login/.env" Sleep 300ms Enter
Wait
Sleep 5s
