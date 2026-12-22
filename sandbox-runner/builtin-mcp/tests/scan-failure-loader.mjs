// Test-only fault injection: the supervisor asks a real subprocess to scan
// its group, but the first scan exits unsuccessfully (e.g. under host load).
import childProcess from 'node:child_process';
import { syncBuiltinESMExports } from 'node:module';

const spawn = childProcess.spawn;
let injected = false;
childProcess.spawn = (file, args, options) => {
  if (file === '/bin/ps' && !injected) {
    injected = true;
    return spawn('/bin/sh', ['-c', 'exit 17'], options);
  }
  return spawn(file, args, options);
};
syncBuiltinESMExports();
