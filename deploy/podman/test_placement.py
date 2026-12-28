"""Run under systemd-run --user --scope -p Delegate=yes on a Linux test machine."""
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile

import cgroup_broker as broker


def podman(*args):
    return subprocess.check_output(["podman", *args], text=True, timeout=45).strip()


# Bounded load in independent containers. Verify PID 1 reaps adopted children.
payload = """
import os, subprocess, threading, time
assert open('/proc/1/comm').read().strip() == 'podman-init'
for _ in range(5):
    subprocess.run(['sh','-c','sleep 0.05 &'],check=True)
for _ in range(100):
    threading.Thread(target=time.sleep,args=(50,),daemon=True).start()
time.sleep(0.5)
assert subprocess.check_output(['sh','-c','echo ok']).strip()==b'ok'
assert not any(') Z ' in open('/proc/'+v+'/stat').read() for v in os.listdir('/proc') if v.isdigit())
print("ready",flush=True)
time.sleep(50)
"""


def exercise(image, root, listener, ids, processes):
    helper = Path(__file__).resolve().parents[2] / "agent-engine/scripts/start-in-cgroup.py"
    groups = []
    for _ in range(3):
        cid = podman("create", "--pull=never", "--network=none", "--userns=keep-id:uid=1000,gid=1000",
                     "--user=1000:1000", "--cgroups=disabled", "--init", "--memory=2g",
                     "--pids-limit=256", "--interactive", "--entrypoint", "python3", image, "-c", payload)
        ids.append(cid)
        proc = subprocess.Popen([sys.executable, "-I", str(helper), listener.getsockname(), cid],
                                stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, text=True)
        processes.append(proc)
        conn, _ = listener.accept()
        with conn:
            broker.serve(conn, root, os.getuid())
        if proc.stdout.readline().strip() != "ready":
            raise RuntimeError("payload failed")
        pid = int(podman("inspect", "--format", "{{.State.Pid}}", cid))
        leaf = broker.group(pid)
        print(leaf, flush=True)
        assert leaf.parent == root and leaf.name.startswith("kiko-") and leaf not in groups
        assert (leaf / "pids.max").read_text().strip() == "256"
        assert (leaf / "memory.max").read_text().strip() == "2147483648"
        groups.append(leaf)
    total = sum(int((child / "pids.current").read_text()) for child in groups)
    print("Independent sandboxes:", len(groups), "total tasks:", total)
    assert total > 256


if __name__ == "__main__":
    root = broker.group(os.getpid())
    if not root.name.startswith("run-") or not root.name.endswith(".scope"):
        sys.exit("use a temporary delegated systemd-run scope")
    ids, processes = [], []
    with tempfile.TemporaryDirectory() as folder, socket.socket(socket.AF_UNIX) as listener:
        listener.bind(folder + "/placement.sock")
        listener.listen()
        listener.settimeout(10)
        try:
            exercise(sys.argv[1], root, listener, ids, processes)
        finally:
            if ids:
                podman("rm", "--ignore", "--force", "--time", "1", *ids)
            for process in processes:
                process.wait(timeout=10)
