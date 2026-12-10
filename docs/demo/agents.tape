# AI tools demo: the Claude Code hook (treenv new --stdin-json) and treenv up for any other tool.
# Rendered by .github/workflows/demo.yml with VHS (https://github.com/charmbracelet/vhs); real commands, real output.

Output docs/assets/agents.gif

Require git
Require treenv

Set Shell "bash"
Set FontSize 15
Set Width 1300
Set Height 540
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
Type `clear; c "Works with your AI coding tool" "treenv init prints the hook for the tools in your repo: Claude Code's runs treenv new; Cursor, worktrunk, gtr run treenv up."` Enter
Wait
Show
Sleep 2.5s
Type "treenv init" Sleep 300ms Enter
Wait
Sleep 3s
Type `echo '{"name": "agent/fix-typo"}' | treenv new --stdin-json` Sleep 300ms Enter
Wait
Sleep 2.5s
Type "git worktree add -q -b hotfix ../hotfix && cd ../hotfix && treenv up" Sleep 300ms Enter
Wait
Sleep 4s

# End on an empty prompt so the GIF loops cleanly.
Hide
Type "clear" Enter
Wait
Show
Sleep 600ms
