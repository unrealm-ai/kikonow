"""Host-side cgroup v2 placement for one Docker Engine, using systemd socket activation."""
import contextlib
import os
from pathlib import Path
import re
import socket
import struct
import subprocess
import sys
import time
import uuid


def group(pid):
    for line in Path(f"/proc/{pid}/cgroup").read_text().splitlines():
        if line.startswith("0::/"):
            return Path("/sys/fs/cgroup") / line[4:]
    raise ValueError("cgroup v2 required")


def move(pid, origin, target):
    if group(pid) != origin:
        raise ValueError("unexpected peer cgroup")
    (target / "cgroup.procs").write_text(str(pid))


def prepare(root):
    # cgroup v2 domain controllers require an empty parent. Docker exec
    # falls back to the init process's leaf once the parent is internal.
    engine = root / "engine"
    engine.mkdir(exist_ok=True)
    control = root / "cgroup.subtree_control"
    for _ in range(10):
        if {"pids", "memory"} <= set(control.read_text().split()):
            return engine
        for pid in (root / "cgroup.procs").read_text().split():
            with contextlib.suppress(FileNotFoundError, ProcessLookupError):
                move(int(pid), root, engine)
        try:
            control.write_text("+pids +memory")
        except OSError:
            time.sleep(0.05)
    raise ValueError("controllers unavailable")


def allocate(root, pid, engine):
    child = root / ("kiko-" + uuid.uuid4().hex)
    child.mkdir()
    try:
        (child / "pids.max").write_text("256")
        (child / "memory.max").write_text("2147483648")
        move(pid, engine, child)
    except Exception:
        with contextlib.suppress(OSError):
            child.rmdir()
        raise


def container_group(name):
    cid = subprocess.check_output(
        ["/usr/bin/docker", "inspect", "--type", "container", "-f", "{{.Id}}", name],
        timeout=3, text=True).strip()
    if not re.fullmatch("[a-f0-9]{64}", cid):
        raise ValueError("invalid container")
    return Path("/sys/fs/cgroup/system.slice") / f"docker-{cid}.scope"


def serve(conn, root, uid):
    conn.settimeout(2)
    pid, caller, _ = struct.unpack("3i", conn.getsockopt(socket.SOL_SOCKET, socket.SO_PEERCRED, 12))
    if caller != uid or pid <= 0:
        raise ValueError("invalid caller")
    command = conn.recv(1)
    if command not in (b"?", b"+"):
        raise ValueError("invalid command")
    if group(pid) not in (root, root / "engine"):
        raise ValueError("outside configured Engine")
    engine = prepare(root)
    for old in root.glob("kiko-*"):
        # The kernel refuses rmdir for populated groups.
        with contextlib.suppress(OSError):
            old.rmdir()
    if command == b"+":
        allocate(root, pid, engine)
    conn.sendall(b"1")


if __name__ == "__main__":
    if os.environ.get("LISTEN_PID") != str(os.getpid()) or os.environ.get("LISTEN_FDS") != "1":
        sys.exit("requires one systemd socket")
    listener = socket.socket(fileno=3)
    while True:
        connection, _ = listener.accept()
        with connection:
            try:
                serve(connection, container_group(sys.argv[1]), int(sys.argv[2]))
            except (OSError, ValueError, subprocess.SubprocessError) as error:
                print("sandbox placement rejected", type(error).__name__, str(error), file=sys.stderr)
