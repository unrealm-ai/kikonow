import assert from 'node:assert/strict';
import { test } from 'node:test';
import { randomUUID, randomBytes, createHash } from 'node:crypto';
import { mkdtemp, mkdir, writeFile, readFile, rm, stat, symlink } from 'node:fs/promises';
import { join } from 'node:path';
import { spawn, spawnSync } from 'node:child_process';
import { createServer, request } from 'node:http';
import { once } from 'node:events';
import { DatabaseSync } from 'node:sqlite';
import { setTimeout as delay } from 'node:timers/promises';
import {
  Client,
  StreamableHTTPClientTransport,
  fromJsonSchema,
} from '@modelcontextprotocol/client';

function manage(socketPath, method, path, value) {
  return new Promise((resolve, reject) => {
    const req = request(
      // Each probe is independent. Synchronous subprocess checks can block
      // this test's event loop past the server's keep-alive timeout.
      { socketPath, method, path, agent: false, headers: { 'content-type': 'application/json' } },
      (res) => {
        let text = '';
        res.on('data', (data) => {
          text += data;
        });
        res.on('end', () => resolve({ status: res.statusCode, body: JSON.parse(text) }));
      },
    );
    req.on('error', reject);
    req.end(value ? JSON.stringify(value) : undefined);
  });
}

async function fixture(
  t,
  {
    recoveryOnly = false,
    crashBeforeRelease = false,
    feishuCLIBackend,
    wecomCLIBackend,
    kikoCLIBackend,
  } = {},
) {
  const root = await mkdtemp('/tmp/builtin-http-');
  const cwd = join(root, 'work');
  await mkdir(cwd);
  const state = join(root, 'state-'.repeat(20));
  const args = [
    '--cwd',
    cwd,
    '--workspace-id',
    randomUUID(),
    '--session-id',
    randomUUID(),
    '--sandbox-instance-id',
    randomUUID(),
    '--runner-boot-id',
    randomUUID(),
    '--state-dir',
    state,
    '--runtime-dir',
    root,
    '--connection-id',
    randomUUID(),
    '--binding-id',
    'builtin',
    '--config-revision',
    '1',
  ];
  const discovery = randomBytes(32).toString('hex');
  const config = join(root, 'launch.json');
  const clients = [];
  const socket = join(root, 'm.sock');
  let child, url, logs;
  async function launch() {
    await writeFile(
      config,
      JSON.stringify({
        launch_args: args,
        host: '127.0.0.1',
        port: 0,
        allowed_hosts: ['127.0.0.1'],
        discovery_token: discovery,
        ...(crashBeforeRelease ? { crash_before_release: true } : {}),
        ...(feishuCLIBackend ? { feishu_cli_backend: feishuCLIBackend } : {}),
        ...(wecomCLIBackend ? { wecom_cli_backend: wecomCLIBackend } : {}),
        ...(kikoCLIBackend ? { kiko_cli_backend: kikoCLIBackend } : {}),
      }),
      { mode: 0o600 },
    );
    child = spawn(
      process.execPath,
      [
        '--disable-warning=ExperimentalWarning',
        recoveryOnly ? 'tests/recovery-http-server.mjs' : 'dist/http-main.js',
        '--config',
        config,
      ],
      { cwd: new URL('..', import.meta.url), stdio: ['ignore', 'ignore', 'pipe'] },
    );
    logs = '';
    child.stderr.on('data', (data) => {
      logs += data;
    });
    let port;
    for (let n = 0; n < (recoveryOnly ? 600 : 200); n++) {
      const line = logs.split('\n').find((line) => line.includes('Builtin HTTP MCP ready'));
      if (line) {
        port = JSON.parse(line).port;
        break;
      }
      if (child.exitCode !== null) throw new Error('HTTP startup failed: ' + logs);
      await delay(50);
    }
    assert.ok(port, 'HTTP did not become ready: ' + logs);
    url = new URL(`http://127.0.0.1:${port}/mcp`);
  }
  t.after(async () => {
    await Promise.allSettled(clients.map((client) => client.close()));
    if (child && child.exitCode === null && child.signalCode === null) {
      const exited = once(child, 'exit');
      child.kill('SIGTERM');
      const killed = setTimeout(() => child.kill('SIGKILL'), 14000);
      await exited;
      clearTimeout(killed);
    }
    await rm(root, { recursive: true, force: true });
  });
  await launch();
  async function client(token, headers = {}) {
    const result = new Client(
      { name: 'builtin-http-test', version: '1' },
      { capabilities: {}, versionNegotiation: { mode: { pin: '2026-07-28' } } },
    );
    clients.push(result);
    await result.connect(
      new StreamableHTTPClientTransport(url, {
        requestInit: { headers: { Authorization: 'Bearer ' + token, ...headers } },
      }),
      { timeout: 10000 },
    );
    return result;
  }
  const window = {
    control_revision: 2,
    assignment_id: randomUUID(),
    generation: 1,
    harness_instance_id: randomUUID(),
    turn_id: randomUUID(),
    open: true,
    access_token: randomBytes(32).toString('hex'),
  };
  return {
    get child() {
      return child;
    },
    root,
    cwd,
    state,
    logs: () => logs,
    get url() {
      return url;
    },
    client,
    discovery,
    window,
    manage: (method, path, value) => manage(socket, method, path, value),
    async restart() {
      if (child.exitCode === null && child.signalCode === null) {
        const exited = once(child, 'exit');
        child.kill('SIGKILL');
        await exited;
      }
      crashBeforeRelease = false;
      await rm(socket);
      args[args.indexOf('--runner-boot-id') + 1] = randomUUID();
      args[args.indexOf('--connection-id') + 1] = randomUUID();
      await launch();
    },
  };
}

