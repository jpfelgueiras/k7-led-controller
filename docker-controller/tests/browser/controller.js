import { test as base, expect } from '@playwright/test';
import { execFileSync, spawn } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { once } from 'node:events';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { createConnection, createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const moduleDir = fileURLToPath(new URL('../..', import.meta.url));

async function requireOfflineLamp() {
  const socket = createConnection({ host: '127.0.0.1', port: 1 });
  socket.setTimeout(1000, () => socket.destroy(new Error('Lamp port probe timed out')));
  try {
    await once(socket, 'connect');
    throw new Error('Tests require closed 127.0.0.1:1');
  } catch (error) {
    if (error.code !== 'ECONNREFUSED') throw error;
  } finally {
    socket.destroy();
  }
}

async function loopbackPort() {
  const socket = createServer();
  socket.listen(0, '127.0.0.1');
  await once(socket, 'listening');
  const port = socket.address().port;
  await new Promise(resolve => socket.close(resolve));
  return port;
}

export const test = base.extend({
  binary: [async ({}, use) => {
    const dir = await mkdtemp(join(tmpdir(), 'k7-browser-build-'));
    try {
      const binary = join(dir, 'k7-controller');
      execFileSync('go', ['run', './cmd/ui-assemble', '-source', '../shared-ui', '-extension', 'web', '-output', 'build/ui'], { cwd: moduleDir });
      execFileSync('go', ['build', '-trimpath', '-buildvcs=false', '-o', binary, './cmd/k7-controller'], { cwd: moduleDir });
      await use(binary);
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  }, { scope: 'worker', timeout: 120000 }],

  controller: async ({ binary }, use) => {
    const dir = await mkdtemp(join(tmpdir(), 'k7-browser-state-'));
    let child, exited, killTimer;
    try {
      await requireOfflineLamp();
      const port = await loopbackPort();
      const url = 'http://127.0.0.1:' + port;
      const password = randomBytes(32).toString('hex');
      const secret = join(dir, 'bootstrap');
      await writeFile(secret, password, { mode: 0o600 });
      child = spawn(binary, [], {
        cwd: moduleDir, stdio: ['ignore', 'ignore', 'pipe'],
        env: {
          TZ: 'Europe/Lisbon', SECURITY_MODE: 'insecure-development',
          HTTP_HOST: '127.0.0.1', HTTP_PORT: String(port),
          K7_HOST: '127.0.0.1', K7_BIND_IP: '127.0.0.1', K7_PORT: '1',
          ADMIN_PASSWORD_FILE: secret, DATA_DIR: join(dir, 'data'),
        },
      });
      let errors = '';
      child.stderr.on('data', chunk => { errors = (errors + chunk).slice(-4096); });
      exited = once(child, 'exit');
      await Promise.race([
        exited.then(() => { throw new Error('Controller exited before ready: ' + errors); }),
        expect.poll(async () => {
          try {
            const ready = await fetch(url + '/health/ready', { signal: AbortSignal.timeout(1000) });
            return (await ready.json()).status;
          } catch { return ''; }
        }, { timeout: 10000 }).toBe('ready'),
      ]);
      await use({ url, password });
      expect(child.exitCode, 'controller stopped during test').toBeNull();
      expect(child.signalCode, 'controller received unexpected signal').toBeNull();
    } finally {
      try {
        if (child && child.exitCode === null && child.signalCode === null) {
          child.kill('SIGTERM');
          killTimer = setTimeout(() => child.kill('SIGKILL'), 16000);
          const [code, signal] = await exited;
          expect({ code, signal }).toEqual({ code: 0, signal: null });
        }
      } finally {
        clearTimeout(killTimer);
        await rm(dir, { recursive: true, force: true });
      }
    }
  },
});
