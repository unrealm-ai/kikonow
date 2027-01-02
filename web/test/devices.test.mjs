import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { Window } from 'happy-dom';
import { parse, compileScript } from '@vue/compiler-sfc';
import esbuild from 'esbuild';

const window = new Window({ url: 'http://127.0.0.1:5173/' });
globalThis.window = window;
for (const name of [
  'document', 'navigator', 'HTMLElement', 'Element', 'SVGElement', 'ShadowRoot', 'Node',
  'Text', 'Comment', 'Image', 'InputEvent', 'MouseEvent', 'KeyboardEvent', 'HTMLInputElement',
  'Document', 'MutationObserver', 'ResizeObserver', 'getComputedStyle', 'requestAnimationFrame', 'cancelAnimationFrame',
]) {
  const value = ['getComputedStyle', 'requestAnimationFrame', 'cancelAnimationFrame'].includes(name)
    ? window[name].bind(window) : window[name];
  Object.defineProperty(globalThis, name, { configurable: true, writable: true, value });
}
const built = await esbuild.build({
  stdin: {
    contents: `export { default as Admin } from './src/direction2/views/PlatformAdminView.vue';
      export { default as Settings } from './src/direction2/views/SettingsView.vue';
      export { currentLocale } from './src/direction2/i18n';
      export {createApp,h,nextTick,reactive} from 'vue'; export {NMessageProvider} from 'naive-ui';`,
    resolveDir: process.cwd(), loader: 'ts',
  },
  bundle: true, write: false, format: 'esm', platform: 'node',
  define: { 'import.meta.env.VITE_PLATFORM_REAL': 'true', 'import.meta.env.VITE_DEVICE_DEMO': 'true', 'import.meta.env.DEV': 'false' },
  plugins: [{ name: 'vue-test', setup(build) {
    build.onLoad({ filter: /\.vue$/ }, async ({ path }) => {
      const { descriptor } = parse(await fs.readFile(path, 'utf8'));
      return { contents: compileScript(descriptor, { id: path, inlineTemplate: true }).content, loader: 'ts' };
    });
  } }],
});
const { Admin, Settings, currentLocale, createApp, h, nextTick, reactive, NMessageProvider } =
  await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);

const wallTimer = setTimeout;
const pause = async () => { await nextTick(); await new Promise(r => wallTimer(r, 35)); await nextTick(); };
const workspace = '/api/v1/workspaces/acme';
const platform = '/api/v1/platform';
const device = {
  name: 'Rhea', device_id: 'device-1', grant_id: 'grant-1', workspace_id: 'acme', workspace_name: 'My workspace', owner_name: 'Morgan',
  mode: 'any', status: 'online', operation_count: 3, last_tool: 'device_run_action',
  created_at: new Date().toISOString(), expires_at: new Date(Date.now() + 120_000).toISOString(),
  environment: { os: 'macOS', os_version: '15.1', cpu_count: 8, memory_bytes: 16 * 2 ** 30, arch: 'arm64', client_version: '0.1' },
  capabilities: ['read', 'create', 'count-lines', 'window'],
};
const list = (items = [device], total = items.length, page = 1) => Response.json({
  items, total, page, page_size: 20,
  counts: { total: 125, online: 85, busy: 20, offline: 10, error: 4, pending: 1, expired: 2, revoked: 3 },
});
const failure = (code, status) => Response.json({ error: { code, message: 'Error', request_id: 'test-id' } }, { status });
async function mount(t, view, handle) {
  const requests = [], errors = [];
  globalThis.fetch = async (url, init) => {
    const req = { url, method: init.method || 'GET', signal: init.signal, body: init.body && JSON.parse(init.body) };
    requests.push(req);
    if (init.credentials !== 'include') errors.push('Missing credentials');
    if (req.method === 'POST' && init.headers.get('X-CSRF-Protection') !== '1') errors.push('Missing CSRF header');
    if (url === workspace) return Response.json({ id: 'acme', name: 'My workspace', role: 'member', version: 1 });
    return handle(req);
  };
  const host = document.createElement('div');
  document.body.appendChild(host);
  currentLocale.value = 'en-US';
  const props = reactive(view === Admin ? { initialSection: 'devices' }
    : { initialTab: 'devices', workspaceId: 'acme', user: { id: 'user-1' } });
  const app = createApp({ render: () => h(NMessageProvider, null, { default: () => h(view, props) }) });
  app.provide('d2DraftGuard', { register() {}, unregister() {} });
  app.config.errorHandler = error => errors.push(String(error));
  app.mount(host);
  t.after(async () => {
    app.unmount();
    host.remove();
    await pause();
    assert.deepEqual(errors, []);
  });
  await pause();
  return { host, requests, props };
}
function input(field, value) {
  field.value = value;
  field.dispatchEvent(new window.InputEvent('input', { bubbles: true }));
}
function submit(selector) {
  document.querySelector(selector).dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
}