const supported = { skip: !['linux', 'darwin'].includes(process.platform) };
test(
  'launch rejects a missing, overlong or occupied runtime directory and preserves the live socket',
  supported,
  async (t) => {
    const f = await fixture(t);
    const config = JSON.parse(await readFile(join(f.root, 'launch.json'), 'utf8'));
    const args = config.launch_args;
    args[args.indexOf('--state-dir') + 1] = join(f.root, 'other-state');
    args.splice(args.indexOf('--runtime-dir'), 2);
    const second = join(f.root, 'second.json');
    for (const [flags, reason] of [
      [[], /--runtime-dir requires an absolute path/],
      [['--runtime-dir', join(f.root, '路'.repeat(32))], /too long for Unix sockets/],
      [['--runtime-dir', f.root], /initialization/],
    ]) {
      await writeFile(second, JSON.stringify({ ...config, launch_args: [...args, ...flags] }), {
        mode: 0o600,
      });
      const child = spawnSync(process.execPath, ['dist/http-main.js', '--config', second], {
        cwd: new URL('..', import.meta.url),
        encoding: 'utf8',
        timeout: 10000,
      });
      assert.equal(child.status, 1);
      assert.match(child.stderr, reason);
      assert.equal((await f.manage('GET', '/state')).status, 200);
    }
  },
);

test(
  'a later Turn of the same runtime can manage background work after HTTP disconnect',
  supported,
  async (t) => {
    const f = await fixture(t);
    assert.equal((await f.manage('POST', '/execution-window', f.window)).status, 200);
    const first = await f.client(f.window.access_token);
    const started = await first.callTool({
      name: 'bash_start',
      arguments: { command: 'sleep 60', yield_time_ms: 0 },
    });
    assert.ok(!started.isError);
    await first.close();
    const closed = await f.manage('POST', '/execution-window', {
      ...f.window,
      open: false,
      control_revision: 3,
    });
    assert.equal(closed.status, 202);
    const next = {
      ...f.window,
      control_revision: 4,
      turn_id: randomUUID(),
      access_token: f.window.access_token,
    };
    const switched = await f.manage('POST', '/execution-window', next);
    assert.ok(
      [200, 202].includes(switched.status),
      JSON.stringify({ switched, state: await f.manage('GET', '/state') }),
    );
    const second = await f.client(next.access_token);
    const listed = await second.callTool({ name: 'bash_list', arguments: {} });
    const process = listed.structuredContent.items.find(
      (item) => item.process_id === started.structuredContent.process_id,
    );
    assert.equal(process.origin_turn_id, f.window.turn_id);
    assert.equal(process.state, 'running');
    const stopped = await second.callTool({
      name: 'bash_terminate',
      arguments: { process_id: process.process_id },
    });
    assert.ok(!stopped.isError);
    await second.callTool({
      name: 'bash_poll',
      arguments: { process_id: process.process_id, yield_time_ms: 1000 },
    });
  },
);

