package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/unrealm-ai/kikonow/contracts/environment"
)

const (
	startFailed       = "sandbox_start_failed"
	resourceExhausted = "sandbox_resource_exhausted"
)

// The gate is shared by all Sessions of an Environment across generations.
// After three failures allow only one half-open probe per five minutes.
func startupCooldown(failures int) time.Duration {
	if failures >= 3 {
		return 5 * time.Minute
	}
	return 10 * time.Second << (failures - 1)
}

// Only this fixed diagnostic vocabulary crosses into logs or Turn results.
// Podman stderr can contain paths, credentials and even Runner output.
type launchError struct {
	code, reason string
	exit         int
}

func (e *launchError) Error() string {
	return fmt.Sprintf("%s: %s (exit %d)", e.code, e.reason, e.exit)
}

func launchFailure(err error) *launchError {
	if failure, ok := errors.AsType[*launchError](err); ok {
		return failure
	}
	return nil
}

func classifyLaunch(err error, stderr string) *launchError {
	e := &launchError{startFailed, "podman startup failed", -1}
	if status, ok := errors.AsType[*exec.ExitError](err); ok {
		e.exit = status.ExitCode()
	} else if err == nil {
		e.exit = 0
	}
	switch {
	case errors.Is(err, syscall.EAGAIN), strings.Contains(stderr, "Resource temporarily unavailable"):
		e.code, e.reason = resourceExhausted, "process creation: Resource temporarily unavailable"
		if strings.Contains(stderr, "crun: clone: Resource temporarily unavailable") {
			e.reason = "crun: clone: Resource temporarily unavailable"
		}
	case strings.Contains(stderr, "sandbox cgroup placement failed"):
		e.reason = "sandbox cgroup placement failed"
	case strings.Contains(stderr, "permission denied"):
		e.reason = "podman permission denied"
	case strings.Contains(stderr, "no space left on device"):
		e.code, e.reason = resourceExhausted, "no space left on device"
	case errors.Is(err, context.DeadlineExceeded):
		e.reason = "Runner readiness timeout"
	case errors.Is(err, errRunnerIdentity):
		e.reason = "Runner identity mismatch"
	}
	return e
}

// Capture a bounded prefix until readiness. A running attachment can live
// for days, and must continue forwarding Runner logs without buffering them.
type launchOutput struct {
	mu     sync.Mutex
	prefix []byte
	ready  bool
}

func (o *launchOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.ready {
		return os.Stderr.Write(p)
	}
	o.prefix = append(o.prefix, p[:min(len(p), 8192-len(o.prefix))]...)
	return len(p), nil
}

func (o *launchOutput) finish() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.ready = true
	s := string(o.prefix)
	o.prefix = nil
	return s
}

func (p *Podman) startCommand(ctx context.Context, id string) *exec.Cmd {
	if p.CgroupSocket != "" {
		return exec.CommandContext(ctx, "/usr/bin/python3", "-I", "/opt/kikonow/agent-engine/scripts/start-in-cgroup.py", p.CgroupSocket, id)
	}
	return exec.CommandContext(ctx, "podman", "start", "--attach", "--interactive", id)
}

func checkCgroupBroker(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }() //nolint:errcheck // No request remains after the one-byte response.
	deadline, _ := ctx.Deadline()
	if err = conn.SetDeadline(deadline); err != nil {
		return err
	}
	if _, err = conn.Write([]byte("?")); err != nil {
		return err
	}
	var reply [1]byte
	if _, err = io.ReadFull(conn, reply[:]); err != nil || reply[0] != '1' {
		return errors.New("sandbox cgroup broker unavailable")
	}
	return nil
}

var sandboxGroup = regexp.MustCompile("^0::/(kiko-[a-f0-9]{32})$")

func verifyPodmanLimits(ctx context.Context, v environment.Descriptor) error {
	c, err := inspectContainer(ctx, v)
	if err != nil || c == nil || !c.State.Running || c.State.Pid <= 0 {
		return errors.New("cannot verify sandbox PID")
	}
	group, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", c.State.Pid))
	match := sandboxGroup.FindStringSubmatch(strings.TrimSpace(string(group)))
	if err != nil || match == nil {
		return errors.New("sandbox has no dedicated cgroup")
	}
	for key, value := range map[string]string{"pids.max": "256", "memory.max": "2147483648"} {
		actual, err := os.ReadFile("/sys/fs/cgroup/" + match[1] + "/" + key)
		if err != nil || strings.TrimSpace(string(actual)) != value {
			return errors.New("sandbox cgroup limit mismatch")
		}
	}
	return nil
}
