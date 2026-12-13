import assert from 'node:assert/strict';
import { test } from 'node:test';
import { existsSync } from 'node:fs';
import { blocksWecomMessageQuery, runWecomCLI } from '../../wecom-cli-wrapper.mjs';

test('blocks chat history commands, not office commands or JSON content', () => {
  for (const args of [
    ['chat', 'messages', 'list'],
    ['--log-level', 'info', 'chat', 'messages', 'get'],
    ['msg', 'search'],
    ['message', 'aibot', 'history'],
  ])
    assert.equal(blocksWecomMessageQuery(args), true, args.join(' '));
  for (const args of [
    ['doc', 'search', '--json', '{"query":"chat messages list"}'],
    ['chat', 'groups', 'list'],
    ['message', 'aibot', 'sessions', 'list'],
    ['message', 'aibot', 'send'],
    ['mail', 'search'],
  ])
    assert.equal(blocksWecomMessageQuery(args), false, args.join(' '));
});

test('without binding nothing is fetched or executed, even with a caller-supplied token', async () => {
  const never = () => assert.fail('should not run');
  assert.equal(
    await runWecomCLI(['doc', 'search'], { WECOM_CLI_ACCESS_TOKEN: 'fixture' }, never, never),
    2,
  );
});

test('only the official CLI child receives the token, with a disposable config directory', async () => {
  const env = {
    KIKO_WECOM_RUNNER_PORT: '8765',
    KIKO_WECOM_CLI_GRANT: 'fixture-grant',
    WECOM_CLI_ACCESS_TOKEN: 'untrusted-token',
  };
  const args = ['doc', 'search', '--json', '{"query":"fixture"}'];
  let temporaryConfig;
  const result = await runWecomCLI(
    args,
    env,
    (url, options) => {
      assert.equal(url, 'http://127.0.0.1:8765/wecom-cli/token');
      assert.equal(options.headers.authorization, 'Bearer fixture-grant');
      return Response.json({ token: 'short-fixture-token' });
    },
    (binary, actual, options) => {
      assert.equal(binary, '/opt/kikoteam/bin/wecom-cli-native');
      assert.deepEqual(actual, args);
      assert.equal(options.env.WECOM_CLI_ACCESS_TOKEN, 'short-fixture-token');
      assert.equal(options.env.KIKO_WECOM_CLI_GRANT, undefined);
      assert.equal(env.WECOM_CLI_ACCESS_TOKEN, 'untrusted-token');
      temporaryConfig = options.env.WECOM_CLI_CONFIG_DIR;
      assert.equal(existsSync(temporaryConfig), true);
      return { status: 0 };
    },
  );
  assert.equal(result, 0);
  assert.equal(existsSync(temporaryConfig), false);
});

test('blocked queries never request a token', async () => {
  const never = () => assert.fail('should not run');
  assert.equal(
    await runWecomCLI(
      ['chat', 'messages', 'list'],
      {
        KIKO_WECOM_RUNNER_PORT: '8765',
        KIKO_WECOM_CLI_GRANT: 'fixture-grant',
      },
      never,
      never,
    ),
    2,
  );
});

test('version and top help pass through unbound; bound history help is not a history call', async () => {
  const never = () => assert.fail('unbound help must not fetch a token');
  const execute = (binary, args, options) => {
    assert.equal(binary, '/opt/kikoteam/bin/wecom-cli-native');
    assert.equal(options.env.WECOM_CLI_ACCESS_TOKEN, undefined);
    assert.ok(args[0] === '--version' || args[0] === '--help');
    return { status: 17 };
  };
  assert.equal(await runWecomCLI(['--version'], {}, never, execute), 17);
  assert.equal(await runWecomCLI(['--help'], {}, never, execute), 17);
  const args = ['chat', 'messages', 'list', '--help'];
  const status = await runWecomCLI(
    args,
    { KIKO_WECOM_RUNNER_PORT: '8765', KIKO_WECOM_CLI_GRANT: 'fixture' },
    () => Response.json({ token: 'short-token' }),
    (binary, supplied, options) => {
      assert.deepEqual(supplied, args);
      assert.equal(options.env.WECOM_CLI_ACCESS_TOKEN, 'short-token');
      return { status: 0 };
    },
  );
  assert.equal(status, 0);
});
