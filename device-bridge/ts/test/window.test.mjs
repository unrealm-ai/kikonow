import test from 'node:test';
import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { DeviceError } from '../dist/core/types.js';
import { openWindow, SharedWindow } from '../dist/executors/window.js';

const signal = new AbortController().signal;
const operation = (name, args = {}, expires = Date.now() + 10_000) => ({
  operation_id: randomUUID(), tool: 'device_' + name, arguments: args,
  expires_at: new Date(expires).toISOString(),
});
const observe = win => win.execute(operation('window_snapshot'), signal);
const press = (snapshot, id = 'echo') => operation('press', { snapshot_id: snapshot.snapshot_id, element_id: id });
const edit = (snapshot, text) => operation('set_text', { snapshot_id: snapshot.snapshot_id, element_id: 'input', text });
const controls = [
  { element_id: 'input', label: 'Input', role: 'AXTextField', value: '', actions: ['set_text'] },
  { element_id: 'echo', label: 'Echo', role: 'AXButton', actions: ['press'] },
  { element_id: 'result', label: 'Result', role: 'AXStaticText', value: '', actions: [] },
];

function fixture() {
  const calls = [];
  const driver = {
    async request(command) {
      calls.push(command);
      return command.op === 'snapshot' ? { elements: structuredClone(controls) } : { ok: true };
    },
    close() {},
  };
  return { win: new SharedWindow(driver), calls, driver };
}

test('window operations cannot name a process, send global events or exceed the text limit', async () => {
  const { win, calls } = fixture();
  assert.deepEqual(win.capabilities, ['window']);
  const snap = { snapshot_id: 'demo' };
  for (const op of [
    operation('window_snapshot', { pid: '123' }),
    operation('press', { ...snap, element_id: 'echo', x: '10' }),
    operation('press', { ...snap, element_id: 'x'.repeat(129) }),
    operation('press', { ...snap, element_id: '' }),
    edit(snap, '\0'), edit(snap, '\ud800'), edit(snap, '😀'.repeat(1025)),
  ]) await assert.rejects(win.execute(op, signal), { code: 'invalid_arguments' });
  assert.doesNotThrow(() => win.validate(edit(snap, '😀'.repeat(1024))));
  await assert.rejects(win.execute(operation('read_text', { path: 'any' }), signal), { code: 'permission_denied' });
  await assert.rejects(win.execute(operation('window_snapshot', {}, Date.now()), signal), { code: 'expired' });
  await assert.rejects(win.execute(operation('window_snapshot'), AbortSignal.abort()), { code: 'cancelled' });
  assert.equal(calls.length, 0);
});

test('only one action on the last observed, explicitly supported control is allowed', async () => {
  const { win, calls } = fixture();
  const first = await observe(win);
  const next = await observe(win);
  assert.notEqual(first.snapshot_id, next.snapshot_id);
  await assert.rejects(win.execute(press(first), signal), { code: 'stale_snapshot' });
  await assert.rejects(win.execute(press(next), signal), { code: 'stale_snapshot' });
  const fresh = await observe(win);
  fresh.elements[2].actions.push('press');
  await assert.rejects(win.execute(press(fresh, 'result'), signal), { code: 'stale_snapshot' });
  await assert.rejects(win.execute(press(await observe(win), 'input'), signal), { code: 'stale_snapshot' });
  const once = press(await observe(win));
  assert.deepEqual(await win.execute(once, signal), { ok: true });
  await assert.rejects(win.execute(once, signal), { code: 'stale_snapshot' });
  assert.deepEqual(calls.filter(c => c.op !== 'snapshot').map(c => c.target), [controls[1]]);
});

test('a snapshot expires after 30 seconds even if an operation still has time left', async t => {
  t.mock.timers.enable({ apis: ['Date'], now: Date.now() });
  const { win, calls } = fixture();
  const snap = await observe(win);
  t.mock.timers.tick(30_000);
  await assert.rejects(win.execute(press(snap), signal), { code: 'stale_snapshot' });
  assert.equal(calls.length, 1);
});

