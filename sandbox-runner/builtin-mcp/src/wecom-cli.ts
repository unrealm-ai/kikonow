import type { ServerResponse } from 'node:http';

export function wecomShellEnvironment(port: number, grant: string): Record<string, string> {
  return { KIKO_WECOM_RUNNER_PORT: String(port), KIKO_WECOM_CLI_GRANT: grant };
}

export async function relayWecomToken(
  response: ServerResponse,
  backend: string,
  grant: string,
  current: () => boolean,
) {
  const upstream = await fetch(backend + '/api/internal/v1/wecom-cli/token', {
    method: 'POST',
    headers: { authorization: 'Bearer ' + grant },
    redirect: 'error',
    signal: AbortSignal.timeout(15_000),
  });
  const headers = { 'content-type': 'application/json', 'cache-control': 'no-store' };
  if (!current() || !upstream.ok) {
    await upstream.body?.cancel();
    response
      .writeHead(current() ? upstream.status : 403, headers)
      .end('{"error":"wecom_token_unavailable"}');
    return;
  }
  const result = (await upstream.json()) as { token?: string };
  if (!current() || typeof result.token !== 'string' || !result.token) {
    response.writeHead(403, headers).end('{"error":"wecom_token_unavailable"}');
    return;
  }
  response.writeHead(200, headers).end(JSON.stringify({ token: result.token }));
}
