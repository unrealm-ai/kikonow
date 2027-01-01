import * as http from 'node:http';
import * as https from 'node:https';
import { setTimeout as sleep } from 'node:timers/promises';
import { DeviceError } from './types.js';
import { isUUID } from './policy.js';

interface RequestOptions {
  method?: 'POST' | 'DELETE';
  body?: unknown;
  cookie?: string;
  token?: string;
  signal?: AbortSignal;
  expected?: number[];
  timeoutMs?: number;
}

interface Reply {
  status: number;
  data: unknown;
  cookie?: string;
}

export function transient(error: unknown): error is DeviceError {
  return error instanceof DeviceError && (error.status === undefined ? error.code === 'device_unavailable' :
    [408, 429, 502, 503, 504].includes(error.status));
}

export async function pause(ms: number, signal: AbortSignal): Promise<void> {
  try {
    await sleep(ms, undefined, { signal });
  } catch {
    throw new DeviceError('cancelled');
  }
}

// Opt in at idempotent call sites only. Never retry initial pairing or start a
// local operation based on an uncertain response to its permission request.
export async function retry<T>(call: () => Promise<T>, signal: AbortSignal, attempts: number,
    onRetry?: (attempt: number) => void, poll = false): Promise<T> {
  for (let attempt = 0; ; attempt++) {
    if (signal.aborted) throw new DeviceError('cancelled');
    try {
      return await call();
    } catch (error) {
      const conflict = poll && error instanceof DeviceError && error.status === 409 && error.code === 'poll_in_progress';
      if (attempt >= attempts || (!conflict && !transient(error))) throw error;
      onRetry?.(attempt + 1);
      const wait = error instanceof DeviceError && error.status === 429 ? 5000 : Math.min(5000, 200 * 2 ** attempt);
      await pause(wait + Math.floor(Math.random() * 150), signal);
    }
  }
}

function origin(server: string): string {
  // Reject ambiguous paths before WHATWG URL normalization can collapse them.
  if (!/^https?:\/\/[^/?#@\\\s]+\/?$/i.test(server) || !URL.canParse(server)) throw new DeviceError('invalid_server');
  const url = new URL(server);
  if (url.protocol !== 'https:' && !['localhost', '127.0.0.1', '[::1]'].includes(url.hostname)) {
    throw new DeviceError('invalid_server');
  }
  return url.origin;
}

function validCredential(value: string): boolean {
  return /^[0-9A-Za-z._~-]{1,4096}$/.test(value);
}

async function readReply(response: http.IncomingMessage, expected: number[], login: boolean): Promise<Reply> {
  const status = response.statusCode ?? 0;
  const id = response.headers['x-request-id'];
  const requestId = isUUID(id) ? id : undefined;
  const invalid = () => new DeviceError('invalid_response', status, requestId);
  if (status >= 300 && status < 400) {
    response.destroy();
    throw invalid();
  }
  const chunks: Buffer[] = [];
  let size = 0;
  for await (const chunk of response) {
    size += chunk.length;
    if (size > 512 * 1024) throw invalid();
    chunks.push(chunk);
  }
  let data: unknown = null;
  if (size > 0) {
    try {
      data = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(Buffer.concat(chunks)));
    } catch {
      // A gateway may respond with HTML. Preserve its HTTP status for bounded retries.
      if (status < 400) throw invalid();
    }
  }
  if (status >= 400) {
    const code = (data as { error?: { code?: unknown } } | null)?.error?.code;
    throw new DeviceError(typeof code === 'string' && /^[a-z][a-z0-9_]{0,63}$/.test(code) ? code : 'request_failed', status, requestId);
  }
  if (!expected.includes(status) || (status !== 204 && (data === null || typeof data !== 'object' || Array.isArray(data)))) {
    throw invalid();
  }
  const reply: Reply = { status, data };
  if (login && status === 200) {
    const cookies = (response.headers['set-cookie'] ?? []).filter(c => c.startsWith('kiko_session='));
    const cookie = cookies[0]?.split(';')[0]?.slice('kiko_session='.length);
    if (cookies.length !== 1 || !cookie || !validCredential(cookie)) throw invalid();
    reply.cookie = cookie;
  }
  return reply;
}

// A private agent for a single origin. Node's HTTP client does not follow redirects
// or persist cookies. No request, header or native transport error is logged.
export class Transport {
  readonly #origin: string;
  readonly #agent: http.Agent;

  constructor(server: string) {
    this.#origin = origin(server);
    this.#agent = this.#origin.startsWith('https:')
      ? new https.Agent({ keepAlive: true, rejectUnauthorized: true })
      : new http.Agent({ keepAlive: true });
  }

  close(): void {
    this.#agent.destroy();
  }

  async request(path: string, options: RequestOptions = {}): Promise<Reply> {
    const { cookie, token, expected = [204], timeoutMs = 5000, method = 'POST' } = options;
    const login = path === 'auth/sessions';
    const user = path === 'auth/session' || path.startsWith('workspaces/');
    const device = path === 'device-pairings/exchange' || path.startsWith('device-grants/');
    if (!/^[a-zA-Z0-9_-]+(?:\/[a-zA-Z0-9_-]+)*$/.test(path) ||
        !(login || user || device || path === 'device-pairings') ||
        method !== (path === 'auth/session' ? 'DELETE' : 'POST') ||
        user !== (cookie !== undefined) || device !== (token !== undefined) ||
        (cookie !== undefined && !validCredential(cookie)) || (token !== undefined && !validCredential(token)) ||
        !Number.isSafeInteger(timeoutMs) || timeoutMs <= 0 || timeoutMs > 30_000) {
      throw new DeviceError('invalid_policy');
    }
    const headers: Record<string, string> = { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' };
    if (login || user) {
      headers.Origin = this.#origin;
      headers['X-CSRF-Protection'] = '1';
    }
    if (cookie) headers.Cookie = 'kiko_session=' + cookie;
    if (token) headers.Authorization = 'Bearer ' + token;
    const timeout = AbortSignal.timeout(timeoutMs);
    const signal = options.signal ? AbortSignal.any([options.signal, timeout]) : timeout;
    try {
      const body = JSON.stringify(options.body ?? {});
      if (Buffer.byteLength(body) > 256 * 1024) throw new DeviceError('invalid_arguments');
      headers['Content-Length'] = String(Buffer.byteLength(body));
      const send = this.#origin.startsWith('https:') ? https.request : http.request;
      const response = await new Promise<http.IncomingMessage>((resolve, reject) => {
        const req = send(this.#origin + '/api/v1/' + path, { method, headers, signal, agent: this.#agent }, resolve);
        req.once('error', reject);
        req.end(body);
      });
      return await readReply(response, expected, login);
    } catch (error) {
      if (options.signal?.aborted) throw new DeviceError('cancelled');
      if (error instanceof DeviceError) throw error;
      throw new DeviceError('device_unavailable');
    }
  }
}
