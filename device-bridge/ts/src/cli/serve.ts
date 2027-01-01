import { homedir } from 'node:os';
import { resolve } from 'node:path';
import { DeviceError, type Capability, type Executor } from '../core/types.js';
import { runSession } from '../core/session.js';
import { FileExecutor } from '../executors/files.js';
import { openWindow } from '../executors/window.js';
import type { Terminal } from './terminal.js';

export function fileCapabilities(value: unknown): Capability[] {
  if (value === undefined) return ['read'];
  if (!Array.isArray(value) || !value.length || new Set(value).size !== value.length ||
      !value.every(v => ['read', 'create', 'count-lines'].includes(v))) throw new DeviceError('invalid_policy');
  return value;
}

export function stateDirectory(path?: string): string {
  return path ? resolve(path) : resolve(homedir(), '.kikonow', 'device-bridge', 'receipts');
}

export async function serve(args: Record<string, string>, demo: boolean, term: Terminal, controller: AbortController) {
  const windowMode = demo || args['window-picker'] === 'true';
  const { signal } = controller;
  let executor: Executor;
  if (windowMode) {
    if (process.platform !== 'darwin') throw new DeviceError('device_unavailable');
    executor = await openWindow({ demo, language: args.lang, english: term.english, signal, onClose: () => controller.abort() });
  } else {
    if (!args.root) throw new DeviceError('invalid_policy');
    const caps = fileCapabilities(args.allow?.split(','));
    const root = resolve(args.root);
    term.info(root + ' [' + caps.join(',') + ']');
    executor = new FileExecutor(root, caps);
  }
  try {
    await runSession({
      name: args.name ?? 'Kiko Device', server: args.server, agentId: args.agent,
      stateDir: stateDirectory(args['state-dir']), executor, signal,
      onEvent(event) {
        term.event(event);
        if (windowMode && !demo && event.event === 'online') term.info(term.text('focus'));
      },
      confirm: (grant, abort) => term.confirm(grant, abort),
    });
  } finally {
    await executor.close();
    term.field('status', 'stopped');
  }
}
