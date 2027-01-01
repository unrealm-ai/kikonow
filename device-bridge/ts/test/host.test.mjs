import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { once } from 'node:events';
import { mkdtempSync, mkdirSync, rmSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createInterface } from 'node:readline';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const main = fileURLToPath(new URL('../dist/main.js', import.meta.url));
const host = [main, 'host', '--stdio'];
const line = msg => JSON.stringify(msg) + '\n';

function run(args, input = '') {
  const child = spawnSync(process.execPath, args, { input, encoding: 'utf8', timeout: 10000 });
  assert.ifError(child.error);
  return child;
}

test('CLI rejects extra capabilities, duplicate arguments and secrets in argv before pairing', () => {
  const server = ['--server', 'http://127.0.0.1:1'];
  for (const args of [
    ['serve', '--root', '.', '--allow', 'read,shell'],
    ['serve', '--root', '.', '--allow', 'read,read'],
    ['serve', '--root', '.', '--window-picker'],
    ['serve', '--root', '.', ...server],
    ['authorize', '--password', 'secret'],
    ['revoke', '--grant', randomUUID(), '--cookie', 'secret'],
  ]) {
    const { status, stdout, stderr } = run([main, ...args, ...server]);
    assert.equal(status, 1);
    assert.equal(stdout, '');
    assert.equal(stderr, 'error=invalid_policy\n');
  }
});

test('host confines stdout to JSON, rejects arbitrary methods and closes on oversized frames', () => {
  const input = '{!\n' + line({ id: 'x', method: 'exec' }) +
    line({ id: 'v', method: 'start', params: { version: 2 } }) +
    line({ id: 'cookie', method: 'start', params: { version: 1, cookie: 'secret' } }) +
    line({ id: 'late', method: 'confirm', params: { grant_id: randomUUID() } }) +
    'a'.repeat(16385);
  const { status, stdout, stderr } = run(host, input);
  assert.equal(status, 1);
  assert.equal(stderr, '');
  assert.doesNotMatch(stdout, /secret/);
  const events = stdout.trim().split('\n').map(s => JSON.parse(s));
  assert.equal(events.shift().event, 'ready');
  assert.equal(events.pop().event, 'stopped');
  assert.deepEqual(events.map(e => e.error), ['invalid_json', 'unknown_method', 'unsupported_protocol',
    'invalid_arguments', 'stale_confirmation', 'frame_too_large']);
});

async function start(t) {
  const dir = mkdtempSync(join(tmpdir(), 'kiko-host-'));
  const root = join(dir, '文件');
  mkdirSync(root);
  const paths = [];
  const grant_id = randomUUID();
  const expires_at = new Date(Date.now() + 60000).toISOString();
  const server = createServer(async (req, res) => {
    for await (const _ of req) { /* consume request */ }
    const path = req.url.split('/').pop();
    paths.push(path);
    if (path === 'device-pairings') {
      res.writeHead(201).end(line({ user_code: 'DEMO-1234', device_code: 'secret-pair', expires_at, interval: 1 }));
    } else if (path === 'exchange') {
      res.writeHead(200).end(line({ token: 'secret-grant', mode: 'any', workspace_id: randomUUID(),
        workspace_name: 'Demo', owner_name: 'Owner', device_id: randomUUID(), grant_id, capabilities: ['read'], expires_at }));
    } else if (path !== 'poll') res.writeHead(204).end();
  });
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  const child = spawn(process.execPath, host, { cwd: dir });
  const exit = once(child, 'close');
  const lines = createInterface({ input: child.stdout })[Symbol.asyncIterator]();
  let stderr = '';
  child.stderr.on('data', chunk => { stderr += chunk; });
  t.after(() => {
    child.kill();
    server.closeAllConnections();
    server.close();
    rmSync(dir, { recursive: true, force: true });
  });
  async function next() {
    const { value } = await lines.next();
    assert.ok(value);
    assert.doesNotMatch(value, /secret|文件/);
    return JSON.parse(value);
  }
  const send = (id, method, params) => child.stdin.write(line({ id, method, params }));
  const ready = await next();
  assert.equal(ready.version, 1);
  assert.deepEqual(ready.capabilities, ['read', 'create', 'count-lines']);
  const params = { version: 1, root, state_dir: join(dir, 'state'), server: 'http://127.0.0.1:' + server.address().port };
  // A UTF-8 code point may span pipe reads.
  const frame = Buffer.from(line({ id: 's', method: 'start', params }));
  const at = frame.indexOf('文') + 1;
  child.stdin.write(frame.subarray(0, at));
  child.stdin.write(frame.subarray(at));
  assert.deepEqual(await next(), { id: 's', ok: true });
  assert.equal((await next()).user_code, 'DEMO-1234');
  const event = await next();
  assert.equal(event.event, 'confirmation_required');
  assert.equal(event.session_id, 's');
  assert.equal(event.grant.grant_id, grant_id);
  assert.deepEqual(paths, ['device-pairings', 'exchange']);
  async function finish(status = 0) {
    assert.deepEqual(await next(), { session_id: 's', event: 'stopped' });
    assert.deepEqual(await exit, [status, null]);
    assert.equal(stderr, '');
    assert.equal(paths.at(-1), 'close');
  }
  return { send, next, grant_id, paths, finish, eof: () => child.stdin.end() };
}

test('host requires matching consent and cleanly stops without waiting for EOF', { timeout: 15000 }, async t => {
  const { send, next, grant_id, paths, finish } = await start(t);
  send('dup', 'start', {});
  assert.equal((await next()).error, 'already_running');
  send('wrong', 'confirm', { grant_id: randomUUID() });
  assert.equal((await next()).error, 'stale_confirmation');
  assert.ok(!paths.includes('activate'));
  send('yes', 'confirm', { grant_id });
  assert.deepEqual(await next(), { id: 'yes', ok: true });
  assert.equal((await next()).event, 'online');
  send('stop', 'stop');
  assert.deepEqual(await next(), { id: 'stop', ok: true });
  await finish();
});

test('host denial closes the pending grant without activation', { timeout: 15000 }, async t => {
  const { send, next, grant_id, paths, finish } = await start(t);
  send('no', 'deny', { grant_id });
  assert.equal((await next()).ok, true);
  assert.equal((await next()).code, 'denied');
  await finish(1);
  assert.ok(!paths.includes('activate'));
});

test('host EOF during consent and after activation cannot resume the previous grant', { timeout: 15000 }, async t => {
  for (const approved of [false, true]) {
    const { send, next, grant_id, paths, finish, eof } = await start(t);
    if (approved) {
      send('yes', 'confirm', { grant_id });
      assert.equal((await next()).ok, true);
      assert.equal((await next()).event, 'online');
    }
    eof();
    await finish();
    assert.equal(paths.includes('activate'), approved);
  }
});
