import { lstat, readdir, realpath, stat } from 'node:fs/promises';
import { dirname, isAbsolute, join, relative, resolve, sep } from 'node:path';
import { homedir } from 'node:os';
import { fileURLToPath } from 'node:url';
import type { FileHandle } from 'node:fs/promises';
import { parsePatch } from './patch-format.js';

const WRITE_TOOLS = new Set(['write', 'edit', 'apply_patch', 'Write', 'Edit']);

function contains(root: string, path: string): boolean {
  const part = relative(root, path);
  return part === '' || (!part.startsWith(`..${sep}`) && part !== '..' && !isAbsolute(part));
}

async function canonical(path: string): Promise<string> {
  try {
    return await realpath(path);
  } catch (error) {
    if (!error || typeof error !== 'object' || !('code' in error) || error.code !== 'ENOENT')
      throw error;
    const parent = dirname(path);
    if (parent === path) throw error;
    return resolve(await canonical(parent), relative(parent, path));
  }
}

export class StateGuard {
  private root = '';
  private work = '';
  private inodes = new Set<string>();
  private resolvedWriteScopes: string[] = [];

  constructor(
    private readonly stateDirectory: string,
    private readonly cwd: string,
    private readonly writeScopes: readonly string[] = [],
  ) {}

  async initialize(): Promise<void> {
    this.root = await realpath(this.stateDirectory);
    const work = await realpath(this.cwd);
    this.work = work;
    const workspace = await canonical('/workspace');
    if (
      contains(work, this.root) ||
      contains(this.root, work) ||
      contains(workspace, this.root) ||
      contains(this.root, workspace)
    )
      throw new Error('Process state and work directories must be separate.');
    const resolved: string[] = [];
    for (const raw of this.writeScopes) {
      const target = await canonical(resolve(work, raw));
      if (!contains(work, target))
        throw new Error('Write scope must stay inside the session work directory.');
      resolved.push(target);
    }
    this.resolvedWriteScopes = resolved;
    await this.refresh();
  }

  async refresh(): Promise<void> {
    const paths = [this.root, ...(await readdir(this.root)).map((name) => join(this.root, name))];
    const inodes = new Set<string>();
    for (const path of paths) {
      let info;
      try {
        info = await lstat(path);
      } catch (error) {
        if (error && typeof error === 'object' && 'code' in error && error.code === 'ENOENT')
          continue;
        throw error;
      }
      if (info.isSymbolicLink() || (info.isFile() && info.nlink !== 1))
        throw new Error('Private process state has an unsafe link.');
      inodes.add(`${info.dev}:${info.ino}`);
    }
    this.inodes = inodes;
  }

  async path(path: string, recursive = false): Promise<void> {
    const target = await canonical(path);
    if (contains(this.root, target) || (recursive && contains(target, this.root)))
      throw new Error('Private process state is not accessible to file tools.');
    try {
      const info = await stat(target);
      if (this.inodes.has(`${info.dev}:${info.ino}`))
        throw new Error('Private process state is not accessible to file tools.');
    } catch (error) {
      if (!error || typeof error !== 'object' || !('code' in error) || error.code !== 'ENOENT')
        throw error;
    }
  }

  async handle(handle: FileHandle): Promise<void> {
    const info = await handle.stat();
    if (this.inodes.has(`${info.dev}:${info.ino}`))
      throw new Error('Private process state is not accessible to file tools.');
  }

  async writePath(path: string): Promise<void> {
    await this.path(path);
    if (this.resolvedWriteScopes.length === 0) return;
    const target = await canonical(path);
    if (!contains(this.work, target))
      throw new Error('Write path is outside the session work directory.');
    if (!this.resolvedWriteScopes.some((scope) => contains(scope, target)))
      throw new Error('Write path is outside the allowed write scopes for this session.');
  }

  async arguments(tool: string, args: Record<string, unknown>): Promise<void> {
    await this.refresh();
    if (tool === 'apply_patch') {
      if (this.resolvedWriteScopes.length > 0 && typeof args.input === 'string') {
        for (const op of parsePatch(args.input)) {
          await this.writePath(resolve(this.cwd, op.path));
          if (op.kind === 'update' && op.move) await this.writePath(resolve(this.cwd, op.move));
        }
      }
      return;
    }
    if (['Read', 'Write', 'Edit', 'Glob', 'Grep'].includes(tool)) {
      const raw = args.file_path ?? args.path;
      const path = typeof raw === 'string' ? raw : this.cwd;
      const resolved = path.startsWith('file://') ? fileURLToPath(path) : resolve(this.cwd, path);
      if (WRITE_TOOLS.has(tool)) {
        await this.writePath(resolved);
      } else {
        await this.path(resolved, tool === 'Glob' || tool === 'Grep');
      }
      return;
    }
    let path = typeof args.path === 'string' ? args.path : this.cwd;
    if (tool === 'read' || tool === 'view_image') {
      await this.path(path.startsWith('file://') ? fileURLToPath(path) : resolve(this.cwd, path));
      return;
    }
    if (path.startsWith('@')) path = path.slice(1);
    path = path.replace(/[\u00a0\u2000-\u200a\u202f\u205f\u3000]/g, ' ');
    if (path === '~') path = homedir();
    else if (path.startsWith('~/')) path = join(homedir(), path.slice(2));
    if (path.startsWith('file://')) path = fileURLToPath(path);
    const resolved = resolve(this.cwd, path);
    if (WRITE_TOOLS.has(tool)) {
      await this.writePath(resolved);
      return;
    }
    await this.path(resolved, tool === 'grep' || tool === 'find' || tool === 'ls');
  }
}
