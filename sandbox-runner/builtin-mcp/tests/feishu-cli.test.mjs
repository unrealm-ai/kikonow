import test from 'node:test';
import assert from 'node:assert/strict';
import { once } from 'node:events';
import { createServer } from 'node:http';
import {
  feishuCLIRequestBodyLimit,
  feishuShellEnvironment,
  relayFeishuCLI,
} from '../dist/feishu-cli.js';

test('only Feishu file uploads can exceed the ordinary relay body limit', () => {
  const file = '/open-apis/im/v1/files';
  assert.equal(feishuCLIRequestBodyLimit('POST', file), 32 * 1024 * 1024);
  assert.equal(feishuCLIRequestBodyLimit('POST', file + '?fixture=1'), 32 * 1024 * 1024);
  for (const [method, path] of [
    ['GET', file],
    ['POST', file + '/other'],
    ['POST', '/open-apis/im/v1/messages'],
    ['POST', '/open-apis/im/v1/images'],
    ['POST', '/mcp'],
  ]) {
    assert.equal(feishuCLIRequestBodyLimit(method, path), 12 * 1024 * 1024);
  }
});

async function listen(t, server) {
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  t.after(() => {
    server.closeAllConnections();
    server.close();
  });
  return 'http://127.0.0.1:' + server.address().port;
}

test('Feishu CLI uses an execution grant and never injects an app secret or provider token', () => {
  const env = feishuShellEnvironment(1234, 'cli_fixture', 'window-grant');
  assert.equal(env.LARKSUITE_CLI_AUTH_PROXY, 'http://127.0.0.1:1234');
  assert.equal(env.LARKSUITE_CLI_STRICT_MODE, 'bot');
  assert.equal(env.LARKSUITE_CLI_DEFAULT_AS, 'bot');
  assert.equal(env.LARKSUITE_CLI_PROXY_KEY, 'window-grant');
  assert.equal(env.LARKSUITE_CLI_APP_SECRET, undefined);
  assert.equal(env.LARKSUITE_CLI_TENANT_ACCESS_TOKEN, undefined);
  assert.equal(env.LARKSUITE_CLI_USER_ACCESS_TOKEN, undefined);
});

test('Feishu relay keeps the approved window and exact signed request', async (t) => {
  let received;
  const backend = await listen(
    t,
    createServer(async (request, response) => {
      let body = '';
      for await (const chunk of request) body += chunk;
      received = { uri: request.url, headers: request.headers, body };
      response.writeHead(200, {
        'Content-Type': 'application/json',
        'Set-Cookie': 'external=value',
      });
      response.end('{"code":0}');
    }),
  );
  const relay = await listen(
    t,
    createServer(async (request, response) => {
      const chunks = [];
      for await (const chunk of request) chunks.push(chunk);
      await relayFeishuCLI(request, response, backend, 'trusted-window', Buffer.concat(chunks));
    }),
  );
  const res = await fetch(relay + '/open-apis/docs_ai/v1/documents?x=%2b&y=%2F', {
    method: 'POST',
    headers: {
      'X-Lark-Proxy-Version': 'v1',
      'X-Lark-Proxy-Signature': 'fixture-wire-signature',
      Authorization: 'Bearer untrusted-caller',
    },
    body: '{"title":"fixture"}',
  });
  assert.equal(res.status, 200);
  assert.equal(res.headers.get('set-cookie'), null);
  assert.equal(
    received.uri,
    '/api/internal/v1/feishu-cli/open-apis/docs_ai/v1/documents?x=%2b&y=%2F',
  );
  assert.equal(received.headers.authorization, 'Bearer trusted-window');
  assert.equal(received.headers['x-lark-proxy-signature'], 'fixture-wire-signature');
  assert.equal(received.body, '{"title":"fixture"}');
  assert.deepEqual(await res.json(), { code: 0 });
});
