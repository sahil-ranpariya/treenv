// Checks the npm launcher with a fake native binary: exit codes pass through, and a signal sent
// only to the launcher (as a hook runner does on timeout) also stops treenv.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { spawn } = require('node:child_process');

const opts = { skip: process.platform === 'win32' && 'POSIX signals', timeout: 10000 };

function pkg(script) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'treenv-npm-'));
  fs.mkdirSync(path.join(dir, 'bin'));
  fs.copyFileSync(path.join(__dirname, '..', 'bin', 'treenv.js'), path.join(dir, 'bin', 'treenv.js'));
  const native = path.join(dir, 'native', `${process.platform}-${process.arch}`);
  fs.mkdirSync(native, { recursive: true });
  fs.writeFileSync(path.join(native, 'treenv'), `#!/bin/sh\n${script}\n`, { mode: 0o755 });
  return { dir, native };
}

function run(dir) {
  const p = spawn(process.execPath, [path.join(dir, 'bin', 'treenv.js')], { stdio: 'ignore' });
  return { p, done: new Promise((resolve) => p.on('exit', (code, signal) => resolve({ code, signal }))) };
}

test('exit code passes through', opts, async () => {
  const { done } = run(pkg('exit 7').dir);
  assert.deepStrictEqual(await done, { code: 7, signal: null });
});

test('SIGTERM to the launcher stops treenv too', opts, async () => {
  const { dir, native } = pkg('echo $$ > "$(dirname "$0")/pid"; exec sleep 60');
  const { p, done } = run(dir);
  const pidFile = path.join(native, 'pid');
  while (!fs.existsSync(pidFile) || !fs.readFileSync(pidFile, 'utf8').trim()) {
    await new Promise((r) => setTimeout(r, 20));
  }
  const child = Number(fs.readFileSync(pidFile, 'utf8'));
  p.kill('SIGTERM');
  assert.deepStrictEqual(await done, { code: null, signal: 'SIGTERM' });
  assert.throws(() => process.kill(child, 0), { code: 'ESRCH' });
});
