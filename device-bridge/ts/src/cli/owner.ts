import { DeviceError } from '../core/types.js';
import { Transport } from '../core/transport.js';
import { isObject, isUUID, validateGrant } from '../core/policy.js';
import type { Terminal } from './terminal.js';

export async function ownerCommand(command: 'authorize' | 'revoke', args: Record<string, string>,
    term: Terminal, signal: AbortSignal): Promise<void> {
  if (!isUUID(args.workspace) || (command === 'revoke' && !isUUID(args.grant))) {
    throw new DeviceError('invalid_policy');
  }
  const http = new Transport(args.server);
  const workspace = args.workspace.toLowerCase();
  const base = 'workspaces/' + workspace + '/';
  let cookie: string | undefined;
  try {
    const login = {
      method: 'password',
      email: await term.prompt('email', signal),
      password: await term.prompt('password', signal),
    };
    let result = await http.request('auth/sessions', { body: login, expected: [200, 202], signal });
    if (result.status === 202) {
      if (!isObject(result.data) || typeof result.data.challenge_id !== 'string') throw new DeviceError('invalid_response');
      const code = await term.prompt('otp', signal);
      result = await http.request('auth/sessions', {
        body: { ...login, challenge_id: result.data.challenge_id, code }, expected: [200], signal,
      });
    }
    cookie = result.cookie;
    if (!cookie) throw new DeviceError('invalid_response');
    if (command === 'revoke') {
      await http.request(base + 'device-grants/' + args.grant.toLowerCase() + '/revoke', {
        cookie, body: {}, expected: [204], signal,
      });
      term.field('status', 'revoked');
      return;
    }

    const user_code = await term.prompt('code', signal);
    const { data } = await http.request(base + 'device-pairings/inspect', {
      cookie, body: { user_code }, expected: [200], signal,
    });
    if (!isObject(data) || typeof data.name !== 'string' || !isObject(data.environment) ||
        typeof data.environment.os !== 'string' || !Array.isArray(data.capabilities) ||
        !data.capabilities.every(v => ['read', 'create', 'count-lines', 'window'].includes(v)) ||
        (data.agent_id !== undefined && !isUUID(data.agent_id))) throw new DeviceError('invalid_response');
    const agent_id = args.agent?.toLowerCase() ?? data.agent_id;
    if (data.agent_id && data.agent_id !== agent_id) throw new DeviceError('denied');
    term.info([workspace, data.name, data.environment.os, data.capabilities.join(',')].join(' '));
    term.scope(agent_id, typeof data.agent_name === 'string' ? data.agent_name : undefined);
    if (await term.prompt('confirm', signal) !== 'yes') throw new DeviceError('denied');
    const approval = await http.request(base + 'device-grants', {
      cookie, body: { user_code, agent_id }, expected: [201], signal,
    });
    const grant = validateGrant(approval.data);
    if (grant.workspace_id !== workspace || grant.agent_id !== agent_id) throw new DeviceError('invalid_response');
    term.field('grant_id', grant.grant_id);
    term.field('status', 'approved');
  } finally {
    try {
      if (cookie) await http.request('auth/session', { method: 'DELETE', cookie, expected: [204], timeoutMs: 3000 });
    } finally {
      http.close();
    }
  }
}
