import type { IncomingMessage, ServerResponse } from 'node:http';
import { Readable } from 'node:stream';
import { pipeline } from 'node:stream/promises';

const REQUEST_HEADERS = [
  'accept',
  'content-type',
  'mcp-session-id',
  'mcp-protocol-version',
  'x-lark-proxy-version',
  'x-lark-proxy-target',
  'x-lark-proxy-identity',
  'x-lark-proxy-signature',
  'x-lark-proxy-timestamp',
  'x-lark-body-sha256',
  'x-lark-proxy-auth-header',
];

const RESPONSE_HEADERS = [
  'content-type',
  'content-disposition',
  'content-range',
  'mcp-session-id',
  'mcp-protocol-version',
  'x-tt-logid',
];

// Matches the Backend relay limit: 30 MB files plus multipart overhead.
export function feishuCLIRequestBodyLimit(method: string | undefined, url: string | undefined) {
  const path = url?.split('?')[0];
  return (method === 'POST' && path === '/open-apis/im/v1/files' ? 32 : 12) * 1024 * 1024;
}

export function feishuShellEnvironment(
  port: number,
  appID: string,
  grant: string,
): Record<string, string> {
  return {
    LARKSUITE_CLI_AUTH_PROXY: 'http://127.0.0.1:' + String(port),
    LARKSUITE_CLI_APP_ID: appID,
    LARKSUITE_CLI_PROXY_KEY: grant,
    LARKSUITE_CLI_BRAND: 'feishu',
    LARKSUITE_CLI_STRICT_MODE: 'bot',
    LARKSUITE_CLI_DEFAULT_AS: 'bot',
  };
}

// Only the controller-originated live window supplies a grant or target.
// Lark's upstream protocol signs the exact raw path, query, and body.
export async function relayFeishuCLI(
  request: IncomingMessage,
  response: ServerResponse,
  backend: string,
  grant: string,
  payload: Buffer,
  current: () => boolean,
): Promise<void> {
  const uri = request.url ?? '';
  const path = uri.split('?')[0] ?? '';
  if (
    (!path.startsWith('/open-apis/') && path !== '/mcp') ||
    !/^\/[a-zA-Z0-9_./-]+$/.test(path) ||
    path
      .split('/')
      .slice(1)
      .some((part) => part === '' || part === '.' || part === '..')
  ) {
    response.writeHead(403).end();
    return;
  }
  const headers = new Headers({ authorization: 'Bearer ' + grant });
  for (const key of REQUEST_HEADERS) {
    const value = request.headers[key];
    if (typeof value === 'string') headers.set(key, value);
  }
  const method = request.method ?? 'GET';
  const signal = AbortSignal.timeout(30_000);
  const upstream = await fetch(backend + '/api/internal/v1/feishu-cli' + uri, {
    method,
    headers,
    redirect: 'error',
    signal,
    ...(method === 'GET' || method === 'HEAD' ? {} : { body: new Uint8Array(payload) }),
  });
  if (!current()) {
    await upstream.body?.cancel();
    response.writeHead(403).end();
    return;
  }
  response.writeHead(
    upstream.status,
    Object.fromEntries(
      RESPONSE_HEADERS.flatMap((k) => {
        const value = upstream.headers.get(k);
        return value ? [[k, value]] : [];
      }),
    ),
  );
  if (upstream.body) {
    await pipeline(Readable.from(streamResponse(upstream.body)), response);
  } else {
    response.end();
  }
}

async function* streamResponse(stream: ReadableStream<Uint8Array>) {
  const reader = stream.getReader();
  try {
    while (true) {
      const result = await reader.read();
      if (result.done) return;
      yield result.value;
    }
  } finally {
    await reader.cancel();
    reader.releaseLock();
  }
}
