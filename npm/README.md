<p align="center">
  <img src="https://raw.githubusercontent.com/sahil-ranpariya/treenv/main/docs/assets/banner.svg" alt="treenv: give every git worktree its own runtime" width="820">
</p>

# treenv

Git worktrees isolate your code, not what it runs on. `treenv` gives every worktree its own **ports**, **`.env` files**, **Docker Compose project** and **installed dependencies**, so several branches or AI agents can run side by side. Ports hard-coded in your source code aren't shifted, and a Compose folder whose `.env` is committed skips Compose isolation: see [which ports treenv owns](https://github.com/sahil-ranpariya/treenv#which-ports-treenv-owns) and [troubleshooting](https://github.com/sahil-ranpariya/treenv#troubleshooting).

```sh
npm install -g treenv
```

```console
$ cd ~/code/myapp
$ treenv new feature/login     # worktree in ../myapp.treenv/feature-login; ports +100 per slot (slot 1: +100, slot 2: +200)
$ treenv ls                    # every worktree with its slot and ports
$ treenv rm feature/login      # stop containers, remove the worktree, delete its Docker volumes, free the slot
```

`treenv rm` deletes the worktree's Compose volumes (its databases) without asking, once git has removed the worktree. Back up any data you need first.

Already have a worktree? Run `treenv up` inside it.

This package bundles the native binaries for macOS, Linux and Windows (x64 and arm64) behind a small Node launcher. It has no dependencies and no install scripts.

**Docs:** [Quick start](https://github.com/sahil-ranpariya/treenv#quick-start) · [Hooks for Claude Code, Cursor, Codex](https://github.com/sahil-ranpariya/treenv#hooks-for-your-tools) · [AI prompts](https://github.com/sahil-ranpariya/treenv#ai-prompts) · [Configuration](https://github.com/sahil-ranpariya/treenv#configuration) · [Troubleshooting](https://github.com/sahil-ranpariya/treenv#troubleshooting)

MIT licensed. Source and issues: https://github.com/sahil-ranpariya/treenv
