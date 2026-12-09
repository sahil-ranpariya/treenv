#!/usr/bin/env node
// Runs the bundled native treenv. shortcut: Node stays resident as the parent (~46 MB), upgrade to per-platform packages if that matters.
const { spawn } = require('node:child_process');
const path = require('node:path');

const platform = `${process.platform}-${process.arch}`;
const exe = path.join(__dirname, '..', 'native', platform, process.platform === 'win32' ? 'treenv.exe' : 'treenv');

// No shell and inherited stdio: arguments are never interpreted, and stdin/stdout stream straight through.
const child = spawn(exe, process.argv.slice(2), { stdio: 'inherit' });

// A hook runner that times out signals only this launcher: pass it on so treenv doesn't keep running orphaned.
const signals = ['SIGINT', 'SIGTERM', 'SIGHUP'];
for (const sig of signals) process.on(sig, () => child.kill(sig));

child.on('error', (err) => {
  console.error(`treenv: cannot run the ${platform} binary (${err.code}). Supported: linux, darwin, win32 on x64 and arm64.`);
  process.exit(1);
});
child.on('exit', (code, signal) => {
  if (signal) {
    // Die by the same signal so callers see the usual 128+n status.
    for (const sig of signals) process.removeAllListeners(sig);
    process.kill(process.pid, signal);
    return;
  }
  process.exit(code ?? 1);
});
