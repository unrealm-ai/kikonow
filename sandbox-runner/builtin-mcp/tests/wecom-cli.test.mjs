import assert from 'node:assert/strict';
import { test } from 'node:test';
import { existsSync } from 'node:fs';
import { runWecomCLI } from '../../wecom-cli-wrapper.mjs';

test('without live binding no provider command runs', async () => {
  const never = () => assert.fail('should not run');
  assert.equal(
    await runWecomCLI(['doc', 'search'], { WECOM_CLI_ACCESS_TOKEN: 'caller-token' }, never, never),
    2,
  );
});

test('native business and history commands use only synthetic grant and loopback endpoint', async () => {
  for (const args of [
    ['doc', 'search'],
    ['chat', 'messages', 'list'],
    ['message', 'files', 'get'],
    ['message', 'aibot', 'send'],
  ]) {
    let config;
    const env = {
      KIKO_WECOM_RUNNER_PORT: '8765',
      KIKO_WECOM_CLI_GRANT: 'fixture-grant',
      WECOM_CLI_ACCESS_TOKEN: 'real-untrusted-token',
      WECOM_CLI_BASE_URL: 'https://untrusted.example',
    };
    const status = await runWecomCLI(
      args,
      env,
      () => assert.fail('wrapper must not fetch provider credentials'),
      (bin, actual, options) => {
        assert.equal(bin, '/opt/kikonow/bin/wecom-cli-native');
        assert.deepEqual(actual, args);
        assert.equal(options.env.WECOM_CLI_ACCESS_TOKEN, 'fixture-grant');
        assert.equal(options.env.WECOM_CLI_BASE_URL, 'http://127.0.0.1:8765/wecom-cli');
        assert.equal(options.env.KIKO_WECOM_CLI_GRANT, undefined);
        config = options.env.WECOM_CLI_CONFIG_DIR;
        assert.ok(existsSync(config));
        return { status: 0 };
      },
    );
    assert.equal(status, 0);
    assert.equal(existsSync(config), false);
  }
});

test('version and top help still work unbound', async () => {
  const never = () => assert.fail('must not fetch');
  for (const arg of ['--version', '--help']) {
    assert.equal(
      await runWecomCLI([arg], {}, never, (_bin, _args, options) => {
        assert.equal(options.env.WECOM_CLI_ACCESS_TOKEN, undefined);
        return { status: 17 };
      }),
      17,
    );
  }
});
