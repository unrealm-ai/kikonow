import { fstatSync, fsyncSync, mkdirSync, writeFileSync } from 'node:fs';
import { closeChild, openChild, openDirectory, releaseDirectory } from '../platform/posix/files.js';
import { isUUID } from './policy.js';
import { DeviceError, type Operation, type Status } from './types.js';

const tools = new Set([
  'device_read_text', 'device_create_text', 'device_run_action',
  'device_window_snapshot', 'device_set_text', 'device_press',
]);

// One private, exclusive ledger per grant. Never persist arguments, results, paths or credentials.
export class ReceiptLedger {
  #fd: number | undefined;

  constructor(stateDir: string, grantId: string) {
    if (!stateDir || !isUUID(grantId)) throw new DeviceError('ledger_unavailable');
    try {
      mkdirSync(stateDir, { recursive: true, mode: 0o700 });
      const parent = openDirectory(stateDir);
      try {
        const stat = fstatSync(parent);
        if (stat.uid !== process.getuid?.() || (stat.mode & 0o077) !== 0) throw new DeviceError('ledger_unavailable');
        this.#fd = openChild(parent, grantId.toUpperCase() + '.receipts', 'create');
      } finally {
        releaseDirectory(parent);
      }
    } catch {
      throw new DeviceError('ledger_unavailable');
    }
  }

  append(operation: Operation, status: 'started' | Status): void {
    if (this.#fd === undefined || !isUUID(operation.operation_id) || !tools.has(operation.tool) ||
        !['started', 'succeeded', 'failed', 'cancelled', 'unknown'].includes(status)) {
      throw new DeviceError('ledger_unavailable');
    }
    try {
      const row = { time: new Date().toISOString(), operation_id: operation.operation_id, tool: operation.tool, status };
      writeFileSync(this.#fd, JSON.stringify(row) + '\n', 'utf8');
      fsyncSync(this.#fd);
    } catch {
      throw new DeviceError('ledger_unavailable');
    }
  }

  close(): void {
    const fd = this.#fd;
    this.#fd = undefined;
    if (fd === undefined) return;
    try { closeChild(fd); } catch { throw new DeviceError('ledger_unavailable'); }
  }
}
