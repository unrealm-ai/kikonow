import type { ServerResponse } from 'node:http';
import { Readable } from 'node:stream';
import { pipeline } from 'node:stream/promises';

const KIKO_CLI_PATH = /^\/kiko-cli\/[a-z0-9-]+\/[a-z0-9-]+$/;

export function isKikoCLIPath(url: string | undefined): url is string {
  return typeof url === 'string' && KIKO_CLI_PATH.test(url);
}

export function kikoCLIShellEnvironment(port: number, grant: string): Record<string, string> {
  return { KIKO_CLI_RUNNER_PORT: String(port), KIKO_CLI_GRANT: grant };
}

function kikoCLITimeoutMS(path: string): number {
  if (path === '/kiko-cli/media/image' || path === '/kiko-cli/media/edit-image') return 350_000;
  if (path === '/kiko-cli/media/video') return 85_000;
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
  const upstream = await fetch(backend + '/api/internal/v1' + path, {
    method: 'POST',
    headers: {
      authorization: 'Bearer ' + grant,
      'content-type': 'application/json',
      accept: 'application/json',
    },
    body: new Uint8Array(payload),
    redirect: 'error',
    signal: AbortSignal.timeout(kikoCLITimeoutMS(path)),
  });
  if (!current()) {
    await upstream.body?.cancel();
    response
      .writeHead(403, headers)
      .end('{"error":{"code":"execution_window_closed","message":"当前执行窗口已关闭"}}');
    return;
  }
  response.writeHead(upstream.status, headers);
  if (upstream.body) {
    await pipeline(Readable.from(responseChunks(upstream.body)), response);
  } else {
    response.end('{}');
  }
}
