// Test-only: use a slow real process for the first group scan, exceeding
// the scanner's two-second timeout while Bash exits normally.
import childProcess from 'node:child_process';
import { syncBuiltinESMExports } from 'node:module';

const spawn = childProcess.spawn;
let injected = false;
childProcess.spawn = (file, args, options) => {
  if (file === '/bin/ps' && !injected) {
    injected = true;
    return spawn('/bin/sleep', ['3'], options);
  }
  return spawn(file, args, options);
};
syncBuiltinESMExports();