test('a secure field, duplicate IDs, unsupported actions or excess data invalidate the snapshot', async () => {
  const { win, driver } = fixture();
  for (const elements of [
    [{ ...controls[0], role: 'AXSecureTextField' }],
    [controls[1], controls[1]],
    [{ ...controls[0], actions: ['press'] }],
    [{ ...controls[0], value: 'x'.repeat(4097) }],
    [{ ...controls[1], pid: 100 }],
    Array.from({ length: 33 }, (_, i) => ({ ...controls[0], element_id: String(i) })),
  ]) {
    driver.request = async () => ({ elements });
    await assert.rejects(observe(win), { code: 'outcome_unknown' });
  }
});

test('an oversize escaped receipt does not leave a usable snapshot', async () => {
  const { win, driver } = fixture();
  const old = await observe(win);
  driver.request = async () => ({
    elements: Array.from({ length: 32 }, (_, i) => ({
      ...controls[0], element_id: String(i), value: '\u0001'.repeat(4096),
    })),
  });
  await assert.rejects(observe(win), { code: 'invalid_arguments' });
  await assert.rejects(win.execute(press(old), signal), { code: 'stale_snapshot' });
});

test('loss of permission, focus or acknowledgement consumes the snapshot without retry', async () => {
  for (const code of ['permission_denied', 'window_changed', 'stale_snapshot', 'outcome_unknown']) {
    const { win, driver } = fixture();
    const once = press(await observe(win));
    let attempts = 0;
    driver.request = async () => { attempts++; throw new DeviceError(code); };
    await assert.rejects(win.execute(once, signal), { code });
    await assert.rejects(win.execute(once, signal), { code: 'stale_snapshot' });
    assert.equal(attempts, 1);
  }
});

test('a pending observation cannot race a second operation or outlive a closed window', async () => {
  const { win, driver } = fixture();
  let release;
  driver.request = () => new Promise(resolve => { release = resolve; });
  const pending = observe(win);
  await assert.rejects(observe(win), { code: 'device_unavailable' });
  win.close();
  release({ elements: controls });
  await assert.rejects(pending, { code: 'cancelled' });
  await assert.rejects(observe(win), { code: 'device_unavailable' });
});

test('cancelled or unsupported requests never launch the system window picker', async () => {
  const options = { demo: false, english: true, signal: AbortSignal.abort(), onClose: assert.fail };
  await assert.rejects(openWindow(options), { code: 'cancelled' });
  if (process.platform !== 'darwin') {
    await assert.rejects(openWindow({ ...options, signal }), { code: 'permission_denied' });
  }
});

test('real private AppKit controls echo exactly one edit after a fresh snapshot', {
  skip: process.platform !== 'darwin', timeout: 20_000,
}, async t => {
  const lifecycle = new AbortController();
  const win = await openWindow({ demo: true, english: true, signal: lifecycle.signal, onClose: assert.fail });
  t.after(() => win.close());
  const first = await observe(win);
  assert.deepEqual(first.elements, controls);
  const phrase = 'Echo 测试 😀 ' + randomUUID();
  const fill = edit(first, phrase);
  assert.deepEqual(await win.execute(fill, signal), { ok: true });
  await assert.rejects(win.execute(fill, signal), { code: 'stale_snapshot' });
  const second = await observe(win);
  assert.equal(second.elements[0].value, phrase);
  assert.equal(second.elements[2].value, '');
  const click = press(second);
  assert.deepEqual(await win.execute(click, signal), { ok: true });
  await assert.rejects(win.execute(click, signal), { code: 'stale_snapshot' });
  assert.equal((await observe(win)).elements[2].value, phrase);
  lifecycle.abort();
  await assert.rejects(observe(win), { code: 'device_unavailable' });
});
