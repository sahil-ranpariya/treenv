---
title: Hooks for Claude Code and Cursor
nav_title: Hooks
description: Copy-paste worktree hooks that run treenv from Claude Code, Cursor, Codex, worktrunk, gtr or plain git, so each new worktree gets its own ports and .env.
---

treenv doesn't replace your worktree tool. It's the setup step the tool calls. Run `treenv init` in your repo to print the snippet for each tool it finds (it writes nothing), or copy one below.

## Claude Code

In `.claude/settings.json`:

```json
{
  "hooks": {
    "WorktreeCreate": [
      { "hooks": [{ "type": "command", "command": "treenv new --stdin-json" }] }
    ]
  }
}
```

This hook replaces Claude Code's own worktree creation: treenv creates the worktree and prints its path on the last line, which Claude Code reads. Command hooks time out after 600 seconds by default, so raise `timeout` if your install is slower.

Remove these worktrees with `treenv rm <branch>`, so their volumes are deleted too.

## Cursor

In `.cursor/worktrees.json`:

```json
{
  "setup-worktree": ["treenv up"]
}
```

## Codex

Codex's docs name no config file for this, and this snippet is unverified. Paste it as the local environment's setup script in the Codex app settings, and check [the Codex docs](https://learn.chatgpt.com/docs/environments/local-environment):

```sh
treenv up
```

## worktrunk

In `.config/wt.toml` (worktrunk asks you to approve project hooks on their first run):

```toml
pre-start = "treenv up"
```

## gtr

In `.gtrconfig`, then run `git gtr trust`:

```ini
[hooks]
    postCreate = treenv up
```

## Plain git

```sh
git worktree add -b hotfix ../myapp-hotfix
cd ../myapp-hotfix && treenv up
```

## Run it on every dev start

From v0.2.0, `treenv up` skips an install whose lockfile hasn't changed (your own `install.commands` still run every time), so it's cheap enough to run before every dev start. That also covers worktrees that no hook set up:

```json
{
  "scripts": {
    "predev": "treenv up"
  }
}
```

If your package manager skips `pre` scripts, as Yarn 2+ does, write `"dev": "treenv up && <your dev command>"`. Everyone who runs the script needs treenv installed globally, not as a dev dependency: a fresh worktree has no `node_modules` yet.

See also: [configuration and port rules](configuration.md).
