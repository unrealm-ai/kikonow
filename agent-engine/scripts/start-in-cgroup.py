"""Join a fresh bounded leaf before Podman spawns conmon and the Runner."""
import os
import socket
import sys

try:
    with socket.socket(socket.AF_UNIX) as broker:
        broker.settimeout(5)
        broker.connect(sys.argv[1])
        broker.sendall(b"+")
        if broker.recv(1) != b"1":
            raise OSError("placement refused")
except OSError:
    print("sandbox cgroup placement failed", file=sys.stderr)
    sys.exit(125)
os.execv("/usr/bin/podman", ["podman", "start", "--attach", "--interactive", sys.argv[2]])
