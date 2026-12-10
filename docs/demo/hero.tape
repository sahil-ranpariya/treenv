# Hero demo: one app, three branches, running at the same time.
# Rendered by .github/workflows/demo.yml with VHS (https://github.com/charmbracelet/vhs); real commands, real output.

Output docs/assets/hero.gif

Require git
Require node
Require curl
Require treenv

Set Shell "bash"
Set FontSize 15
Set Width 1300
Set Height 460
Set Padding 20
Set WindowBar Colorful
Set Framerate 24
Set Theme "GitHub Dark"
Set TypingSpeed 35ms
# Wait for the next prompt instead of guessing how long a command takes.
Set WaitPattern /\$\s*$/
Set WaitTimeout 120s

Source docs/demo/setup.tape

Hide
Type `clear; c "Run every branch of your app at the same time" "Each worktree gets its own ports and env files (and its own Docker Compose database), so nothing collides."` Enter
Wait
Show
Sleep 2.5s
Type "treenv new feat/login" Sleep 300ms Enter
Wait
Sleep 1.2s
Type "treenv new feat/search" Sleep 300ms Enter
Wait
Sleep 1.2s
Type "for wt in . ../myapp.treenv/*; do $wt/dev; done" Sleep 300ms Enter
Wait
Sleep 1s
Type "curl -s localhost:3000 localhost:3100 localhost:3200" Sleep 300ms Enter
Wait
Sleep 4.5s

# Stop the three servers, then end on an empty prompt so the GIF loops cleanly.
Hide
Type "for f in /tmp/demo/myapp/.pid /tmp/demo/myapp.treenv/*/.pid; do kill $(cat $f); done; clear" Enter
Wait
Show
Sleep 600ms
