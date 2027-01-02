import { execFileSync } from 'node:child_process';
import { mkdirSync } from 'node:fs';

if (process.platform === 'darwin') {
  const root = new URL('../', import.meta.url);
  mkdirSync(new URL('dist/native/', root), { recursive: true });
  execFileSync('/usr/bin/xcrun', [
    '--sdk', 'macosx', 'clang', '-fobjc-arc', '-mmacosx-version-min=13.0',
    '-Wall', '-Wextra', '-Werror', '-O2',
    '-framework', 'AppKit', '-framework', 'ApplicationServices',
    'native/darwin/main.m', 'native/darwin/Accessibility.m',
    '-o', 'dist/native/kiko-device-window',
  ], { cwd: root, stdio: 'inherit' });
}
