import { Dispatcher } from './dispatcher.js';
import { isObject, isUUID, pairingRequest, parseOperation, validateGrant, validTime } from './policy.js';
import { ReceiptLedger } from './receipts.js';
import { pause, retry, Transport } from './transport.js';
import { DeviceError, type Executor, type Grant, type SessionOptions } from './types.js';

const active = new WeakSet<Executor>();

function remaining(expires: string, limit: number): number {
  const ms = Date.parse(expires) - Date.now();
  if (ms <= 0) throw new DeviceError('expired');
  return Math.min(ms, limit);
}

async function enroll(http: Transport, options: SessionOptions) {
  const request = pairingRequest(options);
  const { data } = await http.request('device-pairings', { signal: options.signal, body: request, expected: [201] });
  if (!isObject(data) || typeof data.user_code !== 'string' || !/^[A-Z0-9]{4}-[A-Z0-9]{4}$/.test(data.user_code) ||
      typeof data.device_code !== 'string' || !/^[a-zA-Z0-9._~-]{1,4096}$/.test(data.device_code) ||
      data.device_code === data.user_code || !validTime(data.expires_at) || !Number.isSafeInteger(data.interval)) {
    throw new DeviceError('invalid_response');
  }
  const { device_code, user_code, expires_at } = data;
  const signal = AbortSignal.any([options.signal, AbortSignal.timeout(remaining(expires_at, 300_000))]);
  options.onEvent({ event: 'pairing', user_code, expires_at });
  try {
    for (;;) {
      const reply = await retry(() => http.request('device-pairings/exchange', {
        token: device_code, expected: [200, 202], signal,
      }), signal, 3, attempt => options.onEvent({ event: 'reconnecting', attempt }));
      if (!isObject(reply.data)) throw new DeviceError('invalid_response');
      if (reply.status === 202) {
        const seconds = reply.data.interval;
        if (typeof seconds !== 'number' || !Number.isSafeInteger(seconds) || seconds < 1 || seconds > 10) {
          throw new DeviceError('invalid_response');
        }
        await pause(seconds * 1000, signal);
        continue;
      }
      const grant = validateGrant(reply.data);
      const token = reply.data.token;
      if (typeof token !== 'string' || !/^[a-zA-Z0-9._~-]{1,4096}$/.test(token)) throw new DeviceError('invalid_response');
      if ((request.agent_id && grant.agent_id !== request.agent_id) ||
          grant.capabilities.length !== request.capabilities.length ||
          grant.capabilities.some(c => !request.capabilities.includes(c))) throw new DeviceError('denied');
      return { grant, token };
    }
  } catch (error) {
    if (signal.aborted && !options.signal.aborted) throw new DeviceError('expired');
    throw error;
  }
}

async function confirm(options: SessionOptions, grant: Grant, signal: AbortSignal): Promise<void> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), remaining(grant.expires_at, 90_000));
  const confirmation = AbortSignal.any([signal, controller.signal]);
  try {
    if (confirmation.aborted) throw new DeviceError('cancelled');
    const aborted = new Promise<false>(resolve => {
      confirmation.addEventListener('abort', () => resolve(false), { once: true });
    });
    const approved = await Promise.race([options.confirm(structuredClone(grant), confirmation), aborted]);
    if (confirmation.aborted) throw new DeviceError('expired');
    if (approved !== true) throw new DeviceError('denied');
  } finally {
    clearTimeout(timer);
    controller.abort();
  }
}

async function serve(http: Transport, options: SessionOptions, grant: Grant, token: string, signal: AbortSignal) {
  await confirm(options, grant, signal);
  const ledger = new ReceiptLedger(options.stateDir, grant.grant_id);
  try {
    options.executor.validateLedgerLocation(options.stateDir);
    const dispatcher = new Dispatcher(http, options, grant, token, ledger, signal);
    const base = 'device-grants/' + grant.grant_id;
    const online = () => options.onEvent({ event: 'online', grant: structuredClone(grant) });
    const reconnecting = (attempt: number) => options.onEvent({ event: 'reconnecting', attempt });
    await retry(() => http.request(base + '/activate', { token, signal }), signal, 3, reconnecting);
    online();
    while (!signal.aborted) {
      let interrupted = false;
      const reply = await retry(() => http.request(base + '/poll', {
        token, signal, timeoutMs: remaining(grant.expires_at, 15_000), expected: [200, 204],
      }), signal, 8, attempt => { interrupted = true; reconnecting(attempt); }, true);
      if (signal.aborted) break;
      if (interrupted) online();
      if (reply.status === 204) continue;
      const message = reply.data;
      if (isObject(message) && message.kind === 'cancel') {
        if (message.operation_id === undefined) return;
        if (!isUUID(message.operation_id)) throw new DeviceError('invalid_response');
        continue;
      }
      await dispatcher.dispatch(parseOperation(message));
    }
    if (!options.signal.aborted) throw new DeviceError('expired');
  } finally {
    ledger.close();
  }
}

export async function runSession(options: SessionOptions): Promise<void> {
  const { executor, signal } = options;
  if (active.has(executor)) throw new DeviceError('already_running');
  if (signal.aborted) return;
  const http = new Transport(options.server);
  active.add(executor);
  try {
    executor.validateLedgerLocation(options.stateDir);
    const { grant, token } = await enroll(http, options);
    try {
      const lifetime = AbortSignal.timeout(remaining(grant.expires_at, 900_000));
      await serve(http, options, grant, token, AbortSignal.any([signal, lifetime]));
    } catch (error) {
      if (error instanceof DeviceError && error.status === 410 && error.code === 'grant_closed') return;
      if (error instanceof DeviceError && error.code === 'cancelled' && !signal.aborted) throw new DeviceError('expired');
      throw error;
    } finally {
      // Local cancellation must not cancel the best-effort revocation request.
      await http.request('device-grants/' + grant.grant_id + '/close', { token, timeoutMs: 2000 }).catch(() => {});
    }
  } catch (error) {
    if (!signal.aborted) throw error instanceof DeviceError ? error : new DeviceError('device_unavailable');
  } finally {
    active.delete(executor);
    http.close();
  }
}
