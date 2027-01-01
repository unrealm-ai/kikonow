import { spawn } from 'node:child_process';
import { DeviceError, type Result } from '../core/types.js';

export function checkDeadline(signal: AbortSignal, expires: number): void {
  if (signal.aborted) throw new DeviceError('cancelled');
  if (!Number.isFinite(expires) || expires <= Date.now()) throw new DeviceError('expired');
}

// No command arguments come from the caller. Only the already-checked descriptor is passed to wc.
export function countLines(input: number, signal: AbortSignal, expires: number): Promise<Result> {
  checkDeadline(signal, expires);
  return new Promise((resolve, reject) => {
    const remaining = expires - Date.now();
    let child;
    try {
      child = spawn('/usr/bin/wc', ['-l'], {
        cwd: '/', env: {}, shell: false, stdio: [input, 'pipe', 'ignore'],
      });
    } catch {
      reject(new DeviceError('command_failed'));
      return;
    }
    let failure: string | undefined;
    let output = '';
    const stop = (reason: string) => {
      failure ??= reason;
      child.kill('SIGKILL');
    };
    const abort = () => stop('cancelled');
    const timer = setTimeout(() => stop(remaining <= 3000 ? 'expired' : 'command_timeout'), Math.min(remaining, 3000));
    signal.addEventListener('abort', abort, { once: true });
    child.once('error', () => { failure ??= 'command_failed'; });
    child.stdout!.once('error', () => stop('command_failed'));
    child.stdout!.on('data', (chunk: Buffer) => {
      if (output.length + chunk.length > 64) stop('command_failed');
      else output += chunk.toString('latin1');
    });
    child.once('close', code => {
      clearTimeout(timer);
      signal.removeEventListener('abort', abort);
      const value = output.trim();
      if (failure || code !== 0 || !/^[0-9]+$/.test(value) || Number(value) > 16 * 1024 * 1024) {
        reject(new DeviceError(failure ?? 'command_failed'));
      } else {
        resolve({ exit_code: 0, line_count: Number(value) });
      }
    });
  });
}
