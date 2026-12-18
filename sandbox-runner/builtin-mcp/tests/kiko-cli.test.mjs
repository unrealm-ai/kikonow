import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import test from 'node:test';
import { isKikoCLIPath, kikoCLIShellEnvironment, relayKikoCLI } from '../dist/kiko-cli.js';

test('isKikoCLIPath accepts only canonical two-segment CLI routes', () => {
  assert.equal(isKikoCLIPath('/kiko-cli/schedule/create'), true);
  assert.equal(isKikoCLIPath('/kiko-cli/group-history/messages'), true);
  assert.equal(isKikoCLIPath('/kiko-cli/media/edit-image'), true);
  assert.equal(isKikoCLIPath('/kiko-cli/..'), false);
  assert.equal(isKikoCLIPath('/kiko-cli/schedule/create?x=1'), false);
  assert.equal(isKikoCLIPath('/kiko-cli/a/b/c'), false);
  assert.equal(isKikoCLIPath('/mcp'), false);
});

test('kikoCLIShellEnvironment exports port and grant', () => {
  assert.deepEqual(kikoCLIShellEnvironment(19001, 'payload.sig'), {
    KIKO_CLI_RUNNER_PORT: '19001',
    KIKO_CLI_GRANT: 'payload.sig',
  });
});

test('relayKikoCLI forwards authorized JSON body and rejects closed windows', async () => {
  let receivedAuth = '';
  let receivedPath = '';
  let receivedBody = '';
  const upstream = createServer((req, res) => {
    receivedAuth = req.headers.authorization ?? '';
    receivedPath = req.url ?? '';
    const chunks = [];
    req.on('data', (c) => chunks.push(c));
    req.on('end', () => {
      receivedBody = Buffer.concat(chunks).toString('utf8');
      res.writeHead(200, { 'content-type': 'application/json' });
      res.end(JSON.stringify({ ok: true }));
    });
  });
  await new Promise((resolve) => upstream.listen(0, '127.0.0.1', resolve));
  const upstreamPort = upstream.address().port;

  let windowOpen = true;
  const proxy = createServer((req, res) => {
    const chunks = [];
    req.on('data', (c) => chunks.push(c));
    req.on('end', () => {
      void relayKikoCLI(
        req.url ?? '',
        res,
        `http://127.0.0.1:${upstreamPort}`,
        'payload.sig',
        Buffer.concat(chunks),
        () => windowOpen,
      );
    });
  });
  await new Promise((resolve) => proxy.listen(0, '127.0.0.1', resolve));
  const proxyPort = proxy.address().port;

  try {
    const ok = await fetch(`http://127.0.0.1:${proxyPort}/kiko-cli/todo/list`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ limit: 5 }),
    });
    assert.equal(ok.status, 200);
    assert.deepEqual(await ok.json(), { ok: true });
    assert.equal(receivedAuth, 'Bearer payload.sig');
    assert.equal(receivedPath, '/api/internal/v1/kiko-cli/todo/list');
    assert.equal(receivedBody, '{"limit":5}');

    windowOpen = false;
    const closed = await fetch(`http://127.0.0.1:${proxyPort}/kiko-cli/todo/list`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: '{}',
    });
    assert.equal(closed.status, 403);
  } finally {
    proxy.close();
    upstream.close();
  }
});
