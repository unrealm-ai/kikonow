import { request as httpRequest, type IncomingMessage, type ServerResponse } from 'node:http';
import { request as httpsRequest } from 'node:https';
import { Readable } from 'node:stream';
import { pipeline } from 'node:stream/promises';

export const videoCLIPath = '/kiko-cli/media/video';

const KIKO_CLI_PATH = /^\/kiko-cli\/[a-z0-9-]+\/[a-z0-9-]+$/;

export function isKikoCLIPath(url: string | undefined): url is string {
  return typeof url === 'string' && KIKO_CLI_PATH.test(url);
}

export function kikoCLIShellEnvironment(port: number, grant: string): Record<string, string> {
  return { KIKO_CLI_RUNNER_PORT: String(port), KIKO_CLI_GRANT: grant };
}

function kikoCLITimeoutMS(path: string): number {
  if (path === '/kiko-cli/media/image' || path === '/kiko-cli/media/edit-image') return 350_000;
  if (path === videoCLIPath) return 30 * 60_000 + 20_000;
  if (path.startsWith('/kiko-cli/xhs/')) return 455_000;
  return 30_000;
}

async function* responseChunks(stream: ReadableStream<Uint8Array>) {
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

function requestVideo(
  target: string,
  headers: Record<string, string>,
  payload: Buffer,
  signal: AbortSignal,
): Promise<IncomingMessage> {
  // fetch has a five-minute response-header timeout independent of its signal.
  const url = new URL(target);
  const send = url.protocol === 'https:' ? httpsRequest : httpRequest;
  return new Promise((resolve, reject) => {
    const request = send(url, { method: 'POST', headers, signal }, resolve);
    request.once('error', reject);
    request.end(payload);
  });
}

export async function relayKikoCLI(
  path: string,
  response: ServerResponse,
  backend: string,
  grant: string,
  payload: Buffer,
  current: () => boolean,
): Promise<void> {
  const headers = { 'content-type': 'application/json', 'cache-control': 'no-store' };
  if (!isKikoCLIPath(path)) {
    response.writeHead(404, headers).end('{"error":{"code":"not_found","message":"未知命令路径"}}');
    return;
  }
  const target = backend + '/api/internal/v1' + path;
  const requestHeaders = {
    authorization: 'Bearer ' + grant,
    'content-type': 'application/json',
    accept: 'application/json',
  };
  const timeout = AbortSignal.timeout(kikoCLITimeoutMS(path));
  const denyClosed = () =>
    response
      .writeHead(403, headers)
      .end('{"error":{"code":"execution_window_closed","message":"当前执行窗口已关闭"}}');
  if (path === videoCLIPath) {
    const client = new AbortController();
    const disconnect = () => {
      if (!response.writableEnded) client.abort();
    };
    response.once('close', disconnect);
    try {
      const signal = AbortSignal.any([timeout, client.signal]);
      const upstream = await requestVideo(target, requestHeaders, payload, signal);
      if (!current()) {
        upstream.destroy();
        denyClosed();
        return;
      }
      response.writeHead(upstream.statusCode ?? 502, headers);
      await pipeline(upstream, response);
    } finally {
      response.off('close', disconnect);
    }
    return;
  }
  const upstream = await fetch(target, {
    method: 'POST',
    headers: requestHeaders,
    body: new Uint8Array(payload),
    redirect: 'error',
    signal: timeout,
  });
  if (!current()) {
    await upstream.body?.cancel();
    denyClosed();
    return;
  }
  response.writeHead(upstream.status, headers);
  if (upstream.body) {
    await pipeline(Readable.from(responseChunks(upstream.body)), response);
  } else {
    response.end('{}');
  }
}
