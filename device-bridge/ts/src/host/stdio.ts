import { isAbsolute } from 'node:path';
import { isObject, isUUID } from '../core/policy.js';
import { DeviceError, type Grant } from '../core/types.js';
import { FileExecutor } from '../executors/files.js';
import { fileCapabilities, stateDirectory } from '../cli/serve.js';
import { runSession } from '../core/session.js';

const maxFrame = 16 * 1024;
const version = 1;

function exact(value: Record<string, unknown>, keys: string[]) {
  if (!Object.keys(value).every(key => keys.includes(key))) throw new DeviceError('invalid_arguments');
}

function startOptions(params: Record<string, unknown>) {
  exact(params, ['version', 'server', 'root', 'state_dir', 'capabilities', 'name', 'agent_id']);
  const { server, root, state_dir, capabilities, name = 'Kiko Device', agent_id } = params;
  if (params.version !== version) throw new DeviceError('unsupported_protocol');
  if (typeof server !== 'string' || typeof root !== 'string' || !isAbsolute(root) ||
      typeof name !== 'string' || (agent_id !== undefined && !isUUID(agent_id)) ||
      (state_dir !== undefined && (typeof state_dir !== 'string' || !isAbsolute(state_dir)))) {
    throw new DeviceError('invalid_policy');
  }
  return {
    server, name, agentId: agent_id, stateDir: stateDirectory(state_dir),
    executor: new FileExecutor(root, fileCapabilities(capabilities)),
  };
}

function errorCode(error: unknown) {
  return error instanceof DeviceError ? error.code : 'device_unavailable';
}

// One child owns one share. EOF always stops it, including while waiting for consent.
export async function host(controller: AbortController): Promise<void> {
  const { stdin, stdout } = process;
  const { signal } = controller;
  const stop = () => controller.abort();
  let sessionId: string | undefined;
  let task: Promise<void> | undefined;
  let pending: { grantId: string; resolve(allow: boolean): void } | undefined;
  let frame = Buffer.alloc(0);
  const write = (message: object) => {
    if (stdout.destroyed) return stop();
    stdout.write(JSON.stringify(message) + '\n');
    if (stdout.writableLength > 256 * 1024) stop();
  };
  const emit = (message: object) => write({ session_id: sessionId, ...message });

  function confirm(grant: Grant, deadline: AbortSignal) {
    return new Promise<boolean>(resolve => {
      if (deadline.aborted || signal.aborted) return resolve(false);
      const deny = () => finish(false);
      const finish = (allow: boolean) => {
        pending = undefined;
        deadline.removeEventListener('abort', deny);
        signal.removeEventListener('abort', deny);
        resolve(allow);
      };
      pending = { grantId: grant.grant_id, resolve: finish };
      deadline.addEventListener('abort', deny, { once: true });
      signal.addEventListener('abort', deny, { once: true });
      emit({ event: 'confirmation_required', grant });
    });
  }

  function dispatch(line: Buffer) {
    let id: string | null = null;
    try {
      let request: unknown;
      try { request = JSON.parse(new TextDecoder('utf8', { fatal: true }).decode(line)); }
      catch { throw new DeviceError('invalid_json'); }
      if (!isObject(request) || typeof request.id !== 'string' || !/^[A-Za-z0-9_.:-]{1,80}$/.test(request.id)) {
        throw new DeviceError('invalid_arguments');
      }
      id = request.id;
      exact(request, ['id', 'method', 'params']);
      const { method, params = {} } = request;
      if (!isObject(params)) throw new DeviceError('invalid_arguments');
      if (method === 'start') {
        if (task) throw new DeviceError('already_running');
        const options = startOptions(params);
        sessionId = id;
        write({ id, ok: true });
        task = runSession({ ...options, signal, onEvent: emit, confirm })
          .finally(() => options.executor.close())
          .catch(error => {
            if (!signal.aborted) {
              emit({ event: 'error', code: errorCode(error) });
              process.exitCode = 1;
            }
          }).finally(stop);
      } else if (method === 'stop') {
        exact(params, []);
        write({ id, ok: true });
        stop();
      } else if (method === 'confirm' || method === 'deny') {
        exact(params, ['grant_id']);
        if (!pending || pending.grantId !== params.grant_id) throw new DeviceError('stale_confirmation');
        write({ id, ok: true });
        pending.resolve(method === 'confirm');
      } else {
        throw new DeviceError('unknown_method');
      }
    } catch (error) {
      write({ id, ok: false, error: errorCode(error) });
    }
  }

  function read(chunk: Buffer) {
    for (let offset = 0; offset < chunk.length && !signal.aborted;) {
      const lf = chunk.indexOf(10, offset);
      const part = chunk.subarray(offset, lf < 0 ? chunk.length : lf);
      if (part.length + frame.length > maxFrame) {
        write({ id: null, ok: false, error: 'frame_too_large' });
        process.exitCode = 1;
        return stop();
      }
      frame = Buffer.concat([frame, part]);
      if (lf < 0) return;
      dispatch(frame);
      frame = Buffer.alloc(0);
      offset = lf + 1;
    }
  }

  if (signal.aborted) return;
  const stopped = new Promise<void>(resolve => signal.addEventListener('abort', () => resolve(), { once: true }));
  stdin.once('end', stop).once('close', stop).once('error', stop);
  stdout.once('close', stop);
  const supported = process.platform === 'darwin' || process.platform === 'linux';
  write({ event: 'ready', version, platform: process.platform, capabilities: supported ? ['read', 'create', 'count-lines'] : [] });
  stdin.on('data', read);
  await stopped;
  stdin.off('data', read);
  stdin.pause();
  await task;
  emit({ event: 'stopped' });
}