test('admin directory lists totals, localizes environment and revokes by device ID only after confirmation', async t => {
  let revoked = false;
  const { host, requests } = await mount(t, Admin, req => {
    if (req.method === 'POST') { revoked = true; return new Response(null, { status: 204 }); }
    return list([{ ...device, status: revoked ? 'revoked' : 'online' }]);
  });
  assert.deepEqual(requests.map(r => r.url), [platform + '/devices?page=1&page_size=20']);
  assert.deepEqual([...host.querySelectorAll('.device-counts strong')].map(e => e.textContent), ['120', '85', '20', '10', '1', '4']);
  assert.match(host.textContent, /Current devices120/);
  assert.match(host.textContent, /All records \(125\)/);
  assert.match(host.textContent, /Morgan · My workspace/);
  assert.match(host.textContent, /Count file lines/);
  assert.doesNotMatch(host.textContent, /Pair device/);
  host.querySelector('.device-actions button').click();
  await nextTick();
  assert.match(host.textContent, /8 CPU cores · 16 GiB RAM/);
  assert.match(host.textContent, /Control a selected window/);
  currentLocale.value = 'zh-CN';
  await nextTick();
  assert.match(host.textContent, /设备管理/);
  host.querySelector('.device-actions button:last-child').click();
  await pause();
  assert.equal(requests.length, 1);
  document.querySelector('.n-modal .device-actions button:last-child').click();
  await pause();
  assert.equal(requests[1].url, platform + '/devices/device-1/revoke');
  assert.deepEqual(requests[1].body, {});
  assert.equal(requests.length, 3);
  assert.equal(host.querySelectorAll('.device-actions button').length, 1);
});

test('a late response cannot replace a new filter, failures preserve rows, loss of access clears them', async t => {
  const delayed = Promise.withResolvers();
  let result = () => list();
  const { host, requests } = await mount(t, Admin, () => result());
  result = () => delayed.promise;
  input(host.querySelector('.device-toolbar input'), '  Team A  ');
  submit('.device-toolbar form');
  await nextTick();
  assert.match(requests.at(-1).url, /&q=Team\+A$/);
  const old = requests.at(-1);
  result = () => list([{ ...device, status: 'busy', name: 'Nova' }]);
  host.querySelectorAll('.device-counts button')[1].click();
  await pause();
  assert.equal(old.signal.aborted, true);
  assert.match(requests.at(-1).url, /&q=Team\+A&status=busy$/);
  delayed.resolve(list());
  await pause();
  assert.match(host.textContent, /Nova/);
  assert.doesNotMatch(host.textContent, /Rhea/);
  result = () => failure('rate_limited', 429);
  host.querySelector('.device-refresh button').click();
  await pause();
  assert.match(host.textContent, /previously loaded data/);
  assert.match(host.textContent, /Nova/);
  result = () => failure('forbidden', 403);
  host.querySelector('.device-refresh button').click();
  await pause();
  assert.match(host.textContent, /cannot view these devices/);
  assert.doesNotMatch(host.textContent, /Nova/);
});

test('polls do not overlap, honor Retry-After, pause while hidden and stop on loss of access', async t => {
  const pending = Promise.withResolvers();
  const visibility = hidden => {
    Object.defineProperty(document, 'hidden', { configurable: true, value: hidden });
    document.dispatchEvent(new window.Event('visibilitychange'));
  };
  t.mock.timers.enable({ apis: ['setTimeout'] });
  try {
    let result = () => list();
    const { requests } = await mount(t, Admin, () => result());
    result = () => Response.json({ error: { code: 'rate_limited' } }, { status: 429, headers: { 'Retry-After': '23' } });
    t.mock.timers.tick(5000);
    await pause();
    assert.equal(requests.length, 2);
    t.mock.timers.tick(22_999);
    await pause();
    assert.equal(requests.length, 2);
    result = () => pending.promise;
    t.mock.timers.tick(1);
    await pause();
    assert.equal(requests.length, 3);
    t.mock.timers.tick(60_000);
    await pause();
    assert.equal(requests.length, 3);
    visibility(true);
    assert.equal(requests.at(-1).signal.aborted, true);
    pending.resolve(list());
    await pause();
    t.mock.timers.tick(60_000);
    await pause();
    assert.equal(requests.length, 3);
    result = () => failure('unauthorized', 401);
    visibility(false);
    await pause();
    assert.equal(requests.length, 4);
    t.mock.timers.tick(60_000);
    await pause();
    assert.equal(requests.length, 4);
  } finally {
    delete document.hidden;
    t.mock.timers.reset();
  }
});

test('pagination returns to a valid page when records expire between polls', async t => {
  let total = 21;
  const { host, requests } = await mount(t, Admin, req => {
    const second = req.url.includes('page=2');
    if (second) total = 1;
    return list(second ? [] : [device], total, second ? 2 : 1);
  });
  [...host.querySelectorAll('.n-pagination-item')].find(item => item.textContent === '2').click();
  await pause();
  assert.deepEqual(requests.map(r => new URL(r.url, window.location.href).searchParams.get('page')), ['1', '2', '1']);
  assert.match(host.textContent, /Rhea/);
});

