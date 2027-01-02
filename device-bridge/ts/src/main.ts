#!/usr/bin/env node
import { DeviceError } from './core/types.js';
import { isUUID } from './core/policy.js';
import { Terminal, safe } from './cli/terminal.js';
import { serve } from './cli/serve.js';
import { ownerCommand } from './cli/owner.js';
import { host } from './host/stdio.js';

function parse(input: string[]) {
  const args: Record<string, string> = Object.create(null);
  for (let i = 0; i < input.length; i++) {
    const option = input[i];
    const key = option.slice(2);
    if (!/^--[a-z-]+$/.test(option) || key in args) throw new DeviceError('invalid_policy');
    const value = key === 'window-picker' ? 'true' : input[++i];
    if (!value || value.startsWith('--')) throw new DeviceError('invalid_policy');
    args[key] = value;
  }
  if (!args.server || (args.agent !== undefined && !isUUID(args.agent))) throw new DeviceError('invalid_policy');
  return args;
}

const controller = new AbortController();
for (const event of ['SIGINT', 'SIGTERM', 'SIGHUP'] as const) process.on(event, () => controller.abort());
process.stdout.on('error', () => controller.abort());
process.stderr.on('error', () => controller.abort());

async function main([command, ...rest]: string[]) {
  if (command === 'host' && rest.length === 1 && rest[0] === '--stdio') return host(controller);
  if (!command || command === '--help' || rest.includes('--help')) {
    const lang = rest.indexOf('--lang');
    return new Terminal(lang === -1 ? undefined : rest[lang + 1]).help();
  }
  const args = parse(rest);
  const term = new Terminal(args.lang);
  const allowed = (...extra: string[]) => {
    if (Object.keys(args).some(key => !['server', 'lang', ...extra].includes(key))) throw new DeviceError('invalid_policy');
  };
  try {
    switch (command) {
      case 'demo-window':
      case 'serve':
        allowed('name', 'state-dir', 'agent', ...(command === 'demo-window' ? [] :
          args['window-picker'] ? ['window-picker'] : ['root', 'allow']));
        return await serve(args, command === 'demo-window', term, controller);
      case 'authorize':
      case 'revoke':
        allowed('workspace', command === 'authorize' ? 'agent' : 'grant');
        return await ownerCommand(command, args, term, controller.signal);
      default:
        throw new DeviceError('invalid_policy');
    }
  } finally {
    term.close();
  }
}

main(process.argv.slice(2)).catch(error => {
  const code = error instanceof DeviceError ? error.code : 'device_unavailable';
  process.stderr.write('error=' + safe(code) + '\n');
  process.exitCode = 1;
});
