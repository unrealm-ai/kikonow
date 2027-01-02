import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { mkdtempSync, readFileSync, readdirSync, rmSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { runSession } from '../dist/core/session.js';
import { Transport } from '../dist/core/transport.js';
import { DeviceError } from '../dist/core/types.js';
import { validateAction, validateGrant, validTime } from '../dist/core/policy.js';

const future = (ms = 60000) => new Date(Date.now() + ms).toISOString();
const offer = (tool = 'device_create_text', args = { path: 'private.txt', text: 'private input' }) =>
  ({ kind: 'operation', operation_id: randomUUID(), tool, arguments: args, expires_at: future(8000) });

async function fixture(t) {
  const dir = mkdtempSync(join(tmpdir(), 'kiko-session-'));
  const controller = new AbortController();
  const grant = {
    grant_id: randomUUID(), device_id: randomUUID(), workspace_id: randomUUID(), mode: 'single',
    agent_id: randomUUID(), workspace_name: 'Example', owner_name: 'Owner', agent_name: 'Assistant',
    expires_at: future(), capabilities: ['create'], token: 'private-grant-token',
  };
  const f = {
    grant, controller, events: [], calls: [], offers: [], executed: [], dir,
    requests: suffix => f.calls.filter(c => c.path.endsWith(suffix)),
  };
  const server = createServer(async (req, res) => {
    const chunks = [];
    for await (const chunk of req) chunks.push(chunk);
    const raw = Buffer.concat(chunks).toString();
    const path = req.url.slice('/api/v1/'.length);
    const call = { path, headers: req.headers, raw, body: JSON.parse(raw), method: req.method };
    f.calls.push(call);
    const reply = f.override?.(call);
    if (reply === 'disconnect') return req.socket.destroy();
    if (reply === 'stall') return;
    const fallback = () => {
      if (path === 'device-pairings') return [201, {
        device_code: 'private-pair-token', user_code: 'ABCD-2345', interval: 1, expires_at: future(),
      }];
      if (path === 'device-pairings/exchange') return [200, grant];
      if (path.endsWith('/poll') && !call.body.operation_id) return [200, f.offers.shift() ?? { kind: 'cancel' }];
      return [204];
    };
    const [status, data, headers] = reply ?? fallback();
    res.writeHead(status, { 'Content-Type': 'application/json', ...headers });
    res.end(typeof data === 'string' ? data : JSON.stringify(data));
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => {
    controller.abort();
    server.closeAllConnections();
    server.close();
    rmSync(dir, { recursive: true, force: true });
  });
  const options = {
    server: 'http://127.0.0.1:' + server.address().port, name: 'Device', agentId: grant.agent_id,
    stateDir: dir, signal: controller.signal, onEvent: event => f.events.push(event),
    confirm: async approved => { f.approved = approved; return true; },
    executor: {
      capabilities: ['create'], validateLedgerLocation() {}, validate() {}, close() {},
      async execute(op) {
        f.executed.push(op);
        return { path: op.arguments.path, bytes: Buffer.byteLength(op.arguments.text) };
      },
    },
  };
  return Object.assign(f, { options, run: () => runSession(options) });
}

test('RFC3339 backend deadlines accept local offsets and reject normalized or unspecified dates', () => {
  for (const stamp of ['2027-01-01T03:22:00+08:00', '2024-02-29T10:24:30.123456789-03:30', '2026-12-31T02:05:59Z']) {
    assert.equal(validTime(stamp), true, stamp);
  }
  for (const stamp of ['2027-02-29T03:22:00+08:00', '2024-01-01T10:00:00', '2026-01-01T03:05:59+24:00',
    '2027-01-01T24:00:00Z', '2027-01-01T10:00:00+0100', '2027-01-01T10:00:00+01:60']) {
    assert.equal(validTime(stamp), false, stamp);
  }
});

test('pair, activate, reconnect, resend a lost receipt and replay only the receipt', async t => {
  const f = await fixture(t);
  const op = offer();
  op.expires_at = future(8 * 3600000 + 8000).replace('Z', '+08:00');
  f.offers.push(op, { ...op, arguments: { text: op.arguments.text, path: op.arguments.path } });
  f.override = ({ path }) => {
    if (path.endsWith('/activate') && f.requests('/activate').length === 1) return [503, 'gateway unavailable'];
    if (path.endsWith('/poll') && f.requests('/poll').length === 1) return [409, { error: { code: 'poll_in_progress' } }];
    if (path.endsWith('/complete') && f.requests('/complete').length === 1) return 'disconnect';
  };
  await f.run();
  assert.equal(f.executed.length, 1);
  assert.equal(f.requests('/start').length, 1);
  assert.equal(f.requests('/complete').length, 3);
  assert.equal(new Set(f.requests('/complete').map(c => c.raw)).size, 1);
  assert.equal(f.requests('/complete')[0].body.status, 'succeeded');
  assert.equal(f.requests('/close').length, 1);
  assert.equal(f.events.filter(e => e.event === 'reconnecting').length, 2);
  assert.equal(f.calls[0].headers.authorization, undefined);
  assert.equal(f.calls[1].headers.authorization, 'Bearer private-pair-token');
  for (const call of f.calls.slice(2)) {
    assert.equal(call.headers.authorization, 'Bearer private-grant-token');
    assert.equal(call.headers.cookie, undefined);
    assert.equal(call.headers.origin, undefined);
  }
  const ledger = readFileSync(join(f.dir, readdirSync(f.dir)[0]), 'utf8');
  assert.deepEqual(ledger.trim().split('\n').map(l => JSON.parse(l).status), ['started', 'succeeded']);
  assert.doesNotMatch(JSON.stringify([f.events, f.approved, ledger]), /private-|private\.txt|private input/);
});

test('replay with changed arguments fails closed, even for uppercase operation IDs', async t => {
  const f = await fixture(t);
  const op = offer();
  f.offers.push(op, { ...op, operation_id: op.operation_id.toUpperCase(), arguments: { ...op.arguments, text: 'different' } });
  await assert.rejects(f.run(), { code: 'invalid_response' });
  assert.equal(f.executed.length, 1);
  assert.equal(f.requests('/close').length, 1);
});

test('policy rejects a broader grant, spoofed labels and altered capabilities before confirmation', async t => {
  for (const patch of [{ mode: 'any', agent_id: undefined, agent_name: undefined }, { agent_id: randomUUID() },
    { capabilities: ['create', 'read'] }, { capabilities: ['create', 'create'] }, { owner_name: 'Owner\nFake' }]) {
    const f = await fixture(t);
    Object.assign(f.grant, patch);
    await assert.rejects(f.run(), DeviceError);
    assert.equal(f.approved, undefined);
    assert.equal(f.requests('/activate').length, 0);
  }
});

test('local rejection, pending confirmation cancellation and confirmation deadline never activate a device', async t => {
  for (const action of ['deny', 'stop', 'expire']) {
    const f = await fixture(t);
    if (action === 'expire') f.grant.expires_at = future(180);
    f.options.confirm = async (_grant, signal) => {
      if (action === 'deny') return false;
      if (action === 'stop') f.controller.abort();
      f.confirmSignal = signal;
      return new Promise(() => {});
    };
    if (action === 'stop') await f.run();
    else await assert.rejects(f.run(), { code: action === 'deny' ? 'denied' : 'expired' });
    if (action !== 'deny') assert.equal(f.confirmSignal.aborted, true);
    assert.equal(f.requests('/activate').length, 0);
    assert.equal(f.requests('/close').length, 1);
  }
});

test('validate every offer before permission and never replay stale or unacknowledged starts', async t => {
  const f = await fixture(t);
  const stale = offer();
  f.offers.push(offer('device_read_text', { path: 'hello' }), offer('device_create_text', { path: '../x', text: 'x' }),
    { ...offer(), expires_at: future(-20) }, stale, stale, offer(), offer());
  f.override = ({ path }) => {
    if (path.endsWith('/start') && path.includes(stale.operation_id)) return [409, { error: { code: 'operation_inactive' } }];
    if (path.endsWith('/start') && f.requests('/start').length === 2) return 'disconnect';
  };
  await f.run();
  assert.equal(f.executed.length, 1);
  assert.equal(f.requests('/start').length, 3);
  assert.deepEqual(f.requests('/complete').map(c => c.body.error_code),
    ['permission_denied', 'unsafe_path', 'expired', 'device_unavailable', undefined]);
});

test('a cancelled write blocks later side effects but permits a read for verification', async t => {
  const f = await fixture(t);
  const first = offer();
  f.options.executor.capabilities = f.grant.capabilities = ['create', 'read'];
  f.offers.push(first, offer(), offer('device_read_text', { path: 'check' }));
  f.override = call => {
    if (call.path.endsWith('/poll') && call.body.operation_id) return [200, { kind: 'cancel', operation_id: first.operation_id }];
  };
  f.options.executor.execute = async (op, signal) => {
    f.executed.push(op.tool);
    if (op.tool === 'device_read_text') return { text: 'done', truncated: false };
    f.executionSignal = signal;
    return new Promise(() => {});
  };
  await f.run();
  assert.equal(f.executionSignal.aborted, true);
  assert.deepEqual(f.executed, ['device_create_text', 'device_read_text']);
  assert.deepEqual(f.requests('/complete').map(c => c.body.status), ['unknown', 'failed', 'succeeded']);
});

test('deadline aborts local execution and suppresses untrusted result fields', async t => {
  for (const deadline of [true, false]) {
    const f = await fixture(t);
    f.offers.push({ ...offer(), expires_at: future(deadline ? 250 : 8000) });
    f.options.executor.execute = async (op, signal) => {
      f.executionSignal = signal;
      return deadline ? new Promise(() => {}) : { path: op.arguments.path, bytes: 13, private: 'never upload' };
    };
    await f.run();
    assert.equal(f.executionSignal.aborted, true);
    assert.deepEqual(f.requests('/complete')[0].body, { status: 'unknown', error_code: 'outcome_unknown' });
  }
});

test('abort interrupts a long poll, rejects overlapping sessions, and closes with an independent signal', async t => {
  const f = await fixture(t);
  const polling = Promise.withResolvers();
  f.override = ({ path }) => {
    if (path.endsWith('/poll')) { polling.resolve(); return 'stall'; }
  };
  const running = f.run();
  await polling.promise;
  await assert.rejects(f.run(), { code: 'already_running' });
  f.controller.abort();
  await running;
  assert.equal(f.requests('/close').length, 1);
});

test('transport rejects mixed credentials, redirects, untrusted origins and malformed response bodies', async t => {
  for (const url of ['http://example.com', 'http://127.0.0.1.invalid', 'file:///tmp', 'https://x@example.com',
    'https://example.com/a/..', 'https://example.com?secret', 'https://example.com/#fragment']) {
    assert.throws(() => new Transport(url), { code: 'invalid_server' });
  }
  const f = await fixture(t);
  const http = new Transport(f.options.server);
  t.after(() => http.close());
  await assert.rejects(http.request('device-pairings/exchange', { token: 'token', cookie: 'cookie' }), { code: 'invalid_policy' });
  await assert.rejects(http.request('device-grants/../activate', { token: 'token' }), { code: 'invalid_policy' });
  assert.equal(f.calls.length, 0);
  for (const reply of [[307, {}, { Location: f.options.server + '/leak' }], [200, '[' ], [200, 'x'.repeat(524289)]]) {
    f.override = () => reply;
    await assert.rejects(http.request('device-pairings/exchange', { token: 'token', expected: [200] }), { code: 'invalid_response' });
  }
  assert.equal(f.calls.length, 3);
  f.override = () => 'stall';
  await assert.rejects(http.request('device-pairings', { timeoutMs: 80 }), { code: 'device_unavailable' });
});

test('user cookies are scoped, HTTP errors preserve status and request ID without response contents', async t => {
  const f = await fixture(t);
  const http = new Transport(f.options.server);
  t.after(() => http.close());
  const id = randomUUID();
  f.override = ({ path }) => {
    if (path === 'auth/sessions') return [200, {}, { 'Set-Cookie': 'kiko_session=demo-cookie; Path=/; HttpOnly' }];
    if (path === 'auth/session') return [204];
    return [403, { error: { code: 'agent_forbidden', message: 'not for logs' } }, { 'X-Request-ID': id }];
  };
  const { cookie } = await http.request('auth/sessions', { expected: [200] });
  assert.equal(cookie, 'demo-cookie');
  await assert.rejects(http.request('workspaces/' + randomUUID() + '/device-grants', { cookie }), e =>
    e.code === 'agent_forbidden' && e.status === 403 && e.requestId === id && !JSON.stringify(e).includes('not for logs'));
  await http.request('auth/session', { cookie, method: 'DELETE' });
  assert.equal(f.calls[0].headers.cookie, undefined);
  for (const call of f.calls) {
    assert.equal(call.headers['x-csrf-protection'], '1');
    assert.equal(call.headers.origin, f.options.server);
    assert.equal(call.headers.authorization, undefined);
  }
  assert.equal(f.calls[2].headers.cookie, 'kiko_session=demo-cookie');
  assert.equal(f.calls[2].method, 'DELETE');
});

test('shared policy validates exact arguments, byte limits and strips private grant fields', async t => {
  const f = await fixture(t);
  assert.equal(Object.hasOwn(validateGrant(f.grant), 'token'), false);
  for (const path of ['../outside', '/absolute', 'a//b', 'a\\b', 'a\u200fb', 'x'.repeat(256),
    Array(33).fill('x').join('/'), '好'.repeat(100) + '/x']) {
    assert.throws(() => validateAction(offer('device_read_text', { path }), ['read']), { code: 'unsafe_path' });
  }
  assert.throws(() => validateAction(offer('device_run_action', { path: 'x', action: 'unknown' }), ['count-lines']),
    { code: 'invalid_arguments' });
  assert.throws(() => validateAction(offer('device_create_text', { path: 'x', text: '哈'.repeat(11000) }), ['create']),
    { code: 'invalid_arguments' });
  assert.throws(() => validateAction(offer('device_window_snapshot', { extra: '' }), ['window']), { code: 'invalid_arguments' });
  assert.doesNotThrow(() => validateAction(offer('device_window_snapshot', {}), ['window']));
});
