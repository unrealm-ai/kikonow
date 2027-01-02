import { closeSync, constants, openSync, realpathSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join, relative, resolve, sep } from 'node:path';
import { DeviceError } from '../../core/types.js';

// Keep the native module private. Only these three descriptor-relative operations are exposed.
const kinds = { directory: 0, read: 1, create: 2 } as const;
interface Posix {
  openAt(parent: number, component: string, kind: number): number;
  closeChild(fd: number): void;
}
let binding: Posix | undefined;

export function openDirectory(directory: string): number {
  if (!directory || directory.includes('\0')) throw new DeviceError('unsafe_path');
  if (process.platform !== 'darwin' && process.platform !== 'linux') throw new DeviceError('device_unavailable');
  try {
    binding ??= createRequire(import.meta.url)('../../native/posix.node');
  } catch {
    throw new DeviceError('device_unavailable');
  }
  try {
    return openSync(resolve(directory), constants.O_RDONLY | constants.O_DIRECTORY | constants.O_NOFOLLOW);
  } catch {
    throw new DeviceError('unsafe_path');
  }
}

export function openChild(parent: number, name: string, kind: keyof typeof kinds): number {
  if (!binding) throw new DeviceError('device_unavailable');
  try {
    return binding.openAt(parent, name, kinds[kind]);
  } catch (error) {
    const code = (error as NodeJS.ErrnoException).code;
    if (code && ['unsafe_path', 'file_not_found', 'permission_denied', 'already_exists', 'outcome_unknown'].includes(code)) {
      throw new DeviceError(code);
    }
    throw new DeviceError(kind === 'create' ? 'outcome_unknown' : 'device_unavailable');
  }
}

export function closeChild(fd: number): void {
  if (!binding) throw new DeviceError('device_unavailable');
  binding.closeChild(fd);
}

export function releaseDirectory(fd: number): void {
  // Never retry close on a descriptor that may already have been recycled.
  try { closeSync(fd); } catch { /* best effort for pinned root handles */ }
}

// The ledger directory may not exist at pairing time. Resolve its nearest existing ancestor
// to catch aliases of the shared tree even when the final components are missing.
export function checkSeparateTrees(root: string, ledger: string): void {
  if (!ledger || ledger.includes('\0')) throw new DeviceError('invalid_policy');
  const target = resolve(ledger);
  let ancestor = target;
  for (;;) {
    let path: string;
    try {
      path = join(realpathSync.native(ancestor), relative(ancestor, target));
    } catch (error) {
      const parent = dirname(ancestor);
      if (parent === ancestor || (error as NodeJS.ErrnoException).code !== 'ENOENT') {
        throw new DeviceError('invalid_policy');
      }
      ancestor = parent;
      continue;
    }
    const canonical = (entry: string) => (entry.normalize('NFC').toLowerCase() + sep).replace(/\/+$/, '/');
    const a = canonical(root);
    const b = canonical(path);
    if (a.startsWith(b) || b.startsWith(a)) throw new DeviceError('invalid_policy');
    return;
  }
}