test(
  'Feishu sidecar preserves its vendor Host without changing normal MCP admission',
  supported,
  async (t) => {
    const grant = `${'a'.repeat(48)}.${'b'.repeat(43)}`;
    const upstream = createServer((req, res) => {
      assert.equal(req.url, '/api/internal/v1/feishu-cli/mcp');
      assert.equal(req.headers.authorization, `Bearer ${grant}`);
      res.writeHead(200, { 'content-type': 'application/json' }).end('{}');
    });
    upstream.listen(0, '127.0.0.1');
    await once(upstream, 'listening');
    t.after(() => upstream.close());
    const f = await fixture(t, { feishuCLIBackend: `http://127.0.0.1:${upstream.address().port}` });
    assert.equal(
      (
        await f.manage('POST', '/execution-window', {
          ...f.window,
          feishu_cli_grant: grant,
          feishu_cli_app_id: 'cli_fixture',
        })
      ).status,
      200,
    );
    const status = (headers) =>
      new Promise((resolve, reject) => {
        const req = request(f.url, { method: 'POST', headers }, (res) => {
          res.resume();
          res.on('end', () => resolve(res.statusCode));
        });
        req.on('error', reject);
        req.end('{}');
      });
    assert.equal(await status({ host: 'mcp.feishu.cn', 'x-lark-proxy-version': 'v1' }), 200);
    assert.equal(await status({ host: 'mcp.feishu.cn' }), 403);
    assert.equal(await status({ host: 'external.example', 'x-lark-proxy-version': 'v1' }), 403);
    assert.equal(
      await status({
        host: 'mcp.feishu.cn',
        'x-lark-proxy-version': 'v1',
        origin: 'http://example.test',
      }),
      403,
    );
  },
);

test('Feishu file uploads cross the Runner relay without truncation', supported, async (t) => {
  const grant = `${'a'.repeat(48)}.${'b'.repeat(43)}`;
  const payload = Buffer.concat([
    Buffer.from(
      '--fixture\r\nContent-Disposition: form-data; name="file"; filename="qa.bin"\r\n\r\n',
    ),
    Buffer.alloc(13 * 1024 * 1024, 0x45),
    Buffer.from('\r\n--fixture--\r\n'),
  ]);
  const digest = createHash('sha256').update(payload).digest('hex');
  const received = [];
  const upstream = createServer(async (req, res) => {
    const hash = createHash('sha256');
    for await (const chunk of req) hash.update(chunk);
    received.push([
      req.url,
      req.headers['content-type'],
      req.headers.authorization,
      hash.digest('hex'),
    ]);
    res.writeHead(200, { 'content-type': 'application/json' }).end('{}');
  });
  upstream.listen(0, '127.0.0.1');
  await once(upstream, 'listening');
  t.after(() => upstream.close());
  const f = await fixture(t, { feishuCLIBackend: `http://127.0.0.1:${upstream.address().port}` });
  assert.equal(
    (
      await f.manage('POST', '/execution-window', {
        ...f.window,
        feishu_cli_grant: grant,
        feishu_cli_app_id: 'cli_fixture',
      })
    ).status,
    200,
  );
  const contentType = 'multipart/form-data; boundary=fixture';
  const res = await fetch(new URL('/open-apis/im/v1/files', f.url), {
    method: 'POST',
    headers: { 'x-lark-proxy-version': 'v1', 'content-type': contentType },
    body: payload,
  });
  assert.equal(res.status, 200);
  await res.text();
  assert.deepEqual(received, [
    ['/api/internal/v1/feishu-cli/open-apis/im/v1/files', contentType, `Bearer ${grant}`, digest],
  ]);
});

test('the WeCom command relay only serves the live authorized window', supported, async (t) => {
  const grant = `${'a'.repeat(48)}.${'b'.repeat(43)}`;
  let calls = 0;
  const upstream = createServer((req, res) => {
    assert.equal(req.method, 'POST');
    assert.equal(req.url, '/api/internal/v1/wecom-cli/doc/search');
    assert.equal(req.headers.authorization, 'Bearer ' + grant);
    calls++;
    res.writeHead(200, { 'content-type': 'application/json' });
    res.end(JSON.stringify({ result: 'fixture-response' }));
  });
  upstream.listen(0, '127.0.0.1');
  await once(upstream, 'listening');
  t.after(() => upstream.close());
  const f = await fixture(t, { wecomCLIBackend: 'http://127.0.0.1:' + upstream.address().port });
  const requestToken = (token = grant) =>
    fetch(new URL('/wecom-cli/doc/search', f.url), {
      method: 'POST',
      headers: { authorization: 'Bearer ' + token },
    });
  assert.equal((await requestToken()).status, 403);
  assert.equal(
    (await f.manage('POST', '/execution-window', { ...f.window, wecom_cli_grant: grant })).status,
    200,
  );
  assert.equal((await requestToken('wrong-grant')).status, 403);
  const result = await requestToken();
  assert.equal(result.status, 200);
  assert.equal(result.headers.get('cache-control'), 'no-store');
  assert.deepEqual(await result.json(), { result: 'fixture-response' });
  const mcp = await f.client(f.window.access_token);
  const bash = await mcp.callTool({
    name: 'bash_start',
    arguments: {
      command: 'test -n "$KIKO_WECOM_CLI_GRANT" && test -z "${WECOM_CLI_ACCESS_TOKEN:-}"',
      yield_time_ms: 1000,
    },
  });
  assert.equal(bash.structuredContent.exit_code, 0);
  const wrapper = new URL('../../wecom-cli-wrapper.mjs', import.meta.url);
  await writeFile(
    join(f.cwd, 'wecom-probe.mjs'),
    `import { runWecomCLI } from ${JSON.stringify(wrapper.href)};
       const result = await runWecomCLI(['doc', 'search'], process.env, fetch, (bin, args, opts) => {
         const good = bin.endsWith('/wecom-cli-native') && args.join(' ') === 'doc search' &&
           opts.env.WECOM_CLI_ACCESS_TOKEN === process.env.KIKO_WECOM_CLI_GRANT && !opts.env.KIKO_WECOM_CLI_GRANT &&
           !process.env.WECOM_CLI_ACCESS_TOKEN;
         return { status: good ? 0 : 1 };
       });
       process.exitCode = result;`,
  );
  const probe = await mcp.callTool({
    name: 'bash_start',
    arguments: { command: 'node wecom-probe.mjs', yield_time_ms: 1000 },
  });
  assert.equal(probe.structuredContent.exit_code, 0);
  await mcp.close();
  assert.equal(
    (await f.manage('POST', '/execution-window', { ...f.window, control_revision: 3, open: false }))
      .status,
    202,
  );
  assert.equal((await requestToken()).status, 403);
  assert.equal(calls, 1);
});

