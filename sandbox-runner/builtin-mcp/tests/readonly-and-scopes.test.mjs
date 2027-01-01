import assert from 'node:assert/strict';
import test from 'node:test';
import { mkdtemp, mkdir, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { createMcpHandler } from '@modelcontextprotocol/server';
import { configuration } from '../dist/config.js';
import { StateGuard } from '../dist/state-guard.js';
import { createBuiltinServer } from '../dist/server.js';
import { createFileTools } from '../dist/files.js';

const noopLog = () => {};

async function rpcCall(handler, method, params = {}) {
  const res = await handler.fetch(
    new Request('http://builtin/mcp', {
      method: 'POST',
      headers: {
        'content-type': 'application/json',
        accept: 'application/json, text/event-stream',
        'mcp-protocol-version': '2025-11-25',
      },
      body: JSON.stringify({ jsonrpc: '2.0', id: 1, method, params }),
    }),
  );
  const text = await res.text();
  const line = text.split('\n').find((l) => l.startsWith('data: '));
  return JSON.parse(line ? line.slice(6) : text);
}

test('configuration parses access-mode and write-scopes flags', () => {
  const ro = configuration(['--cwd', '/tmp', '--access-mode', 'ro'], {});
  assert.equal(ro.accessMode, 'ro');
  assert.deepEqual(ro.writeScopes, []);

  const scoped = configuration(
    [
      '--cwd',
      '/tmp',
      '--access-mode',
      'rw',
      '--disable-bash',
      'true',
      '--write-scopes',
      '["src/", "docs/guide"]',
    ],
    {},
  );
  assert.equal(scoped.accessMode, 'rw');
  assert.equal(scoped.disableBash, true);
  assert.deepEqual(scoped.writeScopes, ['src', 'docs/guide']);

  assert.throws(() => configuration(['--cwd', '/tmp', '--access-mode', 'admin'], {}));
  assert.throws(() => configuration(['--cwd', '/tmp', '--disable-bash', 'maybe'], {}));
  assert.throws(() =>
    configuration(['--cwd', '/tmp', '--access-mode', 'ro', '--write-scopes', '["src"]'], {}),
  );
  assert.throws(() => configuration(['--cwd', '/tmp', '--write-scopes', '["../escape"]'], {}));
});

test('read-only builtin server hides write tools and disables bash across Pi, Codex, and Claude profiles', async () => {
  const dir = await mkdtemp(join(tmpdir(), 'builtin-ro-'));
  try {
    await writeFile(join(dir, 'sample.txt'), 'hello readonly\n');
    const fakeProcesses = {
      effectsBlocked: false,
      beginFileCall() {},
      finishFileCall() {},
      close() {},
      call() {
        throw new Error('bash must never execute in read-only mode');
      },
    };

    const cases = [
      {
        profile: undefined,
        want: ['read', 'ls', 'find', 'grep'],
        forbidden: ['write', 'edit', 'bash_start'],
      },
      {
        profile: 'codex',
        want: ['read', 'view_image', 'ls', 'find', 'grep'],
        forbidden: ['write', 'apply_patch', 'bash_start'],
      },
      {
        profile: 'claude',
        want: ['Read', 'Glob', 'Grep'],
        forbidden: ['Write', 'Edit', 'bash_start'],
      },
    ];

    for (const tc of cases) {
      const handler = createMcpHandler(
        () =>
          createBuiltinServer(
            dir,
            noopLog,
            createFileTools(dir),
            fakeProcesses,
            undefined,
            undefined,
            {
              exposeActivity: false,
              legacyHttp: true,
              fileProfile: tc.profile,
              accessMode: 'ro',
            },
          ).server,
        { legacy: 'stateless' },
      );
      try {
        const listedMsg = await rpcCall(handler, 'tools/list');
        const listed = listedMsg.result.tools.map((tool) => tool.name).sort();
        assert.deepEqual(listed, [...tc.want].sort(), `profile=${tc.profile ?? 'pi'}`);
        for (const forbidden of tc.forbidden) {
          const callMsg = await rpcCall(handler, 'tools/call', { name: forbidden, arguments: {} });
          assert.ok(callMsg.error, `expected error for ${forbidden}`);
          assert.match(callMsg.error.message, /Read-only sandbox/i);
        }
        const readTool = tc.profile === 'claude' ? 'Read' : 'read';
        const readArg =
          tc.profile === 'claude' ? { file_path: 'sample.txt' } : { path: 'sample.txt' };
        const readMsg = await rpcCall(handler, 'tools/call', {
          name: readTool,
          arguments: readArg,
        });
        assert.equal(readMsg.error, undefined);
        assert.equal(readMsg.result.isError, undefined);
      } finally {
        await handler.close();
      }
    }
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});

test('StateGuard enforces writeScopes on write, edit, and apply_patch while allowing read anywhere in project', async () => {
  const root = await mkdtemp(join(tmpdir(), 'builtin-scopes-'));
  const work = join(root, 'work');
  const state = join(root, 'state');
  try {
    await mkdir(join(work, 'src'), { recursive: true });
    await mkdir(join(work, 'tests'), { recursive: true });
    await mkdir(state, { recursive: true });
    await writeFile(join(work, 'tests', 'spec.ts'), 'export const x = 1;\n');

    const guard = new StateGuard(state, work, ['src']);
    await guard.initialize();

    await guard.arguments('read', { path: 'tests/spec.ts' });
    await guard.arguments('Read', { file_path: 'tests/spec.ts' });
    await guard.arguments('write', { path: 'src/app.ts' });
    await guard.arguments('Write', { file_path: 'src/nested/util.ts' });
    await guard.arguments('apply_patch', {
      input: '*** Begin Patch\n*** Add File: src/new.ts\n+export const ok = true;\n*** End Patch',
    });

    await assert.rejects(
      () => guard.arguments('write', { path: 'tests/spec.ts' }),
      /outside the allowed write scopes/i,
    );
    await assert.rejects(
      () => guard.arguments('Edit', { file_path: 'tests/spec.ts' }),
      /outside the allowed write scopes/i,
    );
    await assert.rejects(
      () => guard.arguments('write', { path: 'src/../tests/spec.ts' }),
      /outside the allowed write scopes/i,
    );
    await assert.rejects(
      () =>
        guard.arguments('apply_patch', {
          input:
            '*** Begin Patch\n*** Update File: tests/spec.ts\n@@\n-export const x = 1;\n+export const x = 2;\n*** End Patch',
        }),
      /outside the allowed write scopes/i,
    );
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('rw_no_bash (disableBash) retains file write tools while hiding and rejecting bash tools', async () => {
  const dir = await mkdtemp(join(tmpdir(), 'builtin-nobash-'));
  try {
    const fakeProcesses = {
      effectsBlocked: false,
      beginFileCall() {},
      finishFileCall() {},
      close() {},
      call() {
        throw new Error('bash must never execute when disableBash is true');
      },
    };
    const handler = createMcpHandler(
      () =>
        createBuiltinServer(
          dir,
          noopLog,
          createFileTools(dir),
          fakeProcesses,
          undefined,
          undefined,
          {
            exposeActivity: false,
            legacyHttp: true,
            accessMode: 'rw',
            disableBash: true,
          },
        ).server,
      { legacy: 'stateless' },
    );
    try {
      const listedMsg = await rpcCall(handler, 'tools/list');
      const listed = listedMsg.result.tools.map((tool) => tool.name).sort();
      assert.deepEqual(listed, ['edit', 'find', 'grep', 'ls', 'read', 'write']);
      const bashMsg = await rpcCall(handler, 'tools/call', {
        name: 'bash_start',
        arguments: { command: 'echo hi' },
      });
      assert.ok(bashMsg.error);
      assert.match(bashMsg.error.message, /Bash tools are disabled/i);
      const writeMsg = await rpcCall(handler, 'tools/call', {
        name: 'write',
        arguments: { path: 'note.txt', content: 'ok' },
      });
      assert.equal(writeMsg.error, undefined);
      assert.equal(writeMsg.result.isError, undefined);
    } finally {
      await handler.close();
    }
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});
