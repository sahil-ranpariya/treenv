# Contributing to treenv

Bug reports, ideas and pull requests are welcome. Please follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## Before you start

- **Bugs:** open an issue with the bug form.
- **Features:** open an issue or a discussion first, so you don't build something that won't be merged.
- **Vulnerabilities:** report them privately, see [SECURITY.md](SECURITY.md).

## Build and test

You need git 2.31+ and Go 1.24+. Node 18+ is only needed for the npm launcher test.

```sh
go vet ./... && go test ./...          # Docker tests skip when Docker isn't available
node --test npm/test/launcher.test.js  # the npm launcher (macOS, Linux)
```

CI runs the same on Linux, macOS and Windows.

## Pull requests

- Keep each one to a single change, with a test for new behaviour.
- Update the README and the site pages in `docs/` when behaviour changes.
- Keep treenv's safety rules: never edit a committed file, never delete the user's files, never kill a process.
