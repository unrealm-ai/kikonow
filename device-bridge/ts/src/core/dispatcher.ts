import { createHash } from 'node:crypto';
import { checkedResult, validateAction } from './policy.js';
import type { ReceiptLedger } from './receipts.js';
import { pause, retry, transient, type Transport } from './transport.js';
import { DeviceError, type Grant, type Operation, type Result, type SessionOptions, type Status } from './types.js';

interface Receipt {
  status: Status;
  error_code?: string;
  result?: Result;
}

const actionErrors = new Set([
  'device_unavailable', 'permission_denied', 'invalid_arguments', 'unsafe_path', 'file_not_found',
  'already_exists', 'invalid_text', 'file_too_large', 'command_failed', 'command_timeout', 'stale_snapshot', 'window_changed',
]);

function failed(code: string): Receipt {
  return { status: 'failed', error_code: code };
}

function fingerprint(op: Operation): string {
  const args = Object.keys(op.arguments).sort().map(k => [k, op.arguments[k]]);
  return createHash('sha256').update(JSON.stringify([op.tool, op.expires_at, args])).digest('hex');
}

// Only one offer is in flight. History lasts for one grant, including the
// original result needed for an identical retry. No result goes to the ledger.
export class Dispatcher {
  readonly #history = new Map<string, { digest: string; receipt: Receipt }>();
  readonly #base: string;
  readonly #token: string;
  #uncertain = false;

  constructor(private readonly http: Transport, private readonly options: SessionOptions,
      private readonly grant: Grant, token: string, private readonly ledger: ReceiptLedger,
      private readonly signal: AbortSignal) {
    this.#base = 'device-grants/' + grant.grant_id;
    this.#token = token;
  }

  async dispatch(op: Operation): Promise<void> {
    const id = op.operation_id;
    const digest = fingerprint(op);
    const prior = this.#history.get(id);
    if (prior) {
      if (prior.digest !== digest) throw new DeviceError('invalid_response');
      if (prior.receipt.error_code !== 'operation_inactive') await this.deliver(id, prior.receipt);
      return;
    }
    if (this.#history.size >= 256) throw new DeviceError('denied');
    const receipt = await this.start(op);
    if (receipt.status === 'unknown') this.#uncertain = true;
    this.#history.set(id, { digest, receipt });
    if (!this.signal.aborted && receipt.error_code !== 'operation_inactive') await this.deliver(id, receipt);
    this.options.onEvent({ event: 'operation_finished', operation_id: id,
      status: receipt.status, error_code: receipt.error_code });
  }

  private async start(op: Operation): Promise<Receipt> {
    const end = Math.min(Date.parse(this.grant.expires_at), Date.parse(op.expires_at), Date.now() + 8000);
    if (end <= Date.now()) return failed('expired');
    if (this.#uncertain && !['device_read_text', 'device_window_snapshot'].includes(op.tool)) return failed('outcome_unknown');
    try {
      validateAction(op, this.grant.capabilities);
      this.options.executor.validate(op);
    } catch (e) {
      return failed(e instanceof DeviceError && actionErrors.has(e.code) ? e.code : 'invalid_arguments');
    }
    const remaining = end - Date.now();
    if (remaining <= 0) return failed('expired');
    try {
      await this.http.request(this.#base + '/operations/' + op.operation_id + '/start', {
        token: this.#token, signal: this.signal, timeoutMs: Math.min(remaining, 2000),
      });
    } catch (error) {
      if (error instanceof DeviceError && error.status === 409 && error.code === 'operation_inactive') {
        return { status: 'cancelled', error_code: 'operation_inactive' };
      }
      if (transient(error)) return failed('device_unavailable');
      throw error;
    }
    if (this.signal.aborted || Date.now() >= end) return failed('expired');
    this.ledger.append(op, 'started');
    this.options.onEvent({ event: 'executing', operation_id: op.operation_id, tool: op.tool });
    const receipt = await this.execute(op, end);
    this.ledger.append(op, receipt.status);
    return receipt;
  }

  private async execute(op: Operation, end: number): Promise<Receipt> {
    const remaining = end - Date.now();
    if (remaining <= 0 || this.signal.aborted) return failed('expired');
    const controller = new AbortController();
    const signal = AbortSignal.any([this.signal, controller.signal, AbortSignal.timeout(remaining)]);
    try {
      const result = await Promise.race([
        this.options.executor.execute(op, signal),
        this.monitor(op.operation_id, end, signal).catch(() => { throw new DeviceError('cancelled'); }),
      ]);
      if (signal.aborted || Date.now() >= end) throw new DeviceError('cancelled');
      return { status: 'succeeded', result: checkedResult(op, result) };
    } catch (error) {
      if (!signal.aborted && error instanceof DeviceError && error.status === undefined && actionErrors.has(error.code)) {
        return failed(error.code);
      }
      // An interrupted write or click may have been applied before cancellation.
      return ['device_read_text', 'device_run_action', 'device_window_snapshot'].includes(op.tool)
        ? { status: 'cancelled', error_code: 'cancelled' }
        : { status: 'unknown', error_code: 'outcome_unknown' };
    } finally {
      controller.abort();
    }
  }

  private async monitor(operation_id: string, end: number, signal: AbortSignal): Promise<never> {
    for (;;) {
      await pause(Math.min(1000, end - Date.now()), signal);
      const remaining = end - Date.now();
      if (remaining <= 0) throw new DeviceError('expired');
      const reply = await this.http.request(this.#base + '/poll', {
        token: this.#token, body: { operation_id }, signal, timeoutMs: Math.min(1800, remaining), expected: [200, 204],
      });
      if (reply.status !== 204) throw new DeviceError('cancelled');
    }
  }

  private async deliver(id: string, receipt: Receipt): Promise<void> {
    try {
      await retry(() => this.http.request(this.#base + '/operations/' + id + '/complete', {
        token: this.#token, signal: this.signal, body: receipt, timeoutMs: 2000,
      }), this.signal, 3);
    } catch (error) {
      if (error instanceof DeviceError && error.status === 409 && (error.code === 'operation_inactive' ||
          (error.code === 'receipt_conflict' && ['failed', 'cancelled'].includes(receipt.status)))) return;
      throw error;
    }
  }
}
