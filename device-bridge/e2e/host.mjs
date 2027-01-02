// Simulate a signed-in desktop host. Only this parent can read the test login.
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { readFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { createInterface } from 'node:readline';

let stage = 'fixture';
function check(condition) {
  if (!condition) throw new Error('unexpected fixture state');
}

async function run() {
  const fixture = process.env.KIKO_DEVICE_EMBEDDED_FIXTURE;
  const base = dirname(fixture);
  const { server, workspace, cookie } = JSON.parse(await readFile(fixture, 'utf8'));
  check(/^http:\/\/127\.0\.0\.1:\d+$/.test(server) && /^[a-f0-9-]{36}$/.test(workspace));
  check(typeof cookie === 'string' && /^[a-zA-Z0-9_-]+$/.test(cookie));
  const root = join(base, 'shared');
  const child = spawn(process.argv[2], ['host', '--stdio'], {
    cwd: root,
    env: { PATH: dirname(process.execPath) + ':/usr/bin:/bin' },
    stdio: ['pipe', 'pipe', 'ignore'],
  });
  const exit = once(child, 'close').catch(() => [null]);
  const timer = setTimeout(() => child.kill('SIGKILL'), 65_000);
  child.stdin.on('error', () => child.kill());
  const send = (method, params) => child.stdin.write(JSON.stringify({ id: method, method, params }) + '\n');
  const reads = new Set();
  let pending;
  let grantID;
  const scope = grant => grant?.workspace_id === workspace && grant.mode === 'any' && !grant.agent_id &&
    Array.isArray(grant.capabilities) && grant.capabilities.length === 1 && grant.capabilities[0] === 'read' &&
    typeof grant.grant_id === 'string' && !('token' in grant);
  try {
    stage = 'ready';
    for await (const line of createInterface({ input: child.stdout })) {
      const msg = JSON.parse(line);
      if (stage === 'ready') {
        check(msg.event === 'ready' && msg.version === 1 && msg.capabilities.includes('read'));
        stage = 'start';
        send('start', { version: 1, server, root, state_dir: join(base, 'ledger'), name: 'Embedded', capabilities: ['read'] });
        continue;
      }
      if (stage === 'start' || stage === 'confirm') {
        check(msg.id === stage && msg.ok === true);
        stage = stage === 'start' ? 'pairing' : 'online';
        continue;
      }
      check(msg.session_id === 'start' && !('token' in msg) && !('device_code' in msg));
      if (msg.event === 'pairing') {
        check(stage === 'pairing' && /^[A-Z0-9]{4}-[A-Z0-9]{4}$/.test(msg.user_code));
        const reply = await fetch(server + '/api/v1/workspaces/' + workspace + '/device-grants', {
          method: 'POST', redirect: 'error', signal: AbortSignal.timeout(5000),
          headers: {
            'content-type': 'application/json', 'x-csrf-protection': '1', origin: server, cookie: 'kiko_session=' + cookie,
          },
          body: JSON.stringify({ user_code: msg.user_code, bind_session: true }),
        });
        check(reply.status === 201);
        const grant = await reply.json();
        check(scope(grant));
        grantID = grant.grant_id;
        stage = 'confirmation_required';
      } else if (msg.event === 'confirmation_required') {
        check(stage === msg.event && scope(msg.grant) && msg.grant.grant_id === grantID);
        stage = 'confirm';
        send('confirm', { grant_id: grantID });
      } else if (msg.event === 'online') {
        check(stage === 'online' && scope(msg.grant) && msg.grant.grant_id === grantID);
        stage = 'reading';
      } else if (msg.event === 'executing') {
        check(stage === 'reading' && !pending && msg.tool === 'device_read_text' &&
          typeof msg.operation_id === 'string' && !reads.has(msg.operation_id));
        pending = msg.operation_id;
      } else if (msg.event === 'operation_finished') {
        check(stage === 'reading' && pending && pending === msg.operation_id && msg.status === 'succeeded');
        reads.add(pending);
        pending = undefined;
      } else if (msg.event === 'stopped') {
        // The Go test revokes the grant after one read from each employee.
        check(stage === 'reading' && !pending && reads.size === 2);
        stage = 'stopped';
        child.stdin.end();
      } else {
        throw new Error('unexpected host event');
      }
    }
    check(stage === 'stopped' && (await exit)[0] === 0);
  } finally {
    child.stdin.end();
    if (child.exitCode === null && child.signalCode === null) child.kill();
    await exit;
    clearTimeout(timer);
  }
}

try {
  await run();
} catch {
  // The test runner includes this output in failures. Never echo a frame or login.
  console.error('Embedded host fixture failed at ' + stage);
  process.exitCode = 1;
}
