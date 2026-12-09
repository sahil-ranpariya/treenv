<p align="center">
  <img src="https://raw.githubusercontent.com/sahil-ranpariya/treenv/main/docs/assets/banner.svg" alt="treenv: give every git worktree its own runtime" width="820">
</p>

# treenv

Git worktrees isolate your code, not what it runs on. `treenv` gives every worktree its own **ports**, **`.env` files**, **Docker Compose project** and **installed dependencies**, so several branches or AI agents can run side by side.

```sh
npm install -g treenv
```

```console
$ cd ~/code/myapp
$ treenv new feature/login     # worktree in ../myapp.treenv/feature-login on ports +100
$ treenv ls                    # every worktree with its slot and ports
$ treenv rm feature/login      # stop containers, remove the worktree, free the slot
```

Already have a worktree? Run `treenv up` inside it.

This package bundles the native binaries for macOS, Linux and Windows (x64 and arm64) behind a small Node launcher. It has no dependencies and no install scripts.

**Docs:** [Quick start](https://github.com/sahil-ranpariya/treenv#quick-start) · [Hooks for Claude Code, Cursor, Codex](https://github.com/sahil-ranpariya/treenv#hooks-for-your-tools) · [AI prompts](https://github.com/sahil-ranpariya/treenv#ai-prompts) · [Configuration](https://github.com/sahil-ranpariya/treenv#configuration) · [Troubleshooting](https://github.com/sahil-ranpariya/treenv#troubleshooting)

MIT licensed. Source and issues: https://github.com/sahil-ranpariya/treenv
