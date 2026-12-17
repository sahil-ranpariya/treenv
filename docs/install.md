---
title: Install on macOS, Linux and Windows
nav_title: Install
description: Install treenv with Homebrew, npm, go install or a release archive on macOS, Linux and Windows. Requirements, checksums, upgrade and uninstall steps.
---

| Method | Command |
|---|---|
| Homebrew (macOS, Linux) | `brew install sahil-ranpariya/tap/treenv` |
| npm (macOS, Linux, Windows) | `npm install -g treenv` |
| Go 1.24+ | `go install github.com/sahil-ranpariya/treenv/cmd/treenv@latest` |

Check that it works:

```sh
treenv --version
```

To try it without installing, run `npx treenv@latest init` inside a git repo. It prints hook config and writes nothing.

## Requirements

- **git 2.31** or newer.
- **Docker Compose 2.24** or newer, only if your repo has a compose file. Without Docker, treenv warns, skips Compose isolation and does everything else.
- The **package managers** your lockfiles need. A missing one is skipped with a warning.
- **Node 18+** for the npm package, which is a thin launcher around the native binary.

## Release archive

Download the archive for your system and `checksums.txt` from [GitHub Releases](https://github.com/sahil-ranpariya/treenv/releases), check it, then put `treenv` on your `PATH`:

```sh
sha256sum -c checksums.txt --ignore-missing   # macOS: shasum -a 256 -c checksums.txt --ignore-missing
```

The binaries aren't notarized, so macOS may refuse to open a downloaded one. Allow it under System Settings → Privacy & Security, or run `xattr -dr com.apple.quarantine /path/to/treenv`. Homebrew and npm avoid this.

## Upgrade

```sh
brew upgrade treenv             # Homebrew
npm install -g treenv@latest    # npm
```

## Uninstall

Run `treenv prune` first to list the merged worktrees you can clean up. If you want a worktree's Docker volumes deleted too, run `treenv rm <branch>` while Docker is running, before you uninstall. Then:

```sh
brew uninstall treenv           # or: npm uninstall -g treenv
```

Worktrees you keep are ordinary git worktrees and keep working.

Next: the [quick start](quick-start.md).
