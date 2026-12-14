# Security policy

## Reporting a vulnerability

Please report it privately through [GitHub's security advisories](https://github.com/sahil-ranpariya/treenv/security/advisories/new), not in a public issue or discussion.

Include the treenv version (`treenv --version`), your OS, and the steps to reproduce it. You can expect a first reply within 7 days.

## Supported versions

Only the latest release gets security fixes.

## Verifying a download

From v0.2.1, each archive on GitHub Releases carries signed build provenance:

```sh
gh attestation verify <archive> -R sahil-ranpariya/treenv
```

## What treenv does with untrusted branches

See [Security](README.md#security) in the README.
