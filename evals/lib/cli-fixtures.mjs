import fs from 'node:fs';
import { names, modelToolArgs, toolName } from './fixtures.mjs';

const groups = ['todo', 'schedule', 'trigger'];
const operations = groups.flatMap(group => {
  const docs = JSON.parse(fs.readFileSync(new URL(`../../backend/cli/client/docs/${group}.json`, import.meta.url)));
  return docs.actions.map(doc => ({
    group, doc,
    name: group === 'trigger' ? 'get_trigger_run_result' : `task_card_${group}_${doc.action}`,
  }));
});
export const cliOperations = new Map(operations.map(op => [op.name, op]));

export function cliScopes(fixture) {
  if (fixture.reportOnly) return { planning: false, trigger: false };
  const expected = fixture.expectedTools ?? [fixture.expectedTool];
  return {
    planning: expected.some(name => ['todo','schedule'].includes(cliOperations.get(name)?.group)),
    trigger: fixture.group === true,
  };
}

const shellQuote = text => "'" + text.replaceAll("'", "'\\''") + "'";
export function cliCommand(name, args) {
  const op = cliOperations.get(name);
  return `kiko ${op.group} ${op.doc.action}` + (Object.keys(args).length ? ' --json ' + shellQuote(JSON.stringify(args)) : '');
}

export function fixtureTool(name, args) {
  return cliOperations.has(name)
    ? {name:toolName(names.bashStart),arguments:JSON.stringify({command:cliCommand(name,args)})}
    : {name:toolName(name),arguments:JSON.stringify(modelToolArgs(name,args))};
}

export function cliReceipt(receipt, exitCode = receipt.error ? 2 : 0) {
  return {
    process_id: 'offline-cli', state: 'exited', exit_code: exitCode,
    chunks: [{stream: exitCode ? 'stderr' : 'stdout', text: (typeof receipt === 'string' ? receipt : JSON.stringify(receipt)) + '\n'}],
    has_more: false,
  };
}

// Recognize one literal CLI command. Never evaluate shell or read files here.
function words(line) {
  const chunks = /'[^']*'|"[^"$`\\]*"|\\['"\\]|[^\s'"\\$;&|<>()`]+/gy;
  const out = [];
  let current = '', joined = false, i = 0;
  while (i < line.length) {
    if (/\s/.test(line[i])) {
      if (joined) out.push(current);
      current = ''; joined = false; i++; continue;
    }
    chunks.lastIndex = i;
    const token = chunks.exec(line)?.[0];
    if (!token) throw Error('unsupported_cli_syntax');
    current += token[0] === "'" || token[0] === '"' ? token.slice(1, -1) : token[0] === '\\' ? token.slice(1) : token;
    joined = true; i = chunks.lastIndex;
  }
  if (joined) out.push(current);
  return out;
}

export function decodeCLI(command, fixture) {
  if (typeof command !== 'string' || !/^\s*kiko\b/.test(command)) return null;
  try {
    const heredoc = /^(.*?) <<'([A-Za-z_][A-Za-z_0-9]*)'\r?\n([\s\S]*)$/.exec(command.trim());
    const [bin, group, action, ...flags] = words(heredoc?.[1] ?? command.trim());
    const op = operations.find(x => x.group === group && x.doc.action === action);
    const scopes = cliScopes(fixture);
    if (bin !== 'kiko' || !op || !(group === 'trigger' ? scopes.trigger : scopes.planning)) throw Error('cli_not_exposed');
    if (flags.length === 1 && ['--help','-h'].includes(flags[0]) && !heredoc) {
      const {description, usage, fields, output_hint} = op.doc;
      return {name: op.name, args: {}, help: [description, ...usage, ...fields.map(f => `--${f.flag} (${f.json_key}): ${f.description}`), output_hint].join('\n')};
    }
    let args = {};
    if (heredoc) {
      const [, , marker, body] = heredoc;
      if (flags.join(' ') !== '--input-file -' || !body.endsWith('\n' + marker)) throw Error('unsupported_cli_input');
      args = JSON.parse(body.slice(0, -(marker.length + 1)));
    } else if (flags[0] === '--json' && flags.length === 2) {
      args = JSON.parse(flags[1]);
    } else {
      for (let i = 0; i < flags.length; i += 2) {
        const field = op.doc.fields.find(f => '--' + f.flag === flags[i]);
        if (!field || flags[i + 1] === undefined || flags[i + 1].startsWith('--') || Object.hasOwn(args, field.json_key)) throw Error('invalid_cli_flag');
        args[field.json_key] = field.type === 'string' ? flags[i + 1] : JSON.parse(flags[i + 1]);
      }
    }
    if (!args || typeof args !== 'object' || Array.isArray(args)) throw Error('invalid_cli_arguments');
    const fields = new Map(op.doc.fields.map(f => [f.json_key, f]));
    for (const [key,value] of Object.entries(args)) {
      const f = fields.get(key);
      if (!f || (f.type.startsWith('array') ? !Array.isArray(value) :
        f.type === 'integer' ? !Number.isInteger(value) :
        typeof value !== f.type || (f.type === 'object' && (!value || Array.isArray(value))))) throw Error('invalid_cli_arguments');
    }
    if (op.doc.fields.some(f => f.required && (!Object.hasOwn(args,f.json_key) || (f.type === 'string' && !args[f.json_key].trim())))) throw Error('missing_cli_argument');
    return {name: op.name,args};
  } catch (error) {
    return {reason: error instanceof SyntaxError ? 'invalid_cli_json' : error.message};
  }
}
