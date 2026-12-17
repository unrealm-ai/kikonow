import { execFile } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { mkdir, stat } from 'node:fs/promises';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { withFileMutationQueue } from '../vendor/pi-tools/lib/core/tools/file-mutation-queue.js';
import { ensureTool } from '../vendor/pi-tools/lib/utils/tools-manager.js';
import { projectReadTool, readFile, writeFile } from './files.js';
import type { NativeResult } from './results.js';
import type { StateGuard } from './state-guard.js';

const exec = promisify(execFile);
type Args = Record<string, unknown>;
type Name = 'Read' | 'Write' | 'Edit' | 'Glob' | 'Grep';

export interface ClaudeFileTool {
  name: Name;
  description: string;
  parameters: object;
  prepareArguments?: undefined;
  execute: (id: string, args: Args, signal: AbortSignal) => Promise<NativeResult>;
}

const definitions = JSON.parse(
  readFileSync(new URL('./assets/claude-tools.json', import.meta.url), 'utf8'),
) as { name: Name; description: string; inputSchema: object }[];

const text = (value: string): NativeResult => ({ content: [{ type: 'text', text: value }] });
const pathFor = (cwd: string, value: string) =>
  value.startsWith('file://') ? fileURLToPath(value) : resolve(cwd, value);

async function ripgrep(args: string[], cwd: string, signal: AbortSignal): Promise<string> {
  signal.throwIfAborted();
  const rg = await ensureTool('rg');
  if (!rg) throw new Error('Ripgrep is unavailable.');
  try {
    return (
      await exec(rg, ['--no-config', '--color=never', ...args], {
        cwd,
        signal,
        maxBuffer: 1024 * 1024,
      })
    ).stdout;
  } catch (error) {
    if (error && typeof error === 'object' && 'code' in error && error.code === 1) return '';
    throw new Error('Search failed. Check the pattern and path or narrow the search.');
  }
}

export function createClaudeFileTools(cwd: string, guard?: StateGuard): ClaudeFileTool[] {
  const read = projectReadTool(cwd, guard);
  const executors: Record<Name, ClaudeFileTool['execute']> = {
    async Read(id, args, signal) {
      const offset = (args.offset as number | undefined) ?? 1;
      const limit = args.limit as number | undefined;
      const result = await read.execute(
        id,
        { path: args.file_path as string, offset, limit },
        signal,
      );
      if (result.content.some(({ type }) => type === 'image')) return result;
      const block = result.content[0];
      if (block?.type !== 'text') return result;
      const truncated = (result.details as { truncation?: { outputLines: number } } | undefined)
        ?.truncation;
      const lines = block.text.replace(/\n$/, '').split('\n');
      const total = truncated?.outputLines ?? Math.min(limit ?? lines.length, lines.length);
      block.text = lines
        .slice(0, total)
        .map((line, i) => `${String(offset + i).padStart(6)}\t${line}`)
        .concat(lines.slice(total))
        .join('\n');
      return result;
    },
    async Write(_id, args, signal) {
      const path = pathFor(cwd, args.file_path as string);
      return withFileMutationQueue(path, async () => {
        signal.throwIfAborted();
        await guard?.path(path);
        signal.throwIfAborted();
        await mkdir(dirname(path), { recursive: true });
        await writeFile(path, args.content as string, guard);
        return text(`Wrote ${args.file_path as string}`);
      });
    },
    async Edit(_id, args, signal) {
      const path = pathFor(cwd, args.file_path as string);
      return withFileMutationQueue(path, async () => {
        signal.throwIfAborted();
        const original = (await readFile(path, guard)).toString('utf8');
        const old = args.old_string as string;
        const next = args.new_string as string;
        if (old === next) throw new Error('old_string and new_string must differ.');
        const parts = original.split(old);
        if (parts.length === 1) throw new Error('old_string was not found exactly in the file.');
        if (parts.length > 2 && args.replace_all !== true)
          throw new Error('old_string matches more than once; add context or set replace_all.');
        signal.throwIfAborted();
        await writeFile(path, parts.join(next), guard);
        return text(`Updated ${args.file_path as string} (${parts.length - 1} replacement(s)).`);
      });
    },
    async Glob(_id, args, signal) {
      const path = pathFor(cwd, (args.path as string | undefined) ?? '.');
      await guard?.path(path, true);
      const raw = await ripgrep(
        ['--files', '--hidden', '--glob', args.pattern as string],
        path,
        signal,
      );
      const matches = await Promise.all(
        raw
          .replace(/\n$/, '')
          .split('\n')
          .filter(Boolean)
          .map(async (file) => ({
            file,
            modified: await stat(resolve(path, file)).then(
              (info) => info.mtimeMs,
              () => 0,
            ),
          })),
      );
      matches.sort((a, b) => b.modified - a.modified || a.file.localeCompare(b.file));
      return text(
        matches.length
          ? matches
              .slice(0, 100)
              .map(({ file }) => resolve(path, file))
              .join('\n') + (matches.length > 100 ? '\n[Results truncated; narrow the glob.]' : '')
          : 'No files found',
      );
    },
    async Grep(_id, args, signal) {
      const path = pathFor(cwd, (args.path as string | undefined) ?? '.');
      await guard?.path(path, true);
      const isDir = (await stat(path)).isDirectory();
      const flags = ['--hidden', '--with-filename', '--no-heading'];
      switch (args.output_mode) {
        case 'content': {
          if (args['-n'] !== false) flags.push('--line-number');
          const context = args.context ?? args['-C'];
          for (const [flag, value] of [
            ['-C', context],
            ['-A', args['-A']],
            ['-B', args['-B']],
          ] as const)
            if (typeof value === 'number') flags.push(flag, String(value));
          break;
        }
        case 'count':
          flags.push('--count');
          break;
        default:
          flags.push('--files-with-matches');
      }
      if (args['-i']) flags.push('--ignore-case');
      if (args.multiline) flags.push('--multiline', '--multiline-dotall');
      if (args.glob) flags.push('--glob', args.glob as string);
      if (args.type) flags.push('--type', args.type as string);
      const raw = await ripgrep(
        [...flags, '--', args.pattern as string, isDir ? '.' : path],
        isDir ? path : dirname(path),
        signal,
      );
      const rows = raw.replace(/\n$/, '').split('\n');
      const offset = (args.offset as number | undefined) ?? 0;
      const limit = (args.head_limit as number | undefined) ?? 250;
      return text(
        raw.length
          ? rows.slice(offset, limit ? offset + limit : undefined).join('\n')
          : 'No matches found',
      );
    },
  };
  return definitions.map(({ name, description, inputSchema }) => ({
    name,
    description,
    parameters: inputSchema,
    execute: executors[name],
  }));
}
