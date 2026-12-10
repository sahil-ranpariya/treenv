# Docker Compose demo: each worktree gets its own Postgres on its own port.
# Rendered by .github/workflows/demo.yml with VHS (https://github.com/charmbracelet/vhs); real commands, real output.

Output docs/assets/compose.gif

Require git
Require docker
Require treenv

Set Shell "bash"
Set FontSize 15
Set Width 1300
Set Height 620
Set Padding 20
Set WindowBar Colorful
Set Framerate 24
Set Theme "GitHub Dark"
Set TypingSpeed 35ms
# Wait for the next prompt instead of guessing how long a command takes.
Set WaitPattern /\$\s*$/
Set WaitTimeout 120s

Source docs/demo/setup.tape

# The app gets Postgres on a hard-coded 5432 in Compose, and a DATABASE_URL pointing at it.
Hide
Type `docker pull -q postgres:16-alpine >/dev/null` Enter
Wait
Type `printf 'services:\n  db:\n    image: postgres:16-alpine\n    environment:\n      POSTGRES_PASSWORD: app\n    ports:\n      - "5432:5432"\n' > compose.yaml && printf 'DATABASE_URL=postgres://postgres:app@localhost:5432/app\n' >> .env && git add compose.yaml && git commit -qm compose` Enter
Wait
Type `clear; c "Its own database, in every worktree" "Each worktree gets its own Compose project and host ports, so plain docker compose up works in all of them at once."` Enter
Wait
Show
Sleep 2.5s
Type "treenv new feat/login" Sleep 300ms Enter
Wait
Sleep 1.2s
Type "docker compose up -d" Sleep 300ms Enter
Wait
Sleep 1s
Type "cd ../myapp.treenv/feat-login && docker compose up -d" Sleep 300ms Enter
Wait
Sleep 1s
Type `docker ps --format "table {{.Names}}\t{{.Ports}}"` Sleep 300ms Enter
Wait
Sleep 3.5s
Type "treenv down" Sleep 300ms Enter
Wait
Sleep 800ms
Type `docker ps --format "table {{.Names}}\t{{.Ports}}"` Sleep 300ms Enter
Wait
Sleep 4s

# Remove both projects and their volumes, then end on an empty prompt so the GIF loops cleanly.
Hide
Type "docker compose down -v -t 0 >/dev/null 2>&1; cd /tmp/demo/myapp && docker compose down -v -t 0 >/dev/null 2>&1; clear" Enter
Wait
Show
Sleep 600ms
