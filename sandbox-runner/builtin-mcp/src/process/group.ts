import { spawn } from 'node:child_process';
import { readFile } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';

interface Member {
  pid: number;
  group: number;
  session: number;
  stamp: string;
  state: string;
}
let pending: Promise<Member[]> | undefined;

export class GroupScanFailure extends Error {
  constructor(readonly code: string) {
    super(code);
  }
}

export function groupScanReason(error: unknown): string {
  return error instanceof GroupScanFailure ? error.code : 'group_scan_failed';
}

async function scan(): Promise<Member[]> {
  const stdout = await new Promise<string>((resolve, reject) => {
    const child = spawn('/bin/ps', ['-axo', 'pid=,pgid=,sess=,lstart=,stat='], {
      detached: true,
      stdio: ['ignore', 'pipe', 'ignore'],
      env: { PATH: '/usr/bin:/bin', LC_ALL: 'C' },
    });
    let text = '';
    let failure: string | undefined;
    const timeout = setTimeout(() => {
      failure = 'ps_timeout';
      child.kill('SIGKILL');
    }, 2000);
    child.stdout.on('data', (bytes: Buffer) => {
      text += bytes.toString();
      if (Buffer.byteLength(text) > 2 * 1024 * 1024) {
        failure ??= 'ps_output_limit';
        child.kill('SIGKILL');
      }
    });
    child.once('error', () => {
      clearTimeout(timeout);
      reject(new GroupScanFailure('ps_spawn_failed'));
    });
    child.once('close', (code) => {
      clearTimeout(timeout);
      if (code === 0 && !failure) resolve(text);
      else reject(new GroupScanFailure(failure ?? 'ps_exit_nonzero'));
    });
  });
  const result: Member[] = [];
  for (const line of stdout.split('\n')) {
    const match = /^\s*(\d+)\s+(\d+)\s+(\S+)\s+(.{24})\s+(\S+)\s*$/.exec(line);
    if (match)
      result.push({
        pid: Number(match[1]),
        group: Number(match[2]),
        session: Number(match[3]),
        stamp: match[4]!,
        state: match[5]!,
      });
  }
  return result;
}

export async function groupMembers(group: number): Promise<Member[]> {
  pending ??= scan().finally(() => {
    pending = undefined;
  });
  const found = (await pending).filter(
    (member) => member.group === group && !member.state.includes('Z'),
  );
  if (process.platform !== 'linux') return found;
  const result = await Promise.all(
    found.map(async (member) => {
      try {
        const raw = await readFile(`/proc/${member.pid}/stat`, 'utf8');
        const fields = raw.slice(raw.lastIndexOf(')') + 2).split(' ');
        if (Number(fields[2]) !== group || fields[0] === 'Z') return undefined;
        return { ...member, session: Number(fields[3]), state: fields[0]!, stamp: fields[19]! };
      } catch (error) {
        // /proc may open successfully and then return ESRCH from read when
        // the task exits. Both races mean this member is gone, not that the
        // whole supervisor or its remaining group should be abandoned.
        if (
          error &&
          typeof error === 'object' &&
          'code' in error &&
          (error.code === 'ENOENT' || error.code === 'ESRCH')
        )
          return undefined;
        throw new GroupScanFailure('proc_stat_read_failed');
      }
    }),
  );
  return result.filter((member) => member !== undefined);
}

// No recovered PID enters this class. A same-group trusted keeper keeps an
// incarnation anchor alive after the command exits but descendants remain.
export class ProcessGroup {
  private keeper: { pid: number; stamp: string } | undefined;
  private ended = false;
  private uncertain = false;
  private inspectionFailure: string | undefined;
  identity = '';

  constructor(
    readonly pid: number,
    private readonly sendSignal: (signal: NodeJS.Signals) => Promise<void>,
    private readonly inspectDiagnostic: (reason: string) => void = () => {},
  ) {}

  async establish(
    readyPid: number,
    exited: () => boolean,
    scanFailed: (reason: string) => void = () => {},
  ): Promise<void> {
    if (readyPid !== this.pid) throw new Error('Supervisor identity does not match readiness.');
    const until = Date.now() + 5000;
    let reported = false;
    while (Date.now() < until && !exited()) {
      let current: Member[];
      try {
        current = await groupMembers(this.pid);
      } catch (error) {
        if (!reported) {
          scanFailed(groupScanReason(error));
          reported = true;
        }
        await delay(50);
        continue;
      }
      const leader = current.find((member) => member.pid === this.pid);
      if (leader && (process.platform !== 'linux' || leader.session === this.pid)) {
        this.keeper = leader;
        this.identity = JSON.stringify(current.map(({ pid, stamp }) => ({ pid, stamp })));
        return;
      }
      await delay(10);
    }
    throw new Error('Process launch identity could not be established.');
  }

  async inspect(): Promise<boolean | null> {
    if (this.ended) return true;
    if (this.uncertain || !this.keeper) return null;
    let current: Member[];
    try {
      current = await groupMembers(this.pid);
    } catch (error) {
      const reason = groupScanReason(error);
      if (this.inspectionFailure !== reason) this.inspectDiagnostic(reason);
      this.inspectionFailure = reason;
      return null;
    }
    if (this.inspectionFailure) {
      this.inspectDiagnostic('group_scan_recovered');
      this.inspectionFailure = undefined;
    }
    if (!current.length) {
      this.ended = true;
      return true;
    }
    const anchored = current.some(
      (member) => member.pid === this.keeper?.pid && member.stamp === this.keeper.stamp,
    );
    if (!anchored) {
      this.inspectDiagnostic('group_anchor_missing');
      this.uncertain = true;
      return null;
    }
    return false;
  }

  async signal(signal: NodeJS.Signals): Promise<boolean> {
    const quiet = await this.inspect();
    if (quiet === true) return true;
    if (quiet === null) return false;
    try {
      // The live supervisor signals its OWN group, so a death between this
      // observation and dispatch cannot redirect a bare numeric PGID signal.
      await this.sendSignal(signal);
      return true;
    } catch (error) {
      if (error && typeof error === 'object' && 'code' in error && error.code === 'ESRCH')
        return (await this.inspect()) === true;
      return false;
    }
  }
}
