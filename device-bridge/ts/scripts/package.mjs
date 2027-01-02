import { execFileSync } from 'node:child_process';
import {
  chmodSync, copyFileSync, cpSync, existsSync, lstatSync, mkdirSync, mkdtempSync,
  readFileSync, renameSync, rmSync, writeFileSync,
} from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const { arch, platform } = process;
const target = platform + '-' + arch;
const releases = join(root, 'release');
const output = join(releases, target);
const dist = join(root, 'dist');
const { name, version, type, engines } = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8'));
const setup = 'Set KIKO_NODE_RUNTIME to a trusted, unpacked Node.js distribution with bin/node and LICENSE.';
const runtime = resolve(process.argv[2] || process.env.KIKO_NODE_RUNTIME || dirname(dirname(process.execPath)));
const binary = join(runtime, 'bin/node');
const license = join(runtime, 'LICENSE');
const clean = { encoding: 'utf8', env: { PATH: '/usr/bin:/bin', LC_ALL: 'C' }, timeout: 10_000 };

if (process.argv.length > 3) throw new Error('Usage: npm run package -- [node-runtime-directory]');
if (!['darwin', 'linux'].includes(platform)) throw new Error('Unsupported platform: ' + platform);
if (!existsSync(binary) || !lstatSync(binary).isFile()) throw new Error(setup);

// A working executable on the build machine can still depend on Homebrew or a
// distribution-specific libnode. Verify load commands before running the copy.
function checkLibraries(file) {
  if (platform === 'darwin') {
    const lines = execFileSync('/usr/bin/otool', ['-L', file], clean).trimEnd().split('\n');
    if (lines.length > 1 && lines.slice(1).every(line => /^\s+\/(usr\/lib|System\/Library)\//.test(line))) return;
  } else {
    const info = execFileSync('readelf', ['-d', file], clean);
    const libraries = [...info.matchAll(/\(NEEDED\).*?\[([^\]]+)\]/g)].map(match => match[1]);
    const system = /^(?:lib(?:c|m|dl|rt|pthread|stdc\+\+|gcc_s|atomic)\.so(?:\.\d+)*|ld-linux-[\w-]+\.so\.\d+)$/;
    if (libraries.every(lib => system.test(lib)) && !/\((?:RPATH|RUNPATH)\)/.test(info)) return;
  }
  throw new Error('Non-portable shared library dependency in ' + file + '. ' + setup);
}

checkLibraries(binary);
if (!existsSync(license) || !lstatSync(license).isFile() || !lstatSync(license).size) throw new Error(setup);
const native = ['native/posix.node'];
if (platform === 'darwin') native.push('native/kiko-device-window');
for (const file of native) checkLibraries(join(dist, file));

// Keep the caller's working directory and pass every argument verbatim.
const launcher = `#!/bin/sh
set -eu
unset NODE_OPTIONS NODE_PATH
case "$0" in
  */*) dir=\${0%/*} ;;
  *) dir=. ;;
esac
exec "$dir/bin/node" "$dir/dist/main.js" "$@"
`;

mkdirSync(releases, { recursive: true });
const staging = mkdtempSync(join(releases, '.' + target + '-'));
const bundle = join(staging, 'bundle');
const previous = join(staging, 'previous');
try {
  mkdirSync(join(bundle, 'bin'), { recursive: true });
  const node = join(bundle, 'bin/node');
  const cli = join(bundle, 'kiko-device');
  copyFileSync(binary, node);
  chmodSync(node, 0o755);
  copyFileSync(license, join(bundle, 'LICENSE'));
  cpSync(dist, join(bundle, 'dist'), {
    recursive: true,
    filter(path) {
      const stat = lstatSync(path);
      return stat.isDirectory() || (stat.isFile() && (path.endsWith('.js') || native.includes(relative(dist, path))));
    },
  });
  writeFileSync(join(bundle, 'package.json'), JSON.stringify({ name, version, type, engines, private: true }, null, 2) + '\n');
  writeFileSync(cli, launcher, { mode: 0o755 });

  const probe = `JSON.stringify([process.release.name, process.platform, process.arch, process.versions.node, process.config.variables.node_shared])`;
  const [engine, os, cpu, nodeVersion, shared] = JSON.parse(execFileSync(node, ['-p', probe], clean));
  const [major, minor] = nodeVersion.split('.').map(Number);
  if (engine !== 'node' || os !== platform || cpu !== arch || shared || major < 22 || (major === 22 && minor < 19)) {
    throw new Error('Expected standalone Node.js ' + engines.node + ' for ' + target + '. ' + setup);
  }
  execFileSync(node, ['-e', "require('./dist/native/posix.node')"], { ...clean, cwd: bundle });
  execFileSync(cli, ['--help', '--lang', 'en'], { ...clean, cwd: staging, stdio: 'pipe' });

  // Publish only a smoke-tested package, preserving any existing release on failure.
  if (existsSync(output)) {
    if (!lstatSync(output).isDirectory() ||
        JSON.parse(readFileSync(join(output, 'package.json'), 'utf8')).name !== name) {
      throw new Error('Refusing to replace an unrelated release directory.');
    }
    renameSync(output, previous);
  }
  try {
    renameSync(bundle, output);
  } catch (error) {
    if (existsSync(previous)) renameSync(previous, output);
    throw error;
  }
  rmSync(previous, { recursive: true, force: true });
  console.log('Packaged ' + target + ' with Node.js v' + nodeVersion + ' at ' + output);
} finally {
  if (!existsSync(previous)) rmSync(staging, { recursive: true, force: true });
}