test('the managed Bash window grants Feishu only to the current turn', supported, async (t) => {
  const f = await fixture(t, { feishuCLIBackend: 'http://127.0.0.1:1' });
  const grant = `${'a'.repeat(48)}.${'b'.repeat(43)}`;
  const authorized = { ...f.window, feishu_cli_grant: grant, feishu_cli_app_id: 'cli_fixture' };
  assert.equal((await f.manage('POST', '/execution-window', authorized)).status, 200);
  const first = await f.client(authorized.access_token);
  const check = await first.callTool({
    name: 'bash_start',
    arguments: {
      command:
        'test "$LARKSUITE_CLI_APP_ID" = cli_fixture && test "$LARKSUITE_CLI_STRICT_MODE" = bot && test -n "$LARKSUITE_CLI_PROXY_KEY" && test -z "${LARKSUITE_CLI_APP_SECRET:-}${LARKSUITE_CLI_TENANT_ACCESS_TOKEN:-}${LARKSUITE_CLI_USER_ACCESS_TOKEN:-}"',
      yield_time_ms: 1000,
    },
  });
  assert.equal(check.structuredContent.exit_code, 0, JSON.stringify(check));
  await first.close();
  assert.equal(
    (await f.manage('POST', '/execution-window', { ...f.window, control_revision: 3, open: false }))
      .status,
    202,
  );
  const next = { ...f.window, control_revision: 4, turn_id: randomUUID() };
  assert.ok([200, 202].includes((await f.manage('POST', '/execution-window', next)).status));
  const second = await f.client(next.access_token);
  const empty = await second.callTool({
    name: 'bash_start',
    arguments: {
      command: 'test -z "${LARKSUITE_CLI_PROXY_KEY:-}${LARKSUITE_CLI_APP_ID:-}"',
      yield_time_ms: 1000,
    },
  });
  assert.equal(empty.structuredContent.exit_code, 0, JSON.stringify(empty));
});

test(
  'crash after attachment before release recovers as failure and reopens the HTTP gate',
  { ...supported, timeout: 90_000 },
  async (t) => {
    const f = await fixture(t, { recoveryOnly: true, crashBeforeRelease: true });
    assert.equal((await f.manage('POST', '/execution-window', f.window)).status, 200);
    const client = await f.client(f.window.access_token);
    const exited = once(f.child, 'exit');
    const request = client
      .callTool({
        name: 'bash_start',
        arguments: { command: 'touch unexpected', yield_time_ms: 0 },
      })
      .catch(() => {});
    assert.deepEqual(await exited, [null, 'SIGKILL']);
    await request;
    await client.close();
    await f.restart();
    const recovered = (await f.manage('GET', '/state')).body;
    assert.equal(recovered.verified, true);
    assert.equal(recovered.active + recovered.unknown + recovered.pending_writes, 0);
    assert.equal((await f.manage('POST', '/execution-window', f.window)).status, 200);
    // Inspect the durable receipt only after releasing the exclusive ledger lock.
    const stopped = once(f.child, 'exit');
    f.child.kill('SIGTERM');
    await stopped;
    const db = new DatabaseSync(join(f.state, 'processes.sqlite'), { readOnly: true });
    try {
      assert.equal(db.prepare('SELECT COUNT(*) AS n FROM processes').get().n, 0);
      const op = db.prepare('SELECT body FROM operations').get();
      const record = JSON.parse(op.body);
      assert.equal(record.phase, 'complete');
      assert.equal(record.process_id, null);
      assert.equal(record.result.structuredContent.error.code, 'spawn_failed');
    } finally {
      db.close();
    }
    await assert.rejects(stat(join(f.cwd, 'unexpected')), { code: 'ENOENT' });
  },
);