test('member revocation targets only the active workspace grant and never retries a write automatically', async t => {
  const { host, requests } = await mount(t, Settings, req =>
    req.method === 'POST' ? failure('dependency_unavailable', 503) : list());
  host.querySelector('.device-actions button:last-child').click();
  await pause();
  const revoke = document.querySelector('.n-modal .device-actions button:last-child');
  revoke.click();
  revoke.click();
  await pause();
  assert.deepEqual(requests.filter(r => r.method === 'POST').map(r => r.url), [workspace + '/device-grants/grant-1/revoke']);
  assert.match(document.querySelector('.n-modal').textContent, /Could not confirm the result.+test-id/);
  assert.match(host.textContent, /Rhea/);
});

test('account change cancels a pending pairing, clears the modal and never displays the previous owner’s data', async t => {
  const pending = Promise.withResolvers();
  let account = 'A';
  const { host, requests, props } = await mount(t, Settings, req => {
    if (req.method === 'POST') return pending.promise;
    return list([{ ...device, name: 'Device ' + account }]);
  });
  assert.match(host.textContent, /Device A/);
  host.querySelector('.device-heading button').click();
  await pause();
  input(document.querySelector('#device-code'), 'ABCD2345');
  submit('.pairing');
  const inspect = requests.at(-1);
  account = 'B';
  props.user = { id: 'user-2' };
  await pause();
  assert.equal(inspect.signal.aborted, true);
  pending.resolve(Response.json(device));
  await pause();
  assert.equal(document.querySelector('.pairing'), null);
  assert.doesNotMatch(host.textContent, /Device A/);
  assert.match(host.textContent, /Device B/);
});

test('malformed success responses neither replace the last snapshot nor enable authorization', async t => {
  let bad = false;
  const { host, requests } = await mount(t, Settings, req => {
    if (req.method === 'POST') return Response.json({ name: 'No scope' });
    return bad ? Response.json({}) : list();
  });
  bad = true;
  host.querySelector('.device-refresh button').click();
  await pause();
  assert.match(host.textContent, /previously loaded data/);
  assert.match(host.textContent, /Rhea/);
  host.querySelector('.device-heading button').click();
  await pause();
  input(document.querySelector('#device-code'), 'ABCD2345');
  submit('.pairing');
  await pause();
  assert.match(document.querySelector('.pairing').textContent, /Invalid server response format/);
  assert.equal(document.querySelector('.pair-summary'), null);
  assert.equal(requests.some(r => r.url.endsWith('/device-grants')), false);
});

test('a failed inspection and an expired preview cannot create grants', async t => {
  let valid = false;
  const { host, requests } = await mount(t, Settings, req => {
    if (req.method === 'GET') return list([]);
    if (!valid) return failure('invalid_pairing_code', 404);
    return Response.json({ ...device, expires_at: new Date(0).toISOString() });
  });
  host.querySelector('.device-heading button').click();
  await pause();
  input(document.querySelector('#device-code'), '1234');
  submit('.pairing');
  assert.equal(requests.length, 2);
  input(document.querySelector('#device-code'), 'abcd2345');
  submit('.pairing');
  await pause();
  assert.match(document.querySelector('.pairing').textContent, /Invalid pairing code.+test-id/);
  valid = true;
  submit('.pairing');
  await pause();
  assert.match(document.querySelector('.pairing').textContent, /pairing code expired/);
  submit('.pairing');
  assert.equal(requests.filter(r => r.url.endsWith('/inspect')).length, 2);
  assert.equal(requests.some(r => r.url.endsWith('/device-grants')), false);
});

for (const fixed of [true, false]) {
  test(`member verifies code before approval (${fixed ? 'device selects employee' : 'all permitted employees'})`, async t => {
    const preview = fixed ? { ...device, mode: 'single', agent_id: 'agent-1', agent_name: 'Aria' } : device;
    const { host, requests } = await mount(t, Settings, req => {
      if (req.url.endsWith('/inspect')) return Response.json(preview);
      if (req.method === 'POST') return Response.json(preview, { status: 201 });
      return list([]);
    });
    assert.equal(requests.at(-1).url, workspace + '/devices?page=1&page_size=20');
    host.querySelector('.device-heading button').click();
    await pause();
    input(document.querySelector('#device-code'), 'abcd-2345');
    submit('.pairing');
    await pause();
    assert.equal(requests.at(-1).url, workspace + '/device-pairings/inspect');
    assert.deepEqual(requests.at(-1).body, { user_code: 'ABCD-2345' });
    assert.match(document.querySelector('.pairing').textContent, /macOS 15.1/);
    assert.equal(document.querySelectorAll('.pairing .n-radio').length, fixed ? 0 : 2);
    assert.match(document.querySelector('.pairing').textContent, fixed ? /Aria/ : /All employees I can chat with/);
    submit('.pairing');
    submit('.pairing');
    await pause();
    const grants = requests.filter(r => r.url === workspace + '/device-grants');
    assert.equal(grants.length, 1);
    assert.deepEqual(grants[0].body, { user_code: 'ABCD-2345', bind_session: true, ...(fixed && { agent_id: 'agent-1' }) });
    assert.match(host.textContent, /confirm the share on the computer/);
    assert.equal(document.querySelector('.pairing'), null);
  });
}
