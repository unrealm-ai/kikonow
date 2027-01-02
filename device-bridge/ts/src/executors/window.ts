import { randomUUID } from 'node:crypto';
import { checkedResult, validateAction } from '../core/policy.js';
import { DeviceError, type Executor, type Operation, type Result } from '../core/types.js';
import { startDriver, type WindowDriver, type WindowOptions } from '../platform/darwin/driver.js';

type Control = { element_id: string; actions: string[] };
type Snapshot = { id: string; elements: Control[]; expires: number; monotonic: number };

export async function openWindow(options: WindowOptions): Promise<Executor> {
  return new SharedWindow(await startDriver(options));
}

// Only the local picker knows which application and window own these controls.
export class SharedWindow implements Executor {
  readonly capabilities = ['window'] as const;
  private snapshot?: Snapshot;
  private busy = false;
  private closed = false;

  constructor(private readonly driver: WindowDriver) {}

  validateLedgerLocation(): void {
    // Window shares have no filesystem root.
  }

  validate(operation: Operation): void {
    validateAction(operation, this.capabilities);
  }

  async execute(operation: Operation, signal: AbortSignal): Promise<Result> {
    this.validate(operation);
    if (this.closed || this.busy) throw new DeviceError('device_unavailable');
    const previous = this.snapshot;
    this.snapshot = undefined;
    const deadline = Date.parse(operation.expires_at);
    if (signal.aborted) throw new DeviceError('cancelled');
    if (!(deadline > Date.now())) throw new DeviceError('expired');
    this.busy = true;
    try {
      if (operation.tool === 'device_window_snapshot') {
        const observed = await this.driver.request({ op: 'snapshot', deadline }, signal);
        if (signal.aborted || this.closed) throw new DeviceError('cancelled');
        if (Date.now() >= deadline) throw new DeviceError('expired');
        const id = randomUUID();
        const result = checkedResult(operation, { ...observed, snapshot_id: id });
        // Escaping can make a valid set of 32 controls exceed the HTTP receipt limit.
        if (Buffer.byteLength(JSON.stringify({ status: 'succeeded', result })) > 256 * 1024) {
          throw new DeviceError('invalid_arguments');
        }
        // Keep validation state independent of anything returned to the caller.
        this.snapshot = {
          id, elements: structuredClone(result.elements as Control[]),
          expires: Date.now() + 30_000, monotonic: performance.now() + 30_000,
        };
        return result;
      }
      const args = operation.arguments;
      const op = operation.tool === 'device_press' ? 'press' : 'set_text';
      const target = previous?.elements.find(e => e.element_id === args.element_id);
      if (!previous || previous.id !== args.snapshot_id || previous.expires <= Date.now() ||
          previous.monotonic <= performance.now() || !target?.actions.includes(op)) {
        throw new DeviceError('stale_snapshot');
      }
      // The native driver rechecks the bound control and deadline immediately before acting.
      const result = await this.driver.request({
        op, target, deadline: Math.min(deadline, previous.expires),
        ...(op === 'set_text' ? { text: args.text } : {}),
      }, signal);
      return checkedResult(operation, result);
    } finally {
      this.busy = false;
    }
  }

  close(): void {
    if (this.closed) return;
    this.closed = true;
    this.snapshot = undefined;
    this.driver.close();
  }
}
