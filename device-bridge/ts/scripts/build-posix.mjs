import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, renameSync, rmSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

if (['darwin', 'linux'].includes(process.platform)) {
  const root = fileURLToPath(new URL('../', import.meta.url));
  const include = [
    process.env.NODE_INCLUDE_DIR,
    join(dirname(process.execPath), '..', 'include', 'node'),
    '/usr/include/node',
    '/usr/local/include/node',
  ].find(path => path && existsSync(join(path, 'node_api.h')));
  if (!include) throw new Error('Set NODE_INCLUDE_DIR to the directory containing node_api.h');
  const out = join(root, 'dist/native');
  const temp = join(out, 'posix.node.' + process.pid);
  mkdirSync(out, { recursive: true });
  try {
    execFileSync(process.env.CC || 'cc', [
      '-std=c11', '-Wall', '-Wextra', '-Werror', '-O2', '-fPIC',
      ...(process.platform === 'darwin' ? ['-bundle', '-undefined', 'dynamic_lookup'] : ['-shared']),
      '-I', include, join(root, 'native/posix/open-at.c'), '-o', temp,
    ], { stdio: 'inherit' });
    renameSync(temp, join(out, 'posix.node'));
  } finally {
    rmSync(temp, { force: true });
  }
}
