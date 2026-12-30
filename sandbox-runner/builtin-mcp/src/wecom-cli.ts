import type { IncomingMessage, ServerResponse } from 'node:http';
import { Readable } from 'node:stream';
import { pipeline } from 'node:stream/promises';

export function wecomShellEnvironment(port: number, grant: string): Record<string, string> {
  return { KIKO_WECOM_RUNNER_PORT: String(port), KIKO_WECOM_CLI_GRANT: grant };
}

export async function relayWecomCLI(
  request: IncomingMessage,
  response: ServerResponse,
  backend: string,
  grant: string,
  payload: Buffer,
  current: () => boolean,
) {
  const uri = request.url ?? '';
  if (!/^\/wecom-cli\/[a-zA-Z0-9_/-]+$/.test(uri) || uri === '/wecom-cli/token') {
    response.writeHead(403).end();
    return;
  }
  const headers = new Headers({ authorization: 'Bearer ' + grant });
  for (const k of ['accept', 'content-type', 'range', 'x-long-poll-taskid']) {
    const v = request.headers[k];
    if (typeof v === 'string') headers.set(k, v);
  }
  const method = request.method ?? 'POST';
  const upstream = await fetch(backend + '/api/internal/v1' + uri, {
    method,
    headers,
    redirect: 'error',
    signal: AbortSignal.timeout(100_000),
    ...(method === 'GET' ? {} : { body: new Uint8Array(payload) }),
  });
  if (!current()) {
    await upstream.body?.cancel();
    response.writeHead(403).end();
    return;
  }
  response.setHeader('cache-control', 'no-store');
  response.writeHead(
    upstream.status,
    Object.fromEntries(
      [
        'content-type',
        'content-disposition',
        'content-range',
        'accept-ranges',
        'cache-control',
      ].flatMap((k) => {
        const value = upstream.headers.get(k);
        return value ? [[k, value]] : [];
      }),
    ),
  );
  if (upstream.body) await pipeline(Readable.fromWeb(upstream.body as never), response);
  else response.end();
}
