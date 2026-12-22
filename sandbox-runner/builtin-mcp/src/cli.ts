import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { ProcessFailure } from './process/result.js';

interface Policy {
  key: string;
  env: Record<string, { secret?: boolean; value?: string }>;
  defaults: Record<string, string>;
  config_dir?: string;
}
const policies = JSON.parse(
  readFileSync(new URL('./assets/cli-policy.json', import.meta.url), 'utf8'),
) as Policy[];

export function coversCLI(digest: string | undefined, prior: string) {
  const active = digest?.split(',') ?? [];
  return prior.split(',').every((key) => active.includes(key));
}

export function cliDefaults(directory: string) {
  const env: Record<string, string> = {};
  for (const policy of policies) {
    Object.assign(env, policy.defaults);
    if (policy.config_dir) env[policy.config_dir] = join(directory, policy.config_dir);
  }
  return env;
}

export function validateCLI(value: unknown, rules: Policy[]) {
  const invalid = new ProcessFailure('cli_authorization_unavailable');
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw invalid;
  const fields = value as Record<string, unknown>;
  const env: Record<string, string> = {};
  const secrets: Buffer[] = [];
  for (const policy of rules) {
    for (const [key, rule] of Object.entries(policy.env)) {
      const v = fields[key];
      if (
        typeof v !== 'string' ||
        !v ||
        v.length > 8192 ||
        /[\r\n\0]/.test(v) ||
        (rule.value !== undefined && rule.value !== v)
      )
        throw invalid;
      env[key] = v;
      if (rule.secret) secrets.push(Buffer.from(v));
    }
  }
  if (!secrets.length || Object.keys(fields).length !== Object.keys(env).length) throw invalid;
  return { env, secrets };
}

export async function cliEnvironment(
  url: string | undefined,
  grant: string,
  signal: AbortSignal,
  prior?: string,
) {
  try {
    if (!url) throw new Error();
    const response = await fetch(url + (prior ? '?check=1' : ''), {
      method: 'POST',
      headers: { Authorization: 'Bearer ' + grant, ...(prior ? { 'X-CLI-Accounts': prior } : {}) },
      redirect: 'error',
      signal: AbortSignal.any([signal, AbortSignal.timeout(15000)]),
    });
    if (!response.ok) {
      await response.body?.cancel();
      if (response.status === 403) throw new ProcessFailure('cli_authorization_changed');
      throw new Error();
    }
    const value: unknown = await response.json();
    if (prior) {
      if (!value || typeof value !== 'object' || Array.isArray(value) || Object.keys(value).length)
        throw new Error();
      return { env: {}, secrets: [] };
    }
    // Derive required fields from the signed grant, never from the response.
    const required = grant
      .split('.', 1)[0]!
      .split(',')
      .map((revision) => {
        const key = revision.split(':', 1)[0];
        const policy = policies.find((p) => p.key === key);
        if (!policy || !Object.keys(policy.env).length) throw new Error();
        return policy;
      });
    if (new Set(required).size !== required.length) throw new Error();
    return validateCLI(value, required);
  } catch (error) {
    if (signal.aborted) throw new ProcessFailure('cancelled');
    if (error instanceof ProcessFailure) throw error;
    throw new ProcessFailure('cli_authorization_unavailable');
  }
}

// Filter both raw and decoded ledger output. Retain only a possible token
// prefix between reads, so ordinary interactive output is available immediately.
export class SecretFilter {
  private pending: Buffer = Buffer.alloc(0);
  constructor(private readonly secrets: Buffer[]) {}
  write(chunk: Buffer, final = false): Buffer {
    if (!this.secrets.length) return chunk;
    let bytes = Buffer.concat([this.pending, chunk]);
    this.pending = Buffer.alloc(0);
    for (const secret of this.secrets) {
      let at = bytes.indexOf(secret);
      if (at < 0) continue;
      const parts: Buffer[] = [];
      let start = 0;
      while (at >= 0) {
        parts.push(bytes.subarray(start, at), Buffer.from('[REDACTED]'));
        start = at + secret.length;
        at = bytes.indexOf(secret, start);
      }
      parts.push(bytes.subarray(start));
      bytes = Buffer.concat(parts);
    }
    if (final) return bytes;
    let cut = bytes.length;
    for (const secret of this.secrets) {
      for (let i = Math.max(0, bytes.length - secret.length + 1); i < cut; i++) {
        if (
          bytes[i] === secret[0] &&
          bytes.subarray(i).equals(secret.subarray(0, bytes.length - i))
        ) {
          cut = i;
          break;
        }
      }
    }
    this.pending = Buffer.from(bytes.subarray(cut));
    return bytes.subarray(0, cut);
  }
}
