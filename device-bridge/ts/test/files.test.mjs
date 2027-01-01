import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import {
  chmodSync, existsSync, linkSync, mkdirSync, mkdtempSync, readFileSync, renameSync,
  rmSync, statSync, symlinkSync, truncateSync, writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { Worker } from 'node:worker_threads';
import { FileExecutor } from '../dist/executors/files.js';
import { ReceiptLedger } from '../dist/core/receipts.js';
import { DeviceError } from '../dist/core/types.js';

function setup(t, capabilities = ['read', 'create', 'count-lines']) {
  const base = mkdtempSync(join(tmpdir(), 'kiko-files-'));
  const root = join(base, 'shared');
  mkdirSync(root);
  const files = new FileExecutor(root, capabilities);
  t.after(() => {
    files.close();
    rmSync(base, { recursive: true, force: true });
  });
  const run = (tool, args, signal = new AbortController().signal) => files.execute(op(tool, args), signal);
  return { base, root, files, run };
}

function op(tool, args) {
  return {
    operation_id: randomUUID(), tool: 'device_' + tool, arguments: args,
    expires_at: new Date(Date.now() + 10_000).toISOString(),
  };
}

function error(code) {
  return value => value instanceof DeviceError && value.code === code && value.message === code;
}

test('exclusive UTF-8 creation, exact readback and real wc -l on a descriptor', async t => {
  const { root, run } = setup(t);
  mkdirSync(join(root, 'nested'));
  const path = 'nested/-v ;$(literal) "案".txt';
  const text = '一\r\n二\nthird';
  const bytes = Buffer.byteLength(text);
  assert.deepEqual(await run('create_text', { path, text }), { path, bytes });
  assert.equal(statSync(join(root, path)).mode & 0o777, 0o600);
  assert.deepEqual(await run('read_text', { path }), { text, truncated: false });
  assert.deepEqual(await run('run_action', { path, action: 'count-lines' }), { exit_code: 0, line_count: 2 });
  await assert.rejects(run('create_text', { path, text: 'replacement' }), error('already_exists'));
  assert.equal(readFileSync(join(root, path), 'utf8'), text);
  await assert.rejects(run('run_action', { path, action: 'count-lines', args: '--version' }), error('invalid_arguments'));
  await assert.rejects(run('run_action', { path, action: 'echo' }), error('invalid_arguments'));
});

test('the pinned directory survives renames without following a replacement', async t => {
  const { base, root, run } = setup(t);
  const old = join(base, 'original');
  renameSync(root, old);
  mkdirSync(root);
  writeFileSync(join(root, 'replaced'), 'private');
  await assert.rejects(run('read_text', { path: 'replaced' }), error('file_not_found'));
  await run('create_text', { path: 'report', text: 'safe' });
  assert.equal(readFileSync(join(old, 'report'), 'utf8'), 'safe');
  assert.equal(existsSync(join(root, 'report')), false);
});

test('reject traversal, symlinks, hard links, FIFO, directories and control characters', async t => {
  const { base, root, run } = setup(t);
  const secret = join(base, 'secret');
  writeFileSync(secret, 'private');
  symlinkSync(base, join(root, 'alias'));
  symlinkSync(secret, join(root, 'link'));
  linkSync(secret, join(root, 'hard'));
  mkdirSync(join(root, 'dir'));
  execFileSync('/usr/bin/mkfifo', [join(root, 'fifo')]);
  assert.throws(() => new FileExecutor(join(root, 'alias')), error('unsafe_path'));
  for (const path of [
    '', '/', '/secret', './secret', '../secret', 'alias/secret', 'dir/../secret', 'dir//file',
    'link', 'hard', 'dir', 'fifo', 'x\0y', 'x\\..\\y', 'x\u202ey', 'a'.repeat(256),
    'a/'.repeat(32) + 'b', ('b'.repeat(250) + '/').repeat(4) + 'c'.repeat(21),
  ]) {
    await assert.rejects(run('read_text', { path }), error('unsafe_path'));
    await assert.rejects(run('run_action', { path, action: 'count-lines' }), error('unsafe_path'));
  }
  for (const path of ['../output', 'alias/output']) {
    await assert.rejects(run('create_text', { path, text: 'private' }), error('unsafe_path'));
  }
  assert.equal(existsSync(join(base, 'output')), false);
  assert.equal(readFileSync(secret, 'utf8'), 'private');
});

test('reject invalid text and oversized files, truncate only on a UTF-8 boundary', async t => {
  const { root, run } = setup(t);
  const path = 'text';
  const file = join(root, path);
  const text = 'a'.repeat(32767);
  writeFileSync(file, text + '🙂');
  assert.deepEqual(await run('read_text', { path }), { text, truncated: true });
  for (const invalid of [Buffer.from([0xc0, 0xaf]), Buffer.from([0xc3]), 'x\0y']) {
    writeFileSync(file, invalid);
    await assert.rejects(run('read_text', { path }), error('invalid_text'));
  }
  for (const invalid of [text + '🙂', '\uD800', '\0']) {
    await assert.rejects(run('create_text', { path: 'new', text: invalid }), error('invalid_arguments'));
  }
  assert.equal(existsSync(join(root, 'new')), false);
  truncateSync(file, 16 * 1024 * 1024 + 1);
  await assert.rejects(run('read_text', { path }), error('file_too_large'));
  await assert.rejects(run('run_action', { path, action: 'count-lines' }), error('file_too_large'));
});

test('capability, deadline and cancellation checks prevent side effects', async t => {
  const { root, files, run } = setup(t, ['read']);
  const path = 'demo';
  const request = op('create_text', { path, text: 'test' });
  await assert.rejects(run('create_text', request.arguments), error('permission_denied'));
  await assert.rejects(run('run_action', { path, action: 'count-lines' }), error('permission_denied'));
  await assert.rejects(run('read_text', { path, text: 'wrong' }), error('invalid_arguments'));
  assert.throws(() => new FileExecutor(root, ['window']), error('invalid_policy'));
  const writable = new FileExecutor(root, ['create']);
  t.after(() => writable.close());
  await assert.rejects(writable.execute(request, AbortSignal.abort()), error('cancelled'));
  request.expires_at = '2000-01-01T00:00:00Z';
  await assert.rejects(writable.execute(request, new AbortController().signal), error('expired'));
  assert.equal(existsSync(join(root, path)), false);
  files.close();
  files.close();
  await assert.rejects(run('read_text', { path }), error('device_unavailable'));
});

test('cancel wc and close during execution both wait for the child to exit', async t => {
  const { root, files, run } = setup(t);
  const path = 'input';
  writeFileSync(join(root, path), 'test');
  const controller = new AbortController();
  const first = run('run_action', { path, action: 'count-lines' }, controller.signal);
  controller.abort();
  await assert.rejects(first, error('cancelled'));
  const second = run('run_action', { path, action: 'count-lines' });
  files.close();
  await assert.rejects(second, error('cancelled'));
});

test('concurrent exclusive create permits exactly one writer across workers', async t => {
  const { root } = setup(t);
  const source = [
    'import { workerData } from "node:worker_threads";',
    'const {FileExecutor} = await import(workerData.module);',
    'const files = new FileExecutor(workerData.root, ["create"]);',
    'try { await files.execute(workerData.request, new AbortController().signal); }',
    'catch (e) { if(e.code !== "already_exists") throw e; process.exitCode = 2; }',
    'finally { files.close(); }',
  ].join('\n');
  const results = await Promise.all(Array.from({ length: 8 }, (_, index) => new Promise((resolve, reject) => {
    const workerData = {
      module: new URL('../dist/executors/files.js', import.meta.url).href,
      root, request: op('create_text', { path: 'unique', text: String(index) }),
    };
    const worker = new Worker(new URL('data:text/javascript,' + encodeURIComponent(source)), { workerData });
    worker.once('error', reject);
    worker.once('exit', resolve);
  })));
  assert.equal(results.filter(code => code === 0).length, 1);
  assert.equal(results.filter(code => code === 2).length, 7);
  assert.equal(readFileSync(join(root, 'unique'), 'utf8'), String(results.indexOf(0)));
});

test('private JSONL ledger is exclusive, metadata-only and separated from the share', t => {
  const { base, root, files } = setup(t);
  const grant = randomUUID();
  const alias = join(base, 'alias');
  symlinkSync(root, alias);
  for (const path of [base, root, join(root, 'state'), join(alias, 'new', 'state')]) {
    assert.throws(() => files.validateLedgerLocation(path), error('invalid_policy'));
  }
  const state = join(base, 'shared-state');
  files.validateLedgerLocation(state);
  const ledger = new ReceiptLedger(state, grant);
  t.after(() => ledger.close());
  files.validateLedgerLocation(state);
  const item = op('create_text', { path: 'sensitive', text: 'secret' });
  ledger.append(item, 'started');
  ledger.append(item, 'succeeded');
  const path = join(state, grant.toUpperCase() + '.receipts');
  assert.equal(statSync(path).mode & 0o777, 0o600);
  assert.equal(statSync(state).mode & 0o777, 0o700);
  const lines = readFileSync(path, 'utf8').trim().split('\n').map(row => JSON.parse(row));
  assert.deepEqual(lines.map(record => record.status), ['started', 'succeeded']);
  for (const row of lines) {
    assert.deepEqual(Object.keys(row).sort(), ['operation_id', 'status', 'time', 'tool']);
    assert.equal(row.operation_id, item.operation_id);
    assert.equal(row.tool, 'device_create_text');
    assert.ok(Number.isFinite(Date.parse(row.time)));
  }
  assert.throws(() => new ReceiptLedger(state, grant), error('ledger_unavailable'));
  assert.throws(() => new ReceiptLedger(state, '../invalid'), error('ledger_unavailable'));
  assert.throws(() => new ReceiptLedger(alias, randomUUID()), error('ledger_unavailable'));
  ledger.close();
  ledger.close();
  assert.throws(() => ledger.append(item, 'failed'), error('ledger_unavailable'));
  chmodSync(state, 0o755);
  assert.throws(() => new ReceiptLedger(state, randomUUID()), error('ledger_unavailable'));
});
