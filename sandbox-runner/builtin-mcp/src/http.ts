import { feishuCLIRequestBodyLimit, feishuShellEnvironment, relayFeishuCLI } from './feishu-cli.js';
import { isKikoCLIPath, kikoCLIShellEnvironment, relayKikoCLI, videoCLIPath } from './kiko-cli.js';
import { relayWecomCLI, wecomShellEnvironment } from './wecom-cli.js';
import { cliEnvironment, coversCLI } from './cli.js';
import { ProcessFailure } from './process/result.js';
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http';
import { chmod } from 'node:fs/promises';
import { join } from 'node:path';
import { randomUUID, randomBytes, timingSafeEqual } from 'node:crypto';
import { Readable } from 'node:stream';
import { pipeline } from 'node:stream/promises';
import { createMcpHandler } from '@modelcontextprotocol/server';
import { createBuiltinServer, callScope } from './server.js';
import type { ProcessManager } from './process/manager.js';
import { COMPLETIONS_LIMIT } from './process/store.js';
import type { ProcessConfig, ProcessContext } from './process/model.js';
import type { FileTool } from './files.js';
import type { FileWorker } from './file-worker.js';
import type { StateGuard } from './state-guard.js';
import type { Logger } from './logging.js';
import type { AccessMode } from './config.js';

interface Window {
  control_revision: number;
  assignment_id: string;
  generation: number;
  harness_instance_id: string;
  turn_id: string;
  open: boolean;
  access_token: string;
  kiko_cli_grant?: string;
  wecom_cli_grant?: string;
  feishu_cli_grant?: string;
  feishu_cli_app_id?: string;
  cli_grant?: string;
}

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const SIGNED_CLI_GRANT = /^[A-Za-z0-9_-]{32,1900}\.[A-Za-z0-9_-]{43}$/;
const OPTIONAL_WINDOW_KEYS = [
  'cli_grant',
  'feishu_cli_grant',
  'feishu_cli_app_id',
  'wecom_cli_grant',
  'kiko_cli_grant',
];
const WINDOW_KEYS = [
  'control_revision',
  'assignment_id',
  'generation',
  'harness_instance_id',
  'turn_id',
  'open',
  'access_token',
];

function validateOptionalGrant(value: unknown, open: boolean): boolean {
  return value === undefined || (open && typeof value === 'string' && SIGNED_CLI_GRANT.test(value));
}

function parseWindow(value: unknown): Window {
  if (!value || typeof value !== 'object' || Array.isArray(value))
    throw new Error('invalid_window');
  const input = value as Record<string, unknown>;
  if (
    Object.keys(input).some(
      (key) => !WINDOW_KEYS.includes(key) && !OPTIONAL_WINDOW_KEYS.includes(key),
    ) ||
    ('cli_grant' in input &&
      (!input.open ||
        typeof input.cli_grant !== 'string' ||
        input.cli_grant.length > 4096 ||
        !/^[a-z0-9_-]+:[a-f0-9]{64}(,[a-z0-9_-]+:[a-f0-9]{64})*\.[A-Za-z0-9_.-]{32,4031}$/.test(
          input.cli_grant,
        ))) ||
    WINDOW_KEYS.some((key) => !(key in input))
  )
    throw new Error('invalid_window');
  for (const key of ['assignment_id', 'harness_instance_id', 'turn_id']) {
    if (typeof input[key] !== 'string' || !UUID.test(input[key])) throw new Error('invalid_window');
  }
  for (const key of ['control_revision', 'generation']) {
    if (!Number.isSafeInteger(input[key]) || Number(input[key]) < 1)
      throw new Error('invalid_window');
  }
  if (
    typeof input.open !== 'boolean' ||
    typeof input.access_token !== 'string' ||
    !/^[A-Za-z0-9_-]{32,256}$/.test(input.access_token)
  )
    throw new Error('invalid_window');
  if (input.feishu_cli_grant !== undefined || input.feishu_cli_app_id !== undefined) {
    if (
      !validateOptionalGrant(input.feishu_cli_grant, input.open) ||
      typeof input.feishu_cli_grant !== 'string' ||
      typeof input.feishu_cli_app_id !== 'string' ||
      !/^cli_[A-Za-z0-9_]{1,100}$/.test(input.feishu_cli_app_id)
    )
      throw new Error('invalid_window');
  }
  if (
    !validateOptionalGrant(input.wecom_cli_grant, input.open) ||
    !validateOptionalGrant(input.kiko_cli_grant, input.open)
  )
    throw new Error('invalid_window');
  // All properties have been validated at this boundary.
  return input as unknown as Window;
}

