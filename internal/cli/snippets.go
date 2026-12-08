package cli

import (
	"os"
	"path/filepath"
)

// snippet is a copy-paste hook for one tool. The README shows the same Text.
type snippet struct {
	Tool   string
	Detect func(root string) bool
	Text   string
}

func hasPath(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

// Formats checked against each tool's docs on 2026-12-08, except Codex (file name undocumented).
var snippets = []snippet{
	{
		Tool:   "Claude Code (.claude/settings.json; the hook replaces Claude's own worktree creation; remove with `treenv rm <branch>`)",
		Detect: func(root string) bool { return hasPath(root, ".claude") },
		Text: `{
  "hooks": {
    "WorktreeCreate": [
      { "hooks": [{ "type": "command", "command": "treenv new --stdin-json" }] }
    ]
  }
}`,
	},
	{
		Tool:   "Cursor (.cursor/worktrees.json)",
		Detect: func(root string) bool { return hasPath(root, ".cursor") },
		Text: `{
  "setup-worktree": ["treenv up"]
}`,
	},
	{
		Tool:   "Codex (unverified — check https://learn.chatgpt.com/docs/environments/local-environment: the docs name no config file, so paste this as the local environment's setup script in the Codex app settings)",
		Detect: func(root string) bool { return hasPath(root, ".codex") },
		Text:   `treenv up`,
	},
	{
		Tool:   "worktrunk (.config/wt.toml)",
		Detect: func(root string) bool { return hasPath(root, ".config/wt.toml") },
		Text:   `pre-start = "treenv up"`,
	},
	{
		Tool:   "gtr (.gtrconfig; then run `git gtr trust`)",
		Detect: func(root string) bool { return hasPath(root, ".gtrconfig") },
		Text: `[hooks]
    postCreate = treenv up`,
	},
}
