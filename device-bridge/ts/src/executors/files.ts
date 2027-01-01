import { fstatSync, fsyncSync, readSync, realpathSync, statSync, writeFileSync } from 'node:fs';
import { validateAction } from '../core/policy.js';
import { DeviceError, type Capability, type Executor, type Operation, type Result } from '../core/types.js';
import { checkSeparateTrees, closeChild, openChild, openDirectory, releaseDirectory } from '../platform/posix/files.js';
import { checkDeadline, countLines } from './actions.js';

const maxText = 32 * 1024;
const maxFile = 16 * 1024 * 1024;

function readText(fd: number): Result {
  const bytes = Buffer.alloc(maxText + 1);
  let size = 0;
  while (size < bytes.length) {
    const n = readSync(fd, bytes, size, bytes.length - size, null);
    if (n === 0) break;
    size += n;
  }
  const truncated = size > maxText;
  const prefix = bytes.subarray(0, Math.min(size, maxText));
  if (prefix.includes(0)) throw new DeviceError('invalid_text');
  // Streaming decode retains a cut UTF-8 sequence instead of returning a broken last character.
  try {
    const text = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(prefix, { stream: truncated });
    return { text, truncated };
  } catch {
    throw new DeviceError('invalid_text');
  }
}

function createText(parent: number, leaf: string, path: string, text: string): Result {
  const fd = openChild(parent, leaf, 'create');
  try {
    try {
      writeFileSync(fd, text, 'utf8');
      fsyncSync(fd);
    } finally {
      closeChild(fd);
    }
    return { path, bytes: Buffer.byteLength(text) };
  } catch {
    // Creation already happened. Do not retry or delete a potentially partial result.
    throw new DeviceError('outcome_unknown');
  }
}

export class FileExecutor implements Executor {
  readonly capabilities: readonly Capability[];
  readonly #root: number;
  readonly #rootPath: string;
  readonly #stopped = new AbortController();

  constructor(root: string, capabilities: readonly Capability[] = ['read']) {
    if (!capabilities.length || capabilities.some(c => !['read', 'create', 'count-lines'].includes(c))) {
      throw new DeviceError('invalid_policy');
    }
    this.capabilities = Object.freeze([...new Set(capabilities)]);
    this.#root = openDirectory(root);
    try {
      this.#rootPath = realpathSync.native(root);
      this.#verifyRoot();
    } catch {
      releaseDirectory(this.#root);
      throw new DeviceError('unsafe_path');
    }
  }

  #verifyRoot(): void {
    const pinned = fstatSync(this.#root, { bigint: true });
    const actual = statSync(this.#rootPath, { bigint: true });
    if (pinned.dev !== actual.dev || pinned.ino !== actual.ino) throw new DeviceError('unsafe_path');
  }

  validateLedgerLocation(directory: string): void {
    if (this.#stopped.signal.aborted) throw new DeviceError('device_unavailable');
    try {
      this.#verifyRoot();
      checkSeparateTrees(this.#rootPath, directory);
    } catch {
      throw new DeviceError('invalid_policy');
    }
  }

  validate(operation: Operation): void {
    if (this.#stopped.signal.aborted) throw new DeviceError('device_unavailable');
    validateAction(operation, this.capabilities);
  }

  async execute(operation: Operation, signal: AbortSignal): Promise<Result> {
    this.validate(operation);
    const expires = Date.parse(operation.expires_at);
    checkDeadline(signal, expires);
    const { path, text } = operation.arguments;
    const parts = path.split('/');
    const leaf = parts.pop()!;
    let parent = this.#root;
    try {
      for (const name of parts) {
        const previous = parent;
        parent = openChild(previous, name, 'directory');
        if (previous !== this.#root) closeChild(previous);
      }
      checkDeadline(signal, expires);
      if (operation.tool === 'device_create_text') return createText(parent, leaf, path, text);
      const fd = openChild(parent, leaf, 'read');
      try {
        if (fstatSync(fd).size > maxFile) throw new DeviceError('file_too_large');
        if (operation.tool === 'device_read_text') return readText(fd);
        return await countLines(fd, AbortSignal.any([signal, this.#stopped.signal]), expires);
      } finally {
        closeChild(fd);
      }
    } catch (error) {
      if (error instanceof DeviceError) throw error;
      throw new DeviceError('device_unavailable');
    } finally {
      if (parent !== this.#root) closeChild(parent);
    }
  }

  close(): void {
    if (this.#stopped.signal.aborted) return;
    this.#stopped.abort();
    releaseDirectory(this.#root);
  }
}