async function body(request: IncomingMessage, limit: number): Promise<Buffer> {
  const chunks: Buffer[] = [];
  let size = 0;
  for await (const chunk of request) {
    const bytes = Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk as string);
    size += bytes.length;
    if (size > limit) throw new Error('body_too_large');
    chunks.push(bytes);
  }
  return Buffer.concat(chunks);
}

function json(response: ServerResponse, status: number, value: object) {
  response.writeHead(status, { 'content-type': 'application/json', 'cache-control': 'no-store' });
  response.end(JSON.stringify(value));
}

function authorized(header: string | undefined, token: string): boolean {
  const actual = Buffer.from(header ?? '');
  const expected = Buffer.from('Bearer ' + token);
  return actual.length === expected.length && timingSafeEqual(actual, expected);
}

async function* responseBytes(stream: ReadableStream<Uint8Array>) {
  const reader = stream.getReader();
  try {
    while (true) {
      const next = await reader.read();
      if (next.done) return;
      yield next.value;
    }
  } finally {
    await reader.cancel();
    reader.releaseLock();
  }
}

export async function startHttp(options: {
  config: ProcessConfig;
  processes: ProcessManager;
  tools: FileTool[];
  guard: StateGuard;
  worker: FileWorker;
  log: Logger;
  host: string;
  port: number;
  allowedHosts: string[];
  discoveryToken: string;
  accessMode?: AccessMode;
  disableBash?: boolean;
  feishuCLIBackend?: string;
  wecomCLIBackend?: string;
  kikoCLIBackend?: string;
  cliURL?: string | undefined;
}) {
  const { config, processes, tools, guard, worker, log } = options;
  const source = config.activity_source;
  if (!source) throw new Error('Managed activity source is required.');
  const scope = callScope();
  let window: Readonly<Window> | undefined;
  let stopped = false;
  let closing = false;
  let managing = false;
  let admissions = 0;
  let cliAdmissions = 0;
  config.cli = async (turn, signal, prior) => {
    const captured = window;
    if (closing || !captured?.open || captured.turn_id !== turn)
      throw new ProcessFailure('execution_window_closed');
    const grant = captured.cli_grant;
    const digest = grant?.split('.', 1)[0];
    if (prior && !coversCLI(digest, prior)) throw new ProcessFailure('cli_authorization_changed');
    if (!grant || !digest) return;
    const result = await cliEnvironment(options.cliURL, grant, signal, prior);
    if (closing || window !== captured || signal.aborted)
      throw new ProcessFailure('execution_window_closed');
    return { digest, ...result };
  };
  const socket = join(config.runtime_directory, 'm.sock');
  const activity = async () => {
    const state = await processes.activity({
      source,
      local_revision: window?.control_revision ?? 1,
      stop_gate: window?.open
        ? null
        : { action_id: config.executor_boot_id, revision: window?.control_revision ?? 1 },
    });
    return { ...state, pending_writes: state.pending_writes + cliAdmissions };
  };

  async function withCLIAdmission(run: () => Promise<void>): Promise<void> {
    cliAdmissions++;
    try {
      await run();
    } finally {
      cliAdmissions--;
    }
  }

  // Start closed. Discovery does not grant tool execution.
  await activity();

  function context(captured: Readonly<Window> | undefined): ProcessContext {
    if (closing || !captured?.open || window !== captured)
      throw new Error('execution_window_closed');
    return {
      workspace_id: config.workspace_id,
      session_id: config.session_id,
      runtime_id: captured.harness_instance_id,
      origin_turn_id: captured.turn_id,
      operation_id: randomUUID(),
      trace_id: randomBytes(16).toString('hex'),
    };
  }

  async function handleKikoCLI(
    request: IncomingMessage,
    response: ServerResponse,
    captured: Readonly<Window> | undefined,
  ): Promise<void> {
    if (
      closing ||
      !options.kikoCLIBackend ||
      !captured?.open ||
      !captured.kiko_cli_grant ||
      !authorized(request.headers.authorization, captured.kiko_cli_grant)
    ) {
      json(response, 403, { error: 'kiko_cli_unavailable' });
      return;
    }
    const payload = await body(request, 1024 * 1024);
    if (window !== captured) {
      json(response, 403, { error: 'execution_window_closed' });
      return;
    }
    const path = request.url ?? '';
    const { kikoCLIBackend } = options;
    const { kiko_cli_grant } = captured;
    // Only this already-admitted video request may finish in a later turn.
    await withCLIAdmission(() =>
      relayKikoCLI(
        path,
        response,
        kikoCLIBackend,
        kiko_cli_grant,
        payload,
        () => !closing && (window === captured || (path === videoCLIPath && sameOwner(captured))),
      ),
    );
  }

  async function dispatchCLIRoute(
    request: IncomingMessage,
    response: ServerResponse,
    captured: Readonly<Window> | undefined,
    sidecar: boolean,
  ): Promise<boolean> {
    const readOnly = options.accessMode === 'ro';
    const bashDisabled = readOnly || options.disableBash === true;
    if (sidecar) {
      if (
        bashDisabled ||
        closing ||
        !options.feishuCLIBackend ||
        !captured?.open ||
        !captured.feishu_cli_grant
      ) {
        json(response, 403, {
          error: bashDisabled ? 'read_only_sandbox_access' : 'feishu_binding_unavailable',
        });
        return true;
      }
      const payload = await body(request, feishuCLIRequestBodyLimit(request.method, request.url));
      if (window !== captured) {
        json(response, 403, { error: 'execution_window_closed' });
        return true;
      }
      const { feishuCLIBackend } = options;
      const { feishu_cli_grant } = captured;
      await withCLIAdmission(() =>
        relayFeishuCLI(
          request,
          response,
          feishuCLIBackend,
          feishu_cli_grant,
          payload,
          () => !closing && window === captured,
        ),
      );
      return true;
    }
    if (request.url?.startsWith('/wecom-cli/')) {
      if (
        bashDisabled ||
        closing ||
        !options.wecomCLIBackend ||
        !captured?.open ||
        !captured.wecom_cli_grant ||
        !authorized(request.headers.authorization, captured.wecom_cli_grant)
      ) {
        json(response, 403, {
          error: bashDisabled ? 'read_only_sandbox_access' : 'wecom_binding_unavailable',
        });
        return true;
      }
      const payload = await body(request, 100 * 1024 * 1024);
      if (window !== captured) {
        json(response, 403, { error: 'execution_window_closed' });
        return true;
      }
      const { wecomCLIBackend } = options;
      const { wecom_cli_grant } = captured;
      await withCLIAdmission(() =>
        relayWecomCLI(
          request,
          response,
          wecomCLIBackend,
          wecom_cli_grant,
          payload,
          () => !closing && window === captured,
        ),
      );
      return true;
    }
    if (request.method === 'POST' && isKikoCLIPath(request.url)) {
      if (bashDisabled) {
        json(response, 403, { error: 'read_only_sandbox_access' });
        return true;
      }
      await handleKikoCLI(request, response, captured);
      return true;
    }
    return false;
  }

  async function mcp(request: IncomingMessage, response: ServerResponse) {
    const host = new URL('http://' + (request.headers.host ?? '')).hostname;
    const sidecar = request.headers['x-lark-proxy-version'] !== undefined;
    // Lark rewrites the connection URL to loopback but retains the vendor Host.
    const vendorHost = sidecar && (host === 'open.feishu.cn' || host === 'mcp.feishu.cn');
    if (request.headers.origin || (!options.allowedHosts.includes(host) && !vendorHost))
      return json(response, 403, { error: 'origin_or_host_denied' });
    const captured = window;
    if (await dispatchCLIRoute(request, response, captured, sidecar)) return;
    if (request.url !== '/mcp') return json(response, 404, { error: 'not_found' });
    const token = captured?.access_token ?? options.discoveryToken;
    if (!authorized(request.headers.authorization, token))
      return json(response, 401, { error: 'unauthorized' });
    if (closing || admissions >= 12) return json(response, 503, { error: 'capacity_unavailable' });
    admissions++;
    const abort = new AbortController();
    response.once('close', () => {
      if (!response.writableEnded) abort.abort();
    });
    const profile = request.headers['x-kiko-runner-profile'];
    const handler = createMcpHandler(
      () =>
        createBuiltinServer(config.cwd, log, tools, processes, guard, worker, {
          context: () => context(captured),
          exposeActivity: false,
          scope,
          legacyHttp: true,
          fileProfile: profile === 'codex' || profile === 'claude' ? profile : undefined,
          accessMode: options.accessMode ?? 'rw',
          disableBash: options.disableBash === true,
        }).server,
      // The SDK provides the 2025 HTTP handshake used by unmodified Pi 1.5.2.
      // Both dialects execute the same handlers and trusted Session window.
      { legacy: 'stateless', maxSubscriptions: 1, maxRequestBodySize: 20 * 1024 * 1024 },
    );
    try {
      const headers = new Headers();
      for (const [key, value] of Object.entries(request.headers)) {
        if (typeof value === 'string') headers.set(key, value);
      }
      const payload = request.method === 'POST' ? await body(request, 20 * 1024 * 1024) : undefined;
      const web = new Request('http://builtin/mcp', {
        method: request.method ?? 'GET',
        headers,
        signal: abort.signal,
        ...(payload ? { body: new Uint8Array(payload) } : {}),
      });
      const result = await handler.fetch(web);
      response.writeHead(result.status, Object.fromEntries(result.headers));
      if (result.body) await pipeline(Readable.from(responseBytes(result.body)), response);
      else response.end();
    } finally {
      await handler.close();
      admissions--;
    }
  }

  async function management(request: IncomingMessage, response: ServerResponse) {
    if (request.method === 'GET' && request.url === '/state') {
      const state = await activity();
      const completions = state.verified ? processes.pendingCompletions() : [];
      return json(response, 200, {
        ...state,
        control_revision: window?.control_revision ?? 0,
        ...(completions.length ? { completions } : {}),
      });
    }
    if (request.method === 'POST' && request.url === '/process-completions/ack') {
      const value: unknown = JSON.parse((await body(request, 8192)).toString('utf8'));
      if (
        !value ||
        typeof value !== 'object' ||
        Object.keys(value).length !== 1 ||
        !('process_ids' in value) ||
        !Array.isArray(value.process_ids) ||
        !value.process_ids.length ||
        value.process_ids.length > COMPLETIONS_LIMIT ||
        !value.process_ids.every(
          (id: unknown): id is string => typeof id === 'string' && UUID.test(id),
        )
      )
        return json(response, 400, { error: 'invalid_process_ids' });
      processes.acknowledgeCompletions(value.process_ids);
      return json(response, 200, {});
    }
    if (request.method !== 'POST' || !['/execution-window', '/stop'].includes(request.url ?? ''))
      return json(response, 404, { error: 'not_found' });
    if (managing) return json(response, 409, { error: 'management_in_progress' });
    managing = true;
    try {
      const next = parseWindow(JSON.parse((await body(request, 8192)).toString('utf8')));
      if (
        options.accessMode === 'ro' &&
        (next.cli_grant || next.feishu_cli_grant || next.wecom_cli_grant || next.kiko_cli_grant)
      )
        return json(response, 400, { error: 'read_only_cli_forbidden' });
      if (request.url === '/stop' && next.open)
        return json(response, 400, { error: 'invalid_window' });
      const failure = await applyWindow(next);
      if (failure) return json(response, 409, { error: failure });
      stopped = request.url === '/stop' || (stopped && !next.open);
      let state = await activity();
      if (request.url === '/stop') {
        await processes.stopAll();
        state = await activity();
      }
      return json(response, quiescent(state) ? 200 : 202, state);
    } finally {
      managing = false;
    }
  }

  async function applyWindow(next: Window): Promise<string | undefined> {
    if (closing) return 'shutdown_in_progress';
    if ((!window && next.control_revision < 2) || conflicts(next)) return 'stale_control_revision';
    if (window && next.control_revision === window.control_revision) return undefined;
    if (window && next.access_token !== window.access_token) return 'fixed_access_token_required';
    if (next.open) {
      const current = await activity();
      if (
        !current.verified ||
        current.unknown ||
        admissions ||
        processes.hasPendingCalls ||
        scope.active.size ||
        scope.controls.size ||
        scope.terminations.size
      )
        return 'previous_execution_unresolved';
      // pending_writes includes open background output streams. They remain
      // owned by the Session across Turns; only a different runtime or a
      // stopped window requires all those streams and groups to be quiescent.
      if (!sameOwner(next) && !quiescent(current)) return 'previous_execution_unresolved';
      await processes.stopChangedCLI(next.cli_grant?.split('.', 1)[0]);
    }
    // Preserve object identity on repeated synchronization, including during
    // admitted calls. Revisions replace execution windows; credentials stay fixed.
    window = Object.freeze(next);
    return undefined;
  }

  function sameOwner(next: Window): boolean {
    return (
      window !== undefined &&
      !stopped &&
      next.assignment_id === window.assignment_id &&
      next.generation === window.generation &&
      next.harness_instance_id === window.harness_instance_id
    );
  }

  function conflicts(next: Window): boolean {
    if (!window) return false;
    if (next.control_revision < window.control_revision) return true;
    return (
      next.control_revision === window.control_revision &&
      (next.cli_grant !== window.cli_grant ||
        WINDOW_KEYS.some((key) => next[key as keyof Window] !== window?.[key as keyof Window]))
    );
  }

  function quiescent(state: {
    active: number;
    unknown: number;
    pending_writes: number;
    verified: boolean;
  }) {
    return (
      state.verified && state.active === 0 && state.unknown === 0 && state.pending_writes === 0
    );
  }

  function listener(fn: typeof mcp) {
    return createServer((request, response) => {
      fn(request, response).catch((error: unknown) => {
        const status =
          error instanceof Error && error.message === 'body_too_large'
            ? 413
            : error instanceof SyntaxError ||
                error instanceof TypeError ||
                (error instanceof Error && error.message === 'invalid_window')
              ? 400
              : 503;
        log(
          'request.failed',
          'Builtin request failed',
          {
            error_code:
              error instanceof Error && error.message === 'body_too_large'
                ? 'body_too_large'
                : 'request_failed',
          },
          status === 503 ? 'ERROR' : 'WARN',
        );
        if (!response.headersSent)
          json(response, status, {
            error: 'request_failed',
          });
        else response.destroy();
      });
    });
  }
  const http = listener(mcp);
  const control = listener(management);
  http.requestTimeout = 30_000;
  control.requestTimeout = 10_000;
  try {
    await new Promise<void>((resolve, reject) => {
      control.once('error', reject);
      control.listen(socket, resolve);
    });
    await chmod(socket, 0o600);
    await new Promise<void>((resolve, reject) => {
      http.once('error', reject);
      http.listen(options.port, options.host, resolve);
    });
  } catch (error) {
    control.close();
    http.close();
    throw error;
  }
  const address = http.address();
  if (
    (options.feishuCLIBackend || options.wecomCLIBackend || options.kikoCLIBackend) &&
    typeof address === 'object' &&
    address
  ) {
    const port = address.port;
    processes.setWindowEnvironment((turn) => {
      if (!window?.open || window.turn_id !== turn) return {};
      return {
        ...(options.feishuCLIBackend && window.feishu_cli_app_id && window.feishu_cli_grant
          ? feishuShellEnvironment(port, window.feishu_cli_app_id, window.feishu_cli_grant)
          : {}),
        ...(options.wecomCLIBackend && window.wecom_cli_grant
          ? wecomShellEnvironment(port, window.wecom_cli_grant)
          : {}),
        ...(options.kikoCLIBackend && window.kiko_cli_grant
          ? kikoCLIShellEnvironment(port, window.kiko_cli_grant)
          : {}),
      };
    });
  }
  return {
    port: typeof address === 'object' && address ? address.port : options.port,
    socket,
    async close() {
      closing = true;
      http.close();
      // Close admission before any asynchronous cleanup. Preserve unknown
      // facts if shutdown cannot establish a quiescent process group.
      if (window)
        window = Object.freeze({
          ...window,
          open: false,
          control_revision: window.control_revision + 1,
        });
      await activity();
      await processes.stopAll();
      scope.shutdown.abort();
      await Promise.allSettled([...scope.active, ...scope.controls, ...scope.terminations]);
      const deadline = Date.now() + 8000;
      let state = await activity();
      while ((state.active || state.pending_writes) && !state.unknown && Date.now() < deadline) {
        await new Promise<void>((resolve) => setTimeout(resolve, 50));
        state = await activity();
      }
      control.close();
      http.closeAllConnections();
      control.closeAllConnections();
      await worker.close();
      processes.close();
      if (!state.verified || state.active || state.unknown || state.pending_writes)
        throw new Error('shutdown_unresolved');
    },
  };
}