test(
  'crashed HTTP builtin keeps the gate until the original group exits; never replays',
  { ...supported, timeout: 90_000 },
  async (t) => {
    const f = await fixture(t, { recoveryOnly: true });
    assert.equal((await f.manage('POST', '/execution-window', f.window)).status, 200);
    const first = await f.client(f.window.access_token);
    const started = await first.callTool({
      name: 'bash_start',
      arguments: {
        command:
          'trap "" TERM; printf once >> count; printf "%s" "$PPID" > supervisor; while test ! -e finish; do sleep .05; done',
        yield_time_ms: 50,
      },
    });
    assert.equal(started.structuredContent.state, 'running');
    for (let n = 0; n < 100; n++) {
      if (await stat(join(f.cwd, 'supervisor')).catch(() => undefined)) break;
      await delay(20);
    }
    assert.equal(await readFile(join(f.cwd, 'count'), 'utf8'), 'once');
    await first.close();
    const supervisor = Number(await readFile(join(f.cwd, 'supervisor'), 'utf8'));
    assert.ok(Number.isSafeInteger(supervisor) && supervisor > 1);
    const owned = spawnSync('/bin/ps', ['-p', String(supervisor), '-o', 'command='], {
      encoding: 'utf8',
    }).stdout;
    assert.match(owned, /supervisor-entry\.js/);
    assert.ok(owned.includes(f.root));

    // Hold this test's actual supervisor until the new HTTP process opens.
    // Its real five-second cleanup deadline is unrelated to fixture startup time.
    process.kill(supervisor, 'SIGSTOP');
    try {
      await f.restart();
      const live = (await f.manage('GET', '/state')).body;
      assert.equal(live.verified, true);
      assert.equal(live.unknown, 1, 'old group still exists');
      assert.equal((await f.manage('POST', '/execution-window', f.window)).status, 409);
    } finally {
      try {
        await writeFile(join(f.cwd, 'finish'), '');
      } finally {
        process.kill(supervisor, 'SIGCONT');
      }
    }
    let settled;
    for (let n = 0; n < 130; n++) {
      settled = (await f.manage('GET', '/state')).body;
      if (settled.verified && settled.unknown === 0 && settled.pending_writes === 0) break;
      await delay(50);
    }
    assert.equal(
      settled.active + settled.unknown + settled.pending_writes,
      0,
      JSON.stringify(settled),
    );
    assert.equal(settled.completions[0].outcome, 'unknown');
    assert.equal(settled.completions[0].exit_code, null);
    assert.equal((await f.manage('POST', '/execution-window', f.window)).status, 200);
    const resumed = await f.client(f.window.access_token);
    const result = await resumed.callTool({
      name: 'bash_poll',
      arguments: { process_id: started.structuredContent.process_id },
    });
    assert.equal(result.structuredContent.state, 'lost');
    assert.equal(result.structuredContent.group_quiescent, true);
    assert.equal(result.structuredContent.output_complete, false);
    assert.equal(await readFile(join(f.cwd, 'count'), 'utf8'), 'once');
  },
);

