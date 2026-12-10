# Cleanup demo: rm removes a finished worktree and refuses the main checkout and uncommitted work.
# Rendered by .github/workflows/demo.yml with VHS (https://github.com/charmbracelet/vhs); real commands, real output.

Output docs/assets/cleanup.gif

Require git
Require treenv

Set Shell "bash"
Set FontSize 15
Set Width 1300
Set Height 440
Set Padding 20
Set WindowBar Colorful
Set Framerate 24
Set Theme "GitHub Dark"
Set TypingSpeed 35ms
# Wait for the next prompt instead of guessing how long a command takes.
Set WaitPattern /\$\s*$/
Set WaitTimeout 120s

Source docs/demo/setup.tape

# Two worktrees; feat/search has uncommitted work.
Hide
Type `treenv new feat/login >/dev/null 2>&1; treenv new feat/search >/dev/null 2>&1; echo wip > ../myapp.treenv/feat-search/notes.md` Enter
Wait
Type `clear; c "Clean up without losing work" "treenv rm removes a finished worktree and frees its slot, but refuses your main checkout and uncommitted work."` Enter
Wait
Show
Sleep 2.5s
Type "treenv ls" Sleep 300ms Enter
Wait
Sleep 2.5s
Type "treenv rm feat/login" Sleep 300ms Enter
Wait
Sleep 800ms
Type "treenv rm feat/search" Sleep 300ms Enter
Wait
Sleep 2s
Type "treenv rm main" Sleep 300ms Enter
Wait
Sleep 1.5s
Type "treenv ls" Sleep 300ms Enter
Wait
Sleep 4s

# End on an empty prompt so the GIF loops cleanly.
Hide
Type "clear" Enter
Wait
Show
Sleep 600ms
