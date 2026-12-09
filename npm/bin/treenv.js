#!/usr/bin/env node
// Runs the bundled native treenv. shortcut: Node stays resident as the parent (~46 MB), upgrade to per-platform packages if that matters.
const { spawnSync } = require('node:child_process');
const path = require('node:path');

const platform = `${process.platform}-${process.arch}`;
const exe = path.join(__dirname, '..', 'native', platform, process.platform === 'win32' ? 'treenv.exe' : 'treenv');

// No shell and inherited stdio: arguments are never interpreted, and stdin/stdout stream straight through.
const r = spawnSync(exe, process.argv.slice(2), { stdio: 'inherit' });
if (r.error) {
  console.error(`treenv: cannot run the ${platform} binary (${r.error.code}). Supported: linux, darwin, win32 on x64 and arm64.`);
  process.exit(1);
}
if (r.signal) process.kill(process.pid, r.signal);
process.exit(r.status ?? 1);