test(
  'production HTTP exposes all eleven tools, binds identity, and stops managed commands',
  supported,
  async (t) => {
    const f = await fixture(t);
    assert.equal((await fetch(f.url, { method: 'POST' })).status, 401);
    const discovery = await f.client(f.discovery);
    assert.equal((await discovery.listTools()).tools.length, 11);
    await assert.rejects(
      discovery.callTool({
        name: 'bash_start',
        arguments: { command: 'touch forbidden' },
      }),
    );
    assert.equal((await f.manage('POST', '/execution-window', f.window)).status, 200);
    assert.equal((await f.manage('POST', '/execution-window', f.window)).status, 200);
    const client = await f.client(f.window.access_token);
    const call = (name, args) => client.callTool({ name, arguments: args }, { timeout: 15000 });
    await assert.rejects(
      client.request(
        { method: 'builtin/processes/activity', params: {} },
        fromJsonSchema({ type: 'object' }),
      ),
      /Method not found/,
    );
    const created = await call('write', { path: 'nested/demo.txt', content: 'alpha\nbeta\n' });
    assert.ok(!created.isError, JSON.stringify(created));
    const edited = await call('edit', {
      path: 'nested/demo.txt',
      edits: [{ oldText: 'beta', newText: 'gamma' }],
    });
    assert.ok(!edited.isError, JSON.stringify(edited));
    for (const [name, args] of [
      ['read', { path: 'nested/demo.txt' }],
      ['grep', { pattern: 'gamma', path: 'nested' }],
      ['find', { pattern: '**/*.txt' }],
      ['ls', { path: 'nested' }],
    ]) {
      const result = await call(name, args);
      assert.ok(!result.isError, name + JSON.stringify(result));
      assert.match(
        JSON.stringify(result),
        name === 'read' || name === 'grep' ? /gamma/ : /demo.txt/,
      );
    }
    assert.equal(await readFile(join(f.cwd, 'nested/demo.txt'), 'utf8'), 'alpha\ngamma\n');
    const cx = await f.client(f.window.access_token, { 'X-Kiko-Runner-Profile': 'codex' });
    const piTools = (await client.listTools()).tools;
    const cxTools = (await cx.listTools()).tools;
    assert.deepEqual(
      cxTools.filter(({ name }) => !['apply_patch', 'view_image'].includes(name)),
      piTools.filter(({ name }) => name !== 'edit'),
    );
    const pixel =
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC';
    await writeFile(join(f.cwd, 'nested/pixel.png'), Buffer.from(pixel, 'base64'));
    assert.ok(cxTools.some(({ name }) => name === 'view_image'));
    await assert.rejects(call('view_image', { path: 'nested/pixel.png' }), /Unknown builtin tool/);
    const view = (path) => cx.callTool({ name: 'view_image', arguments: { path } });
    assert.deepEqual((await view('nested/pixel.png')).content, [
      { type: 'image', mimeType: 'image/png', data: pixel },
    ]);
    assert.equal((await view('nested/demo.txt')).isError, true);
    assert.equal((await view('../pixel.png')).isError, true);
    await symlink('/etc/passwd', join(f.cwd, 'nested/outside.png'));
    assert.equal((await view('nested/outside.png')).isError, true);
    const patch = [
      '*** Begin Patch',
      '*** Update File: nested/demo.txt',
      '@@',
      '-gamma',
      '+delta',
      '*** End Patch',
    ].join('\n');
    await assert.rejects(call('apply_patch', { patch }), /Unknown builtin tool/);
    await assert.rejects(
      cx.callTool({ name: 'edit', arguments: { path: 'nested/demo.txt', edits: [] } }),
      /Unknown builtin tool/,
    );
    const patched = await cx.callTool({ name: 'apply_patch', arguments: { patch } });
    assert.ok(!patched.isError, JSON.stringify(patched));
    assert.equal(await readFile(join(f.cwd, 'nested/demo.txt'), 'utf8'), 'alpha\ndelta\n');

    const cc = await f.client(f.window.access_token, { 'X-Kiko-Runner-Profile': 'claude' });
    const ccTools = (await cc.listTools()).tools;
    assert.deepEqual(
      ccTools.map(({ name }) => name),
      [
        'Read',
        'Write',
        'Edit',
        'Glob',
        'Grep',
        ...piTools.filter(({ name }) => name.startsWith('bash_')).map(({ name }) => name),
      ],
    );
    assert.deepEqual(
      ccTools.filter(({ name }) => name.startsWith('bash_')),
      piTools.filter(({ name }) => name.startsWith('bash_')),
    );
    const ccCall = (name, args) => cc.callTool({ name, arguments: args });
    const file_path = 'nested/claude.txt';
    const edit = (old_string, new_string, replace_all) =>
      ccCall('Edit', { file_path, old_string, new_string, replace_all });
    await assert.rejects(ccCall('apply_patch', { patch }), /Unknown builtin tool/);
    assert.ok(!(await ccCall('Write', { file_path, content: 'alpha\nbeta\nbeta\n' })).isError);
    assert.match(
      (await ccCall('Read', { file_path, offset: 2, limit: 1 })).content[0].text,
      /^ +2\tbeta\n\n\[2 more lines in file\./,
    );
    assert.equal((await edit('beta', 'gamma', false)).isError, true);
    assert.equal((await edit('Alpha', 'gamma', false)).isError, true);
    assert.ok(!(await edit('alpha', 'head', false)).isError);
    assert.ok(!(await edit('beta', '$&done', true)).isError);
    assert.equal(await readFile(join(f.cwd, file_path), 'utf8'), 'head\n$&done\n$&done\n');
    assert.match(
      (await ccCall('Glob', { pattern: '**/claude.txt' })).content[0].text,
      /claude\.txt$/,
    );
    const search = { pattern: 'DONE', '-i': true, glob: '**/claude.txt' };
    assert.match((await ccCall('Grep', search)).content[0].text, /claude\.txt$/);
    assert.match(
      (await ccCall('Grep', { ...search, output_mode: 'content', offset: 1, head_limit: 1 }))
        .content[0].text,
      /claude\.txt:3:\$&done$/,
    );
    assert.match(
      (await ccCall('Grep', { ...search, output_mode: 'count' })).content[0].text,
      /claude\.txt:2$/,
    );

    const concurrent = await Promise.all([
      edit('head', 'first', false),
      edit('$&done', 'last', true),
    ]);
    assert.ok(concurrent.every((result) => !result.isError));
    assert.equal(await readFile(join(f.cwd, file_path), 'utf8'), 'first\nlast\nlast\n');

    const started = await call('bash_start', {
      command: 'read line; printf "received:%s" "$line"',
      stdin_open: true,
      yield_time_ms: 0,
    });
    const pid = started.structuredContent.process_id;
    assert.match(pid, /^[0-9a-f-]{36}$/);
    const written = await call('bash_write', {
      process_id: pid,
      text: 'hello\n',
      close_stdin: true,
    });
    assert.equal(written.structuredContent.input_state, 'accepted');
    const polled = await call('bash_poll', { process_id: pid, yield_time_ms: 1000 });
    assert.match(JSON.stringify(polled), /received:hello/);
    const long = await call('bash_start', { command: 'sleep 60', yield_time_ms: 0 });
    assert.ok(
      (await call('bash_list', {})).structuredContent.items.some(
        (item) => item.process_id === long.structuredContent.process_id,
      ),
    );
    await call('bash_terminate', { process_id: long.structuredContent.process_id });
    await call('bash_poll', { process_id: long.structuredContent.process_id, yield_time_ms: 1000 });
    const stopping = await call('bash_start', { command: 'sleep 60', yield_time_ms: 0 });
    assert.ok(!stopping.isError);
    assert.equal(
      (
        await f.manage('POST', '/execution-window', {
          ...f.window,
          control_revision: 3,
          harness_instance_id: randomUUID(),
          access_token: randomBytes(32).toString('hex'),
        })
      ).status,
      409,
    );
    const stop = { ...f.window, control_revision: 3, open: false };
    assert.ok([200, 202].includes((await f.manage('POST', '/stop', stop)).status));
    let state;
    for (let i = 0; i < 160; i++) {
      state = (await f.manage('GET', '/state')).body;
      if (state.verified && !state.active && !state.unknown && !state.pending_writes) break;
      await delay(50);
    }
    assert.equal(state.verified, true);
    assert.equal(state.active + state.unknown + state.pending_writes, 0);
    assert.equal((await f.manage('POST', '/execution-window', f.window)).status, 409);
    await assert.rejects(call('bash_start', { command: 'touch forbidden' }));
    const next = {
      ...f.window,
      control_revision: 4,
      turn_id: randomUUID(),
      access_token: f.window.access_token,
    };
    assert.equal(
      (
        await f.manage('POST', '/execution-window', {
          ...next,
          access_token: randomBytes(32).toString('hex'),
        })
      ).status,
      409,
    );
    assert.equal((await f.manage('POST', '/execution-window', next)).status, 200);
    assert.notEqual(
      (
        await fetch(f.url, {
          method: 'POST',
          headers: { Authorization: 'Bearer ' + f.window.access_token },
        })
      ).status,
      401,
    );
    const current = await f.client(next.access_token);
    const result = await current.callTool({
      name: 'bash_start',
      arguments: { command: 'printf after-stop' },
      _meta: { 'builtin-mcp/call': { session_id: randomUUID() } },
    });
    assert.ok(!result.isError, JSON.stringify(result));
    assert.match(JSON.stringify(result), /after-stop/);
    const listed = await current.callTool({ name: 'bash_list', arguments: {} });
    assert.equal(
      listed.structuredContent.items.find(
        (item) => item.process_id === result.structuredContent.process_id,
      ).origin_turn_id,
      next.turn_id,
    );
    const shutdownWork = await current.callTool({
      name: 'bash_start',
      arguments: { command: 'sleep 60', yield_time_ms: 0 },
    });
    assert.ok(!shutdownWork.isError);
    assert.ok(!f.logs().includes(next.access_token));
    f.child.kill('SIGTERM');
    const [exit] = await once(f.child, 'exit');
    assert.equal(exit, 0, f.logs());
  },
);

test(
  'an admitted video CLI can finish after a turn change and report through Bash',
  { ...supported, timeout: 20_000 },
  async (t) => {
    const admitted = Promise.withResolvers();
    const finish = Promise.withResolvers();
    const video = { status: 'ready', path: 'outputs/videos/test.mp4' };
    const backend = createServer((req, res) => {
      req.resume();
      req.once('end', () => {
        admitted.resolve(req.url);
        void finish.promise.then(() => res.end(JSON.stringify(video)));
      });
    });
    await new Promise((resolve) => backend.listen(0, '127.0.0.1', resolve));
    t.after(() => {
      finish.resolve();
      backend.closeAllConnections();
      backend.close();
    });
    const f = await fixture(t, { kikoCLIBackend: `http://127.0.0.1:${backend.address().port}` });
    const grant = `${'a'.repeat(48)}.${'b'.repeat(43)}`;
    assert.equal(
      (await f.manage('POST', '/execution-window', { ...f.window, kiko_cli_grant: grant })).status,
      200,
    );
    const client = await f.client(f.window.access_token);
    await writeFile(
      join(f.cwd, 'video-cli-probe.mjs'),
      `
const response = await fetch('http://127.0.0.1:' + process.env.KIKO_CLI_RUNNER_PORT + '/kiko-cli/media/video', {
  method: 'POST',
  headers: { Authorization: 'Bearer ' + process.env.KIKO_CLI_GRANT },
  body: '{}',
});
console.log(await response.text());
if (!response.ok) process.exitCode = 1;
`,
    );
    const start = await client.callTool({
      name: 'bash_start',
      arguments: {
        command: 'node video-cli-probe.mjs',
        yield_time_ms: 0,
        max_runtime_ms: 1_860_000,
      },
    });
    assert.equal(start.structuredContent.state, 'running');
    assert.equal(await admitted.promise, '/api/internal/v1/kiko-cli/media/video');
    const closed = { ...f.window, control_revision: 3, open: false };
    assert.ok([200, 202].includes((await f.manage('POST', '/execution-window', closed)).status));
    const next = { ...f.window, control_revision: 4, turn_id: randomUUID() };
    assert.ok([200, 202].includes((await f.manage('POST', '/execution-window', next)).status));
    const oldGrant = await fetch(new URL('/kiko-cli/media/video', f.url), {
      method: 'POST',
      headers: { Authorization: 'Bearer ' + grant },
      body: '{}',
      signal: AbortSignal.timeout(2000),
    });
    assert.equal(oldGrant.status, 403);
    finish.resolve();
    const id = start.structuredContent.process_id;
    let completions;
    for (let i = 0; i < 100; i++) {
      completions = (await f.manage('GET', '/state')).body.completions;
      if (completions) break;
      await delay(50);
    }
    assert.deepEqual(completions, [
      { process_id: id, origin_turn_id: f.window.turn_id, outcome: 'succeeded', exit_code: 0 },
    ]);
    const poll = await client.callTool({ name: 'bash_poll', arguments: { process_id: id } });
    assert.match(JSON.stringify(poll.structuredContent), /outputs\/videos\/test\.mp4/);
  },
);

test(
  'management alone receives a minimal acknowledged background completion',
  supported,
  async (t) => {
    const f = await fixture(t);
    assert.equal((await f.manage('POST', '/execution-window', f.window)).status, 200);
    const client = await f.client(f.window.access_token);
    const call = (name, args) => client.callTool({ name, arguments: args }, { timeout: 15000 });
    const quick = await call('bash_start', { command: 'exit 0' });
    assert.equal(quick.structuredContent.state, 'exited');
    const start = await call('bash_start', {
      command: 'read line; printf "not-in-completion-%s" "$line"; exit 7',
      stdin_open: true,
      yield_time_ms: 0,
    });
    assert.equal(start.structuredContent.state, 'running');
    const id = start.structuredContent.process_id;
    const pending = () => f.manage('GET', '/state');
    const ack = (process_ids) => f.manage('POST', '/process-completions/ack', { process_ids });
    assert.equal((await pending()).body.completions, undefined);
    assert.equal((await ack([id])).status, 200, 'an early ack cannot consume pending work');
    assert.equal((await ack(['malformed'])).status, 400);
    const result = await call('bash_write', { process_id: id, text: 'test\n', close_stdin: true });
    assert.equal(result.structuredContent.input_state, 'accepted');
    let state;
    for (let i = 0; i < 100; i++) {
      state = await pending();
      if (state.body.completions) break;
      await delay(50);
    }
    assert.deepEqual(state.body.completions, [
      {
        process_id: id,
        origin_turn_id: f.window.turn_id,
        outcome: 'failed',
        exit_code: 7,
      },
    ]);
    // Command evidence is independent of the mutable execution window and not a
    // public tool. Command output is still available through its original handle.
    const poll = await call('bash_poll', { process_id: id });
    assert.match(JSON.stringify(poll.structuredContent), /not-in-completion-test/);
    assert.equal(
      (
        await fetch(new URL('/process-completions/ack', f.url), {
          method: 'POST',
          headers: { Authorization: 'Bearer ' + f.window.access_token },
          body: JSON.stringify({ process_ids: [id] }),
        })
      ).status,
      404,
    );
    assert.deepEqual((await pending()).body.completions, state.body.completions);
    assert.equal((await ack([id])).status, 200);
    assert.equal((await ack([id])).status, 200);
    assert.equal((await pending()).body.completions, undefined);
  },
);
